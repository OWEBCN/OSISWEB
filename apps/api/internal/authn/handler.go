package authn

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/challenge"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/mfa"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/password"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

const maxRequestBody = 16 << 10

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,63}$`)

type Handler struct {
	db         *sql.DB
	sessions   *session.Service
	mfa        *mfa.Service
	challenges *challenge.Service
	origins    *OriginGuard
	limiter    *LoginLimiter
	dummyHash  string
}

func NewHandler(
	db *sql.DB,
	sessions *session.Service,
	mfaService *mfa.Service,
	challenges *challenge.Service,
	trustedOrigins []string,
	environment string,
) (*Handler, error) {
	if db == nil || sessions == nil || mfaService == nil || challenges == nil {
		return nil, errors.New("authentication dependencies are required")
	}
	origins, err := NewOriginGuard(trustedOrigins, environment)
	if err != nil {
		return nil, errors.New("TRUSTED_ORIGINS must contain explicit valid origins")
	}
	dummyHash, err := password.Hash("OWEB dummy credential timing verification only")
	if err != nil {
		return nil, fmt.Errorf("prepare dummy credential hash: %w", err)
	}
	return &Handler{
		db:         db,
		sessions:   sessions,
		mfa:        mfaService,
		challenges: challenges,
		origins:    origins,
		limiter:    NewLoginLimiter(10, 15*time.Minute, 10_000),
		dummyHash:  dummyHash,
	}, nil
}

func (h *Handler) Middleware(next http.Handler) http.Handler {
	return h.origins.CORS(next)
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/auth/login", h.origins.Wrap(http.HandlerFunc(h.login)))
	mux.Handle("POST /api/v1/auth/logout", h.origins.Wrap(http.HandlerFunc(h.logout)))
	mux.Handle("POST /api/v1/auth/mfa/verify", h.origins.Wrap(http.HandlerFunc(h.verifyMFAChallenge)))
	mux.Handle("POST /api/v1/auth/mfa/enroll/start", h.origins.Wrap(http.HandlerFunc(h.startMFAEnrollment)))
	mux.Handle("POST /api/v1/auth/mfa/enroll/confirm", h.origins.Wrap(http.HandlerFunc(h.confirmMFAEnrollment)))
	mux.Handle("POST /api/v1/auth/mfa/recovery-codes/rotate", h.origins.Wrap(http.HandlerFunc(h.rotateRecoveryCodes)))
	mux.HandleFunc("GET /api/v1/auth/me", h.me)
	h.registerRecoveryRoutes(mux)
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type challengeRequest struct {
	ChallengeToken string `json:"challenge_token"`
	Code           string `json:"code"`
	RecoveryCode   string `json:"recovery_code"`
}

type enrollmentStartRequest struct {
	ChallengeToken string `json:"challenge_token"`
}

type enrollmentConfirmRequest struct {
	ChallengeToken string `json:"challenge_token"`
	Code           string `json:"code"`
}

type recoveryCodesRotateRequest struct {
	TOTPCode string `json:"totp_code"`
}

type account struct {
	id           string
	passwordHash string
	status       string
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}

	username := strings.ToLower(strings.TrimSpace(request.Username))
	validUsername := usernamePattern.MatchString(username)
	validPassword := request.Password != "" && len([]byte(request.Password)) <= 1024
	candidatePassword := request.Password
	if !validPassword {
		candidatePassword = "invalid-password-input"
	}

	metadata := auditlog.RequestMetadataFromContext(r.Context())
	ip := metadata.IPAddress
	if ip == "" {
		ip = remoteIP(r.RemoteAddr)
	}
	if !h.limiter.Allow(ip, username) {
		if err := h.writeAuthEvent(r.Context(), "auth.login.failed", auditlog.OutcomeFailure, "rate_limited"); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication is temporarily unavailable"})
			return
		}
		w.Header().Set("Retry-After", "900")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many login attempts"})
		return
	}

	var user account
	found := false
	if validUsername {
		err := h.db.QueryRowContext(r.Context(), `
			SELECT id::text, password_hash, status
			FROM identity.users
			WHERE username = $1
		`, username).Scan(&user.id, &user.passwordHash, &user.status)
		switch {
		case err == nil:
			found = true
		case errors.Is(err, sql.ErrNoRows):
			_, _ = password.Verify(h.dummyHash, candidatePassword)
		default:
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication is temporarily unavailable"})
			return
		}
	} else {
		_, _ = password.Verify(h.dummyHash, candidatePassword)
	}

	verified := false
	if found {
		ok, err := password.Verify(user.passwordHash, candidatePassword)
		verified = err == nil && ok
		if err != nil {
			_, _ = password.Verify(h.dummyHash, candidatePassword)
		}
	}
	if !found || !verified || !validPassword || user.status != "active" {
		if err := h.writeAuthEvent(r.Context(), "auth.login.failed", auditlog.OutcomeFailure, "invalid_credentials"); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication is temporarily unavailable"})
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid username or password"})
		return
	}

	h.limiter.Reset(ip, username)
	required, err := h.mfa.RequiresMFA(r.Context(), user.id)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication is temporarily unavailable"})
		return
	}
	hasFactor, err := h.mfa.HasActiveFactor(r.Context(), user.id)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication is temporarily unavailable"})
		return
	}

	if required || hasFactor {
		purpose := challenge.PurposeLoginMFA
		if !hasFactor {
			purpose = challenge.PurposeMFAEnroll
		}
		token, err := h.challenges.Issue(r.Context(), user.id, purpose)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication is temporarily unavailable"})
			return
		}
		if purpose == challenge.PurposeMFAEnroll {
			writeJSON(w, http.StatusAccepted, map[string]any{
				"mfa_enrollment_required": true,
				"challenge_token":         token,
				"expires_in_seconds":      300,
			})
		} else {
			writeJSON(w, http.StatusAccepted, map[string]any{
				"mfa_required":       true,
				"challenge_token":    token,
				"expires_in_seconds": 300,
			})
		}
		return
	}

	h.finishLogin(w, r, user.id, nil, true)
}

func (h *Handler) verifyMFAChallenge(w http.ResponseWriter, r *http.Request) {
	var request challengeRequest
	if err := decodeJSON(w, r, &request); err != nil || strings.TrimSpace(request.ChallengeToken) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	pending, err := h.challenges.Lookup(r.Context(), request.ChallengeToken, challenge.PurposeLoginMFA)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "MFA verification failed"})
		return
	}

	switch {
	case request.Code != "" && request.RecoveryCode == "":
		err = h.mfa.VerifyTOTP(r.Context(), pending.UserID, request.Code)
	case request.RecoveryCode != "" && request.Code == "":
		err = h.mfa.UseRecoveryCode(r.Context(), pending.UserID, request.RecoveryCode)
	default:
		err = mfa.ErrInvalidCode
	}
	if err != nil {
		if errors.Is(err, mfa.ErrInvalidCode) || errors.Is(err, mfa.ErrInvalidRecovery) {
			_ = h.challenges.Fail(r.Context(), request.ChallengeToken)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "MFA verification failed"})
			return
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication is temporarily unavailable"})
		return
	}

	ctx := auditlog.WithActor(r.Context(), auditlog.Actor{UserID: pending.UserID, Type: auditlog.ActorUser})
	if err := h.challenges.Consume(ctx, request.ChallengeToken, pending.UserID, challenge.PurposeLoginMFA); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "MFA verification failed"})
		return
	}
	h.finishLogin(w, r.WithContext(ctx), pending.UserID, nil, true)
}

func (h *Handler) startMFAEnrollment(w http.ResponseWriter, r *http.Request) {
	var request enrollmentStartRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}

	var userID, username string
	ctx := r.Context()
	if strings.TrimSpace(request.ChallengeToken) != "" {
		pending, err := h.challenges.Lookup(ctx, request.ChallengeToken, challenge.PurposeMFAEnroll)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "MFA enrollment challenge is invalid or expired"})
			return
		}
		userID = pending.UserID
	} else {
		principal, authCtx, err := h.authenticateRequest(r)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		userID, ctx = principal.UserID, authCtx
	}

	if err := h.db.QueryRowContext(ctx, "SELECT username FROM identity.users WHERE id=$1::uuid AND status='active'", userID).Scan(&username); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	enrollment, err := h.mfa.StartEnrollment(ctx, userID, username)
	if err != nil {
		if errors.Is(err, mfa.ErrAlreadyEnrolled) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "MFA is already enrolled"})
			return
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA enrollment is temporarily unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":           enrollment.Secret,
		"provisioning_uri": enrollment.ProvisioningURI,
		"algorithm":        "SHA1",
		"digits":           6,
		"period_seconds":   30,
	})
}

func (h *Handler) confirmMFAEnrollment(w http.ResponseWriter, r *http.Request) {
	var request enrollmentConfirmRequest
	if err := decodeJSON(w, r, &request); err != nil || strings.TrimSpace(request.Code) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}

	var userID string
	var pendingChallenge bool
	ctx := r.Context()
	if strings.TrimSpace(request.ChallengeToken) != "" {
		pending, err := h.challenges.Lookup(ctx, request.ChallengeToken, challenge.PurposeMFAEnroll)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "MFA enrollment challenge is invalid or expired"})
			return
		}
		userID, pendingChallenge = pending.UserID, true
	} else {
		principal, authCtx, err := h.authenticateRequest(r)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		userID, ctx = principal.UserID, authCtx
	}

	codes, err := h.mfa.ConfirmEnrollment(ctx, userID, request.Code)
	if err != nil {
		if errors.Is(err, mfa.ErrInvalidCode) {
			if pendingChallenge {
				_ = h.challenges.Fail(ctx, request.ChallengeToken)
			}
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "MFA enrollment verification failed"})
			return
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA enrollment is temporarily unavailable"})
		return
	}

	if pendingChallenge {
		ctx = auditlog.WithActor(ctx, auditlog.Actor{UserID: userID, Type: auditlog.ActorUser})
		if err := h.challenges.Consume(ctx, request.ChallengeToken, userID, challenge.PurposeMFAEnroll); err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "MFA enrollment challenge is invalid or expired"})
			return
		}
		h.finishLogin(w, r.WithContext(ctx), userID, codes, true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mfa_enabled":    true,
		"recovery_codes": codes,
		"warning":        "Recovery codes are shown once. Store them securely.",
	})
}

func (h *Handler) rotateRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	var request recoveryCodesRotateRequest
	if err := decodeJSON(w, r, &request); err != nil || strings.TrimSpace(request.TOTPCode) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	principal, ctx, err := h.authenticateRequest(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	codes, err := h.mfa.RegenerateRecoveryCodes(ctx, principal.UserID, request.TOTPCode)
	if err != nil {
		if errors.Is(err, mfa.ErrInvalidCode) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "MFA verification failed"})
			return
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "recovery code rotation is temporarily unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"recovery_codes": codes,
		"warning":        "Previous recovery codes are invalid. New codes are shown once.",
	})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cookie, cookieErr := r.Cookie(session.CookieName)
	if cookieErr == nil && cookie.Value != "" {
		principal, err := h.sessions.Authenticate(ctx, cookie.Value)
		if err == nil {
			ctx = auditlog.WithActor(ctx, auditlog.Actor{UserID: principal.UserID, Type: auditlog.ActorUser})
		}
		if _, err := h.sessions.Revoke(ctx, cookie.Value); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "logout is temporarily unavailable"})
			return
		}
		if err == nil {
			if auditErr := h.writeAuthEvent(ctx, "auth.logout", auditlog.OutcomeSuccess, "user_logout"); auditErr != nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "logout is temporarily unavailable"})
				return
			}
		}
	}
	session.ClearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	principal, _, err := h.authenticateRequest(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	var username string
	var mustChange bool
	if err := h.db.QueryRowContext(r.Context(), `
		SELECT username, must_change_password
		FROM identity.users
		WHERE id=$1::uuid AND status='active'
	`, principal.UserID).Scan(&username, &mustChange); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":            principal.UserID,
		"username":           username,
		"must_change_password": mustChange,
	})
}

func (h *Handler) authenticateRequest(r *http.Request) (session.Principal, context.Context, error) {
	cookie, err := r.Cookie(session.CookieName)
	if err != nil || cookie.Value == "" {
		return session.Principal{}, r.Context(), session.ErrUnauthenticated
	}
	principal, err := h.sessions.Authenticate(r.Context(), cookie.Value)
	if err != nil {
		return session.Principal{}, r.Context(), err
	}
	ctx := auditlog.WithActor(r.Context(), auditlog.Actor{UserID: principal.UserID, Type: auditlog.ActorUser})
	return principal, ctx, nil
}

func (h *Handler) finishLogin(w http.ResponseWriter, r *http.Request, userID string, recoveryCodes []string, updateLastLogin bool) {
	ctx := auditlog.WithActor(r.Context(), auditlog.Actor{UserID: userID, Type: auditlog.ActorUser})
	token, err := h.sessions.Issue(ctx, userID, r.UserAgent())
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication is temporarily unavailable"})
		return
	}
	revokeOnFailure := func() {
		_, _ = h.sessions.Revoke(ctx, token)
	}

	if updateLastLogin {
		result, err := h.db.ExecContext(ctx, `
			UPDATE identity.users
			SET last_login_at = clock_timestamp(),
			    updated_at = clock_timestamp()
			WHERE id = $1::uuid AND status = 'active'
		`, userID)
		if err != nil {
			revokeOnFailure()
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication is temporarily unavailable"})
			return
		}
		affected, err := result.RowsAffected()
		if err != nil || affected != 1 {
			revokeOnFailure()
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
	}

	if err := h.writeAuthEvent(ctx, "auth.login.succeeded", auditlog.OutcomeSuccess, "credentials_verified"); err != nil {
		revokeOnFailure()
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication is temporarily unavailable"})
		return
	}
	principal, err := h.sessions.Authenticate(ctx, token)
	if err != nil {
		revokeOnFailure()
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication is temporarily unavailable"})
		return
	}
	if err := session.SetCookie(w, token, principal.ExpiresAt); err != nil {
		revokeOnFailure()
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication is temporarily unavailable"})
		return
	}
	response := map[string]any{"authenticated": true}
	if len(recoveryCodes) > 0 {
		response["recovery_codes"] = recoveryCodes
		response["recovery_codes_warning"] = "Recovery codes are shown once. Store them securely."
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) writeAuthEvent(ctx context.Context, action string, outcome auditlog.Outcome, reason string) error {
	event := auditlog.EventFromContext(ctx, action, outcome)
	event.ReasonCode = reason
	return auditlog.NewWriter(h.db).Write(ctx, event)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	if contentType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0])); contentType != "application/json" {
		return errors.New("content type must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	if err := rejectDuplicateAuthnJSONKeys(body); err != nil {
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

func rejectDuplicateAuthnJSONKeys(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if err := consumeAuthnJSONValue(decoder); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request must contain one JSON value")
		}
		return err
	}
	return nil
}

func consumeAuthnJSONValue(decoder *json.Decoder) error {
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
			foldedKey := canonicalAuthnJSONKey(key)
			if _, exists := seen[foldedKey]; exists {
				return errors.New("duplicate JSON object key")
			}
			seen[foldedKey] = struct{}{}
			if err := consumeAuthnJSONValue(decoder); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim('}') {
			return errors.New("malformed JSON object")
		}
	case '[':
		for decoder.More() {
			if err := consumeAuthnJSONValue(decoder); err != nil {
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

func canonicalAuthnJSONKey(key string) string {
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

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func remoteIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		return host
	}
	return remoteAddr
}

