package operations

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestWriteOperationsJSONDisablesCaching(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeOperationsJSON(recorder, 200, map[string]string{"status": "ok"})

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
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("response body is not valid JSON: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("response body = %#v, want status=ok", body)
	}
}

func TestWriteOperationsErrorDisablesCaching(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeOperationsError(recorder, 503)

	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := recorder.Header().Get("Pragma"); got != "no-cache" {
		t.Fatalf("Pragma = %q, want no-cache", got)
	}
	if got := recorder.Code; got != 503 {
		t.Fatalf("status = %d, want 503", got)
	}
}
