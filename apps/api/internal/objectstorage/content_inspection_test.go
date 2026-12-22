package objectstorage

import (
	"errors"
	"fmt"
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
	body := minimalValidPDF()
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
	// PDF trailing whitespace is valid; retain the valid cross-reference section.
	body := minimalValidPDF()
	body = append(body, bytesRepeat(' ', int(MaxEvidenceFileBytes)-len(body))...)
	if _, err := InspectEvidenceContent(body); err != nil {
		t.Fatalf("5,000,000-byte PDF should be within policy: %v", err)
	}
}

func TestInspectEvidenceContentRejectsMalformedPDFStructure(t *testing.T) {
	valid := minimalValidPDF()
	cases := map[string][]byte{
		"missing EOF": []byte(strings.Replace(string(valid), "%%EOF", "", 1)),
		"missing startxref": []byte(strings.Replace(string(valid), "startxref", "startref", 1)),
		"wrong xref offset": []byte(strings.Replace(string(valid), fmt.Sprintf("startxref\\n%d", strings.Index(string(valid), "xref")), "startxref\\n1", 1)),
		"missing trailer root": []byte(strings.Replace(string(valid), "/Root 1 0 R", "/Info 1 0 R", 1)),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := InspectEvidenceContent(body); !errors.Is(err, ErrMediaTypeRejected) {
				t.Fatalf("error = %v, want ErrMediaTypeRejected", err)
			}
		})
	}
}

func minimalValidPDF() []byte {
	var b strings.Builder
	b.WriteString("%PDF-1.7\\n")
	objectOffset := b.Len()
	b.WriteString("1 0 obj\\n<< /Type /Catalog >>\\nendobj\\n")
	xrefOffset := b.Len()
	b.WriteString("xref\\n0 2\\n0000000000 65535 f \\n")
	fmt.Fprintf(&b, "%010d 00000 n \\n", objectOffset)
	b.WriteString("trailer\\n<< /Size 2 /Root 1 0 R >>\\nstartxref\\n")
	fmt.Fprintf(&b, "%d\\n%%%%EOF\\n", xrefOffset)
	return []byte(b.String())
}

func bytesRepeat(value byte, count int) []byte {
	out := make([]byte, count)
	for i := range out {
		out[i] = value
	}
	return out
}
