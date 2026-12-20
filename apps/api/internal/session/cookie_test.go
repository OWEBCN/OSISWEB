package session

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const testCookieToken = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"

func TestSetCookieUsesSecureHostOnlyAttributes(t *testing.T) {
	expiresAt := time.Now().Add(time.Hour)
	response := httptest.NewRecorder()

	if err := SetCookie(response, testCookieToken, expiresAt); err != nil {
		t.Fatalf("SetCookie returned error: %v", err)
	}

	cookies := response.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("SetCookie emitted %d cookies, want 1", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != CookieName {
		t.Fatalf("cookie name = %q, want %q", cookie.Name, CookieName)
	}
	if cookie.Value != testCookieToken {
		t.Fatal("session cookie value did not match issued token")
	}
	if !cookie.Secure || !cookie.HttpOnly {
		t.Fatal("session cookie must be Secure and HttpOnly")
	}
	if cookie.Path != "/" || cookie.Domain != "" {
		t.Fatal("session cookie must be host-only and scoped to /")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("SameSite = %v, want Lax", cookie.SameSite)
	}
	if !cookie.Expires.Equal(expiresAt.UTC().Truncate(time.Second)) {
		t.Fatalf("cookie expiry = %v, want %v", cookie.Expires, expiresAt.UTC().Truncate(time.Second))
	}
}

func TestSetCookieRejectsInvalidOrExpiredToken(t *testing.T) {
	response := httptest.NewRecorder()
	if err := SetCookie(response, "invalid", time.Now().Add(time.Hour)); err == nil {
		t.Fatal("expected invalid token error")
	}
	if err := SetCookie(response, testCookieToken, time.Now().Add(-time.Minute)); err == nil {
		t.Fatal("expected expired cookie error")
	}
}

func TestClearCookieExpiresSessionCookie(t *testing.T) {
	response := httptest.NewRecorder()
	ClearCookie(response)

	var cookie *http.Cookie
	for _, candidate := range response.Result().Cookies() {
		if candidate.Name == CookieName {
			cookie = candidate
			break
		}
	}
	if cookie == nil {
		t.Fatal("expected a session cookie deletion header")
	}
	if cookie.MaxAge != -1 || cookie.Value != "" {
		t.Fatal("session cookie deletion must clear the value and set MaxAge=-1")
	}
	if !cookie.Secure || !cookie.HttpOnly || cookie.Path != "/" || cookie.Domain != "" {
		t.Fatal("deleted cookie must preserve the original secure host-only scope")
	}
}
