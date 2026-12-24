package authn

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"database/sql"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/challenge"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/mfa"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/password"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

const authTestDatabaseEnv = "OWEB_TEST_DATABASE_URL"

func openAuthTestDB(t *testing.T) *sql.DB {
	t.Helper()
	databaseURL := strings.TrimSpace(os.Getenv(authTestDatabaseEnv))
	if databaseURL == "" {
		t.Skipf("set %s to a dedicated PostgreSQL database ending in _test to run authentication HTTP integration tests", authTestDatabaseEnv)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open authentication test database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var name string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(name, "_test") {
		t.Fatalf("refusing authentication integration tests against database %q", name)
	}
	return db
}

func newTestHandler(t *testing.T, db *sql.DB) (*Handler, *session.Service) {
	t.Helper()
	key := bytes.Repeat([]byte{0x42}, 32)
	mfaService, err := mfa.NewService(db, key, "OWEB Test")
	if err != nil {
		t.Fatalf("create MFA service: %v", err)
	}
	sessions := session.NewService(db)
	handler, err := NewHandler(db, sessions, mfaService, challenge.NewService(db), []string{"http://localhost:3000"}, "development")
	if err != nil {
		t.Fatalf("create authentication handler: %v", err)
	}
	return handler, sessions
}

func createAuthTestUser(t *testing.T, ctx context.Context, db *sql.DB, username, plainPassword string) string {
	t.Helper()
	hash, err := password.Hash(plainPassword)
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	var userID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, $2, 'active')
		RETURNING id::text
	`, username, hash).Scan(&userID); err != nil {
		t.Fatalf("create test user: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = db.ExecContext(cleanupCtx, "DELETE FROM access.user_role_assignments WHERE user_id=$1::uuid", userID)
		_, _ = db.ExecContext(cleanupCtx, "UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", userID)
	})
	return userID
}

func addAdminRole(t *testing.T, ctx context.Context, db *sql.DB, userID string) {
	t.Helper()
	var roleID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles (role_code, name, is_system)
		VALUES ('admin', 'Admin', TRUE)
		ON CONFLICT (role_code) DO UPDATE SET name = access.roles.name
		RETURNING id::text
	`).Scan(&roleID); err != nil {
		t.Fatalf("create/read admin role: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments (user_id, role_id, scope_type)
		VALUES ($1::uuid, $2::uuid, 'global')
	`, userID, roleID); err != nil {
		t.Fatalf("assign admin role: %v", err)
	}
}

func authRequest(t *testing.T, handler http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Origin", "http://localhost:3000")
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func decodeResponse[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode JSON response %q: %v", response.Body.String(), err)
	}
	return result
}

func getSessionCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == session.CookieName {
			return cookie
		}
	}
	t.Fatal("session cookie not found")
	return nil
}

func TestLoginMeAndLogoutUseSecureSessionCookie(t *testing.T) {
	db := openAuthTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	username, plainPassword := fmt.Sprintf("auth_http_%d", time.Now().UnixNano()), "correct horse battery staple"
	userID := createAuthTestUser(t, ctx, db, username, plainPassword)
	handler, sessions := newTestHandler(t, db)
	mux := http.NewServeMux()
	handler.Register(mux)
	wrapped := auditlog.HTTPMiddleware(mux)

	response := authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/login",
		fmt.Sprintf(`{"username":%q,"password":%q}`, username, plainPassword), nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", response.Code, response.Body.String())
	}
	cookie := getSessionCookie(t, response)
	if !cookie.Secure || !cookie.HttpOnly || cookie.Path != "/" || cookie.Domain != "" || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("login session cookie does not have required secure host-only attributes")
	}

	me := authRequest(t, wrapped, http.MethodGet, "/api/v1/auth/me", "", cookie)
	if me.Code != http.StatusOK {
		t.Fatalf("me status = %d, body = %s", me.Code, me.Body.String())
	}
	var meBody map[string]any
	if err := json.Unmarshal(me.Body.Bytes(), &meBody); err != nil {
		t.Fatal(err)
	}
	if meBody["user_id"] != userID || meBody["username"] != username {
		t.Fatalf("unexpected /me response: %+v", meBody)
	}

	logout := authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/logout", "{}", cookie)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, body = %s", logout.Code, logout.Body.String())
	}
	cleared := getSessionCookie(t, logout)
	if cleared.MaxAge != -1 || cleared.Value != "" {
		t.Fatal("logout did not expire the session cookie")
	}
	rawCookie := cookie.Value
	if _, err := sessions.Authenticate(ctx, rawCookie); !errors.Is(err, session.ErrUnauthenticated) {
		t.Fatalf("session after logout error = %v, want ErrUnauthenticated", err)
	}
}

func TestLoginDoesNotEnumerateUnknownOrInactiveAccounts(t *testing.T) {
	db := openAuthTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	plainPassword := "correct horse battery staple"
	hash, err := password.Hash(plainPassword)
	if err != nil { t.Fatal(err) }

	handler, _ := newTestHandler(t, db)
	mux := http.NewServeMux()
	handler.Register(mux)
	wrapped := auditlog.HTTPMiddleware(mux)

	unknown := authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/login",
		fmt.Sprintf(`{"username":%q,"password":%q}`, "not_a_real_user", plainPassword), nil)
	if unknown.Code != http.StatusUnauthorized {
		t.Fatalf("unknown account status=%d, want 401", unknown.Code)
	}
	for _, status := range []string{"pending", "locked", "disabled"} {
		t.Run(status, func(t *testing.T) {
			username := fmt.Sprintf("inactive_auth_%s_%d", status, time.Now().UnixNano())
			if _, err := db.ExecContext(ctx, `
				INSERT INTO identity.users (username, password_hash, status)
				VALUES ($1, $2, $3)
			`, username, hash, status); err != nil { t.Fatal(err) }
			t.Cleanup(func(){ _, _ = db.ExecContext(context.Background(), "DELETE FROM identity.users WHERE username=$1", username) })

			inactive := authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/login",
				fmt.Sprintf(`{"username":%q,"password":%q}`, username, plainPassword), nil)
			if inactive.Code != http.StatusUnauthorized {
				t.Fatalf("%s account status=%d, want 401", status, inactive.Code)
			}
			if !bytes.Equal(inactive.Body.Bytes(), unknown.Body.Bytes()) {
				t.Fatalf("%s login response reveals account state: inactive=%q unknown=%q", status, inactive.Body.String(), unknown.Body.String())
			}
		})
	}
}

func TestAdminMustEnrollAndCompleteMFABeforeSession(t *testing.T) {
	db := openAuthTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	username, plainPassword := fmt.Sprintf("admin_mfa_%d", time.Now().UnixNano()), "correct horse battery staple"
	userID := createAuthTestUser(t, ctx, db, username, plainPassword)
	addAdminRole(t, ctx, db, userID)

	handler, sessions := newTestHandler(t, db)
	mux := http.NewServeMux()
	handler.Register(mux)
	wrapped := auditlog.HTTPMiddleware(mux)

	login := authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/login",
		fmt.Sprintf(`{"username":%q,"password":%q}`, username, plainPassword), nil)
	if login.Code != http.StatusAccepted {
		t.Fatalf("admin login status = %d, body = %s", login.Code, login.Body.String())
	}
	var challengeBody struct {
		Required bool   `json:"mfa_enrollment_required"`
		Token    string `json:"challenge_token"`
	}
	challengeBody = decodeResponse[struct {
		Required bool   `json:"mfa_enrollment_required"`
		Token    string `json:"challenge_token"`
	}](t, login)
	if !challengeBody.Required || challengeBody.Token == "" {
		t.Fatalf("expected enrollment challenge: %+v", challengeBody)
	}
	if len(login.Result().Cookies()) != 0 {
		t.Fatal("admin must not receive a full session before MFA enrollment")
	}

	start := authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/mfa/enroll/start",
		fmt.Sprintf(`{"challenge_token":%q}`, challengeBody.Token), nil)
	if start.Code != http.StatusOK {
		t.Fatalf("enrollment start status = %d, body = %s", start.Code, start.Body.String())
	}
	var startBody struct {
		Secret string `json:"secret"`
	}
	startBody = decodeResponse[struct { Secret string `json:"secret"` }](t, start)
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(startBody.Secret)
	if err != nil { t.Fatalf("decode TOTP secret: %v", err) }

	step := time.Now().Unix()/30 + 1 // small permitted skew; avoids the just-used setup step
	code := testTOTP(secret, step)
	confirm := authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/mfa/enroll/confirm",
		fmt.Sprintf(`{"challenge_token":%q,"code":%q}`, challengeBody.Token, code), nil)
	if confirm.Code != http.StatusOK {
		t.Fatalf("enrollment confirmation status = %d, body = %s", confirm.Code, confirm.Body.String())
	}
	cookie := getSessionCookie(t, confirm)
	var confirmBody struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	confirmBody = decodeResponse[struct { RecoveryCodes []string `json:"recovery_codes"` }](t, confirm)
	if len(confirmBody.RecoveryCodes) != 10 {
		t.Fatalf("got %d recovery codes, want 10", len(confirmBody.RecoveryCodes))
	}

	if _, err := sessions.Authenticate(ctx, cookie.Value); err != nil {
		t.Fatalf("session after successful MFA enrollment: %v", err)
	}
	logout := authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/logout", "{}", cookie)
	if logout.Code != http.StatusNoContent { t.Fatalf("logout status = %d", logout.Code) }

	loginAgain := authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/login",
		fmt.Sprintf(`{"username":%q,"password":%q}`, username, plainPassword), nil)
	if loginAgain.Code != http.StatusAccepted {
		t.Fatalf("second admin login status = %d, body = %s", loginAgain.Code, loginAgain.Body.String())
	}
	var loginBody struct { Token string `json:"challenge_token"` }
	loginBody = decodeResponse[struct { Token string `json:"challenge_token"` }](t, loginAgain)

	verify := authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/mfa/verify",
		fmt.Sprintf(`{"challenge_token":%q,"recovery_code":%q}`, loginBody.Token, confirmBody.RecoveryCodes[0]), nil)
	if verify.Code != http.StatusOK {
		t.Fatalf("recovery-code login status = %d, body = %s", verify.Code, verify.Body.String())
	}
	secondCookie := getSessionCookie(t, verify)
	_ = authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/logout", "{}", secondCookie)

	loginThird := authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/login",
		fmt.Sprintf(`{"username":%q,"password":%q}`, username, plainPassword), nil)
	var thirdBody struct { Token string `json:"challenge_token"` }
	thirdBody = decodeResponse[struct { Token string `json:"challenge_token"` }](t, loginThird)
	reused := authRequest(t, wrapped, http.MethodPost, "/api/v1/auth/mfa/verify",
		fmt.Sprintf(`{"challenge_token":%q,"recovery_code":%q}`, thirdBody.Token, confirmBody.RecoveryCodes[0]), nil)
	if reused.Code != http.StatusUnauthorized {
		t.Fatalf("reused recovery code status = %d, body = %s", reused.Code, reused.Body.String())
	}
	if len(reused.Result().Cookies()) != 0 {
		t.Fatal("reused recovery code must not issue a session")
	}
}

func testTOTP(secret []byte, counter int64) string {
	var message [8]byte
	binary.BigEndian.PutUint64(message[:], uint64(counter))
	mac := hmac.New(sha1.New, secret)
	_, _ = mac.Write(message[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff) % 1_000_000
	return fmt.Sprintf("%06d", value)
}

func TestOriginGuardMiddlewareRejectsMissingOriginBeforeHandler(t *testing.T) {
	guard, err := NewOriginGuard([]string{"https://oweb.example"}, "production")
	if err != nil { t.Fatal(err) }
	called := false
	handler := guard.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || called {
		t.Fatalf("missing-origin request status=%d called=%v", response.Code, called)
	}
}

