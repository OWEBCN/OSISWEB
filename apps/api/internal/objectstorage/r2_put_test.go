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

type r2PutRoundTripFunc func(*http.Request) (*http.Response, error)

func (f r2PutRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPutObjectStreamsExactBoundedBytesToPrivateUUID(t *testing.T) {
	p := testPresigner(t)
	client := &http.Client{Transport: r2PutRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPut { t.Fatalf("method = %q, want PUT", r.Method) }
		if r.URL.Host != "0123456789abcdef0123456789abcdef.r2.cloudflarestorage.com" { t.Fatalf("unexpected host: %q", r.URL.Host) }
		if r.ContentLength != int64(len("evidence-bytes")) { t.Fatalf("ContentLength = %d", r.ContentLength) }
		body, err := io.ReadAll(r.Body)
		if err != nil { t.Fatal(err) }
		if string(body) != "evidence-bytes" { t.Fatalf("body = %q", body) }
		if r.URL.Query().Get("X-Amz-SignedHeaders") != "host" { t.Fatalf("unexpected signed headers: %q", r.URL.Query().Get("X-Amz-SignedHeaders")) }
		if r.Header.Get("If-None-Match") != "" { t.Fatalf("server-only retryable PUT unexpectedly sets conditional header: %q", r.Header.Get("If-None-Match")) }
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	if err := p.PutObject(context.Background(), client, "550e8400-e29b-41d4-a716-446655440000", time.Minute, []byte("evidence-bytes"), 32); err != nil {
		t.Fatal(err)
	}
}

func TestPutObjectRejectsEmptyOversizeAndInvalidKeyBeforeNetwork(t *testing.T) {
	p := testPresigner(t)
	client := &http.Client{Transport: r2PutRoundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("network must not be called for invalid input")
		return nil, nil
	})}
	for _, tc := range []struct { name, objectID string; body []byte; max int64; want error }{
		{"empty", "550e8400-e29b-41d4-a716-446655440000", nil, 8, ErrEmptyObject},
		{"oversize", "550e8400-e29b-41d4-a716-446655440000", []byte("123456789"), 8, ErrObjectTooLarge},
		{"invalid-key", "../bad", []byte("x"), 8, nil},
	} {
		err := p.PutObject(context.Background(), client, tc.objectID, time.Minute, tc.body, tc.max)
		if tc.want != nil && !errors.Is(err, tc.want) { t.Errorf("%s: error = %v, want %v", tc.name, err, tc.want) }
		if tc.want == nil && err == nil { t.Errorf("%s: expected invalid object key error", tc.name) }
	}
}

func TestPutObjectDoesNotFollowRedirect(t *testing.T) {
	p := testPresigner(t)
	calls := 0
	client := &http.Client{Transport: r2PutRoundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusTemporaryRedirect, Header: http.Header{"Location": []string{"https://attacker.invalid/collect"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	err := p.PutObject(context.Background(), client, "550e8400-e29b-41d4-a716-446655440000", time.Minute, []byte("x"), 8)
	if err == nil || calls != 1 { t.Fatalf("error = %v, calls = %d; want one failed non-followed redirect", err, calls) }
}

func TestPutObjectPassesCanceledContextToTransport(t *testing.T) {
	p := testPresigner(t)
	called := false
	client := &http.Client{Transport: r2PutRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		if err := r.Context().Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("expected canceled request context")
	})}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := p.PutObject(ctx, client, "550e8400-e29b-41d4-a716-446655440000", time.Minute, []byte("x"), 8)
	if !errors.Is(err, context.Canceled) { t.Fatalf("error = %v, want context.Canceled", err) }
	if !called { t.Fatal("transport did not receive the request context") }
}
