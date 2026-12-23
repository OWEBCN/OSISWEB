package evidenceupload

import (
	"net/http/httptest"
	"testing"
)

func TestWriteJSONDisablesCaching(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeJSON(recorder, 200, map[string]string{"status": "ok"})

	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want application/json; charset=utf-8", got)
	}
	if got := recorder.Code; got != 200 {
		t.Fatalf("status = %d, want 200", got)
	}
}

func TestWriteErrorDisablesCaching(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeError(recorder, 404)

	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := recorder.Code; got != 404 {
		t.Fatalf("status = %d, want 404", got)
	}
}
