package objectstorage

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
)

// NewObjectID returns a cryptographically random RFC 4122 version 4 UUID.
// Callers must generate this identifier server-side; never accept an object
// key supplied by a browser or API client.
func NewObjectID() (string, error) {
	return newObjectID(rand.Reader)
}

func newObjectID(source io.Reader) (string, error) {
	if source == nil {
		return "", fmt.Errorf("object ID random source is required")
	}
	var id [16]byte
	if _, err := io.ReadFull(source, id[:]); err != nil {
		return "", fmt.Errorf("generate object ID: %w", err)
	}

	// RFC 4122: version 4 and the RFC variant.
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80

	var encoded [32]byte
	hex.Encode(encoded[:], id[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		encoded[0:8], encoded[8:12], encoded[12:16],
		encoded[16:20], encoded[20:32]), nil
}
