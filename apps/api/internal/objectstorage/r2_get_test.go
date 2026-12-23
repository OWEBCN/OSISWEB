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

type r2GetRoundTripFunc func(*http.Request) (*http.Response, error)

func (f r2GetRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestGetObjectReadsWithinExplicitLimit(t *testing.T) {
	p := testPresigner(t)
	client := &http.Client{Transport: r2GetRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %q, want GET", r.Method)
		}
		if r.URL.Host != "0123456789abcdef0123456789abcdef.r2.cloudflarestorage.com" {
			t.Fatalf("unexpected R2 host: %q", r.URL.Host)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header: func() http.Header {
				header := make(http.Header)
				header.Set("Content-Type", " application/pdf ")
				header.Set("ETag", "\"etag-value\"")
				return header
			}(),
			Body:          io.NopCloser(strings.NewReader("pdf-bytes")),
			ContentLength: int64(len("pdf-bytes")),
		}, nil
	})}

	got, err := p.GetObject(context.Background(), client, "550e8400-e29b-41d4-a716-446655440000", time.Minute, 32)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Body) != "pdf-bytes" || got.ContentType != "application/pdf" || got.ETag != "\"etag-value\"" {
		t.Fatalf("unexpected object content: %#v", got)
	}
}

func TestGetObjectRejectsDeclaredOversizeBeforeRead(t *testing.T) {
	p := testPresigner(t)
	client := &http.Client{Transport: r2GetRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("too large")), ContentLength: 9}, nil
	})}
	_, err := p.GetObject(context.Background(), client, "550e8400-e29b-41d4-a716-446655440000", time.Minute, 8)
	if !errors.Is(err, ErrObjectTooLarge) {
		t.Fatalf("error = %v, want ErrObjectTooLarge", err)
	}
}

func TestGetObjectRejectsStreamingOversize(t *testing.T) {
	p := testPresigner(t)
	client := &http.Client{Transport: r2GetRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("123456789")), ContentLength: -1}, nil
	})}
	_, err := p.GetObject(context.Background(), client, "550e8400-e29b-41d4-a716-446655440000", time.Minute, 8)
	if !errors.Is(err, ErrObjectTooLarge) {
		t.Fatalf("error = %v, want ErrObjectTooLarge", err)
	}
}

func TestGetObjectMapsNotFound(t *testing.T) {
	p := testPresigner(t)
	client := &http.Client{Transport: r2GetRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusNotFound, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	_, err := p.GetObject(context.Background(), client, "550e8400-e29b-41d4-a716-446655440000", time.Minute, 8)
	if !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("error = %v, want ErrObjectNotFound", err)
	}
}

func TestGetObjectDoesNotFollowRedirect(t *testing.T) {
	p := testPresigner(t)
	calls := 0
	client := &http.Client{Transport: r2GetRoundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"https://attacker.invalid/collect"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	_, err := p.GetObject(context.Background(), client, "550e8400-e29b-41d4-a716-446655440000", time.Minute, 8)
	if err == nil || calls != 1 {
		t.Fatalf("error = %v, transport calls = %d; want one non-followed redirect", err, calls)
	}
}

func TestGetObjectRequiresClientAndExplicitLimit(t *testing.T) {
	p := testPresigner(t)
	objectID := "550e8400-e29b-41d4-a716-446655440000"
	if _, err := p.GetObject(context.Background(), nil, objectID, time.Minute, 8); err == nil {
		t.Fatal("expected nil client error")
	}
	client := &http.Client{Transport: r2GetRoundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("transport must not be called for invalid limit")
		return nil, nil
	})}
	if _, err := p.GetObject(context.Background(), client, objectID, time.Minute, 0); err == nil {
		t.Fatal("expected explicit size limit error")
	}
}
