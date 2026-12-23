package operations

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeBudgetJSONBoundaries(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		wantOK bool
	}{
		{name: "valid object", body: `{"title":"budget"}`, wantOK: true},
		{name: "unknown field", body: `{"title":"budget","unexpected":true}`},
		{name: "trailing JSON", body: `{"title":"budget"} {}`},
		{name: "malformed JSON", body: `{"title":`},
		{name: "oversized body", body: `{"title":"` + strings.Repeat("x", 24*1024) + `"}`},
		{name: "duplicate top-level key", body: `{"title":"budget","title":"attacker"}`},
		{name: "case-insensitive duplicate key", body: `{"title":"budget","TITLE":"attacker"}`},
		{name: "duplicate nested key", body: `{"title":"budget","metadata":{"code":"one","code":"two"}}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			var dst struct {
				Title    string         `json:"title"`
				Metadata map[string]any `json:"metadata"`
			}
			got := decodeBudgetJSON(rec, req, &dst)
			if got != tc.wantOK {
				t.Fatalf("decodeBudgetJSON()=%v, want %v", got, tc.wantOK)
			}
			if !tc.wantOK && rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d, want 400", rec.Code)
			}
			if tc.wantOK && dst.Title != "budget" {
				t.Fatalf("decoded title=%q", dst.Title)
			}
		})
	}
}
