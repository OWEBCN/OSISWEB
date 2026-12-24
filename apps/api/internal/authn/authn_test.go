package authn

import (
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestCORSAllowsCredentialsOnlyForExactConfiguredOrigin(t *testing.T) {
	guard, err := NewOriginGuard([]string{"https://oweb.example"}, "production")
	if err != nil {
		t.Fatal(err)
	}
	handler := guard.CORS(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	allowed := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	allowed.Header.Set("Origin", "https://oweb.example")
	allowedResponse := httptest.NewRecorder()
	handler.ServeHTTP(allowedResponse, allowed)
	if allowedResponse.Code != http.StatusNoContent {
		t.Fatalf("allowed CORS status = %d", allowedResponse.Code)
	}
	if allowedResponse.Header().Get("Access-Control-Allow-Origin") != "https://oweb.example" ||
		allowedResponse.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatal("trusted origin must receive exact allow-origin and credentials headers")
	}

	untrusted := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	untrusted.Header.Set("Origin", "https://evil.example")
	untrustedResponse := httptest.NewRecorder()
	handler.ServeHTTP(untrustedResponse, untrusted)
	if untrustedResponse.Header().Get("Access-Control-Allow-Origin") != "" ||
		untrustedResponse.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatal("untrusted origin must not receive CORS permission headers")
	}
}

func TestCORSPrefightValidatesOriginMethodAndHeaders(t *testing.T) {
	guard, err := NewOriginGuard([]string{"https://oweb.example"}, "production")
	if err != nil {
		t.Fatal(err)
	}
	handler := guard.CORS(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("preflight must not reach the downstream handler")
	}))

	request := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	request.Header.Set("Origin", "https://oweb.example")
	request.Header.Set("Access-Control-Request-Method", "POST")
	request.Header.Set("Access-Control-Request-Headers", "content-type")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("valid preflight status = %d, body = %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Access-Control-Allow-Origin") != "https://oweb.example" ||
		response.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatal("valid preflight must allow only the configured credentialed origin")
	}

	badHeader := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	badHeader.Header.Set("Origin", "https://oweb.example")
	badHeader.Header.Set("Access-Control-Request-Method", "POST")
	badHeader.Header.Set("Access-Control-Request-Headers", "x-evil-header")
	badResponse := httptest.NewRecorder()
	handler.ServeHTTP(badResponse, badHeader)
	if badResponse.Code != http.StatusForbidden {
		t.Fatalf("unsupported preflight header status = %d, want 403", badResponse.Code)
	}
}


func TestDecodeJSONRejectsDuplicateKeys(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "duplicate top-level key", body: `{"username":"first","username":"second"}`},
		{name: "case-insensitive duplicate top-level key", body: `{"username":"first","USERNAME":"second"}`},
		{name: "duplicate nested key", body: `{"username":"first","metadata":{"mode":"safe","mode":"unsafe"}}`},
		{name: "case-insensitive duplicate nested key", body: `{"username":"first","metadata":{"mode":"safe","MODE":"unsafe"}}`},
		{name: "Unicode simple-fold duplicate nested key", body: `{"username":"first","metadata":{"Key":"safe","key":"unsafe"}}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			var target struct {
				Username string         `json:"username"`
				Metadata map[string]any `json:"metadata"`
			}
			if err := decodeJSON(response, request, &target); err == nil {
				t.Fatal("duplicate JSON keys must be rejected")
			}
		})
	}
}

func TestDecodeJSONAcceptsOneObjectWithoutDuplicateKeys(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"username":"operator","metadata":{"mode":"safe"}}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	var target struct {
		Username string         `json:"username"`
		Metadata map[string]any `json:"metadata"`
	}
	if err := decodeJSON(response, request, &target); err != nil {
		t.Fatalf("decode valid JSON: %v", err)
	}
	if target.Username != "operator" || target.Metadata["mode"] != "safe" {
		t.Fatalf("unexpected decoded value: %#v", target)
	}
}


func TestDecodeJSONRejectsInvalidRequestBoundaries(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
	}{
		{name: "wrong content type", contentType: "text/plain", body: `{"username":"operator"}`},
		{name: "missing content type", body: `{"username":"operator"}`},
		{name: "malformed JSON", contentType: "application/json", body: `{"username":`},
		{name: "unknown field", contentType: "application/json", body: `{"username":"operator","unexpected":true}`},
		{name: "multiple JSON values", contentType: "application/json", body: `{"username":"operator"} {"username":"second"}`},
		{name: "trailing garbage", contentType: "application/json", body: `{"username":"operator"} trailing`},
		{name: "oversized body", contentType: "application/json", body: strings.Repeat("x", maxRequestBody+1)},
		{name: "empty body", contentType: "application/json", body: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))
			if test.contentType != "" {
				request.Header.Set("Content-Type", test.contentType)
			}
			response := httptest.NewRecorder()
			var target struct {
				Username string `json:"username"`
			}
			if err := decodeJSON(response, request, &target); err == nil {
				t.Fatal("invalid request must be rejected")
			}
		})
	}
}

func TestDecodeJSONAcceptsJSONCharsetParameter(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"username":"operator"}`))
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	response := httptest.NewRecorder()
	var target struct {
		Username string `json:"username"`
	}
	if err := decodeJSON(response, request, &target); err != nil {
		t.Fatalf("decode valid JSON: %v", err)
	}
	if target.Username != "operator" {
		t.Fatalf("username=%q, want operator", target.Username)
	}
}
