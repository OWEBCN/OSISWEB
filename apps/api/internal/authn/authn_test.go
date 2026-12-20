package authn

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLoginLimiterCountsPairAndExpiresWindow(t *testing.T) {
	limiter := NewLoginLimiter(2, time.Minute, 10)
	now := time.Unix(1_700_000_000, 0)
	if !limiter.allowAt("192.0.2.1", "Admin", now) {
		t.Fatal("first attempt should be allowed")
	}
	if !limiter.allowAt("192.0.2.1", "admin", now.Add(time.Second)) {
		t.Fatal("second attempt should be allowed")
	}
	if limiter.allowAt("192.0.2.1", "ADMIN", now.Add(2*time.Second)) {
		t.Fatal("third attempt for same normalized pair should be limited")
	}
	if !limiter.allowAt("192.0.2.2", "admin", now.Add(2*time.Second)) {
		t.Fatal("different source address should have a separate bucket")
	}
	if !limiter.allowAt("192.0.2.1", "admin", now.Add(time.Minute)) {
		t.Fatal("attempt after window expiry should be allowed")
	}
}

func TestLoginLimiterIsBoundedAndFailsClosedAtCapacity(t *testing.T) {
	limiter := NewLoginLimiter(5, time.Hour, 1)
	now := time.Unix(1_700_000_000, 0)
	if !limiter.allowAt("192.0.2.1", "first", now) {
		t.Fatal("first key should be allowed")
	}
	if limiter.allowAt("192.0.2.2", "second", now) {
		t.Fatal("new key at capacity must fail closed")
	}
	if len(limiter.entries) != 1 {
		t.Fatalf("limiter retained %d entries, want 1", len(limiter.entries))
	}
	if !limiter.allowAt("192.0.2.2", "second", now.Add(2*time.Hour)) {
		t.Fatal("expired key should be pruned before capacity check")
	}
}

func TestLoginLimiterReset(t *testing.T) {
	limiter := NewLoginLimiter(1, time.Hour, 10)
	now := time.Now()
	if !limiter.allowAt("192.0.2.1", "admin", now) {
		t.Fatal("first attempt should be allowed")
	}
	if limiter.allowAt("192.0.2.1", "admin", now) {
		t.Fatal("second attempt should be limited")
	}
	limiter.Reset("192.0.2.1", "ADMIN")
	if !limiter.allowAt("192.0.2.1", "admin", now) {
		t.Fatal("reset should clear normalized login bucket")
	}
}

func TestOriginGuardRequiresExactConfiguredOrigin(t *testing.T) {
	guard, err := NewOriginGuard([]string{"https://oweb.example", "http://localhost:3000"}, "development")
	if err != nil {
		t.Fatalf("NewOriginGuard: %v", err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := guard.Wrap(next)

	tests := []struct {
		name   string
		origin string
		referer string
		want   int
	}{
		{name: "https exact", origin: "https://oweb.example", want: http.StatusNoContent},
		{name: "localhost exact", origin: "http://localhost:3000", want: http.StatusNoContent},
		{name: "different host", origin: "https://evil.example", want: http.StatusForbidden},
		{name: "subdomain spoof", origin: "https://oweb.example.evil.test", want: http.StatusForbidden},
		{name: "null origin", origin: "null", want: http.StatusForbidden},
		{name: "missing origin", want: http.StatusForbidden},
		{name: "referer same origin", referer: "https://oweb.example/settings", want: http.StatusNoContent},
		{name: "referer different origin", referer: "https://evil.example/settings", want: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
			if test.origin != "" { request.Header.Set("Origin", test.origin) }
			if test.referer != "" { request.Header.Set("Referer", test.referer) }
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.want {
				t.Fatalf("status = %d, want %d", response.Code, test.want)
			}
		})
	}
}

func TestOriginGuardRejectsWildcardAndNonHTTPSProductionOrigins(t *testing.T) {
	if _, err := NewOriginGuard([]string{"*"}, "development"); err == nil {
		t.Fatal("wildcard origin must be rejected")
	}
	if _, err := NewOriginGuard([]string{"http://localhost:3000"}, "production"); err == nil {
		t.Fatal("production must reject HTTP origins")
	}
	if _, err := NewOriginGuard(nil, "development"); err == nil {
		t.Fatal("empty origin allowlist must be rejected")
	}
}

func TestOriginGuardRejectsPathInAllowlist(t *testing.T) {
	if _, err := NewOriginGuard([]string{"https://oweb.example/app"}, "production"); err == nil {
		t.Fatal("origin allowlist must contain origins, not paths")
	}
}
