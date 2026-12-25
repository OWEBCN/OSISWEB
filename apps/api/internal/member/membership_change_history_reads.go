package member

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type membershipChangeEvent struct {
	EventType string     `json:"event_type"`
	FromStatus *string   `json:"from_status"`
	ToStatus string      `json:"to_status"`
	Reason *string       `json:"reason"`
	CreatedAt time.Time  `json:"created_at"`
}

type membershipChangeHistoryItem struct {
	RequestID string `json:"request_id"`
	Changes map[string]string `json:"changes"`
	Reason string `json:"reason"`
	Status string `json:"status"`
	DecisionReason *string `json:"decision_reason"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
	DecidedAt *time.Time `json:"decided_at"`
	AppliedAt *time.Time `json:"applied_at"`
	Events []membershipChangeEvent `json:"events"`
}

type membershipChangeHistoryResponse struct {
	MemberID string `json:"member_id"`
	Items []membershipChangeHistoryItem `json:"items"`
	Limit int `json:"limit"`
	Offset int `json:"offset"`
	Total int `json:"total"`
}

// membershipChangeHistory exposes the current-period request and immutable
// transition timeline only to actors already authorized to read member records.
func (h *Handler) membershipChangeHistory(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	memberID := r.PathValue("memberID")
	archivedRead := strings.TrimSpace(r.PathValue("periodID")) != ""
	if !validUUID(memberID) {
		writeError(w, http.StatusNotFound)
		return
	}
	limit, err := boundedInt(r.URL.Query().Get("limit"), 100, 1, 100)
	if err != nil {
		writeError(w, http.StatusBadRequest)
		return
	}
	offset, err := boundedInt(r.URL.Query().Get("offset"), 0, 0, 10000)
	if err != nil {
		writeError(w, http.StatusBadRequest)
		return
	}
	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	var total int
	if err := tx.QueryRowContext(r.Context(), `
		SELECT COUNT(*)
		FROM organization.member_change_requests cr
		JOIN organization.memberships ms ON ms.id=cr.membership_id AND ms.period_id=cr.period_id
		JOIN organization.periods p ON p.id=ms.period_id
		WHERE ms.member_id=$1::uuid AND ms.period_id=$2::uuid
		  AND (($3::boolean AND p.status='archived') OR (NOT $3::boolean AND p.status='active'))
		  AND ($3::boolean OR (ms.status='active'
		    AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE)
		    AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE)))
	`, memberID, scope.PeriodID, archivedRead).Scan(&total); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	result := membershipChangeHistoryResponse{MemberID: memberID, Items: make([]membershipChangeHistoryItem, 0), Limit: limit, Offset: offset, Total: total}
	rows, err := tx.QueryContext(r.Context(), `
		SELECT cr.id::text, cr.requested_changes, cr.reason, cr.status,
		       cr.decision_reason, cr.created_at, cr.updated_at,
		       cr.submitted_at, cr.decided_at, cr.applied_at
		FROM organization.member_change_requests cr
		JOIN organization.memberships ms
		  ON ms.id=cr.membership_id AND ms.period_id=cr.period_id
		JOIN organization.periods p ON p.id=ms.period_id
		WHERE ms.member_id=$1::uuid AND ms.period_id=$2::uuid
		  AND (($3::boolean AND p.status='archived') OR (NOT $3::boolean AND p.status='active'))
		  AND ($3::boolean OR (ms.status='active'
		    AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE)
		    AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE)))
		ORDER BY cr.created_at DESC, cr.id DESC
		LIMIT $4 OFFSET $5
	`, memberID, scope.PeriodID, archivedRead, limit, offset)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item membershipChangeHistoryItem
		var changes []byte
		var decisionReason sql.NullString
		var submittedAt, decidedAt, appliedAt sql.NullTime
		if err := rows.Scan(&item.RequestID, &changes, &item.Reason, &item.Status,
			&decisionReason, &item.CreatedAt, &item.UpdatedAt,
			&submittedAt, &decidedAt, &appliedAt); err != nil {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		if err := json.Unmarshal(changes, &item.Changes); err != nil || len(item.Changes) != 1 {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		if decisionReason.Valid { item.DecisionReason = &decisionReason.String }
		if submittedAt.Valid { item.SubmittedAt = &submittedAt.Time }
		if decidedAt.Valid { item.DecidedAt = &decidedAt.Time }
		if appliedAt.Valid { item.AppliedAt = &appliedAt.Time }
		item.Events = make([]membershipChangeEvent, 0)
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	if err := rows.Close(); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}

	// Load events only after closing the request cursor. This also works with
	// pools configured for a single database connection in integration tests.
	for index := range result.Items {
		eventRows, err := tx.QueryContext(r.Context(), `
			SELECT event_type, from_status, to_status, reason, created_at
			FROM organization.member_change_request_events
			WHERE request_id=$1::uuid
			ORDER BY created_at ASC, id ASC
		`, result.Items[index].RequestID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		for eventRows.Next() {
			var event membershipChangeEvent
			var fromStatus, reason sql.NullString
			if err := eventRows.Scan(&event.EventType, &fromStatus, &event.ToStatus, &reason, &event.CreatedAt); err != nil {
				_ = eventRows.Close()
				writeError(w, http.StatusServiceUnavailable)
				return
			}
			if fromStatus.Valid { event.FromStatus = &fromStatus.String }
			if reason.Valid { event.Reason = &reason.String }
			result.Items[index].Events = append(result.Items[index].Events, event)
		}
		if err := eventRows.Err(); err != nil {
			_ = eventRows.Close()
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		_ = eventRows.Close()
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
