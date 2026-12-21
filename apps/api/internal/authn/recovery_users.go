package authn

import (
	"net/http"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type adminRecoveryUser struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	FullName string `json:"full_name"`
	Status   string `json:"status"`
}

// searchAdminRecoveryUsers exposes only the minimum account identifiers needed
// for an authorized Admin to select a recovery target.
func (h *Handler) searchAdminRecoveryUsers(w http.ResponseWriter, r *http.Request) {
	operator, err := h.requireRecoveryOperator(r, "admin")
	if err != nil {
		h.writeRecoveryOperatorError(w, err)
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]byte(query)) < 3 || len([]byte(query)) > 64 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "search query must be 3–64 bytes"})
		return
	}
	escaped := strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(query)
	rows, err := h.db.QueryContext(operator.ctx, `
		SELECT account.id::text, account.username,
		       COALESCE(member.full_name, ''), account.status
		FROM identity.users AS account
		LEFT JOIN organization.members AS member ON member.id = account.member_id
		WHERE account.status IN ('active', 'locked')
		  AND (account.username ILIKE '%' || $1 || '%' ESCAPE '\\'
		       OR member.full_name ILIKE '%' || $1 || '%' ESCAPE '\\')
		ORDER BY account.username ASC
		LIMIT 21
	`, escaped)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account search is temporarily unavailable"})
		return
	}
	defer rows.Close()
	users := make([]adminRecoveryUser, 0, 20)
	for rows.Next() {
		var item adminRecoveryUser
		if err := rows.Scan(&item.UserID, &item.Username, &item.FullName, &item.Status); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account search is temporarily unavailable"})
			return
		}
		if item.UserID == operator.principal.UserID {
			continue
		}
		users = append(users, item)
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account search is temporarily unavailable"})
		return
	}
	hasMore := len(users) > 20
	if hasMore {
		users = users[:20]
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"users": users, "has_more": hasMore})
}

// Keep this compile-time assertion close to the endpoint's authentication contract.
var _ = session.ErrUnauthenticated
