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
var ErrObjectChangedDuringVerification = errors.New("R2 object size changed between HEAD and GET verification")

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


// HeadInspectAndScan performs an inexpensive server-side HEAD preflight before
// downloading an uploaded object. A known oversized or empty object is rejected
// before GET; unknown Content-Length is handled by the bounded GET path. The
// downloaded bytes are still inspected and scanned, and a known HEAD/GET size
// mismatch is rejected. HEAD metadata is only a resource preflight, never proof
// of content type, checksum, or malware status.
func HeadInspectAndScan(
	ctx context.Context,
	presigner *objectstorage.R2Presigner,
	client *http.Client,
	objectID string,
	headTTL time.Duration,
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
	if client == nil {
		return VerifiedObjectScan{}, errors.New("R2 HTTP client is required")
	}
	if maxBytes <= 0 {
		return VerifiedObjectScan{}, errors.New("a positive R2 object size limit is required")
	}
	if err := ctx.Err(); err != nil {
		return VerifiedObjectScan{}, fmt.Errorf("evidence verification context: %w", err)
	}

	metadata, err := presigner.HeadObject(ctx, client, objectID, headTTL)
	if err != nil {
		return VerifiedObjectScan{}, fmt.Errorf("preflight private evidence object: %w", err)
	}
	if metadata.ContentLength == 0 {
		return VerifiedObjectScan{}, objectstorage.ErrEmptyObject
	}
	if metadata.ContentLength > maxBytes {
		return VerifiedObjectScan{}, objectstorage.ErrObjectTooLarge
	}

	verified, err := FetchInspectAndScan(
		ctx, presigner, client, objectID, getTTL, maxBytes, allowedMediaTypes, scanner,
	)
	if err != nil {
		return VerifiedObjectScan{}, err
	}
	if metadata.ContentLength >= 0 && metadata.ContentLength != verified.Content.Size {
		return VerifiedObjectScan{}, ErrObjectChangedDuringVerification
	}
	return verified, nil
}
