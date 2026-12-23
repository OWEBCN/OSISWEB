package authz

import (
	"database/sql"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

const maxDelegationRequestBody = 16 << 10

type DelegationHTTPHandler struct {
	db          *sql.DB
	delegations *DelegationService
	sessions    SessionAuthenticator
	originWrap  func(http.Handler) http.Handler
}

func NewDelegationHTTPHandler(
	db *sql.DB,
	delegations *DelegationService,
	sessions SessionAuthenticator,
	originWrap func(http.Handler) http.Handler,
) (*DelegationHTTPHandler, error) {
	if db == nil || delegations == nil || sessions == nil || originWrap == nil {
		return nil, ErrDelegationUnavailable
	}
	return &DelegationHTTPHandler{
		db: db, delegations: delegations, sessions: sessions, originWrap: originWrap,
	}, nil
}

type createDelegationRequest struct {
	DelegateUserID  string     `json:"delegate_user_id"`
	GrantPeriodID   string     `json:"grant_period_id"`
	ScopeType       ScopeType  `json:"scope_type"`
	PeriodID        string     `json:"period_id"`
	DivisionID      string     `json:"division_id"`
	StartsAt        *time.Time `json:"starts_at"`
	EndsAt          *time.Time `json:"ends_at"`
	PermissionCodes []string   `json:"permission_codes"`
	Reason          string     `json:"reason"`
}

type amendDelegationRequest struct {
	ScopeType       ScopeType  `json:"scope_type"`
	PeriodID        string     `json:"period_id"`
	DivisionID      string     `json:"division_id"`
	StartsAt        time.Time  `json:"starts_at"`
	EndsAt          *time.Time `json:"ends_at"`
	PermissionCodes []string   `json:"permission_codes"`
	Reason          string     `json:"reason"`
}

type revokeDelegationRequest struct {
	Reason string `json:"reason"`
}

// CreateHandler returns an authenticated handler but deliberately does not
// register a route. Route registration and permission enablement remain blocked
// until the production database trust-boundary gate has passed.
func (h *DelegationHTTPHandler) CreateHandler() http.Handler {
	return h.originWrap(http.HandlerFunc(h.create))
}

// AmendHandler returns an authenticated handler but deliberately does not
// register a route. Grantor identity is always derived from the server session.
func (h *DelegationHTTPHandler) AmendHandler() http.Handler {
	return h.originWrap(http.HandlerFunc(h.amend))
}

// RevokeHandler returns an authenticated handler but deliberately does not
// register a route. Grantor identity is always derived from the server session.
func (h *DelegationHTTPHandler) RevokeHandler() http.Handler {
	return h.originWrap(http.HandlerFunc(h.revoke))
}

func (h *DelegationHTTPHandler) authenticate(r *http.Request) (session.Principal, error) {
	cookie, err := r.Cookie(session.CookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	principal, err := h.sessions.Authenticate(r.Context(), cookie.Value)
	if err != nil {
		return session.Principal{}, err
	}
	var mustChangePassword bool
	err = h.db.QueryRowContext(r.Context(), `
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

func (h *DelegationHTTPHandler) create(w http.ResponseWriter, r *http.Request) {
	principal, err := h.authenticate(r)
	if err != nil {
		writeDelegationAuthenticationError(w, err)
		return
	}
	var request createDelegationRequest
	if err := decodeDelegationJSON(w, r, &request); err != nil {
		writeDelegationHTTPError(w, http.StatusBadRequest, "invalid request")
		return
	}
	id, err := h.delegations.Create(r.Context(), principal.UserID, DelegationInput{
		DelegateUserID: request.DelegateUserID,
		GrantPeriodID: request.GrantPeriodID,
		Scope: Scope{
			Type: request.ScopeType,
			PeriodID: strings.TrimSpace(request.PeriodID),
			DivisionID: strings.TrimSpace(request.DivisionID),
		},
		StartsAt: request.StartsAt,
		EndsAt: request.EndsAt,
		PermissionCodes: request.PermissionCodes,
		Reason: request.Reason,
	})
	if err != nil {
		writeDelegationServiceError(w, err)
		return
	}
	writeDelegationJSON(w, http.StatusCreated, map[string]string{"delegation_id": id})
}

func (h *DelegationHTTPHandler) amend(w http.ResponseWriter, r *http.Request) {
	principal, err := h.authenticate(r)
	if err != nil {
		writeDelegationAuthenticationError(w, err)
		return
	}
	var request amendDelegationRequest
	if err := decodeDelegationJSON(w, r, &request); err != nil {
		writeDelegationHTTPError(w, http.StatusBadRequest, "invalid request")
		return
	}
	err = h.delegations.Amend(r.Context(), principal.UserID, DelegationAmendment{
		DelegationID: strings.TrimSpace(r.PathValue("delegationID")),
		Scope: Scope{
			Type: request.ScopeType,
			PeriodID: strings.TrimSpace(request.PeriodID),
			DivisionID: strings.TrimSpace(request.DivisionID),
		},
		StartsAt: request.StartsAt,
		EndsAt: request.EndsAt,
		PermissionCodes: request.PermissionCodes,
		Reason: request.Reason,
	})
	if err != nil {
		writeDelegationServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *DelegationHTTPHandler) revoke(w http.ResponseWriter, r *http.Request) {
	principal, err := h.authenticate(r)
	if err != nil {
		writeDelegationAuthenticationError(w, err)
		return
	}
	var request revokeDelegationRequest
	if err := decodeDelegationJSON(w, r, &request); err != nil {
		writeDelegationHTTPError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := h.delegations.Revoke(
		r.Context(), principal.UserID, strings.TrimSpace(r.PathValue("delegationID")), request.Reason,
	); err != nil {
		writeDelegationServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeDelegationJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	if contentType != "application/json" {
		return errors.New("content type must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxDelegationRequestBody)
	decoder := json.NewDecoder(r.Body)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("request body must be a JSON object")
	}
	if err := rejectDuplicateDelegationJSONKeys(trimmed); err != nil {
		return err
	}
	strictDecoder := json.NewDecoder(bytes.NewReader(trimmed))
	strictDecoder.DisallowUnknownFields()
	if err := strictDecoder.Decode(destination); err != nil {
		return err
	}
	var objectTrailing any
	if err := strictDecoder.Decode(&objectTrailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request must contain one JSON object")
		}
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

func rejectDuplicateDelegationJSONKeys(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if err := consumeDelegationJSONValue(decoder); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request must contain one JSON object")
		}
		return err
	}
	return nil
}

func canonicalDelegationJSONKey(key string) string {
	var builder strings.Builder
	for _, current := range key {
		canonical := current
		for folded := unicode.SimpleFold(current); folded != current; folded = unicode.SimpleFold(folded) {
			if folded < canonical {
				canonical = folded
			}
		}
		builder.WriteRune(canonical)
	}
	return builder.String()
}

func consumeDelegationJSONValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("JSON object key must be a string")
			}
			foldedKey := canonicalDelegationJSONKey(key)
			if _, exists := seen[foldedKey]; exists {
				return errors.New("duplicate JSON object key")
			}
			seen[foldedKey] = struct{}{}
			if err := consumeDelegationJSONValue(decoder); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim('}') {
			return errors.New("malformed JSON object")
		}
	case '[':
		for decoder.More() {
			if err := consumeDelegationJSONValue(decoder); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim(']') {
			return errors.New("malformed JSON array")
		}
	default:
		return errors.New("unexpected JSON delimiter")
	}
	return nil
}

func writeDelegationAuthenticationError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrAssignmentPasswordChangeRequired) {
		writeDelegationHTTPError(w, http.StatusForbidden, "password change is required before this operation")
		return
	}
	if errors.Is(err, session.ErrUnauthenticated) || errors.Is(err, session.ErrInvalidToken) {
		writeDelegationHTTPError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	writeDelegationHTTPError(w, http.StatusServiceUnavailable, "authentication is temporarily unavailable")
}

func writeDelegationServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidDelegation):
		writeDelegationHTTPError(w, http.StatusBadRequest, "invalid delegation")
	case errors.Is(err, ErrDelegationDenied), errors.Is(err, ErrDelegationExecutiveAppointmentRequired):
		writeDelegationHTTPError(w, http.StatusForbidden, "delegation operation denied")
	case errors.Is(err, ErrDelegationNotFound):
		writeDelegationHTTPError(w, http.StatusNotFound, "delegation not found")
	case errors.Is(err, ErrDelegationNotActive), errors.Is(err, ErrDelegationConflict):
		writeDelegationHTTPError(w, http.StatusConflict, "delegation conflicts with current state")
	default:
		writeDelegationHTTPError(w, http.StatusServiceUnavailable, "delegation service is temporarily unavailable")
	}
}

func writeDelegationHTTPError(w http.ResponseWriter, status int, message string) {
	writeDelegationJSON(w, status, map[string]string{"error": message})
}

func writeDelegationJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
