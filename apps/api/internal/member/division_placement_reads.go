package member

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type divisionPlacementAppointmentOption struct {
	Position   string  `json:"position"`
	DivisionID *string `json:"division_id"`
	Division   *string `json:"division"`
}

type divisionPlacementDivisionOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type divisionPlacementOptionsResponse struct {
	MemberID     string                              `json:"member_id"`
	FullName     string                              `json:"full_name"`
	Appointments []divisionPlacementAppointmentOption `json:"appointments"`
	Divisions    []divisionPlacementDivisionOption   `json:"divisions"`
}

// divisionPlacementOptions exposes only the minimum information required by
// an authorized placement executor. It intentionally does not grant or depend
// on general member-directory access.
func (h *Handler) divisionPlacementOptions(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) {
		writeError(w, http.StatusServiceUnavailable)
		return
	}

	memberID := r.PathValue("memberID")
	if !validUUID(memberID) {
		writeError(w, http.StatusNotFound)
		return
	}

	var result divisionPlacementOptionsResponse
	result.Appointments = make([]divisionPlacementAppointmentOption, 0)
	result.Divisions = make([]divisionPlacementDivisionOption, 0)
	err := h.db.QueryRowContext(r.Context(), `
		SELECT m.id::text, m.full_name
		FROM organization.members m
		JOIN organization.memberships ms ON ms.member_id=m.id
		JOIN organization.periods p ON p.id=ms.period_id AND p.status='active'
		WHERE m.id=$1::uuid AND ms.period_id=$2::uuid
		  AND m.status='active' AND ms.status='active'
		  AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE)
		  AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE)
	`, memberID, scope.PeriodID).Scan(&result.MemberID, &result.FullName)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}

	appointments, err := h.db.QueryContext(r.Context(), `
		SELECT pos.name, div.id::text, div.name
		FROM organization.member_appointments ap
		JOIN organization.memberships ms
		  ON ms.id=ap.membership_id AND ms.period_id=ap.period_id
		JOIN organization.positions pos
		  ON pos.id=ap.position_id AND pos.period_id=ap.period_id
		LEFT JOIN organization.divisions div
		  ON div.id=ap.division_id AND div.period_id=ap.period_id
		WHERE ms.member_id=$1::uuid AND ap.period_id=$2::uuid
		  AND ms.status='active'
		  AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE)
		  AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE)
		  AND ap.status='active'
		  AND (ap.starts_on IS NULL OR ap.starts_on<=CURRENT_DATE)
		  AND (ap.ends_on IS NULL OR ap.ends_on>=CURRENT_DATE)
		ORDER BY pos.sort_order, pos.name, div.name
	`, memberID, scope.PeriodID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	for appointments.Next() {
		var item divisionPlacementAppointmentOption
		var divisionID, division sql.NullString
		if err := appointments.Scan(&item.Position, &divisionID, &division); err != nil {
			_ = appointments.Close()
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		if divisionID.Valid {
			item.DivisionID = &divisionID.String
		}
		if division.Valid {
			item.Division = &division.String
		}
		result.Appointments = append(result.Appointments, item)
	}
	if err := appointments.Err(); err != nil {
		_ = appointments.Close()
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	if err := appointments.Close(); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}

	divisions, err := h.db.QueryContext(r.Context(), `
		SELECT id::text, name
		FROM organization.divisions
		WHERE period_id=$1::uuid AND status='active'
		ORDER BY name, id
	`, scope.PeriodID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	for divisions.Next() {
		var item divisionPlacementDivisionOption
		if err := divisions.Scan(&item.ID, &item.Name); err != nil {
			_ = divisions.Close()
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		result.Divisions = append(result.Divisions, item)
	}
	if err := divisions.Err(); err != nil {
		_ = divisions.Close()
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	if err := divisions.Close(); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

 
func (h *Handler) divisionPlacementCapability(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"can_execute": true})
}
