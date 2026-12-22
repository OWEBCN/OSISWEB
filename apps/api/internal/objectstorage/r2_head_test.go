package objectstorage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHeadObjectReturnsMetadataFromR2(t *testing.T) {
	p, err := NewR2Presigner(R2Config{
		AccountID: "0123456789abcdef0123456789abcdef",
		Bucket: "oweb-private",
		AccessKeyID: "access",
		SecretAccessKey: "secret",
	})
	if err != nil { t.Fatal(err) }
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodHead { t.Fatalf("method = %s, want HEAD", r.Method) }
		if r.URL.Scheme != "https" || !strings.Contains(r.URL.RawQuery, "X-Amz-Signature=") {
			t.Fatalf("request URL is not a signed HTTPS URL")
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header: http.Header{"Content-Type": []string{"application/pdf"}, "Etag": []string{"\"opaque-etag\""}},
			ContentLength: 123,
			Body: io.NopCloser(strings.NewReader("")),
			Request: r,
		}, nil
	})}
	got, err := p.HeadObject(context.Background(), client, "00010203-0405-4607-8809-0a0b0c0d0e0f", time.Minute)
	if err != nil { t.Fatal(err) }
	if got.ContentLength != 123 || got.ContentType != "application/pdf" || got.ETag != "\"opaque-etag\"" {
		t.Fatalf("metadata = %#v", got)
	}
}

func TestHeadObjectMapsNotFoundWithoutLeakingSignedURL(t *testing.T) {
	p, err := NewR2Presigner(R2Config{AccountID:"0123456789abcdef0123456789abcdef", Bucket:"oweb-private", AccessKeyID:"access", SecretAccessKey:"secret"})
	if err != nil { t.Fatal(err) }
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode:http.StatusNotFound, Header:make(http.Header), Body:io.NopCloser(strings.NewReader("")), Request:r}, nil
	})}
	_, err = p.HeadObject(context.Background(), client, "00010203-0405-4607-8809-0a0b0c0d0e0f", time.Minute)
	if !errors.Is(err, ErrObjectNotFound) { t.Fatalf("error = %v, want ErrObjectNotFound", err) }
	if strings.Contains(err.Error(), "X-Amz-Signature") { t.Fatal("error leaked signed URL") }
}

func TestHeadObjectDoesNotFollowRedirects(t *testing.T) {
	p, err := NewR2Presigner(R2Config{AccountID:"0123456789abcdef0123456789abcdef", Bucket:"oweb-private", AccessKeyID:"access", SecretAccessKey:"secret"})
	if err != nil { t.Fatal(err) }
	calls := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode:http.StatusFound, Header:http.Header{"Location":[]string{"https://attacker.invalid/collect"}}, Body:io.NopCloser(strings.NewReader("")), Request:r}, nil
	})}
	_, err = p.HeadObject(context.Background(), client, "00010203-0405-4607-8809-0a0b0c0d0e0f", time.Minute)
	if err == nil || !strings.Contains(err.Error(), "HTTP 302") { t.Fatalf("error = %v, want HTTP 302", err) }
	if calls != 1 { t.Fatalf("transport calls = %d, want 1", calls) }
}

func TestHeadObjectRequiresHTTPClient(t *testing.T) {
	p, err := NewR2Presigner(R2Config{AccountID:"0123456789abcdef0123456789abcdef", Bucket:"oweb-private", AccessKeyID:"access", SecretAccessKey:"secret"})
	if err != nil { t.Fatal(err) }
	if _, err := p.HeadObject(context.Background(), nil, "00010203-0405-4607-8809-0a0b0c0d0e0f", time.Minute); err == nil {
		t.Fatal("expected missing HTTP client error")
	}
}
