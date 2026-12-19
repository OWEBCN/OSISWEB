package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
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
