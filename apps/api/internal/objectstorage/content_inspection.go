package objectstorage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strings"
)

var (
	ErrEmptyObject       = errors.New("evidence object is empty")
	ErrMediaTypeRejected = errors.New("evidence object media type is not allowed")
)

// InspectedContent contains server-derived content facts. MediaType is detected
// from bytes, never copied from the browser or R2 Content-Type metadata.
type InspectedContent struct {
	MediaType string
	SHA256    string
	Size      int64
}

// InspectContent sniffs the supplied bytes and calculates SHA-256. The caller
// must provide the approved media-type allowlist; this function intentionally
// has no built-in policy. Detection uses Go's standard-library 512-byte
// signature/text sniffing and is not a malware scanner or full file parser.
func InspectContent(body []byte, allowedMediaTypes []string) (InspectedContent, error) {
	if len(body) == 0 {
		return InspectedContent{}, ErrEmptyObject
	}
	if len(allowedMediaTypes) == 0 {
		return InspectedContent{}, errors.New("an approved media-type allowlist is required")
	}

	allowed := make(map[string]struct{}, len(allowedMediaTypes))
	for _, candidate := range allowedMediaTypes {
		mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(candidate))
		if err != nil || mediaType == "" {
			return InspectedContent{}, fmt.Errorf("invalid media type in allowlist")
		}
		allowed[strings.ToLower(mediaType)] = struct{}{}
	}

	detected, _, err := mime.ParseMediaType(http.DetectContentType(body))
	if err != nil {
		return InspectedContent{}, fmt.Errorf("parse detected media type: %w", err)
	}
	detected = strings.ToLower(detected)
	if _, ok := allowed[detected]; !ok {
		return InspectedContent{}, fmt.Errorf("%w: detected %s", ErrMediaTypeRejected, detected)
	}

	sum := sha256.Sum256(body)
	return InspectedContent{
		MediaType: detected,
		SHA256:    hex.EncodeToString(sum[:]),
		Size:      int64(len(body)),
	}, nil
}
