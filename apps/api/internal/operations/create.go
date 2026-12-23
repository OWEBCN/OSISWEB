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

type createProkerRequest struct {
	Code        string  `json:"code"`
	Title       string  `json:"title"`
	Purpose     string  `json:"purpose"`
	Description string  `json:"description"`
	DivisionID  *string `json:"division_id"`
	StartsOn    *string `json:"starts_on"`
	EndsOn      *string `json:"ends_on"`
}

func (h *Handler) createProker(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || (scope.Type != authz.ScopePeriod && scope.Type != authz.ScopeDivision) || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	if !validateOperationsJSONBody(w, r, 64*1024) { return }
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request createProkerRequest
	if err := decoder.Decode(&request); err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}

	request.Code = strings.TrimSpace(request.Code)
	request.Title = strings.TrimSpace(request.Title)
	request.Purpose = strings.TrimSpace(request.Purpose)
	request.Description = strings.TrimSpace(request.Description)
	if request.Code == "" || len(request.Code) > 40 || request.Title == "" || len(request.Title) > 180 {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	if request.DivisionID != nil {
		value := strings.TrimSpace(*request.DivisionID)
		if value == "" {
			request.DivisionID = nil
		} else if !validOperationsUUID(value) {
			writeOperationsError(w, http.StatusBadRequest)
			return
		} else {
			request.DivisionID = &value
		}
	}
	if scope.Type == authz.ScopeDivision {
		if request.DivisionID == nil || *request.DivisionID != scope.DivisionID {
			writeOperationsError(w, http.StatusBadRequest)
			return
		}
	} else if request.DivisionID != nil {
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

	event := auditlog.EventFromContext(r.Context(), "operations.proker.created", auditlog.OutcomeSuccess)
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

	if err := lockWritablePeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}

	var prokerID string
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO operations.prokers (
			period_id, division_id, code, title, purpose, description,
			starts_on, ends_on, created_by
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::date, $8::date, $9::uuid)
		ON CONFLICT (period_id, code) DO NOTHING
		RETURNING id::text
	`, scope.PeriodID, nullableString(request.DivisionID), request.Code, request.Title,
		request.Purpose, request.Description, nullableDate(startsOn), nullableDate(endsOn),
		event.ActorUserID).Scan(&prokerID)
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

	writeOperationsJSON(w, http.StatusCreated, map[string]string{"id": prokerID, "status": "draft"})
}

func parseOptionalDate(value *string) (*time.Time, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.DateOnly, strings.TrimSpace(*value))
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func nullableDate(value *time.Time) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func validOperationsUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index, character := range value {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			if character != '-' {
				return false
			}
		} else if !((character >= '0' && character <= '9') || (character >= 'a' && character <= 'f') || (character >= 'A' && character <= 'F')) {
			return false
		}
	}
	return true
}
