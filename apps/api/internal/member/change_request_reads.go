package member

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type changeRequestListItem struct {
	RequestID string            `json:"request_id"`
	MemberID  string            `json:"member_id"`
	FullName  string            `json:"full_name"`
	Changes   map[string]string `json:"changes"`
	Reason    string            `json:"reason"`
	Status    string            `json:"status"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

type changeRequestListResponse struct {
	Items  []changeRequestListItem `json:"items"`
	Limit  int                     `json:"limit"`
	Offset int                     `json:"offset"`
	Total  int                     `json:"total"`
}

// registerChangeRequestReadRoutes deliberately separates the submitter's
// private history from the Pembina review queue. Neither route exposes the
// general member directory to PSDM or BPH officers.
func (h *Handler) registerChangeRequestReadRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/organization/member-change-requests/review-queue",
		authz.RequirePermission(h.sessions, h.authorization, "member.change.approve", h.activePeriodScope)(http.HandlerFunc(h.reviewQueue)))
	mux.HandleFunc("GET /api/v1/organization/member-change-requests/mine", h.myChangeRequests)
	mux.HandleFunc("GET /api/v1/organization/periods/{periodID}/member-change-requests/mine", h.myArchivedChangeRequests)
}

func (h *Handler) reviewQueue(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	h.listChangeRequests(w, r, scope.PeriodID, "", "awaiting_approval", "active", false)
}

func (h *Handler) myChangeRequests(w http.ResponseWriter, r *http.Request) {
	r, actorID, ok := h.authenticateMutationActor(w, r)
	if !ok {
		return
	}
	var periodID string
	if err := h.db.QueryRowContext(r.Context(),
		"SELECT id::text FROM organization.periods WHERE status='active'").Scan(&periodID); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	h.listChangeRequests(w, r, periodID, actorID, "", "active", false)
}

// myArchivedChangeRequests is deliberately submitter-only. It does not use
// the Pembina review permission and cannot return another person's requests.
func (h *Handler) myArchivedChangeRequests(w http.ResponseWriter, r *http.Request) {
	r, actorID, ok := h.authenticateMutationActor(w, r)
	if !ok {
		return
	}
	periodID := r.PathValue("periodID")
	if !validUUID(periodID) {
		writeError(w, http.StatusNotFound)
		return
	}
	var archivedPeriodID string
	err := h.db.QueryRowContext(r.Context(),
		"SELECT id::text FROM organization.periods WHERE id=$1::uuid AND status='archived'",
		periodID).Scan(&archivedPeriodID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	h.listChangeRequests(w, r, archivedPeriodID, actorID, "", "archived", true)
}

func (h *Handler) listChangeRequests(w http.ResponseWriter, r *http.Request, periodID, submitterID, status, periodStatus string, includeInactiveMembers bool) {
	limit, err := boundedInt(r.URL.Query().Get("limit"), 25, 1, 100)
	if err != nil {
		writeError(w, http.StatusBadRequest)
		return
	}
	offset, err := boundedInt(r.URL.Query().Get("offset"), 0, 0, 10000)
	if err != nil {
		writeError(w, http.StatusBadRequest)
		return
	}

	const base = `
		FROM organization.member_change_requests cr
		JOIN organization.memberships ms ON ms.id=cr.membership_id AND ms.period_id=cr.period_id
		JOIN organization.members m ON m.id=ms.member_id
		JOIN organization.periods p ON p.id=ms.period_id
		WHERE cr.period_id=$1::uuid AND p.status=$4
		  AND ($5::boolean OR m.status='active')
		  AND ($2::uuid IS NULL OR cr.submitted_by=$2::uuid)
		  AND ($3::text='' OR cr.status=$3)
	`
	var submitterFilter any
	if submitterID != "" {
		submitterFilter = submitterID
	}
	var total int
	if err := h.db.QueryRowContext(r.Context(), "SELECT COUNT(*) "+base,
		periodID, submitterFilter, status, periodStatus, includeInactiveMembers).Scan(&total); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT cr.id::text, m.id::text, m.full_name, cr.requested_changes,
		       cr.reason, cr.status, cr.created_at, cr.updated_at
	`+base+`
		ORDER BY cr.created_at DESC, cr.id DESC
		LIMIT $6 OFFSET $7
	`, periodID, submitterFilter, status, periodStatus, includeInactiveMembers, limit, offset)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()

	items := make([]changeRequestListItem, 0)
	for rows.Next() {
		var item changeRequestListItem
		var changes []byte
		if err := rows.Scan(&item.RequestID, &item.MemberID, &item.FullName,
			&changes, &item.Reason, &item.Status, &item.CreatedAt, &item.UpdatedAt); err != nil {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		if err := json.Unmarshal(changes, &item.Changes); err != nil || len(item.Changes) != 1 {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		allowed := len(item.Changes) == 1
		if allowed {
			_, fullName := item.Changes["full_name"]
			_, memberNumber := item.Changes["member_number"]
			_, membershipStatus := item.Changes["membership_status"]
			allowed = fullName || memberNumber || membershipStatus
		}
		if !allowed {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, changeRequestListResponse{
		Items: items, Limit: limit, Offset: offset, Total: total,
	})
}
