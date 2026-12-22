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
	if len(got.SHA256) != 64 {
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


func TestInspectEvidenceContentEnforcesApprovedPDFPolicy(t *testing.T) {
	body := []byte("%PDF-1.7\\n1 0 obj\\n<< /Type /Catalog >>\\nendobj\\n%%EOF")
	got, err := InspectEvidenceContent(body)
	if err != nil {
		t.Fatal(err)
	}
	if got.MediaType != "application/pdf" || got.Size != int64(len(body)) || len(got.SHA256) != 64 {
		t.Fatalf("unexpected inspected evidence: %+v", got)
	}
}

func TestInspectEvidenceContentRejectsUnsupportedAndSpoofedContent(t *testing.T) {
	for name, body := range map[string][]byte{
		"html renamed as pdf": []byte("<html>not a PDF</html>"),
		"plain text":          []byte("just a note"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := InspectEvidenceContent(body); !errors.Is(err, ErrMediaTypeRejected) {
				t.Fatalf("error = %v, want ErrMediaTypeRejected", err)
			}
		})
	}
}

func TestInspectEvidenceContentRejectsMalformedPNG(t *testing.T) {
	// PNG signature is recognizable, but the payload is not a decodable image.
	body := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00}
	if _, err := InspectEvidenceContent(body); !errors.Is(err, ErrMediaTypeRejected) {
		t.Fatalf("error = %v, want malformed image rejection", err)
	}
}

func TestInspectEvidenceContentRejectsEmptyAndOversizedFiles(t *testing.T) {
	if _, err := InspectEvidenceContent(nil); !errors.Is(err, ErrEmptyObject) {
		t.Fatalf("empty error = %v, want ErrEmptyObject", err)
	}
	oversized := make([]byte, MaxEvidenceFileBytes+1)
	if _, err := InspectEvidenceContent(oversized); !errors.Is(err, ErrObjectTooLarge) {
		t.Fatalf("oversized error = %v, want ErrObjectTooLarge", err)
	}
}

func TestInspectEvidenceContentAcceptsExactlyFiveMillionBytesWhenContentIsValid(t *testing.T) {
	// A PDF's trailing whitespace is valid; keep the header and EOF marker.
	body := make([]byte, MaxEvidenceFileBytes)
	copy(body, []byte("%PDF-1.7\\n%%EOF"))
	for i := len("%PDF-1.7\\n%%EOF"); i < len(body); i++ {
		body[i] = ' '
	}
	if _, err := InspectEvidenceContent(body); err != nil {
		t.Fatalf("5,000,000-byte PDF should be within policy: %v", err)
	}
}
