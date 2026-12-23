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

type createProkerAmendmentRequest struct {
	Reason      string  `json:"reason"`
	Title       string  `json:"title"`
	Purpose     string  `json:"purpose"`
	Description string  `json:"description"`
	StartsOn    *string `json:"starts_on"`
	EndsOn      *string `json:"ends_on"`
}

type prokerAmendmentSnapshot struct {
	Code        string  `json:"code"`
	DivisionID  *string `json:"division_id"`
	Title       string  `json:"title"`
	Purpose     string  `json:"purpose"`
	Description string  `json:"description"`
	StartsOn    *string `json:"starts_on"`
	EndsOn      *string `json:"ends_on"`
}

func (h *Handler) createProkerAmendment(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	if !validateOperationsJSONBody(w, r, 64*1024) { return }
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request createProkerAmendmentRequest
	if err := decoder.Decode(&request); err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	request.Reason = strings.TrimSpace(request.Reason)
	request.Title = strings.TrimSpace(request.Title)
	request.Purpose = strings.TrimSpace(request.Purpose)
	request.Description = strings.TrimSpace(request.Description)
	if request.Reason == "" || len(request.Reason) > 2000 || request.Title == "" || len(request.Title) > 180 {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	startsOn, err := parseOptionalDate(request.StartsOn)
	if err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	endsOn, err := parseOptionalDate(request.EndsOn)
	if err != nil || (startsOn != nil && endsOn != nil && endsOn.Before(*startsOn)) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}

	event := auditlog.EventFromContext(r.Context(), "operations.proker.amendment_submitted", auditlog.OutcomeSuccess)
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

	_, approved, lockErr := lockWritableProject(r.Context(), tx, scope.ProjectID)
	if errors.Is(lockErr, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if lockErr != nil {
		writeWritablePeriodLockError(w, lockErr)
		return
	}
	if !approved {
		writeOperationsError(w, http.StatusConflict)
		return
	}

	var code, divisionID, workflowStatus string
	err = tx.QueryRowContext(r.Context(), `
		SELECT code, COALESCE(division_id::text,''), workflow_status
		FROM operations.prokers WHERE id=$1::uuid
	`, scope.ProjectID).Scan(&code, &divisionID, &workflowStatus)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if workflowStatus != "approved" {
		writeOperationsError(w, http.StatusConflict)
		return
	}

	var baseVersionID string
	err = tx.QueryRowContext(r.Context(), `
		SELECT id::text FROM operations.proker_versions
		WHERE proker_id=$1::uuid ORDER BY version_number DESC LIMIT 1
	`, scope.ProjectID).Scan(&baseVersionID)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	var divisionValue *string
	if divisionID != "" {
		divisionValue = &divisionID
	}
	snapshot, err := json.Marshal(prokerAmendmentSnapshot{
		Code: code, DivisionID: divisionValue, Title: request.Title,
		Purpose: request.Purpose, Description: request.Description,
		StartsOn: request.StartsOn, EndsOn: request.EndsOn,
	})
	if err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var amendmentID string
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO operations.proker_amendments
		  (proker_id,base_version_id,proposed_snapshot,reason,created_by)
		VALUES ($1::uuid,$2::uuid,$3::jsonb,$4,$5::uuid)
		RETURNING id::text
	`, scope.ProjectID, baseVersionID, string(snapshot), request.Reason, event.ActorUserID).Scan(&amendmentID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeOperationsError(w, http.StatusConflict)
			return
		}
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO operations.proker_workflow_events(proker_id,version_id,action,actor_user_id,reason,metadata)
		VALUES($1::uuid,$2::uuid,'amendment_submitted',$3::uuid,$4,$5::jsonb)
	`, scope.ProjectID, baseVersionID, event.ActorUserID, request.Reason, amendmentMetadata(amendmentID)); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	event.EntityType, event.EntityID = "proker", scope.ProjectID
	if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusCreated, map[string]string{"id": amendmentID, "status": "submitted"})
}

func amendmentMetadata(amendmentID string) string {
	encoded, _ := json.Marshal(map[string]string{"amendment_id": amendmentID})
	return string(encoded)
}

func (h *Handler) reviewProkerAmendment(w http.ResponseWriter, r *http.Request) {
	h.transitionProkerAmendment(w, r, "admin_reviewed", "amendment_admin_reviewed", "proker.admin_review", []string{"submitted"}, false)
}

func (h *Handler) requestProkerAmendmentChanges(w http.ResponseWriter, r *http.Request) {
	h.transitionProkerAmendment(w, r, "changes_requested", "amendment_changes_requested", "proker.admin_review", []string{"submitted", "admin_reviewed"}, true)
}

func (h *Handler) approveProkerAmendment(w http.ResponseWriter, r *http.Request) {
	h.transitionProkerAmendment(w, r, "approved", "amendment_approved", "proker.approve", []string{"admin_reviewed"}, false)
}

func (h *Handler) rejectProkerAmendment(w http.ResponseWriter, r *http.Request) {
	h.transitionProkerAmendment(w, r, "rejected", "amendment_rejected", "proker.approve", []string{"admin_reviewed"}, true)
}

func (h *Handler) transitionProkerAmendment(w http.ResponseWriter, r *http.Request, nextStatus, action, _ string, allowedStates []string, reasonRequired bool) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	amendmentID := strings.TrimSpace(r.PathValue("amendmentID"))
	if !validOperationsUUID(amendmentID) {
		writeOperationsError(w, http.StatusBadRequest)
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
	if (reasonRequired && request.Reason == "") || len(request.Reason) > 2000 {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}

	event := auditlog.EventFromContext(r.Context(), "operations.proker."+action, auditlog.OutcomeSuccess)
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

	_, approved, lockErr := lockWritableProject(r.Context(), tx, scope.ProjectID)
	if errors.Is(lockErr, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if lockErr != nil {
		writeWritablePeriodLockError(w, lockErr)
		return
	}
	if !approved {
		writeOperationsError(w, http.StatusConflict)
		return
	}

	var currentVersionID, amendmentStatus string
	err = tx.QueryRowContext(r.Context(), `
		SELECT id::text FROM operations.proker_versions
		WHERE proker_id=$1::uuid ORDER BY version_number DESC LIMIT 1
	`, scope.ProjectID).Scan(&currentVersionID)
	if err != nil {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	var baseVersionID, snapshotJSON string
	err = tx.QueryRowContext(r.Context(), `
		SELECT base_version_id::text, proposed_snapshot::text, status
		FROM operations.proker_amendments
		WHERE id=$1::uuid AND proker_id=$2::uuid FOR UPDATE
	`, amendmentID, scope.ProjectID).Scan(&baseVersionID, &snapshotJSON, &amendmentStatus)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if baseVersionID != currentVersionID {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	allowed := false
	for _, state := range allowedStates {
		if amendmentStatus == state {
			allowed = true
			break
		}
	}
	if !allowed {
		writeOperationsError(w, http.StatusConflict)
		return
	}

	var newVersionID any
	if nextStatus == "approved" {
		var proposed prokerAmendmentSnapshot
		if err := json.Unmarshal([]byte(snapshotJSON), &proposed); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		startsOn, err := parseOptionalDate(proposed.StartsOn)
		if err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		endsOn, err := parseOptionalDate(proposed.EndsOn)
		if err != nil || (startsOn != nil && endsOn != nil && endsOn.Before(*startsOn)) {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		result, err := tx.ExecContext(r.Context(), `
			UPDATE operations.prokers
			SET title=$2,purpose=$3,description=$4,starts_on=$5::date,ends_on=$6::date,updated_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid AND workflow_status='approved'
		`, scope.ProjectID, proposed.Title, proposed.Purpose, proposed.Description, nullableDate(startsOn), nullableDate(endsOn))
		if err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		affected, err := result.RowsAffected()
		if err != nil || affected != 1 {
			writeOperationsError(w, http.StatusConflict)
			return
		}
		var nextVersion int
		if err := tx.QueryRowContext(r.Context(), `
			SELECT COALESCE(MAX(version_number),0)+1 FROM operations.proker_versions WHERE proker_id=$1::uuid
		`, scope.ProjectID).Scan(&nextVersion); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		versionSnapshot, _ := json.Marshal(map[string]any{
			"code": proposed.Code, "division_id": proposed.DivisionID, "title": proposed.Title,
			"purpose": proposed.Purpose, "description": proposed.Description,
			"starts_on": proposed.StartsOn, "ends_on": proposed.EndsOn, "version": nextVersion,
		})
		var createdVersionID string
		if err := tx.QueryRowContext(r.Context(), `
			INSERT INTO operations.proker_versions(proker_id,version_number,snapshot,created_by)
			VALUES($1::uuid,$2,$3::jsonb,$4::uuid) RETURNING id::text
		`, scope.ProjectID, nextVersion, string(versionSnapshot), event.ActorUserID).Scan(&createdVersionID); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		newVersionID = createdVersionID
	}

	if nextStatus == "admin_reviewed" {
		_, err = tx.ExecContext(r.Context(), `
			UPDATE operations.proker_amendments
			SET status=$2,reviewed_by=$3::uuid,reviewed_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid
		`, amendmentID, nextStatus, event.ActorUserID)
	} else if nextStatus == "approved" || nextStatus == "rejected" {
		_, err = tx.ExecContext(r.Context(), `
			UPDATE operations.proker_amendments
			SET status=$2,decided_by=$3::uuid,decided_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid
		`, amendmentID, nextStatus, event.ActorUserID)
	} else {
		_, err = tx.ExecContext(r.Context(), `
			UPDATE operations.proker_amendments
			SET status=$2,reviewed_by=$3::uuid,reviewed_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid
		`, amendmentID, nextStatus, event.ActorUserID)
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	versionForEvent := any(currentVersionID)
	if newVersionID != nil {
		versionForEvent = newVersionID
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO operations.proker_workflow_events(proker_id,version_id,action,actor_user_id,reason,metadata)
		VALUES($1::uuid,$2::uuid,$3,$4::uuid,$5,$6::jsonb)
	`, scope.ProjectID, versionForEvent, action, event.ActorUserID, request.Reason, amendmentMetadata(amendmentID)); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	event.EntityType, event.EntityID = "proker", scope.ProjectID
	if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]string{"id": amendmentID, "status": nextStatus})
}


type prokerAmendmentDetail struct {
	ID string `json:"id"`
	BaseVersionID string `json:"base_version_id"`
	ProposedSnapshot json.RawMessage `json:"proposed_snapshot"`
	Reason string `json:"reason"`
	Status string `json:"status"`
	CreatedBy string `json:"created_by"`
	ReviewedBy *string `json:"reviewed_by,omitempty"`
	DecidedBy *string `json:"decided_by,omitempty"`
	CreatedAt string `json:"created_at"`
	ReviewedAt *string `json:"reviewed_at,omitempty"`
	DecidedAt *string `json:"decided_at,omitempty"`
}

func (h *Handler) getProkerAmendment(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	amendmentID := strings.TrimSpace(r.PathValue("amendmentID"))
	if !validOperationsUUID(amendmentID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var item prokerAmendmentDetail
	var snapshot []byte
	var reviewedBy, decidedBy, reviewedAt, decidedAt sql.NullString
	err := h.db.QueryRowContext(r.Context(), `
		SELECT id::text,base_version_id::text,proposed_snapshot,reason,status,created_by::text,
		       reviewed_by::text,decided_by::text,
		       to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		       to_char(reviewed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		       to_char(decided_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.proker_amendments
		WHERE id=$1::uuid AND proker_id=$2::uuid
	`, amendmentID, scope.ProjectID).Scan(
		&item.ID,&item.BaseVersionID,&snapshot,&item.Reason,&item.Status,&item.CreatedBy,
		&reviewedBy,&decidedBy,&item.CreatedAt,&reviewedAt,&decidedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	item.ProposedSnapshot = append(json.RawMessage(nil), snapshot...)
	if reviewedBy.Valid { item.ReviewedBy = &reviewedBy.String }
	if decidedBy.Valid { item.DecidedBy = &decidedBy.String }
	if reviewedAt.Valid { item.ReviewedAt = &reviewedAt.String }
	if decidedAt.Valid { item.DecidedAt = &decidedAt.String }
	writeOperationsJSON(w, http.StatusOK, item)
}

func (h *Handler) listProkerAmendments(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id::text,base_version_id::text,proposed_snapshot,reason,status,created_by::text,
		       reviewed_by::text,decided_by::text,
		       to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		       to_char(reviewed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		       to_char(decided_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.proker_amendments
		WHERE proker_id=$1::uuid
		ORDER BY created_at DESC,id DESC
	`, scope.ProjectID)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	items := make([]prokerAmendmentDetail, 0)
	for rows.Next() {
		var item prokerAmendmentDetail
		var snapshot []byte
		var reviewedBy, decidedBy, reviewedAt, decidedAt sql.NullString
		if err := rows.Scan(
			&item.ID,&item.BaseVersionID,&snapshot,&item.Reason,&item.Status,&item.CreatedBy,
			&reviewedBy,&decidedBy,&item.CreatedAt,&reviewedAt,&decidedAt,
		); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		item.ProposedSnapshot = append(json.RawMessage(nil), snapshot...)
		if reviewedBy.Valid { item.ReviewedBy = &reviewedBy.String }
		if decidedBy.Valid { item.DecidedBy = &decidedBy.String }
		if reviewedAt.Valid { item.ReviewedAt = &reviewedAt.String }
		if decidedAt.Valid { item.DecidedAt = &decidedAt.String }
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]any{"items": items})
}
