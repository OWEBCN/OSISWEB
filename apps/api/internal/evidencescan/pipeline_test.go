package evidencescan

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
)

type readingScanner struct {
	verdict Verdict
	err error
	read int
}

func (s *readingScanner) Scan(_ context.Context, content io.Reader) (Verdict, error) {
	data, err := io.ReadAll(content)
	if err != nil {
		return "", err
	}
	s.read = len(data)
	return s.verdict, s.err
}

func TestInspectAndScanUsesSameBytesForInspectionAndScanner(t *testing.T) {
	content := []byte("%PDF-1.7\nOWEB evidence")
	scanner := &readingScanner{verdict: VerdictClean}
	inspected, verdict, err := InspectAndScan(context.Background(), scanner, content, []string{"application/pdf"}, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictClean {
		t.Fatalf("verdict = %q, want clean", verdict)
	}
	if inspected.MediaType != "application/pdf" || inspected.Size != int64(len(content)) || len(inspected.SHA256) != 64 {
		t.Fatalf("unexpected inspection result: %+v", inspected)
	}
	if scanner.read != len(content) {
		t.Fatalf("scanner read %d bytes, want %d", scanner.read, len(content))
	}
}

func TestInspectAndScanRejectsOversizeBeforeCallingScanner(t *testing.T) {
	scanner := &readingScanner{verdict: VerdictClean}
	_, verdict, err := InspectAndScan(context.Background(), scanner, []byte("%PDF-1.7"), []string{"application/pdf"}, 4)
	if !errors.Is(err, ErrContentTooLarge) || verdict == VerdictClean {
		t.Fatalf("result = (%q, %v), want size error and no clean verdict", verdict, err)
	}
	if scanner.read != 0 {
		t.Fatalf("scanner read %d bytes; oversized content must not be scanned", scanner.read)
	}
}

func TestInspectAndScanDoesNotScanRejectedMediaType(t *testing.T) {
	scanner := &readingScanner{verdict: VerdictClean}
	_, verdict, err := InspectAndScan(context.Background(), scanner, []byte("<html>not a pdf</html>"), []string{"application/pdf"}, 1024)
	if !errors.Is(err, objectstorage.ErrMediaTypeRejected) || verdict == VerdictClean {
		t.Fatalf("result = (%q, %v), want media rejection and no clean verdict", verdict, err)
	}
	if scanner.read != 0 {
		t.Fatal("scanner must not run after content inspection fails")
	}
}

func TestInspectAndScanFailsClosedForScannerErrorsAndRejection(t *testing.T) {
	content := []byte("%PDF-1.7\nOWEB evidence")
	scanErr := errors.New("scanner unavailable")
	for _, tc := range []struct {
		name string
		scanner Scanner
		want Verdict
		wantErr error
	}{
		{name: "unavailable", scanner: nil, wantErr: ErrScannerUnavailable},
		{name: "error", scanner: testScanner{err: scanErr}, wantErr: scanErr},
		{name: "rejected", scanner: testScanner{verdict: VerdictRejected}, want: VerdictRejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inspected, verdict, err := InspectAndScan(context.Background(), tc.scanner, content, []string{"application/pdf"}, 1024)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) || verdict == VerdictClean {
					t.Fatalf("result = (%+v, %q, %v), want error %v and no clean", inspected, verdict, err, tc.wantErr)
				}
				return
			}
			if err != nil || verdict != tc.want {
				t.Fatalf("result = (%q, %v), want (%q, nil)", verdict, err, tc.want)
			}
		})
	}
}

func TestInspectAndScanRequiresExplicitLimit(t *testing.T) {
	for _, limit := range []int64{0, -1} {
		if _, verdict, err := InspectAndScan(context.Background(), testScanner{verdict: VerdictClean}, []byte("%PDF-1.7"), []string{"application/pdf"}, limit); err == nil || verdict == VerdictClean {
			t.Fatalf("limit %d result = (%q, %v), want error and no clean verdict", limit, verdict, err)
		}
	}
}

func TestInspectAndScanHonorsScannerInput(t *testing.T) {
	// The scanner must receive bytes, not browser-provided metadata.
	scanner := &readingScanner{verdict: VerdictClean}
	content := []byte("%PDF-1.7\n" + strings.Repeat("x", 20))
	if _, _, err := InspectAndScan(context.Background(), scanner, content, []string{"application/pdf"}, 1024); err != nil {
		t.Fatal(err)
	}
	if scanner.read != len(content) {
		t.Fatalf("scanner read %d bytes, want %d", scanner.read, len(content))
	}
}
