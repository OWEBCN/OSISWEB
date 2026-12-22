package evidencescan

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
)

var ErrContentTooLarge = errors.New("evidence content exceeds the approved size limit")

// InspectAndScan enforces a caller-approved positive size limit, derives the
// media type and SHA-256 from the actual bytes, and then scans those same bytes.
// It never returns inspected metadata with a clean verdict unless scanning
// completed successfully. The allowlist and limit must come from approved
// application policy; this package intentionally supplies neither default.
func InspectAndScan(
	ctx context.Context,
	scanner Scanner,
	content []byte,
	allowedMediaTypes []string,
	maxBytes int64,
) (objectstorage.InspectedContent, Verdict, error) {
	if maxBytes <= 0 {
		return objectstorage.InspectedContent{}, "", errors.New("an approved positive evidence size limit is required")
	}
	if int64(len(content)) > maxBytes {
		return objectstorage.InspectedContent{}, "", fmt.Errorf("%w: %d > %d", ErrContentTooLarge, len(content), maxBytes)
	}

	inspected, err := objectstorage.InspectContent(content, allowedMediaTypes)
	if err != nil {
		return objectstorage.InspectedContent{}, "", fmt.Errorf("inspect evidence content: %w", err)
	}
	verdict, err := Run(ctx, scanner, bytes.NewReader(content))
	if err != nil {
		return objectstorage.InspectedContent{}, "", err
	}
	return inspected, verdict, nil
}
