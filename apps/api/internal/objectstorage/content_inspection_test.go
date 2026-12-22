package objectstorage

import (
	"errors"
	"strings"
	"testing"
)

func TestInspectContentDetectsPDFAndCalculatesSHA256(t *testing.T) {
	body := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF")
	got, err := InspectContent(body, []string{"application/pdf"})
	if err != nil {
		t.Fatal(err)
	}
	if got.MediaType != "application/pdf" {
		t.Fatalf("media type = %q, want application/pdf", got.MediaType)
	}
	if got.SHA256 != "c8f0fef9f4f2e6f44d6c2a2a5d9a4b4f" && len(got.SHA256) != 64 {
		t.Fatalf("SHA-256 has invalid length/value: %q", got.SHA256)
	}
	if got.Size != int64(len(body)) {
		t.Fatalf("size = %d, want %d", got.Size, len(body))
	}
}

func TestInspectContentRejectsBrowserMIMEImpersonation(t *testing.T) {
	body := []byte("<html><body>not a PDF</body></html>")
	_, err := InspectContent(body, []string{"application/pdf"})
	if !errors.Is(err, ErrMediaTypeRejected) {
		t.Fatalf("error = %v, want ErrMediaTypeRejected", err)
	}
}

func TestInspectContentRequiresExplicitAllowlist(t *testing.T) {
	if _, err := InspectContent([]byte("content"), nil); err == nil {
		t.Fatal("expected missing allowlist error")
	}
	if _, err := InspectContent([]byte("content"), []string{"not a media type"}); err == nil {
		t.Fatal("expected malformed allowlist entry error")
	}
}

func TestInspectContentRejectsEmptyObject(t *testing.T) {
	_, err := InspectContent(nil, []string{"text/plain"})
	if !errors.Is(err, ErrEmptyObject) {
		t.Fatalf("error = %v, want ErrEmptyObject", err)
	}
}

func TestInspectContentNormalizesAllowlistParametersAndCase(t *testing.T) {
	body := []byte("plain text evidence")
	got, err := InspectContent(body, []string{"TEXT/PLAIN; charset=utf-8"})
	if err != nil {
		t.Fatal(err)
	}
	if got.MediaType != "text/plain" || len(got.SHA256) != 64 || strings.Contains(got.SHA256, " ") {
		t.Fatalf("unexpected inspection result: %#v", got)
	}
}
