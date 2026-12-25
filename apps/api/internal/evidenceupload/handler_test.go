package evidenceupload

import (
	"net/http"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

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


func TestDownloadEvidenceRequiresResolvedAuthorizedPeriodScope(t *testing.T) {
	presigner, err := objectstorage.NewR2Presigner(objectstorage.R2Config{
		AccountID:       "0123456789abcdef0123456789abcdef",
		Bucket:          "oweb-private-evidence",
		AccessKeyID:     "test-access-key",
		SecretAccessKey: "test-secret-key",
	})
	if err != nil {
		t.Fatalf("create test presigner: %v", err)
	}

	handler := &Handler{presigner: presigner}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/operations/periods/00000000-0000-4000-8000-000000000001/fund-requests/00000000-0000-4000-8000-000000000002/evidence/00000000-0000-4000-8000-000000000003/versions/00000000-0000-4000-8000-000000000004/download", nil)
	request.SetPathValue("periodID", "00000000-0000-4000-8000-000000000001")
	request.SetPathValue("requestID", "00000000-0000-4000-8000-000000000002")
	request.SetPathValue("evidenceID", "00000000-0000-4000-8000-000000000003")
	request.SetPathValue("versionID", "00000000-0000-4000-8000-000000000004")
	recorder := httptest.NewRecorder()

	// No authz middleware has attached the DB-resolved period scope. The handler
	// must deny before touching its nil DB dependency or issuing a signed URL.
	handler.downloadEvidence(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if strings.Contains(recorder.Body.String(), "download_url") || strings.Contains(recorder.Body.String(), "X-Amz-Signature") {
		t.Fatalf("unauthorized response exposed a download capability: %s", recorder.Body.String())
	}
}


func TestDecodeJSONRejectsDuplicateKeys(t *testing.T) {
	bodies := []string{
		`{"label":"first","label":"second"}`,
		`{"label":"first","LABEL":"second"}`,
		`{"label":"evidence","metadata":{"mode":"safe","mode":"unsafe"}}`,
		`{"label":"evidence","metadata":{"mode":"safe","MODE":"unsafe"}}`,
		`{"label":"evidence","metadata":{"Key":"safe","key":"unsafe"}}`,
	}
	for _, body := range bodies {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		rec := httptest.NewRecorder()
		var input struct {
			Label string `json:"label"`
			Metadata map[string]string `json:"metadata"`
		}
		if decodeJSON(rec, req, &input) {
			t.Errorf("decodeJSON accepted duplicate-key payload %q", body)
		}
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d for duplicate-key payload %q, want 400", rec.Code, body)
		}
	}
}

func TestWriteEvidencePeriodLockErrorMapsSerializationConflict(t *testing.T) {
	rec := httptest.NewRecorder()
	writeEvidencePeriodLockError(rec, &pgconn.PgError{Code: "40001"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
}

func TestWriteEvidencePeriodLockErrorKeepsUnexpectedDatabaseErrorsUnavailable(t *testing.T) {
	rec := httptest.NewRecorder()
	writeEvidencePeriodLockError(rec, errors.New("database unavailable"))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}


func TestWriteEvidencePeriodLockErrorMapsWrappedLifecycleConflicts(t *testing.T) {
	tests := []struct {
		name string
		err error
		wantStatus int
	}{
		{name: "wrapped archived period", err: errors.Join(errEvidencePeriodArchived, errors.New("lock upload session period")), wantStatus: http.StatusConflict},
		{name: "wrapped serialization conflict", err: errors.Join(&pgconn.PgError{Code: "40001"}, errors.New("commit serializable transaction")), wantStatus: http.StatusConflict},
		{name: "wrapped database failure", err: errors.Join(errors.New("database unavailable"), errors.New("commit upload session")), wantStatus: http.StatusServiceUnavailable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			writeEvidencePeriodLockError(recorder, test.err)
			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d (error: %v)", recorder.Code, test.wantStatus, test.err)
			}
		})
	}
}
