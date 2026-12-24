package evidenceupload

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
)

// putEvidenceObjectWriteOnce accepts a retry only when a bounded private GET
// proves that the existing write-once object is byte-for-byte identical.
func putEvidenceObjectWriteOnce(ctx context.Context, presigner *objectstorage.R2Presigner, client *http.Client, objectID string, body []byte) error {
	if presigner == nil {
		return errors.New("evidence object presigner is required")
	}
	if client == nil {
		return errors.New("evidence object HTTP client is required")
	}
	if len(body) == 0 {
		return objectstorage.ErrEmptyObject
	}
	if int64(len(body)) > objectstorage.MaxEvidenceFileBytes {
		return objectstorage.ErrObjectTooLarge
	}

	putErr := presigner.PutObject(ctx, client, objectID, time.Minute, body, objectstorage.MaxEvidenceFileBytes)
	if putErr == nil {
		return nil
	}

	existing, getErr := presigner.GetObject(ctx, client, objectID, time.Minute, objectstorage.MaxEvidenceFileBytes)
	if getErr == nil && bytes.Equal(existing.Body, body) {
		return nil
	}
	return putErr
}
