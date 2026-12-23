package member

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeMutationBodyRejectsDuplicateKeys(t *testing.T) {
	bodies := []string{
		`{"full_name":"First Name","full_name":"Second Name","reason":"Correcting official member details"}`,
		`{"full_name":"First Name","FULL_NAME":"Second Name","reason":"Correcting official member details"}`,
		`{"full_name":"First Name","metadata":{"mode":"safe","mode":"unsafe"},"reason":"Correcting official member details"}`,
		`{"full_name":"First Name","metadata":{"mode":"safe","MODE":"unsafe"},"reason":"Correcting official member details"}`,
		`{"full_name":"First Name","metadata":{"Key":"safe","key":"unsafe"},"reason":"Correcting official member details"}`,
	}
	for _, body := range bodies {
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		var target struct {
			FullName string `json:"full_name"`
			Reason string `json:"reason"`
			Metadata map[string]string `json:"metadata"`
		}
		if err := decodeMutationBody(request, &target); err == nil {
			t.Errorf("decodeMutationBody accepted duplicate-key payload %q", body)
		}
	}
}

func TestDecodeMutationBodyAcceptsUniqueKeys(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"full_name":"First Name","reason":"Correcting official member details"}`))
	var target struct {
		FullName string `json:"full_name"`
		Reason string `json:"reason"`
	}
	if err := decodeMutationBody(request, &target); err != nil {
		t.Fatalf("decodeMutationBody rejected valid request: %v", err)
	}
	if target.FullName != "First Name" || target.Reason != "Correcting official member details" {
		t.Fatalf("unexpected decoded payload: %#v", target)
	}
}