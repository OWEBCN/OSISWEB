package objectstorage

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestNewObjectIDReturnsRFC4122Version4UUID(t *testing.T) {
	source := []byte{
		0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07,
		0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f,
	}
	got, err := newObjectID(bytes.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	if got != "00010203-0405-4607-8809-0a0b0c0d0e0f" {
		t.Fatalf("object ID = %q, want canonical UUID v4", got)
	}
	if !validUUID(got) {
		t.Fatalf("generated object ID is rejected by signer: %q", got)
	}
}

func TestNewObjectIDRejectsMissingRandomSource(t *testing.T) {
	if _, err := newObjectID(nil); err == nil {
		t.Fatal("expected missing random source error")
	}
}

func TestNewObjectIDPropagatesEntropyFailure(t *testing.T) {
	_, err := newObjectID(strings.NewReader("short"))
	if err == nil || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("error = %v, want wrapped unexpected EOF", err)
	}
}

func TestNewObjectIDProducesDistinctIdentifiers(t *testing.T) {
	first, err := NewObjectID()
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewObjectID()
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("two independently generated object IDs unexpectedly match")
	}
}
