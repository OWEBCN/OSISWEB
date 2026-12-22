package authz

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDelegationRequestsRejectCallerSuppliedActorFields(t *testing.T) {
	for _, field := range []string{"grantor_user_id", "created_by", "actor_user_id", "user_id"} {
		t.Run(field, func(t *testing.T) {
			body := `{"delegate_user_id":"00000000-0000-4000-8000-000000000001","grant_period_id":"00000000-0000-4000-8000-000000000002","scope_type":"period","period_id":"00000000-0000-4000-8000-000000000002","permission_codes":["proposal.approve.stage"],"reason":"approved","` + field + `":"00000000-0000-4000-8000-000000000003"}`
			request := httptest.NewRequest("POST", "/", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			var decoded createDelegationRequest
			if err := decodeDelegationJSON(httptest.NewRecorder(), request, &decoded); err == nil {
				t.Fatalf("expected caller-supplied %s to be rejected", field)
			}
		})
	}
}

func TestDelegationJSONRequiresSingleStrictJSONObject(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{name: "trailing object", body: `{"reason":"first"} {"reason":"second"}`},
		{name: "unknown field", body: `{"reason":"test","unexpected":true}`},
		{name: "duplicate top-level key", body: `{"reason":"first","reason":"second"}`},
		{name: "case-variant duplicate key", body: `{"reason":"first","Reason":"second"}`},
		{name: "duplicate nested key", body: `{"reason":"test","extra":{"x":1,"x":2}}`},
		{name: "malformed json", body: `{"reason":`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			var decoded revokeDelegationRequest
			if err := decodeDelegationJSON(httptest.NewRecorder(), request, &decoded); err == nil {
				t.Fatal("expected strict JSON decoder to reject request")
			}
		})
	}
}

func TestDelegationJSONRequiresApplicationJSON(t *testing.T) {
	request := httptest.NewRequest("POST", "/", strings.NewReader(`{"reason":"test"}`))
	request.Header.Set("Content-Type", "text/plain")
	var decoded revokeDelegationRequest
	if err := decodeDelegationJSON(httptest.NewRecorder(), request, &decoded); err == nil {
		t.Fatal("expected non-JSON content type to be rejected")
	}
}

func TestDelegationJSONRequiresObjectRoot(t *testing.T) {
	for _, body := range []string{`null`, `[]`, `"text"`, `123`, `true`} {
		t.Run(body, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			var decoded revokeDelegationRequest
			if err := decodeDelegationJSON(httptest.NewRecorder(), request, &decoded); err == nil {
				t.Fatalf("expected non-object JSON root %q to be rejected", body)
			}
		})
	}
}

func TestDelegationJSONEnforcesBodyLimit(t *testing.T) {
	body := `{"reason":"` + strings.Repeat("x", maxDelegationRequestBody) + `"}`
	request := httptest.NewRequest("POST", "/", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	var decoded revokeDelegationRequest
	if err := decodeDelegationJSON(httptest.NewRecorder(), request, &decoded); err == nil {
		t.Fatal("expected oversized request body to be rejected")
	}
}
