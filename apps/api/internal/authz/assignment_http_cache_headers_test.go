package authz

import (
	"net/http/httptest"
	"testing"
)

func TestWriteAssignmentJSONDisablesCaching(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeAssignmentJSON(recorder, 200, map[string]string{"assignment_id": "example"})

	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := recorder.Header().Get("Pragma"); got != "no-cache" {
		t.Fatalf("Pragma = %q, want no-cache", got)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want application/json; charset=utf-8", got)
	}
	if got := recorder.Code; got != 200 {
		t.Fatalf("status = %d, want 200", got)
	}
}
