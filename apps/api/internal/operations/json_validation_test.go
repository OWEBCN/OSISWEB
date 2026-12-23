package operations

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeCommitteeJSONRejectsDuplicateKeys(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "duplicate top-level key", body: `{"title":"safe","title":"unsafe"}`},
		{name: "case-insensitive top-level key", body: `{"title":"safe","TITLE":"unsafe"}`},
		{name: "duplicate nested key", body: `{"title":"safe","metadata":{"mode":"safe","mode":"unsafe"}}`},
		{name: "case-insensitive nested key", body: `{"title":"safe","metadata":{"mode":"safe","MODE":"unsafe"}}`},
		{name: "Unicode simple-fold nested key", body: `{"title":"safe","metadata":{"Key":"safe","key":"unsafe"}}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))
			response := httptest.NewRecorder()
			var target struct {
				Title string `json:"title"`
				Metadata map[string]string `json:"metadata"`
			}
			if decodeCommitteeJSON(response, request, &target) {
				t.Fatal("duplicate JSON keys must be rejected")
			}
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status=%d, want 400", response.Code)
			}
		})
	}
}

func TestDecodeCommitteeJSONAcceptsUniqueKeys(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"title":"safe","metadata":{"mode":"review"}}`))
	response := httptest.NewRecorder()
	var target struct {
		Title string `json:"title"`
		Metadata map[string]string `json:"metadata"`
	}
	if !decodeCommitteeJSON(response, request, &target) {
		t.Fatalf("valid JSON rejected: %s", response.Body.String())
	}
	if target.Title != "safe" || target.Metadata["mode"] != "review" {
		t.Fatalf("unexpected decoded value: %#v", target)
	}
}
