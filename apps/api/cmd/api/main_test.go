package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

type pingFunc func(context.Context) error

func (fn pingFunc) PingContext(ctx context.Context) error {
	return fn(ctx)
}

func TestHealthEndpoint(t *testing.T) {
	handler := newRouter(pingFunc(func(context.Context) error { return nil }))
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	assertJSONStatus(t, response, http.StatusOK, "ok")
}

func TestReadinessEndpointWhenDatabaseIsAvailable(t *testing.T) {
	handler := newRouter(pingFunc(func(context.Context) error { return nil }))
	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	assertJSONStatus(t, response, http.StatusOK, "ready")
}

func TestReadinessEndpointWhenDatabaseIsUnavailable(t *testing.T) {
	handler := newRouter(pingFunc(func(context.Context) error {
		return errors.New("database unavailable")
	}))
	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	assertJSONStatus(t, response, http.StatusServiceUnavailable, "not_ready")
}

func assertJSONStatus(t *testing.T, response *httptest.ResponseRecorder, wantStatus int, wantBodyStatus string) {
	t.Helper()

	if response.Code != wantStatus {
		t.Fatalf("expected status %d, got %d", wantStatus, response.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["status"] != wantBodyStatus {
		t.Fatalf("expected status field %q, got %q", wantBodyStatus, body["status"])
	}
}

func TestApplicationHandlerAddsRequestID(t *testing.T) {
	handler := requestLogger(auditlog.HTTPMiddleware(newRouter(pingFunc(func(context.Context) error { return nil }))))
	request := httptest.NewRequest(http.MethodGet, "/api/v1", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}
	if got := response.Header().Get(auditlog.RequestIDHeader); got == "" {
		t.Fatal("expected application response to include a request ID")
	}
}

func TestDelegationReadRoutesRemainUnregisteredByDefault(t *testing.T) {
	handler := newRouter(pingFunc(func(context.Context) error { return nil }))

	// Handler factories exist, but production route registration is a separate
	// security decision. Keep these paths absent until the database trust
	// boundary, font asset, and explicit activation review are complete.
	for _, path := range []string{
		"/api/v1/delegations/history",
		"/api/v1/delegations/export",
	} {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != http.StatusNotFound {
				t.Fatalf("delegation route %q must remain unregistered by default: got %d, want %d", path, response.Code, http.StatusNotFound)
			}
		})
	}
}
