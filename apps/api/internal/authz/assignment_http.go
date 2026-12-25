package authz

import (
	"bytes"
	"encoding/json"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

const maxAssignmentRequestBody = 16 << 10

var ErrAssignmentPasswordChangeRequired = errors.New("account must change its password before managing roles")

type AssignmentHTTPHandler struct {
	assignments *AssignmentService
	sessions SessionAuthenticator
	originWrap func(http.Handler) http.Handler
}

func NewAssignmentHTTPHandler(
	assignments *AssignmentService,
	sessions SessionAuthenticator,
	originWrap func(http.Handler) http.Handler,
) (*AssignmentHTTPHandler, error) {
	if assignments == nil || sessions == nil || originWrap == nil {
		return nil, ErrAssignmentUnavailable
	}
	return &AssignmentHTTPHandler{
		assignments: assignments,
		sessions: sessions,
		originWrap: originWrap,
	}, nil
}

// Register exposes scoped role assignment read, create, and revoke operations.
func (h *AssignmentHTTPHandler) Register(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/admin/role-assignments", h.originWrap(http.HandlerFunc(h.list)))
	mux.Handle("POST /api/v1/admin/role-assignments", h.originWrap(http.HandlerFunc(h.create)))
	mux.Handle("POST /api/v1/admin/role-assignments/{assignmentID}/revoke", h.originWrap(http.HandlerFunc(h.revoke)))
	h.registerCatalogRoutes(mux)
	mux.Handle("GET /api/v1/organization/periods/closable", h.originWrap(http.HandlerFunc(h.listClosablePeriods)))
	mux.Handle("POST /api/v1/organization/periods/{periodID}/close", h.originWrap(http.HandlerFunc(h.closePeriod)))
}

type createAssignmentRequest struct {
	TargetUserID string     `json:"target_user_id"`
	RoleCode     string     `json:"role_code"`
	ScopeType    ScopeType  `json:"scope_type"`
	PeriodID     string     `json:"period_id"`
	DivisionID   string     `json:"division_id"`
	StartsAt     *time.Time `json:"starts_at"`
	EndsAt       *time.Time `json:"ends_at"`
	Reason       string     `json:"reason"`
}

type revokeAssignmentRequest struct {
	Reason string `json:"reason"`
}

func (h *AssignmentHTTPHandler) create(w http.ResponseWriter, r *http.Request) {
	principal, err := h.authenticate(r)
	if err != nil {
		writeAssignmentAuthenticationError(w, err)
		return
	}
	var request createAssignmentRequest
	if err := decodeAssignmentJSON(w, r, &request); err != nil {
		writeAssignmentHTTPError(w, http.StatusBadRequest, "invalid request")
		return
	}
	input := RoleAssignmentInput{
		TargetUserID: request.TargetUserID,
		RoleCode: request.RoleCode,
		Scope: Scope{
			Type: request.ScopeType,
			PeriodID: strings.TrimSpace(request.PeriodID),
			DivisionID: strings.TrimSpace(request.DivisionID),
		},
		StartsAt: request.StartsAt,
		EndsAt: request.EndsAt,
		Reason: request.Reason,
	}
	assignmentID, err := h.assignments.AssignRole(r.Context(), principal.UserID, input)
	if err != nil {
		writeAssignmentServiceError(w, err)
		return
	}
	writeAssignmentJSON(w, http.StatusCreated, map[string]string{"assignment_id": assignmentID})
}

func (h *AssignmentHTTPHandler) revoke(w http.ResponseWriter, r *http.Request) {
	principal, err := h.authenticate(r)
	if err != nil {
		writeAssignmentAuthenticationError(w, err)
		return
	}
	var request revokeAssignmentRequest
	if err := decodeAssignmentJSON(w, r, &request); err != nil {
		writeAssignmentHTTPError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := h.assignments.RevokeRoleAssignment(
		r.Context(), principal.UserID, r.PathValue("assignmentID"), request.Reason,
	); err != nil {
		writeAssignmentServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AssignmentHTTPHandler) authenticate(r *http.Request) (session.Principal, error) {
	cookie, err := r.Cookie(session.CookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	principal, err := h.sessions.Authenticate(r.Context(), cookie.Value)
	if err != nil {
		return session.Principal{}, err
	}
	var mustChangePassword bool
	err = h.assignments.db.QueryRowContext(r.Context(), `
		SELECT must_change_password
		FROM identity.users
		WHERE id=$1::uuid AND status='active'
	`, principal.UserID).Scan(&mustChangePassword)
	if errors.Is(err, sql.ErrNoRows) {
		return session.Principal{}, session.ErrUnauthenticated
	}
	if err != nil {
		return session.Principal{}, err
	}
	if mustChangePassword {
		return session.Principal{}, ErrAssignmentPasswordChangeRequired
	}
	return principal, nil
}

func writeAssignmentAuthenticationError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrAssignmentPasswordChangeRequired) {
		writeAssignmentHTTPError(w, http.StatusForbidden, "password change is required before this operation")
		return
	}
	if errors.Is(err, session.ErrUnauthenticated) || errors.Is(err, session.ErrInvalidToken) {
		writeAssignmentHTTPError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	writeAssignmentHTTPError(w, http.StatusServiceUnavailable, "authentication is temporarily unavailable")
}

func decodeAssignmentJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	if contentType != "application/json" {
		return errors.New("content type must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAssignmentRequestBody)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	if err := rejectDuplicateDelegationJSONKeys(body); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request must contain one JSON value")
		}
		return err
	}
	return nil
}

func writeAssignmentServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidAssignment):
		writeAssignmentHTTPError(w, http.StatusBadRequest, "invalid role assignment")
	case errors.Is(err, ErrSelfAssignment), errors.Is(err, ErrProtectedRole),
		errors.Is(err, ErrAssignmentDenied), errors.Is(err, ErrAssignmentTargetScopeMismatch),
		errors.Is(err, ErrExecutiveAppointmentRequired):
		writeAssignmentHTTPError(w, http.StatusForbidden, "role assignment operation denied")
	case errors.Is(err, ErrAssignmentNotFound):
		writeAssignmentHTTPError(w, http.StatusNotFound, "role assignment not found")
	case errors.Is(err, ErrAssignmentAlreadyExists), errors.Is(err, ErrAssignmentNotActive),
		errors.Is(err, ErrAssignmentPeriodUnavailable):
		writeAssignmentHTTPError(w, http.StatusConflict, "role assignment conflicts with current state")
	default:
		writeAssignmentHTTPError(w, http.StatusServiceUnavailable, "role assignment service is temporarily unavailable")
	}
}

func writeAssignmentHTTPError(w http.ResponseWriter, status int, message string) {
	writeAssignmentJSON(w, status, map[string]string{"error": message})
}

func writeAssignmentJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
