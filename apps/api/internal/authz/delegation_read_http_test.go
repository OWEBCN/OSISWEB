package authz

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseDelegationReadFilter(t *testing.T) {
	tests := []struct {
		name         string
		target       string
		allowCursor  bool
		requirePeriod bool
		wantErr      bool
		wantLimit    int
	}{
		{name: "history defaults without period filter", target: "/history", allowCursor: true, wantLimit: DefaultDelegationHistoryPageSize},
		{name: "export requires period", target: "/export", requirePeriod: true, wantErr: true},
		{name: "export valid bounded filters", target: "/export?grant_period_id=00000000-0000-4000-8000-000000000001&status=revoked&created_from=2026-01-01T00%3A00%3A00Z", requirePeriod: true},
		{name: "history cursor pair", target: "/history?limit=10&before_created_at=2026-01-01T00%3A00%3A00Z&before_id=00000000-0000-4000-8000-000000000002", allowCursor: true, wantLimit: 10},
		{name: "cursor missing id", target: "/history?before_created_at=2026-01-01T00%3A00%3A00Z", allowCursor: true, wantErr: true},
		{name: "cursor missing timestamp", target: "/history?before_id=00000000-0000-4000-8000-000000000002", allowCursor: true, wantErr: true},
		{name: "duplicate query value", target: "/history?status=all&status=revoked", allowCursor: true, wantErr: true},
		{name: "unknown query key", target: "/history?include_secrets=true", allowCursor: true, wantErr: true},
		{name: "invalid limit", target: "/history?limit=101", allowCursor: true, wantErr: true},
		{name: "empty limit", target: "/history?limit=", allowCursor: true, wantErr: true},
		{name: "invalid time", target: "/history?created_from=yesterday", allowCursor: true, wantErr: true},
		{name: "inverted date range", target: "/history?created_from=2026-02-01T00%3A00%3A00Z&created_until=2026-01-01T00%3A00%3A00Z", allowCursor: true, wantErr: true},
		{name: "export rejects cursor", target: "/export?grant_period_id=00000000-0000-4000-8000-000000000001&limit=10", requirePeriod: true, wantErr: true},
		{name: "unknown status", target: "/history?status=everything", allowCursor: true, wantErr: true},
		{name: "empty status", target: "/history?status=", allowCursor: true, wantErr: true},
		{name: "empty period", target: "/export?grant_period_id=", requirePeriod: true, wantErr: true},
		{name: "malformed query encoding", target: "/history?status=%zz", allowCursor: true, wantErr: true},
		{name: "malformed period ID", target: "/export?grant_period_id=not-a-uuid", requirePeriod: true, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("GET", test.target, nil)
			filter, err := parseDelegationReadFilter(request, test.allowCursor, test.requirePeriod)
			if (err != nil) != test.wantErr {
				t.Fatalf("parseDelegationReadFilter error = %v, wantErr %v", err, test.wantErr)
			}
			if err == nil && test.wantLimit != 0 && filter.Limit != test.wantLimit {
				t.Fatalf("limit = %d, want %d", filter.Limit, test.wantLimit)
			}
		})
	}
}

func TestNewDelegationExportRequestIDIsOpaqueAndUnique(t *testing.T) {
	first, err := newDelegationExportRequestID()
	if err != nil {
		t.Fatalf("newDelegationExportRequestID: %v", err)
	}
	second, err := newDelegationExportRequestID()
	if err != nil {
		t.Fatalf("newDelegationExportRequestID: %v", err)
	}
	if len(first) != 32 || len(second) != 32 || first == second || strings.ContainsAny(first, " /\\r\\n") {
		t.Fatalf("request IDs are not opaque unique hex values: %q %q", first, second)
	}
}

func TestDelegationReadHandlersRejectNonGETMethods(t *testing.T) {
	handler := &DelegationReadHTTPHandler{}
	for _, test := range []struct {
		name string
		call func(http.ResponseWriter, *http.Request)
	}{
		{name: "history", call: handler.historyPage},
		{name: "export", call: handler.exportPDF},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/delegations", nil)
			test.call(response, request)
			if response.Code != http.StatusMethodNotAllowed {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
			}
			if response.Header().Get("Allow") != http.MethodGet {
				t.Fatalf("Allow = %q, want GET", response.Header().Get("Allow"))
			}
			if response.Header().Get("Cache-Control") != "private, no-store" || response.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatalf("private response headers missing: %#v", response.Header())
			}
		})
	}
}
