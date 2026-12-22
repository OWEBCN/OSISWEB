package evidencescan

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
)

// FetchInspectApprovedEvidenceAndScan applies the approved OWEB evidence
// policy to bytes fetched from private R2, then scans those exact bytes.
// Callers must authorize the evidence operation before invoking this function.
func FetchInspectApprovedEvidenceAndScan(
	ctx context.Context,
	presigner *objectstorage.R2Presigner,
	client *http.Client,
	objectID string,
	getTTL time.Duration,
	scanner Scanner,
) (VerifiedObjectScan, error) {
	if ctx == nil {
		return VerifiedObjectScan{}, ErrInvalidInput
	}
	if presigner == nil || client == nil {
		return VerifiedObjectScan{}, errors.New("R2 presigner and HTTP client are required")
	}
	if scanner == nil {
		return VerifiedObjectScan{}, ErrScannerUnavailable
	}
	object, err := presigner.GetObject(ctx, client, objectID, getTTL, objectstorage.MaxEvidenceFileBytes)
	if err != nil {
		return VerifiedObjectScan{}, fmt.Errorf("fetch private evidence object: %w", err)
	}
	content, err := objectstorage.InspectEvidenceContent(object.Body)
	if err != nil {
		return VerifiedObjectScan{}, fmt.Errorf("inspect private evidence object: %w", err)
	}
	verdict, err := Run(ctx, scanner, bytes.NewReader(object.Body))
	if err != nil {
		return VerifiedObjectScan{}, err
	}
	return VerifiedObjectScan{Content: content, Verdict: verdict}, nil
}

// HeadInspectApprovedEvidenceAndScan performs a metadata preflight, then
// enforces the approved 5,000,000-byte PDF/JPEG/PNG policy against downloaded
// bytes and scans the exact content. HEAD metadata is never trusted as MIME or
// malware evidence.
func HeadInspectApprovedEvidenceAndScan(
	ctx context.Context,
	presigner *objectstorage.R2Presigner,
	client *http.Client,
	objectID string,
	headTTL time.Duration,
	getTTL time.Duration,
	scanner Scanner,
) (VerifiedObjectScan, error) {
	if ctx == nil {
		return VerifiedObjectScan{}, ErrInvalidInput
	}
	if presigner == nil || client == nil {
		return VerifiedObjectScan{}, errors.New("R2 presigner and HTTP client are required")
	}
	if scanner == nil {
		return VerifiedObjectScan{}, ErrScannerUnavailable
	}
	metadata, err := presigner.HeadObject(ctx, client, objectID, headTTL)
	if err != nil {
		return VerifiedObjectScan{}, fmt.Errorf("preflight private evidence object: %w", err)
	}
	if metadata.ContentLength == 0 {
		return VerifiedObjectScan{}, objectstorage.ErrEmptyObject
	}
	if metadata.ContentLength > objectstorage.MaxEvidenceFileBytes {
		return VerifiedObjectScan{}, objectstorage.ErrObjectTooLarge
	}
	verified, err := FetchInspectApprovedEvidenceAndScan(ctx, presigner, client, objectID, getTTL, scanner)
	if err != nil {
		return VerifiedObjectScan{}, err
	}
	if metadata.ContentLength >= 0 && metadata.ContentLength != verified.Content.Size {
		return VerifiedObjectScan{}, ErrObjectChangedDuringVerification
	}
	return verified, nil
}
