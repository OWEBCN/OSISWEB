package operations

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type workflowRequest struct {
	Reason string `json:"reason"`
}

func (h *Handler) submitProker(w http.ResponseWriter, r *http.Request) {
	h.transitionProker(w, r, "proker.submitted", "proker.submit", []string{"draft", "changes_requested"}, "submitted", false, true)
}

func (h *Handler) reviewProker(w http.ResponseWriter, r *http.Request) {
	h.transitionProker(w, r, "proker.admin_reviewed", "proker.admin_review", []string{"submitted"}, "admin_reviewed", true, false)
}

func (h *Handler) requestChangesProker(w http.ResponseWriter, r *http.Request) {
	h.transitionProker(w, r, "proker.changes_requested", "proker.admin_review", []string{"submitted", "admin_reviewed"}, "changes_requested", true, false)
}

func (h *Handler) rejectProker(w http.ResponseWriter, r *http.Request) {
	h.transitionProker(w, r, "proker.rejected", "proker.approve", []string{"admin_reviewed"}, "rejected", true, false)
}

func (h *Handler) decideProker(w http.ResponseWriter, r *http.Request) {
	h.transitionProker(w, r, "proker.approved", "proker.approve", []string{"admin_reviewed"}, "approved", true, false)
}

func (h *Handler) cancelProker(w http.ResponseWriter, r *http.Request) {
	h.transitionProker(w, r, "proker.cancelled", "proker.cancel", []string{"draft", "submitted", "admin_reviewed", "changes_requested", "approved"}, "cancelled", true, false)
}

func (h *Handler) transitionProker(w http.ResponseWriter, r *http.Request, action, permission string, allowedStates []string, nextState string, reasonRequired, createVersion bool) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if !validateOperationsJSONBody(w, r, 8*1024) { return }
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request workflowRequest
	if err := decoder.Decode(&request); err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	request.Reason = strings.TrimSpace(request.Reason)
	if reasonRequired && request.Reason == "" {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	if len(request.Reason) > 2000 {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	event := auditlog.EventFromContext(r.Context(), action, auditlog.OutcomeSuccess)
	if event.ActorType != auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) {
		writeOperationsError(w, http.StatusUnauthorized)
		return
	}

	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()

	var periodID string
	err = tx.QueryRowContext(r.Context(), `
		SELECT period_id::text FROM operations.prokers WHERE id=$1::uuid
	`, scope.ProjectID).Scan(&periodID)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err := lockWritablePeriod(r.Context(), tx, periodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}

	var status, lockedPeriodID, divisionID, code, title, purpose, description, startsOn, endsOn string
	err = tx.QueryRowContext(r.Context(), `
		SELECT workflow_status, period_id::text, COALESCE(division_id::text,''), code, title, purpose, description,
		       COALESCE(starts_on::text,''), COALESCE(ends_on::text,'')
		FROM operations.prokers WHERE id=$1::uuid FOR UPDATE
	`, scope.ProjectID).Scan(&status, &lockedPeriodID, &divisionID, &code, &title, &purpose, &description, &startsOn, &endsOn)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if lockedPeriodID != periodID {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	allowed := false
	for _, state := range allowedStates {
		if status == state {
			allowed = true
			break
		}
	}
	if !allowed {
		writeOperationsError(w, http.StatusConflict)
		return
	}

	var versionID any
	if createVersion {
		var nextVersion int
		if err := tx.QueryRowContext(r.Context(), `SELECT COALESCE(MAX(version_number),0)+1 FROM operations.proker_versions WHERE proker_id=$1::uuid`, scope.ProjectID).Scan(&nextVersion); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		snapshot, _ := json.Marshal(map[string]any{
			"code": code, "title": title, "purpose": purpose, "description": description,
			"division_id": nullableStringValue(divisionID), "starts_on": nullableStringValue(startsOn), "ends_on": nullableStringValue(endsOn),
			"version": nextVersion,
		})
		var createdVersionID string
		if err := tx.QueryRowContext(r.Context(), `
			INSERT INTO operations.proker_versions(proker_id,version_number,snapshot,created_by)
			VALUES($1::uuid,$2,$3::jsonb,$4::uuid) RETURNING id::text
		`, scope.ProjectID, nextVersion, string(snapshot), event.ActorUserID).Scan(&createdVersionID); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		versionID = createdVersionID
	}
	if _, err := tx.ExecContext(r.Context(), `UPDATE operations.prokers
		SET workflow_status=$2::text,
		    status=CASE
		      WHEN $2::text='approved' THEN 'planned'::varchar
		      WHEN $2::text='cancelled' THEN 'cancelled'::varchar
		      ELSE status
		    END,
		    updated_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid`, scope.ProjectID, nextState); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO operations.proker_workflow_events(proker_id,version_id,action,actor_user_id,reason)
		VALUES($1::uuid,$2::uuid,$3,$4::uuid,$5)
	`, scope.ProjectID, versionID, strings.TrimPrefix(action, "proker."), event.ActorUserID, request.Reason); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	event.EntityType = "proker"
	event.EntityID = scope.ProjectID
	if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]string{"id": scope.ProjectID, "workflow_status": nextState})
}

func nullableStringValue(value string) any {
	if value == "" { return nil }
	return value
}

type prokerHistoryItem struct {
	ID string `json:"id"`
	Action string `json:"action"`
	Reason string `json:"reason"`
	ActorUserID string `json:"actor_user_id"`
	VersionNumber *int `json:"version_number,omitempty"`
	Snapshot json.RawMessage `json:"snapshot,omitempty"`
	Metadata json.RawMessage `json:"metadata,omitempty"`
	CreatedAt string `json:"created_at"`
}

func (h *Handler) getProkerHistory(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopeProject {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT event.id::text, event.action, event.reason, event.actor_user_id::text,
		       version.version_number, version.snapshot, event.metadata,
		       to_char(event.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.proker_workflow_events event
		LEFT JOIN operations.proker_versions version
		  ON version.id=event.version_id AND version.proker_id=event.proker_id
		WHERE event.proker_id=$1::uuid
		ORDER BY event.created_at ASC, event.id ASC
	`, scope.ProjectID)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	items := make([]prokerHistoryItem, 0)
	for rows.Next() {
		var item prokerHistoryItem
		var versionNumber sql.NullInt64
		var snapshot []byte
		if err := rows.Scan(&item.ID, &item.Action, &item.Reason, &item.ActorUserID, &versionNumber, &snapshot, &item.Metadata, &item.CreatedAt); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		if versionNumber.Valid {
			value := int(versionNumber.Int64)
			item.VersionNumber = &value
		}
		if len(snapshot) > 0 {
			item.Snapshot = append(json.RawMessage(nil), snapshot...)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]any{"items": items})
}
