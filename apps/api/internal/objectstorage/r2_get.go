package objectstorage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

var ErrObjectTooLarge = errors.New("R2 object exceeds the configured size limit")

// ObjectContent contains bytes fetched from the private object store and
// response metadata. Callers must still inspect the bytes, calculate a
// cryptographic digest, and scan the content before accepting evidence.
type ObjectContent struct {
	Body        []byte
	ContentType string
	ETag        string
}

// GetObject fetches one server-generated object UUID through a short-lived
// signed GET. maxBytes is mandatory and supplied by the caller's approved
// policy; the function never chooses an implicit upload-size limit.
// Redirects are not followed because the signed URL is a bearer credential.
func (p *R2Presigner) GetObject(ctx context.Context, client *http.Client, objectID string, ttl time.Duration, maxBytes int64) (ObjectContent, error) {
	if client == nil {
		return ObjectContent{}, errors.New("R2 HTTP client is required")
	}
	if maxBytes <= 0 || maxBytes == math.MaxInt64 {
		return ObjectContent{}, errors.New("a positive R2 object size limit below MaxInt64 is required")
	}
	signed, err := p.PresignDownload(objectID, ttl)
	if err != nil {
		return ObjectContent{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, signed.URL, nil)
	if err != nil {
		return ObjectContent{}, fmt.Errorf("create R2 GET request: %w", err)
	}

	safeClient := *client
	safeClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}
	resp, err := safeClient.Do(req)
	if err != nil {
		return ObjectContent{}, fmt.Errorf("request R2 object content: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ObjectContent{}, ErrObjectNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ObjectContent{}, fmt.Errorf("R2 GET returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return ObjectContent{}, ErrObjectTooLarge
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return ObjectContent{}, fmt.Errorf("read R2 object content: %w", err)
	}
	if int64(len(body)) > maxBytes {
		return ObjectContent{}, ErrObjectTooLarge
	}
	return ObjectContent{
		Body:        body,
		ContentType: strings.TrimSpace(resp.Header.Get("Content-Type")),
		ETag:        strings.TrimSpace(resp.Header.Get("ETag")),
	}, nil
}
