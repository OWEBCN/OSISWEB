package authz

import (
	"net/http"
	"strconv"
	"strings"
)

func (h *AssignmentHTTPHandler) registerCatalogRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/admin/catalog/periods", h.originWrap(http.HandlerFunc(h.listCatalogPeriods)))
	mux.Handle("GET /api/v1/admin/catalog/divisions", h.originWrap(http.HandlerFunc(h.listCatalogDivisions)))
	mux.Handle("GET /api/v1/admin/catalog/assignment-candidates", h.originWrap(http.HandlerFunc(h.searchCatalogCandidates)))
}

func (h *AssignmentHTTPHandler) listCatalogPeriods(w http.ResponseWriter, r *http.Request) {
	principal, err := h.authenticate(r)
	if err != nil {
		writeAssignmentAuthenticationError(w, err)
		return
	}
	items, err := h.assignments.ListManageablePeriods(r.Context(), principal.UserID)
	if err != nil {
		writeCatalogServiceError(w, err)
		return
	}
	writeAssignmentJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *AssignmentHTTPHandler) listCatalogDivisions(w http.ResponseWriter, r *http.Request) {
	principal, err := h.authenticate(r)
	if err != nil {
		writeAssignmentAuthenticationError(w, err)
		return
	}
	periodID := strings.TrimSpace(r.URL.Query().Get("period_id"))
	if !isUUIDLike(periodID) {
		writeAssignmentHTTPError(w, http.StatusBadRequest, "valid period_id is required")
		return
	}
	items, err := h.assignments.ListManageableDivisions(r.Context(), principal.UserID, periodID)
	if err != nil {
		writeCatalogServiceError(w, err)
		return
	}
	writeAssignmentJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *AssignmentHTTPHandler) searchCatalogCandidates(w http.ResponseWriter, r *http.Request) {
	principal, err := h.authenticate(r)
	if err != nil {
		writeAssignmentAuthenticationError(w, err)
		return
	}
	query := r.URL.Query()
	periodID := strings.TrimSpace(query.Get("period_id"))
	divisionID := strings.TrimSpace(query.Get("division_id"))
	search := strings.TrimSpace(query.Get("q"))
	if !isUUIDLike(periodID) || (divisionID != "" && !isUUIDLike(divisionID)) {
		writeAssignmentHTTPError(w, http.StatusBadRequest, "valid period_id and optional division_id are required")
		return
	}
	scope := Scope{Type: ScopePeriod, PeriodID: periodID}
	if divisionID != "" {
		scope.Type, scope.DivisionID = ScopeDivision, divisionID
	}
	limit, offset := defaultCatalogLimit, 0
	if raw := query.Get("limit"); raw != "" {
		parsed, parseErr := strconv.Atoi(raw)
		if parseErr != nil {
			writeAssignmentHTTPError(w, http.StatusBadRequest, "invalid pagination")
			return
		}
		limit = parsed
	}
	if raw := query.Get("offset"); raw != "" {
		parsed, parseErr := strconv.Atoi(raw)
		if parseErr != nil {
			writeAssignmentHTTPError(w, http.StatusBadRequest, "invalid pagination")
			return
		}
		offset = parsed
	}
	result, err := h.assignments.SearchAssignmentCandidates(r.Context(), principal.UserID, scope, search, limit, offset)
	if err != nil {
		writeCatalogServiceError(w, err)
		return
	}
	writeAssignmentJSON(w, http.StatusOK, result)
}

func writeCatalogServiceError(w http.ResponseWriter, err error) {
	switch {
	case err == ErrInvalidAssignment:
		writeAssignmentHTTPError(w, http.StatusBadRequest, "invalid organization catalog filter")
	case err == ErrAssignmentDenied:
		writeAssignmentHTTPError(w, http.StatusForbidden, "organization catalog access denied")
	default:
		writeAssignmentHTTPError(w, http.StatusServiceUnavailable, "organization catalog is temporarily unavailable")
	}
}
