package objectstorage

import (
	"bytes"
	"crypto/sha256"
	"image"
	_ "image/jpeg"
	_ "image/png"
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


// Approved evidence upload policy. Keep this limit in bytes so enforcement is
// identical across API instances and independent of locale/UI formatting.
const MaxEvidenceFileBytes int64 = 5_000_000

// MaxEvidenceImagePixels bounds decoded image memory even when a small
// compressed upload expands to an unusually large bitmap.
const MaxEvidenceImagePixels int64 = 40_000_000

var AllowedEvidenceMediaTypes = []string{
	"application/pdf",
	"image/jpeg",
	"image/png",
}

// InspectEvidenceContent applies OWEB's approved evidence allowlist and byte
// limit before malware scanning. The media type and digest are derived from
// the bytes; caller-provided filenames and MIME headers are not consulted.
// Image formats are fully decoded to reject truncated/corrupt image payloads.
// PDF validation performs conservative structural checks; it is not a complete
// PDF parser, semantic validator, or malware scanner.
func InspectEvidenceContent(body []byte) (InspectedContent, error) {
	if len(body) == 0 {
		return InspectedContent{}, ErrEmptyObject
	}
	if int64(len(body)) > MaxEvidenceFileBytes {
		return InspectedContent{}, ErrObjectTooLarge
	}

	content, err := InspectContent(body, AllowedEvidenceMediaTypes)
	if err != nil {
		return InspectedContent{}, err
	}

	switch content.MediaType {
	case "image/jpeg", "image/png":
		if err := validateEvidenceImage(body, content.MediaType); err != nil {
			return InspectedContent{}, fmt.Errorf("%w: malformed %s image", ErrMediaTypeRejected, content.MediaType)
		}
	case "application/pdf":
		if err := validateEvidencePDF(body); err != nil {
			return InspectedContent{}, fmt.Errorf("%w: malformed PDF structure", ErrMediaTypeRejected)
		}
	}
	return content, nil
}

// evidenceImageDimensionsWithinLimit avoids multiplying attacker-controlled
// dimensions: width*height can overflow int64 before the pixel ceiling check.
func evidenceImageDimensionsWithinLimit(width, height int64) bool {
	if width <= 0 || height <= 0 {
		return false
	}
	return width <= MaxEvidenceImagePixels/height
}

func validateEvidenceImage(body []byte, mediaType string) error {
	config, format, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return err
	}
	if config.Width <= 0 || config.Height <= 0 {
		return errors.New("invalid image dimensions")
	}
	if !evidenceImageDimensionsWithinLimit(int64(config.Width), int64(config.Height)) {
		return errors.New("image dimensions exceed the safe decode limit")
	}
	expected := map[string]string{"image/jpeg": "jpeg", "image/png": "png"}[mediaType]
	if format != expected {
		return errors.New("image format does not match detected media type")
	}
	_, decodedFormat, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return err
	}
	if decodedFormat != expected {
		return errors.New("decoded image format does not match detected media type")
	}
	return nil
}


// validateEvidencePDF rejects truncated or internally inconsistent PDF
// containers. It verifies the header, terminal EOF marker, startxref offset,
// and the referenced classic xref table or xref-stream object. This is a
// conservative structural gate, not a full implementation of ISO 32000.
func validateEvidencePDF(body []byte) error {
	headerEnd := len(body)
	if headerEnd > 1024 {
		headerEnd = 1024
	}
	header := body[:headerEnd]
	if !bytes.Contains(header, []byte("%PDF-1.")) && !bytes.Contains(header, []byte("%PDF-2.0")) {
		return errors.New("PDF header is missing or unsupported")
	}

	eof := bytes.LastIndex(body, []byte("%%EOF"))
	if eof < 0 {
		return errors.New("PDF EOF marker is missing")
	}
	for _, b := range body[eof+len("%%EOF"):] {
		if b != ' ' && b != '\t' && b != '\r' && b != '\n' && b != '\f' && b != 0 {
			return errors.New("non-whitespace data follows PDF EOF")
		}
	}

	startxref := bytes.LastIndex(body[:eof], []byte("startxref"))
	if startxref < 0 {
		return errors.New("PDF startxref is missing")
	}
	cursor := startxref + len("startxref")
	for cursor < eof && (body[cursor] == ' ' || body[cursor] == '\t' || body[cursor] == '\r' || body[cursor] == '\n') {
		cursor++
	}
	digitStart := cursor
	for cursor < eof && body[cursor] >= '0' && body[cursor] <= '9' {
		cursor++
	}
	if cursor == digitStart {
		return errors.New("PDF startxref offset is invalid")
	}
	offset := uint64(0)
	for _, digit := range body[digitStart:cursor] {
		if offset > (^uint64(0)-uint64(digit-'0'))/10 {
			return errors.New("PDF startxref offset overflows")
		}
		offset = offset*10 + uint64(digit-'0')
	}
	if offset >= uint64(len(body)) || offset >= uint64(startxref) {
		return errors.New("PDF startxref offset is outside the cross-reference section")
	}
	section := body[offset:startxref]
	trimmed := bytes.TrimLeft(section, " \t\r\n")
	if bytes.HasPrefix(trimmed, []byte("xref")) {
		if !bytes.Contains(section, []byte("trailer")) || !bytes.Contains(section, []byte("/Root")) {
			return errors.New("PDF xref table or trailer is incomplete")
		}
		return nil
	}
	if !bytes.Contains(section, []byte("/Type /XRef")) || !bytes.Contains(section, []byte("endobj")) {
		return errors.New("PDF startxref does not reference an xref table or xref stream")
	}
	return nil
}
