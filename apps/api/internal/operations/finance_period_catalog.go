package operations

import (
	"errors"
	"net/http"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func (h *Handler) listFinancePeriods(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	cookie, err := r.Cookie(session.CookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		writeOperationsError(w, http.StatusUnauthorized)
		return
	}
	principal, err := h.sessions.Authenticate(r.Context(), cookie.Value)
	if err != nil {
		if errors.Is(err, session.ErrUnauthenticated) || errors.Is(err, session.ErrInvalidToken) {
			writeOperationsError(w, http.StatusUnauthorized)
		} else {
			writeOperationsError(w, http.StatusServiceUnavailable)
		}
		return
	}
	if strings.TrimSpace(principal.UserID) == "" {
		writeOperationsError(w, http.StatusUnauthorized)
		return
	}
	permission := strings.TrimSpace(r.URL.Query().Get("permission"))
	if permission == "" {
		permission = "finance.cashbook.read"
	}
	switch permission {
	case "finance.cashbook.read", "finance.budget.read", "finance.fund_request.read", "finance.report.read":
	default:
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	items, err := h.authorization.ListAuthorizedPeriods(r.Context(), principal.UserID, permission)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]any{"items": items})
}
