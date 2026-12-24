package authn

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

func TestPrivateAuthenticationAndRecoveryEndpointsRejectAnonymousRequests(t *testing.T) {
	db := openAuthTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	username := fmt.Sprintf("anonymous_boundary_%d", time.Now().UnixNano())
	userID := createAuthTestUser(t, ctx, db, username, "unchanged-password-for-anonymous-boundary")
	var passwordHashBefore string
	if err := db.QueryRowContext(ctx,
		"SELECT password_hash FROM identity.users WHERE id=$1::uuid",
		userID,
	).Scan(&passwordHashBefore); err != nil {
		t.Fatalf("read target password hash before anonymous requests: %v", err)
	}

	handler, _ := newTestHandler(t, db)
	mux := http.NewServeMux()
	handler.Register(mux)
	wrapped := auditlog.HTTPMiddleware(mux)

	requestID := "550e8400-e29b-41d4-a716-446655440000"
	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "private profile", method: http.MethodGet, path: "/api/v1/auth/me"},
		{name: "password change", method: http.MethodPost, path: "/api/v1/auth/password/change", body: `{"current_password":"old","new_password":"New-Strong-Passphrase-2026!"}`},
		{name: "MFA enrollment start", method: http.MethodPost, path: "/api/v1/auth/mfa/enroll/start", body: `{}`},
		{name: "MFA enrollment confirm", method: http.MethodPost, path: "/api/v1/auth/mfa/enroll/confirm", body: `{"code":"123456"}`},
		{name: "recovery code rotation", method: http.MethodPost, path: "/api/v1/auth/mfa/recovery-codes/rotate", body: `{"totp_code":"123456"}`},
		{name: "admin recovery user search", method: http.MethodGet, path: "/api/v1/admin/users"},
		{name: "Pembina reset request list", method: http.MethodGet, path: "/api/v1/pembina/mfa-reset-requests"},
		{name: "admin password recovery", method: http.MethodPost, path: "/api/v1/admin/users/" + userID + "/recover-password", body: `{"reason":"anonymous boundary test"}`},
		{name: "admin MFA reset request", method: http.MethodPost, path: "/api/v1/admin/users/" + userID + "/mfa-reset-requests", body: `{"reason":"anonymous boundary test"}`},
		{name: "Pembina reset approval", method: http.MethodPost, path: "/api/v1/pembina/mfa-reset-requests/" + requestID + "/approve", body: `{"reason":"anonymous boundary test"}`},
		{name: "Pembina reset rejection", method: http.MethodPost, path: "/api/v1/pembina/mfa-reset-requests/" + requestID + "/reject", body: `{"reason":"anonymous boundary test"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := authRequest(t, wrapped, tc.method, tc.path, tc.body, nil)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("anonymous %s returned status=%d body=%s, want 401", tc.name, response.Code, response.Body.String())
			}
			if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Pragma") != "no-cache" {
				t.Fatalf("anonymous %s cache headers: Cache-Control=%q Pragma=%q",
					tc.name, response.Header().Get("Cache-Control"), response.Header().Get("Pragma"))
			}
			if strings.Contains(response.Body.String(), username) || strings.Contains(response.Body.String(), userID) {
				t.Fatalf("anonymous %s response disclosed target identity: %s", tc.name, response.Body.String())
			}
		})
	}

	var passwordHashAfter string
	if err := db.QueryRowContext(ctx,
		"SELECT password_hash FROM identity.users WHERE id=$1::uuid",
		userID,
	).Scan(&passwordHashAfter); err != nil {
		t.Fatalf("read target password hash after anonymous requests: %v", err)
	}
	if passwordHashAfter != passwordHashBefore {
		t.Fatal("anonymous password-change or recovery request modified the target password")
	}
}
