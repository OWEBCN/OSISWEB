package operations

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type updateProkerRequest struct {
	Title             string  `json:"title"`
	Purpose           string  `json:"purpose"`
	Description       string  `json:"description"`
	StartsOn          *string `json:"starts_on"`
	EndsOn            *string `json:"ends_on"`
	ExpectedUpdatedAt string  `json:"expected_updated_at"`
}

func (h *Handler) updateProker(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	if !validateOperationsJSONBody(w, r, 64*1024) { return }
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request updateProkerRequest
	if err := decoder.Decode(&request); err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}

	request.Title = strings.TrimSpace(request.Title)
	request.Purpose = strings.TrimSpace(request.Purpose)
	request.Description = strings.TrimSpace(request.Description)
	if request.Title == "" || len(request.Title) > 180 || len(request.ExpectedUpdatedAt) == 0 {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	expectedUpdatedAt, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(request.ExpectedUpdatedAt))
	if err != nil {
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

	event := auditlog.EventFromContext(r.Context(), "operations.proker.updated", auditlog.OutcomeSuccess)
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
		writeOperationsError(w, http.StatusConflict)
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

	var prokerID string
	err = tx.QueryRowContext(r.Context(), `
		UPDATE operations.prokers AS proker
		SET title=$2, purpose=$3, description=$4, starts_on=$5::date, ends_on=$6::date,
		    updated_at=CURRENT_TIMESTAMP
		WHERE proker.id=$1::uuid AND proker.updated_at=$7::timestamptz
		  AND proker.status='draft' AND proker.workflow_status IN ('draft','changes_requested')
		  AND proker.period_id=$8::uuid
		  AND EXISTS (SELECT 1 FROM organization.periods p WHERE p.id=proker.period_id AND p.status='active')
		RETURNING id::text
	`, scope.ProjectID, request.Title, request.Purpose, request.Description,
		nullableDate(startsOn), nullableDate(endsOn), expectedUpdatedAt, periodID).Scan(&prokerID)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	event.EntityType = "proker"
	event.EntityID = prokerID
	if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	writeOperationsJSON(w, http.StatusOK, map[string]string{"id": prokerID, "status": "updated"})
}
