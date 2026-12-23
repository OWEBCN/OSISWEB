package member

import (
	"database/sql"
	"net/http"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type organizationStructureItem struct {
	ID          string  `json:"id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Status      string  `json:"status"`
	SortOrder   int     `json:"sort_order"`
}

type organizationStructureResponse struct {
	PeriodID   string                       `json:"period_id"`
	PeriodName string                       `json:"period_name"`
	Divisions  []organizationStructureItem  `json:"divisions"`
	Positions  []organizationStructureItem `json:"positions"`
}

// organizationStructure is a read-only active-period catalog. It deliberately
// does not expose appointment assignments or grant any structure mutation.
func (h *Handler) organizationStructure(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) {
		writeError(w, http.StatusServiceUnavailable)
		return
	}

	var response organizationStructureResponse
	if err := h.db.QueryRowContext(r.Context(),
		"SELECT id::text,name FROM organization.periods WHERE id=$1::uuid AND status='active'",
		scope.PeriodID,
	).Scan(&response.PeriodID, &response.PeriodName); err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound)
			return
		}
		writeError(w, http.StatusServiceUnavailable)
		return
	}

	divisions, err := h.db.QueryContext(r.Context(), `
		SELECT id::text,division_code,name,description,status,sort_order
		FROM organization.divisions
		WHERE period_id=$1::uuid
		ORDER BY sort_order,name,id
	`, scope.PeriodID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	defer divisions.Close()
	response.Divisions = make([]organizationStructureItem, 0)
	for divisions.Next() {
		var item organizationStructureItem
		var description sql.NullString
		if err := divisions.Scan(&item.ID,&item.Code,&item.Name,&description,&item.Status,&item.SortOrder); err != nil {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		if description.Valid { item.Description = &description.String }
		response.Divisions = append(response.Divisions,item)
	}
	if err := divisions.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	if err := divisions.Close(); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}

	positions, err := h.db.QueryContext(r.Context(), `
		SELECT id::text,position_code,name,description,status,sort_order
		FROM organization.positions
		WHERE period_id=$1::uuid
		ORDER BY sort_order,name,id
	`, scope.PeriodID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	defer positions.Close()
	response.Positions = make([]organizationStructureItem, 0)
	for positions.Next() {
		var item organizationStructureItem
		var description sql.NullString
		if err := positions.Scan(&item.ID,&item.Code,&item.Name,&description,&item.Status,&item.SortOrder); err != nil {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		if description.Valid { item.Description = &description.String }
		response.Positions = append(response.Positions,item)
	}
	if err := positions.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}

	writeJSON(w,http.StatusOK,response)
}
