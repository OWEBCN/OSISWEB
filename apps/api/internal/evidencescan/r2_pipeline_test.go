package evidencescan

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
)

type r2PipelineRoundTripper func(*http.Request) (*http.Response, error)

func (f r2PipelineRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func pipelinePresigner(t *testing.T) *objectstorage.R2Presigner {
	t.Helper()
	p, err := objectstorage.NewR2Presigner(objectstorage.R2Config{
		AccountID: "0123456789abcdef0123456789abcdef",
		Bucket: "oweb-private-evidence",
		AccessKeyID: "test-access-key",
		SecretAccessKey: "test-secret-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFetchInspectAndScanUsesR2BytesNotObjectHeaders(t *testing.T) {
	content := []byte("%PDF-1.7\nOWEB evidence")
	scanner := &readingScanner{verdict: VerdictClean}
	client := &http.Client{Transport: r2PipelineRoundTripper(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %q, want GET", r.Method)
		}
		header := make(http.Header)
		header.Set("Content-Type", "text/html")
		header.Set("ETag", "untrusted-etag")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header: header,
			Body: io.NopCloser(strings.NewReader(string(content))),
			ContentLength: int64(len(content)),
		}, nil
	})}

	got, err := FetchInspectAndScan(
		context.Background(), pipelinePresigner(t), client,
		"550e8400-e29b-41d4-a716-446655440000", time.Minute, 1024,
		[]string{"application/pdf"}, scanner,
	)
	if err != nil {
		t.Fatal(err)
	}
	if got.Verdict != VerdictClean || got.Content.MediaType != "application/pdf" {
		t.Fatalf("unexpected verification result: %+v", got)
	}
	if got.Content.Size != int64(len(content)) || len(got.Content.SHA256) != 64 {
		t.Fatalf("unexpected inspected metadata: %+v", got.Content)
	}
	if scanner.read != len(content) {
		t.Fatalf("scanner read %d bytes, want %d", scanner.read, len(content))
	}
}

func TestFetchInspectAndScanDoesNotScanOversizedObject(t *testing.T) {
	scanner := &readingScanner{verdict: VerdictClean}
	client := &http.Client{Transport: r2PipelineRoundTripper(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader("123456789")), ContentLength: 9,
		}, nil
	})}
	_, err := FetchInspectAndScan(
		context.Background(), pipelinePresigner(t), client,
		"550e8400-e29b-41d4-a716-446655440000", time.Minute, 8,
		[]string{"text/plain"}, scanner,
	)
	if !errors.Is(err, objectstorage.ErrObjectTooLarge) {
		t.Fatalf("error = %v, want ErrObjectTooLarge", err)
	}
	if scanner.read != 0 {
		t.Fatalf("scanner read %d bytes; oversized object must not be scanned", scanner.read)
	}
}

func TestFetchInspectAndScanRejectsMissingScannerBeforeNetwork(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: r2PipelineRoundTripper(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("unexpected network call")
	})}
	_, err := FetchInspectAndScan(
		context.Background(), pipelinePresigner(t), client,
		"550e8400-e29b-41d4-a716-446655440000", time.Minute, 1024,
		[]string{"application/pdf"}, nil,
	)
	if !errors.Is(err, ErrScannerUnavailable) || calls != 0 {
		t.Fatalf("error = %v, network calls = %d; want unavailable scanner and no network", err, calls)
	}
}

func TestFetchInspectAndScanFailsClosedOnRejectedContent(t *testing.T) {
	content := []byte("%PDF-1.7\nOWEB evidence")
	scanner := &readingScanner{verdict: VerdictRejected}
	client := &http.Client{Transport: r2PipelineRoundTripper(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(string(content))), ContentLength: int64(len(content)),
		}, nil
	})}
	got, err := FetchInspectAndScan(
		context.Background(), pipelinePresigner(t), client,
		"550e8400-e29b-41d4-a716-446655440000", time.Minute, 1024,
		[]string{"application/pdf"}, scanner,
	)
	if err != nil {
		t.Fatal(err)
	}
	if got.Verdict != VerdictRejected {
		t.Fatalf("verdict = %q, want rejected", got.Verdict)
	}
}

func TestFetchInspectAndScanRejectsDisallowedDetectedType(t *testing.T) {
	content := []byte("<html>not a PDF</html>")
	scanner := &readingScanner{verdict: VerdictClean}
	client := &http.Client{Transport: r2PipelineRoundTripper(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(string(content))), ContentLength: int64(len(content)),
		}, nil
	})}
	_, err := FetchInspectAndScan(
		context.Background(), pipelinePresigner(t), client,
		"550e8400-e29b-41d4-a716-446655440000", time.Minute, 1024,
		[]string{"application/pdf"}, scanner,
	)
	if !errors.Is(err, objectstorage.ErrMediaTypeRejected) {
		t.Fatalf("error = %v, want ErrMediaTypeRejected", err)
	}
	if scanner.read != 0 {
		t.Fatal("scanner must not run when detected media type is rejected")
	}
}
