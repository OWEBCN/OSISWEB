package member

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type Handler struct {
	db *sql.DB
	sessions authz.SessionAuthenticator
	authorization *authz.Service
	originWrap func(http.Handler) http.Handler
}

func NewHandler(db *sql.DB, sessions authz.SessionAuthenticator, authorization *authz.Service, originWrap func(http.Handler) http.Handler) (*Handler, error) {
	if db == nil || sessions == nil || authorization == nil || originWrap == nil {
		return nil, errors.New("member handler dependencies are required")
	}
	return &Handler{db: db, sessions: sessions, authorization: authorization, originWrap: originWrap}, nil
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/organization/structure", authz.RequirePermission(h.sessions, h.authorization, "member.read", h.activePeriodScope)(http.HandlerFunc(h.organizationStructure)))
	mux.Handle("GET /api/v1/organization/members/capability", authz.RequirePermission(h.sessions, h.authorization, "member.read", h.activePeriodScope)(http.HandlerFunc(h.memberReadCapability)))
	mux.Handle("GET /api/v1/organization/members", authz.RequirePermission(h.sessions, h.authorization, "member.read", h.activePeriodScope)(http.HandlerFunc(h.list)))
	mux.Handle("GET /api/v1/organization/members/{memberID}", authz.RequirePermission(h.sessions, h.authorization, "member.read", h.memberPeriodScope)(http.HandlerFunc(h.detail)))
	mux.Handle("GET /api/v1/organization/periods/{periodID}/members/{memberID}/appointment-history", authz.RequirePermission(h.sessions, h.authorization, "member.read", h.archivedMemberHistoryPeriodScope)(http.HandlerFunc(h.appointmentHistory)))
	mux.Handle("GET /api/v1/organization/members/{memberID}/appointment-history", authz.RequirePermission(h.sessions, h.authorization, "member.read", h.memberHistoryPeriodScope)(http.HandlerFunc(h.appointmentHistory)))
	mux.Handle("GET /api/v1/organization/periods/{periodID}/members/{memberID}/membership-change-history", authz.RequirePermission(h.sessions, h.authorization, "member.read", h.archivedMemberHistoryPeriodScope)(http.HandlerFunc(h.membershipChangeHistory)))
	mux.Handle("GET /api/v1/organization/members/{memberID}/membership-change-history", authz.RequirePermission(h.sessions, h.authorization, "member.read", h.memberHistoryPeriodScope)(http.HandlerFunc(h.membershipChangeHistory)))
	mux.Handle("GET /api/v1/organization/members/{memberID}/division-placement", authz.RequirePermission(h.sessions, h.authorization, "member.division_placement.execute", h.memberPeriodScope)(http.HandlerFunc(h.divisionPlacementOptions)))
	mux.Handle("GET /api/v1/organization/division-placement/capability", authz.RequirePermission(h.sessions, h.authorization, "member.division_placement.execute", h.activePeriodScope)(http.HandlerFunc(h.divisionPlacementCapability)))
	mux.Handle("GET /api/v1/organization/division-placement/member-search", authz.RequirePermission(h.sessions, h.authorization, "member.division_placement.execute", h.activePeriodScope)(http.HandlerFunc(h.searchDivisionPlacementMembers)))
	h.registerMutationRoutes(mux)
	h.registerChangeRequestReadRoutes(mux)
}

func (h *Handler) memberReadCapability(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"can_read": true})
}

func (h *Handler) activePeriodScope(_ *http.Request) (authz.Scope, error) {
	var periodID string
	err := h.db.QueryRow("SELECT id::text FROM organization.periods WHERE status = 'active'").Scan(&periodID)
	if err != nil {
		return authz.Scope{}, err
	}
	return authz.Scope{Type: authz.ScopePeriod, PeriodID: periodID}, nil
}

func (h *Handler) memberPeriodScope(r *http.Request) (authz.Scope, error) {
	memberID := strings.TrimSpace(r.PathValue("memberID"))
	if !validUUID(memberID) {
		return authz.Scope{}, errors.New("invalid member id")
	}
	var periodID string
	err := h.db.QueryRow("SELECT p.id::text FROM organization.periods p JOIN organization.memberships ms ON ms.period_id=p.id JOIN organization.members m ON m.id=ms.member_id WHERE p.status='active' AND ms.status='active' AND m.id=$1::uuid AND m.status='active'", memberID).Scan(&periodID)
	if err != nil {
		return authz.Scope{}, err
	}
	return authz.Scope{Type: authz.ScopePeriod, PeriodID: periodID}, nil
}

// memberHistoryPeriodScope applies the effective-date boundary only to the
// private history endpoints. Other member routes retain their established
// not-found behavior for future or expired memberships.
// Archive reads bind the existing member.read permission to one persisted archived period/member pair.
func (h *Handler) archivedMemberHistoryPeriodScope(r *http.Request) (authz.Scope, error) {
	periodID := strings.TrimSpace(r.PathValue("periodID"))
	memberID := strings.TrimSpace(r.PathValue("memberID"))
	if !validUUID(periodID) || !validUUID(memberID) { return authz.Scope{}, errors.New("invalid archived member history identity") }
	var resolvedPeriodID string
	err := h.db.QueryRowContext(r.Context(), "SELECT p.id::text FROM organization.periods p INNER JOIN organization.memberships ms ON ms.period_id=p.id WHERE p.id=$1::uuid AND p.status='archived' AND ms.member_id=$2::uuid", periodID, memberID).Scan(&resolvedPeriodID)
	if err != nil { return authz.Scope{}, err }
	return authz.Scope{Type: authz.ScopePeriod, PeriodID: resolvedPeriodID}, nil
}

func (h *Handler) memberHistoryPeriodScope(r *http.Request) (authz.Scope, error) {
	memberID := strings.TrimSpace(r.PathValue("memberID"))
	if !validUUID(memberID) {
		return authz.Scope{}, errors.New("invalid member id")
	}
	var periodID string
	err := h.db.QueryRow(`SELECT p.id::text FROM organization.periods p
		JOIN organization.memberships ms ON ms.period_id=p.id
		JOIN organization.members m ON m.id=ms.member_id
		WHERE p.status='active' AND ms.status='active' AND m.id=$1::uuid AND m.status='active'
		  AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE)
		  AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE)`, memberID).Scan(&periodID)
	if err != nil {
		return authz.Scope{}, err
	}
	return authz.Scope{Type: authz.ScopePeriod, PeriodID: periodID}, nil
}

type Appointment struct {
	Position string  `json:"position"`
	Division *string `json:"division"`
	PublicCode *string `json:"public_code"`
}
type Member struct {
	MemberID string `json:"member_id"`
	PublicID string `json:"public_id"`
	PeriodPersonNumber int64 `json:"period_person_number"`
	MemberNumber *string `json:"member_number"`
	FullName string `json:"full_name"`
	MemberStatus string `json:"member_status"`
	MembershipStatus string `json:"membership_status"`
	Appointments []Appointment `json:"appointments"`
}
type listResponse struct {
	Items []Member `json:"items"`
	Limit int `json:"limit"`
	Offset int `json:"offset"`
	Total int `json:"total"`
}

const appointmentJSON = "COALESCE((SELECT json_agg(json_build_object('position', pos.name, 'division', div.name, 'public_code', ap.public_code) ORDER BY pos.sort_order, pos.name) FROM organization.member_appointments ap JOIN organization.positions pos ON pos.id=ap.position_id AND pos.period_id=ap.period_id LEFT JOIN organization.divisions div ON div.id=ap.division_id AND div.period_id=ap.period_id WHERE ap.membership_id=ms.id AND ap.period_id=ms.period_id AND ap.status='active' AND pos.status='active' AND (div.id IS NULL OR div.status='active') AND (ap.starts_on IS NULL OR ap.starts_on<=CURRENT_DATE) AND (ap.ends_on IS NULL OR ap.ends_on>=CURRENT_DATE)), '[]'::json)"

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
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
	var total int
	if err := h.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM organization.members m JOIN organization.memberships ms ON ms.member_id=m.id WHERE ms.period_id=$1::uuid AND ms.status='active' AND m.status='active' AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE) AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE) AND EXISTS (SELECT 1 FROM organization.periods p WHERE p.id=ms.period_id AND p.status='active')", scope.PeriodID).Scan(&total); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	query := "SELECT m.id::text, m.public_id, ms.period_person_number, m.member_number, m.full_name, m.status, ms.status, " + appointmentJSON + " FROM organization.members m JOIN organization.memberships ms ON ms.member_id=m.id WHERE ms.period_id=$1::uuid AND ms.status='active' AND m.status='active' AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE) AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE) AND EXISTS (SELECT 1 FROM organization.periods p WHERE p.id=ms.period_id AND p.status='active') ORDER BY m.full_name, m.id LIMIT $2 OFFSET $3"
	rows, err := h.db.QueryContext(r.Context(), query, scope.PeriodID, limit, offset)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	items := make([]Member, 0)
	for rows.Next() {
		var item Member
		var number sql.NullString
		var appointments []byte
		if err := rows.Scan(&item.MemberID, &item.PublicID, &item.PeriodPersonNumber, &number, &item.FullName, &item.MemberStatus, &item.MembershipStatus, &appointments); err != nil {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		if number.Valid {
			item.MemberNumber = &number.String
		}
		if err := json.Unmarshal(appointments, &item.Appointments); err != nil {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		if item.Appointments == nil {
			item.Appointments = []Appointment{}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, listResponse{Items: items, Limit: limit, Offset: offset, Total: total})
}

func (h *Handler) detail(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	memberID := strings.TrimSpace(r.PathValue("memberID"))
	if !validUUID(memberID) {
		writeError(w, http.StatusNotFound)
		return
	}
	query := "SELECT m.id::text, m.public_id, ms.period_person_number, m.member_number, m.full_name, m.status, ms.status, " + appointmentJSON + " FROM organization.members m JOIN organization.memberships ms ON ms.member_id=m.id WHERE m.id=$1::uuid AND ms.period_id=$2::uuid AND ms.status='active' AND m.status='active' AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE) AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE) AND EXISTS (SELECT 1 FROM organization.periods p WHERE p.id=ms.period_id AND p.status='active')"
	var item Member
	var number sql.NullString
	var appointments []byte
	err := h.db.QueryRowContext(r.Context(), query, memberID, scope.PeriodID).Scan(&item.MemberID, &item.PublicID, &item.PeriodPersonNumber, &number, &item.FullName, &item.MemberStatus, &item.MembershipStatus, &appointments)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	if number.Valid {
		item.MemberNumber = &number.String
	}
	if err := json.Unmarshal(appointments, &item.Appointments); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	if item.Appointments == nil {
		item.Appointments = []Appointment{}
	}
	writeJSON(w, http.StatusOK, item)
}

func boundedQueryInt(r *http.Request, key string, fallback, min, max int) (int, error) {
	if len(r.URL.Query()[key]) > 1 {
		return 0, errors.New("repeated query parameter")
	}
	return boundedInt(r.URL.Query().Get(key), fallback, min, max)
}

func boundedInt(raw string, fallback, min, max int) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < min || value > max {
		return 0, errors.New("value outside supported range")
	}
	return value, nil
}

func validUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index, character := range value {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			if character != '-' {
				return false
			}
		} else if !((character >= '0' && character <= '9') || (character >= 'a' && character <= 'f') || (character >= 'A' && character <= 'F')) {
			return false
		}
	}
	return true
}

func writeError(w http.ResponseWriter, status int) {
	writeJSON(w, status, map[string]string{"error": "request could not be completed"})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
