package member

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func mutationRequest(t *testing.T, f *memberHTTPFixture, userID, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	authorization, err := authz.NewServiceWithConfig(f.db, authz.Config{
		KetuaPositionCode: f.ketuaPositionCode,
		WakilPositionCode: "wakil_ketua_osis",
	})
	if err != nil { t.Fatal(err) }
	handler, err := NewHandler(f.db, memberSessionStub{principal: session.Principal{UserID:userID}}, authorization)
	if err != nil { t.Fatal(err) }
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	request.AddCookie(&http.Cookie{Name:session.CookieName, Value:"member-mutation-test-session"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	return response
}

func TestMemberChangeRequestSubmissionAndPembinaApproval(t *testing.T) {
	f := newMemberHTTPFixture(t)
	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Updated Integration Member","reason":"Correcting the official member name"}`)
	if submit.Code != http.StatusAccepted {
		t.Fatalf("submit status=%d body=%s, want 202", submit.Code, submit.Body.String())
	}
	var submitted changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &submitted); err != nil { t.Fatal(err) }
	if !validUUID(submitted.RequestID) || submitted.Status != "awaiting_approval" {
		t.Fatalf("unexpected submission response: %+v", submitted)
	}

	approve := mutationRequest(t, f, f.pembinaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+submitted.RequestID+"/decision",
		`{"decision":"approve","reason":"Reviewed the supporting correction and approved it"}`)
	if approve.Code != http.StatusOK {
		t.Fatalf("approval status=%d body=%s, want 200", approve.Code, approve.Body.String())
	}
	var updatedName string
	if err := f.db.QueryRow("SELECT full_name FROM organization.members WHERE id=$1::uuid", f.targetID).Scan(&updatedName); err != nil { t.Fatal(err) }
	if updatedName != "Updated Integration Member" {
		t.Fatalf("member full_name=%q, want approved value", updatedName)
	}
	var status string
	var appliedAt bool
	if err := f.db.QueryRow("SELECT status, applied_at IS NOT NULL FROM organization.member_change_requests WHERE id=$1::uuid", submitted.RequestID).Scan(&status,&appliedAt); err != nil { t.Fatal(err) }
	if status != "approved" || !appliedAt {
		t.Fatalf("request status=%s applied=%v, want approved/applied",status,appliedAt)
	}
	var eventCount int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM organization.member_change_request_events WHERE request_id=$1::uuid",submitted.RequestID).Scan(&eventCount); err != nil { t.Fatal(err) }
	if eventCount != 3 {
		t.Fatalf("request event count=%d, want submitted+approved+applied",eventCount)
	}
}

func TestMemberMutationRoleFieldAllowlist(t *testing.T) {
	f := newMemberHTTPFixture(t)
	secretaryID := f.createRoleUser(t,"sekretaris_bph","")
	psdmID := f.createRoleUser(t,"ketua_psdm","")

	number := mutationRequest(t,f,secretaryID,http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/number",
		`{"member_number":"NEW-2026-01","reason":"Correcting the member number record"}`)
	if number.Code != http.StatusAccepted {
		t.Fatalf("secretary number request status=%d body=%s, want 202",number.Code,number.Body.String())
	}
	profile := mutationRequest(t,f,secretaryID,http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Not Allowed","reason":"Attempt to edit the member profile"}`)
	if profile.Code != http.StatusForbidden {
		t.Fatalf("secretary profile request status=%d body=%s, want 403",profile.Code,profile.Body.String())
	}
	psdmProfile := mutationRequest(t,f,psdmID,http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"PSDM Approved Profile","reason":"Updating approved administrative profile"}`)
	if psdmProfile.Code != http.StatusAccepted {
		t.Fatalf("PSDM profile request status=%d body=%s, want 202",psdmProfile.Code,psdmProfile.Body.String())
	}
	treasurer := mutationRequest(t,f,f.treasurerID,http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/number",
		`{"member_number":"FORBIDDEN","reason":"Attempt to edit member number"}`)
	if treasurer.Code != http.StatusForbidden {
		t.Fatalf("treasurer number request status=%d body=%s, want 403",treasurer.Code,treasurer.Body.String())
	}
}

func TestMemberChangeRequestRejectsInvalidReasonsAndUnknownFields(t *testing.T) {
	f := newMemberHTTPFixture(t)
	short := mutationRequest(t,f,f.ketuaID,http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Updated Name","reason":"too short"}`)
	if short.Code != http.StatusBadRequest {
		t.Fatalf("short reason status=%d body=%s, want 400",short.Code,short.Body.String())
	}
	unknown := mutationRequest(t,f,f.ketuaID,http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Updated Name","reason":"A valid reason for update","contact_email":"x@example.com"}`)
	if unknown.Code != http.StatusBadRequest {
		t.Fatalf("unknown field status=%d body=%s, want 400",unknown.Code,unknown.Body.String())
	}
	if strings.Contains(strings.ToLower(unknown.Body.String()),"x@example.com") {
		t.Fatal("error response leaked submitted contact data")
	}
}
