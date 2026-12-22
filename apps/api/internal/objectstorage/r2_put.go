package objectstorage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// PutObject writes bounded bytes to one server-generated UUID key. The signed
// URL is used only by this server and must never be returned to a browser.
// The signed If-None-Match condition makes the object key write-once. If a
// prior PUT succeeded but its DB commit failed, callers must GET and compare
// the existing bounded bytes before treating a retry as idempotent success.
func (p *R2Presigner) PutObject(ctx context.Context, client *http.Client, objectID string, ttl time.Duration, body []byte, maxBytes int64) error {
	if client == nil {
		return errors.New("R2 HTTP client is required")
	}
	if maxBytes <= 0 || int64(len(body)) > maxBytes {
		return ErrObjectTooLarge
	}
	if len(body) == 0 {
		return ErrEmptyObject
	}
	signed, err := p.PresignUpload(objectID, ttl)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, signed.URL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create R2 PUT request: %w", err)
	}
	req.ContentLength = int64(len(body))
	req.Header.Set("Content-Type", "application/octet-stream")
	for name, value := range signed.RequiredHeaders {
		req.Header.Set(name, value)
	}

	safeClient := *client
	safeClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}
	resp, err := safeClient.Do(req)
	if err != nil {
		return fmt.Errorf("write R2 object: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("R2 PUT returned HTTP %d", resp.StatusCode)
	}
	return nil
}
