package objectstorage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

var ErrObjectNotFound = errors.New("R2 object not found")

// ObjectMetadata contains untrusted metadata reported by the object store.
// It must not be treated as content validation; callers still need to read
// the object bytes, calculate a digest, inspect the content, and scan it.
type ObjectMetadata struct {
	ContentLength int64
	ContentType   string
	ETag          string
}

// HeadObject issues a short-lived, signed HEAD request for one server-generated
// object UUID. Redirects are deliberately not followed because the URL is a
// bearer credential and must not be forwarded to another host.
func (p *R2Presigner) HeadObject(ctx context.Context, client *http.Client, objectID string, ttl time.Duration) (ObjectMetadata, error) {
	if client == nil {
		return ObjectMetadata{}, errors.New("R2 HTTP client is required")
	}
	signed, err := p.PresignHead(objectID, ttl)
	if err != nil {
		return ObjectMetadata{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, signed.URL, nil)
	if err != nil {
		return ObjectMetadata{}, fmt.Errorf("create R2 HEAD request: %w", err)
	}

	safeClient := *client
	safeClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}
	resp, err := safeClient.Do(req)
	if err != nil {
		return ObjectMetadata{}, fmt.Errorf("request R2 object metadata: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ObjectMetadata{}, ErrObjectNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ObjectMetadata{}, fmt.Errorf("R2 HEAD returned HTTP %d", resp.StatusCode)
	}
	return ObjectMetadata{
		ContentLength: resp.ContentLength,
		ContentType:   strings.TrimSpace(resp.Header.Get("Content-Type")),
		ETag:          strings.TrimSpace(resp.Header.Get("ETag")),
	}, nil
}
