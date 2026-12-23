package evidenceupload

import (
	"errors"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
)

func TestFinalizationContentFailuresAreTerminalRejections(t *testing.T) {
	cases := []struct {
		err error
		code string
	}{
		{objectstorage.ErrEmptyObject, "empty_object"},
		{objectstorage.ErrObjectTooLarge, "file_too_large"},
		{objectstorage.ErrMediaTypeRejected, "unsupported_or_malformed_content"},
	}
	for _, tc := range cases {
		if !isRejectedEvidenceContent(tc.err) {
			t.Errorf("expected %v to be rejected content", tc.err)
		}
		if got := evidenceFailureCode(tc.err); got != tc.code {
			t.Errorf("evidenceFailureCode(%v) = %q, want %q", tc.err, got, tc.code)
		}
	}
}

func TestFinalizationInfrastructureFailuresRemainRetryable(t *testing.T) {
	for _, err := range []error{
		errors.New("R2 timeout"),
		errors.New("scanner transport failed"),
		objectstorage.ErrObjectNotFound,
	} {
		if isRejectedEvidenceContent(err) {
			t.Errorf("infrastructure failure %v must not become a content rejection", err)
		}
	}
}

func TestNewUUIDReturnsRFC4122Shape(t *testing.T) {
	value, err := newUUID()
	if err != nil { t.Fatal(err) }
	if !validUUID(value) { t.Fatalf("generated invalid UUID: %q", value) }
	if value[14] != '4' { t.Fatalf("UUID version nibble = %q, want 4", value[14]) }
}
