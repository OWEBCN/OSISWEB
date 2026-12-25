package authz

import (
	"errors"
	"net/http"
	"strings"
)

func (h *AssignmentHTTPHandler) listClosablePeriods(w http.ResponseWriter, r *http.Request) {
	principal, err := h.authenticate(r)
	if err != nil {
		writeAssignmentAuthenticationError(w, err)
		return
	}
	periods, err := h.assignments.authorization.ListAuthorizedPeriods(
		r.Context(), principal.UserID, PermissionOrganizationPeriodClose,
	)
	if err != nil {
		writeCatalogServiceError(w, err)
		return
	}
	active := make([]OrganizationPeriod, 0, len(periods))
	for _, period := range periods {
		if period.Status == "active" {
			active = append(active, period)
		}
	}
	writeAssignmentJSON(w, http.StatusOK, map[string]any{"items": active})
}

func (h *AssignmentHTTPHandler) closePeriod(w http.ResponseWriter, r *http.Request) {
	principal, err := h.authenticate(r)
	if err != nil {
		writeAssignmentAuthenticationError(w, err)
		return
	}
	periodID := strings.TrimSpace(r.PathValue("periodID"))
	if !isUUIDLike(periodID) {
		writeAssignmentHTTPError(w, http.StatusBadRequest, "valid period ID is required")
		return
	}
	closedAt, err := h.assignments.ClosePeriod(r.Context(), principal.UserID, periodID)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidAssignment):
			writeAssignmentHTTPError(w, http.StatusBadRequest, "invalid period closure request")
		case errors.Is(err, ErrPeriodNotFound):
			writeAssignmentHTTPError(w, http.StatusNotFound, "organization period not found")
		case errors.Is(err, ErrPeriodCloseDenied):
			writeAssignmentHTTPError(w, http.StatusForbidden, "period closure is not authorized")
		case errors.Is(err, ErrPeriodNotActive), errors.Is(err, ErrPeriodAlreadyClosed):
			writeAssignmentHTTPError(w, http.StatusConflict, "organization period is not open for closure")
		default:
			writeAssignmentHTTPError(w, http.StatusServiceUnavailable, "period closure is temporarily unavailable")
		}
		return
	}
	writeAssignmentJSON(w, http.StatusOK, map[string]any{
		"period_id": periodID,
		"status": "archived",
		"closed_at": closedAt,
		"closed_by": principal.UserID,
	})
}
