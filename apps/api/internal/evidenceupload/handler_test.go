package evidenceupload

import (
	"net/http"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
)

func TestValidFileNameRejectsPathAndControlCharacters(t *testing.T) {
	valid := []string{"nota.jpg", "bukti transfer.pdf", "foto.png", "bukti"}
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

func TestReadEvidenceUploadBodyAcceptsExactFiveMegabytes(t *testing.T) {
	body := strings.Repeat("a", int(objectstorage.MaxEvidenceFileBytes))
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
	rec := httptest.NewRecorder()
	got, err := readEvidenceUploadBody(rec, req)
	if err != nil { t.Fatal(err) }
	if int64(len(got)) != objectstorage.MaxEvidenceFileBytes {
		t.Fatalf("body length = %d, want %d", len(got), objectstorage.MaxEvidenceFileBytes)
	}
}

func TestReadEvidenceUploadBodyAcceptsExactFiveMegabytesWithoutContentLength(t *testing.T) {
	body := strings.Repeat("b", int(objectstorage.MaxEvidenceFileBytes))
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
	req.ContentLength = -1
	rec := httptest.NewRecorder()
	got, err := readEvidenceUploadBody(rec, req)
	if err != nil { t.Fatal(err) }
	if int64(len(got)) != objectstorage.MaxEvidenceFileBytes {
		t.Fatalf("body length = %d, want %d", len(got), objectstorage.MaxEvidenceFileBytes)
	}
}

func TestReadEvidenceUploadBodyRejectsFiveMegabytesPlusOne(t *testing.T) {
	body := strings.Repeat("a", int(objectstorage.MaxEvidenceFileBytes+1))
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
	req.ContentLength = -1 // Exercise a streamed/chunked body without a trusted length.
	rec := httptest.NewRecorder()
	_, err := readEvidenceUploadBody(rec, req)
	if !errors.Is(err, errEvidenceUploadTooLarge) {
		t.Fatalf("error = %v, want hard size-limit rejection", err)
	}
}

func TestReadEvidenceUploadBodyRejectsDeclaredOversizeBeforeReading(t *testing.T) {
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader("small"))
	req.ContentLength = objectstorage.MaxEvidenceFileBytes + 1
	rec := httptest.NewRecorder()
	_, err := readEvidenceUploadBody(rec, req)
	if !errors.Is(err, errEvidenceUploadTooLarge) {
		t.Fatalf("error = %v, want declared oversize rejection", err)
	}
}

func TestReadEvidenceUploadBodyRejectsEmpty(t *testing.T) {
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(""))
	rec := httptest.NewRecorder()
	_, err := readEvidenceUploadBody(rec, req)
	if !errors.Is(err, errEvidenceUploadEmpty) {
		t.Fatalf("error = %v, want empty-body rejection", err)
	}
}


func TestWriteEvidencePeriodLockErrorMapsLifecycleOutcomes(t *testing.T) {
	tests := []struct {
		name string
		err error
		wantStatus int
	}{
		{name: "missing period", err: errEvidencePeriodNotFound, wantStatus: http.StatusNotFound},
		{name: "archived period", err: errEvidencePeriodArchived, wantStatus: http.StatusConflict},
		{name: "database failure", err: errors.New("database unavailable"), wantStatus: http.StatusServiceUnavailable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			writeEvidencePeriodLockError(recorder, test.err)
			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, test.wantStatus)
			}
			if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}
