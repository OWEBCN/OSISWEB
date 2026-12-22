package evidencescan

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
)

// VerifiedObjectScan contains only facts derived from the bytes downloaded
// from private R2 storage. R2 Content-Type and ETag are deliberately not
// treated as proof of file type, integrity, or malware status.
type VerifiedObjectScan struct {
	Content objectstorage.InspectedContent
	Verdict Verdict
}

// FetchInspectAndScan downloads one opaque R2 object within the caller-approved
// byte limit, derives MIME type and SHA-256 from its bytes, and scans those
// exact bytes. It does not persist metadata or authorize access; callers must
// perform resource authorization before invoking it and must persist a
// terminal result only through a separately approved audited workflow.
func FetchInspectAndScan(
	ctx context.Context,
	presigner *objectstorage.R2Presigner,
	client *http.Client,
	objectID string,
	getTTL time.Duration,
	maxBytes int64,
	allowedMediaTypes []string,
	scanner Scanner,
) (VerifiedObjectScan, error) {
	if ctx == nil {
		return VerifiedObjectScan{}, ErrInvalidInput
	}
	if scanner == nil {
		return VerifiedObjectScan{}, ErrScannerUnavailable
	}
	if err := ctx.Err(); err != nil {
		return VerifiedObjectScan{}, fmt.Errorf("evidence verification context: %w", err)
	}

	object, err := presigner.GetObject(ctx, client, objectID, getTTL, maxBytes)
	if err != nil {
		return VerifiedObjectScan{}, fmt.Errorf("fetch private evidence object: %w", err)
	}
	if len(object.Body) == 0 {
		return VerifiedObjectScan{}, objectstorage.ErrEmptyObject
	}

	content, verdict, err := InspectAndScan(ctx, scanner, object.Body, allowedMediaTypes, maxBytes)
	if err != nil {
		return VerifiedObjectScan{}, fmt.Errorf("inspect and scan private evidence object: %w", err)
	}
	if verdict != VerdictClean && verdict != VerdictRejected {
		return VerifiedObjectScan{}, errors.New("evidence verification returned an invalid terminal verdict")
	}
	return VerifiedObjectScan{Content: content, Verdict: verdict}, nil
}
