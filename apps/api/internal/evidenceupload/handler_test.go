package evidenceupload

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidFileNameRejectsPathAndControlCharacters(t *testing.T) {
	valid := []string{"nota.jpg", "bukti transfer.pdf", "foto.png", "bukti", "nota-keuangan_日本語.pdf"}
	for _, value := range valid {
		if !validFileName(value) { t.Errorf("validFileName(%q) = false", value) }
	}
	invalid := []string{"", ".", "..", "../nota.pdf", "folder/nota.pdf", "folder\\nota.pdf", "bad\nname.pdf", strings.Repeat("a", 256)}
	for _, value := range invalid {
		if validFileName(value) { t.Errorf("validFileName(%q) = true, want false", value) }
	}
}

func TestDecodeJSONRejectsUnknownAndTrailingFields(t *testing.T) {
	for _, body := range []string{
		`{"label":"nota","unexpected":true}`,
		`{"label":"nota"} {"label":"another"}`,
		`{"label":`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		rec := httptest.NewRecorder()
		var input createEvidenceRequest
		if decodeJSON(rec, req, &input) { t.Errorf("decodeJSON accepted %q", body) }
		if rec.Code != http.StatusBadRequest { t.Errorf("status = %d for %q", rec.Code, body) }
	}
}

func TestDecodeJSONAcceptsSingleKnownObject(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"label":"nota kas"}`))
	rec := httptest.NewRecorder()
	var input createEvidenceRequest
	if !decodeJSON(rec, req, &input) { t.Fatalf("decodeJSON rejected valid request: %d", rec.Code) }
	if input.Label != "nota kas" { t.Fatalf("label = %q", input.Label) }
}
