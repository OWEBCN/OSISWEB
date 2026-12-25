package member

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type appointmentHistoryItem struct {
	AppointmentID string  `json:"appointment_id"`
	PublicCode    *string `json:"public_code"`
	PositionID    string  `json:"position_id"`
	Position      string  `json:"position"`
	DivisionID    *string `json:"division_id"`
	Division      *string `json:"division"`
	Status        string  `json:"status"`
	StartsOn      *string `json:"starts_on"`
	EndsOn        *string `json:"ends_on"`
}

type appointmentHistoryResponse struct {
	MemberID string                  `json:"member_id"`
	Items    []appointmentHistoryItem `json:"items"`
	Limit    int                     `json:"limit"`
	Offset   int                     `json:"offset"`
	Total    int                     `json:"total"`
}

// appointmentHistory is a read-only view of appointment transitions in the
// active or explicitly addressed archived period. The member.read permission
// is checked by route middleware; this endpoint never mutates organization data.
func (h *Handler) appointmentHistory(w http.ResponseWriter, r *http.Request) {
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
		FROM organization.memberships ms
		JOIN organization.periods p ON p.id=ms.period_id AND (($3::boolean AND p.status='archived') OR (NOT $3::boolean AND p.status='active'))
		JOIN organization.member_appointments ap ON ap.membership_id=ms.id AND ap.period_id=ms.period_id
		JOIN organization.positions pos ON pos.id=ap.position_id AND pos.period_id=ap.period_id
		WHERE ms.member_id=$1::uuid AND ms.period_id=$2::uuid
		  AND ($3::boolean OR (ms.status='active'
		    AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE)
		    AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE)))
	`, memberID, scope.PeriodID, archivedRead).Scan(&total); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	result := appointmentHistoryResponse{MemberID: memberID, Items: make([]appointmentHistoryItem, 0), Limit: limit, Offset: offset, Total: total}
	rows, err := tx.QueryContext(r.Context(), `
		SELECT ap.id::text, ap.public_code, pos.id::text, pos.name,
		       div.id::text, div.name, ap.status, ap.starts_on, ap.ends_on
		FROM organization.memberships ms
		JOIN organization.periods p ON p.id=ms.period_id AND (($3::boolean AND p.status='archived') OR (NOT $3::boolean AND p.status='active'))
		JOIN organization.member_appointments ap
		  ON ap.membership_id=ms.id AND ap.period_id=ms.period_id
		JOIN organization.positions pos
		  ON pos.id=ap.position_id AND pos.period_id=ap.period_id
		LEFT JOIN organization.divisions div
		  ON div.id=ap.division_id AND div.period_id=ap.period_id
		WHERE ms.member_id=$1::uuid AND ms.period_id=$2::uuid
		  AND ($3::boolean OR (ms.status='active'
		    AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE)
		    AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE)))
		ORDER BY ap.starts_on ASC NULLS FIRST, ap.id
		LIMIT $4 OFFSET $5
	`, memberID, scope.PeriodID, archivedRead, limit, offset)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item appointmentHistoryItem
		var divisionID, division sql.NullString
		var startsOn, endsOn sql.NullTime
		if err := rows.Scan(&item.AppointmentID, &item.PublicCode, &item.PositionID, &item.Position,
			&divisionID, &division, &item.Status, &startsOn, &endsOn); err != nil {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		if divisionID.Valid {
			item.DivisionID = &divisionID.String
		}
		if division.Valid {
			item.Division = &division.String
		}
		if startsOn.Valid {
			value := startsOn.Time.Format(time.DateOnly)
			item.StartsOn = &value
		}
		if endsOn.Valid {
			value := endsOn.Time.Format(time.DateOnly)
			item.EndsOn = &value
		}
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
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
