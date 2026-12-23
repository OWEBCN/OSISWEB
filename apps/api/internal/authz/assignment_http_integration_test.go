package authz

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type assignmentSessionStub struct {
	principal session.Principal
	err error
}

func (s assignmentSessionStub) Authenticate(context.Context, string) (session.Principal, error) {
	return s.principal, s.err
}

func TestAssignmentHTTPCreateAndRevokeUseAuthenticatedSession(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_http")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)

	authorization := NewService(f.db)
	assignments, err := NewAssignmentService(f.db, authorization)
	if err != nil {
		t.Fatal(err)
	}
	sessions := assignmentSessionStub{principal: session.Principal{UserID: f.userID}}
	identityOrigin := func(next http.Handler) http.Handler { return next }
	handler, err := NewAssignmentHTTPHandler(assignments, sessions, identityOrigin)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	body := `{"target_user_id":"` + targetID + `","role_code":"anggota","scope_type":"period","period_id":"` + periodID + `","reason":"Verified membership for the current organization period."}`
	createRequest := httptest.NewRequest(http.MethodPost, "/api/v1/admin/role-assignments", strings.NewReader(body))
	createRequest.Header.Set("Content-Type", "application/json")
	createRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
	createResponse := httptest.NewRecorder()
	mux.ServeHTTP(createResponse, createRequest)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s, want %d", createResponse.Code, createResponse.Body.String(), http.StatusCreated)
	}
	var created map[string]string
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	assignmentID := created["assignment_id"]
	if !isUUIDLike(assignmentID) {
		t.Fatalf("created assignment ID is invalid: %q", assignmentID)
	}

	revokeRequest := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/admin/role-assignments/"+assignmentID+"/revoke",
		strings.NewReader(`{"reason":"Membership ended after the period review."}`),
	)
	revokeRequest.Header.Set("Content-Type", "application/json")
	revokeRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
	revokeResponse := httptest.NewRecorder()
	mux.ServeHTTP(revokeResponse, revokeRequest)
	if revokeResponse.Code != http.StatusNoContent {
		t.Fatalf("revoke status=%d body=%s, want %d", revokeResponse.Code, revokeResponse.Body.String(), http.StatusNoContent)
	}
}

func TestAssignmentHTTPRejectsMissingSessionAndInvalidJSON(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_http_reject")
	enableRoleAssignmentManagement(t, f, periodID)
	assignments, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewAssignmentHTTPHandler(
		assignments,
		assignmentSessionStub{principal: session.Principal{UserID: f.userID}},
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	missingSession := httptest.NewRequest(http.MethodPost, "/api/v1/admin/role-assignments", strings.NewReader(`{}`))
	missingSession.Header.Set("Content-Type", "application/json")
	missingSessionResponse := httptest.NewRecorder()
	mux.ServeHTTP(missingSessionResponse, missingSession)
	if missingSessionResponse.Code != http.StatusUnauthorized {
		t.Fatalf("missing session status=%d, want %d", missingSessionResponse.Code, http.StatusUnauthorized)
	}

	invalidJSON := httptest.NewRequest(http.MethodPost, "/api/v1/admin/role-assignments", strings.NewReader(`{"unknown":true}`))
	invalidJSON.Header.Set("Content-Type", "application/json")
	invalidJSON.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
	invalidJSONResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidJSONResponse, invalidJSON)
	if invalidJSONResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid JSON status=%d, want %d", invalidJSONResponse.Code, http.StatusBadRequest)
	}

	duplicateJSON := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/admin/role-assignments",
		strings.NewReader(`{"target_user_id":"00000000-0000-4000-8000-000000000001","role_code":"anggota","ROLE_CODE":"ketua_osis","scope_type":"period","period_id":"00000000-0000-4000-8000-000000000002","reason":"A sufficiently detailed reason for this assignment."}`),
	)
	duplicateJSON.Header.Set("Content-Type", "application/json")
	duplicateJSON.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
	duplicateJSONResponse := httptest.NewRecorder()
	mux.ServeHTTP(duplicateJSONResponse, duplicateJSON)
	if duplicateJSONResponse.Code != http.StatusBadRequest {
		t.Fatalf("duplicate JSON key status=%d body=%s, want %d", duplicateJSONResponse.Code, duplicateJSONResponse.Body.String(), http.StatusBadRequest)
	}
}

func TestAssignmentHTTPRequiresPasswordChangeBeforeRoleAdministration(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.ExecContext(context.Background(),
		"UPDATE identity.users SET must_change_password=TRUE WHERE id=$1::uuid", f.userID); err != nil {
		t.Fatal(err)
	}
	assignments, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewAssignmentHTTPHandler(
		assignments,
		assignmentSessionStub{principal: session.Principal{UserID: f.userID}},
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/admin/role-assignments",
		strings.NewReader(`{"target_user_id":"00000000-0000-4000-8000-000000000001","role_code":"anggota","scope_type":"period","period_id":"00000000-0000-4000-8000-000000000002","reason":"A sufficiently detailed reason for this assignment."}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("must-change-password status=%d body=%s, want %d", response.Code, response.Body.String(), http.StatusForbidden)
	}
}
