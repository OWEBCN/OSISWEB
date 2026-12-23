package authz

import "testing"

func TestRejectDuplicateDelegationJSONKeysUsesUnicodeSimpleFolding(t *testing.T) {
	for _, body := range []string{
		`{"role":"first","role":"second"}`,
		`{"metadata":{"mode":"safe","MODE":"unsafe"}}`,
		`{"metadata":{"Key":"safe","key":"unsafe"}}`,
	} {
		if err := rejectDuplicateDelegationJSONKeys([]byte(body)); err == nil {
			t.Errorf("duplicate JSON keys accepted: %s", body)
		}
	}
	if err := rejectDuplicateDelegationJSONKeys([]byte(`{"metadata":{"Key":"safe","mode":"review"}}`)); err != nil {
		t.Fatalf("unique JSON keys rejected: %v", err)
	}
}
