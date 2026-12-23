package operations

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type applyChecklistTemplateRequest struct {
	TemplateID string `json:"template_id"`
}

func (h *Handler) applyProkerChecklistTemplate(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	if !validateOperationsJSONBody(w, r, 8*1024) { return }
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request applyChecklistTemplateRequest
	if err := decoder.Decode(&request); err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(request.TemplateID) != request.TemplateID || !validOperationsUUID(request.TemplateID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}

	event := auditlog.EventFromContext(r.Context(), "operations.proker_checklist.template_applied", auditlog.OutcomeSuccess)
	if event.ActorType != auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) {
		writeOperationsError(w, http.StatusUnauthorized)
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()

	var count int
	err = tx.QueryRowContext(r.Context(), `
		SELECT operations.instantiate_proker_checklist_template($1::uuid, $2::uuid, $3::uuid)
	`, scope.ProjectID, request.TemplateID, event.ActorUserID).Scan(&count)
	if err != nil {
		message := strings.ToLower(err.Error())
		if strings.Contains(message, "not found") {
			writeOperationsError(w, http.StatusNotFound)
		} else if strings.Contains(message, "unique") || strings.Contains(message, "duplicate") {
			writeOperationsError(w, http.StatusConflict)
		} else if strings.Contains(message, "published checklist template") {
			writeOperationsError(w, http.StatusConflict)
		} else {
			writeOperationsError(w, http.StatusServiceUnavailable)
		}
		return
	}
	event.EntityType = "proker_checklist"
	event.EntityID = scope.ProjectID
	if err = auditlog.NewWriter(tx).Write(r.Context(), event); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err = tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusCreated, map[string]any{
		"created_items": count,
		"template_id": request.TemplateID,
		"proker_id": scope.ProjectID,
	})
}
