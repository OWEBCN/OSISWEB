package member

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authn"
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
	handler, err := NewHandler(f.db, memberSessionStub{principal: session.Principal{UserID:userID}}, authorization, testOriginWrap)
	if err != nil { t.Fatal(err) }
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	request.AddCookie(&http.Cookie{Name:session.CookieName, Value:"member-mutation-test-session"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	return response
}

func TestMemberAdministrativeMutationAppliesWithoutPembinaApproval(t *testing.T) {
	f := newMemberHTTPFixture(t)
	var originalName string
	if err := f.db.QueryRow("SELECT full_name FROM organization.members WHERE id=$1::uuid", f.targetID).Scan(&originalName); err != nil { t.Fatal(err) }
	response := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Updated Integration Member","reason":"Correcting the official member name"}`)
	if response.Code != http.StatusOK { t.Fatalf("mutation status=%d body=%s, want 200", response.Code, response.Body.String()) }
	var result changeRequestResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil { t.Fatal(err) }
	if !validUUID(result.RequestID) || result.Status != "applied" { t.Fatalf("unexpected mutation response: %+v", result) }
	var updatedName, status string
	var requiresApproval, appliedAt, hasDecision bool
	if err := f.db.QueryRow("SELECT m.full_name, cr.status, cr.requires_approval, cr.applied_at IS NOT NULL, cr.decision_by IS NOT NULL FROM organization.member_change_requests cr JOIN organization.memberships ms ON ms.id=cr.membership_id JOIN organization.members m ON m.id=ms.member_id WHERE cr.id=$1::uuid", result.RequestID).Scan(&updatedName, &status, &requiresApproval, &appliedAt, &hasDecision); err != nil { t.Fatal(err) }
	if updatedName != "Updated Integration Member" || status != "applied" || requiresApproval || !appliedAt || hasDecision {
		t.Fatalf("direct mutation state name=%q status=%q requires_approval=%v applied=%v has_decision=%v", updatedName, status, requiresApproval, appliedAt, hasDecision)
	}
	var beforeRaw, afterRaw []byte
	if err := f.db.QueryRow("SELECT before_values,after_values FROM organization.member_change_request_events WHERE request_id=$1::uuid AND event_type='applied'", result.RequestID).Scan(&beforeRaw, &afterRaw); err != nil { t.Fatal(err) }
	var before, after map[string]string
	if err := json.Unmarshal(beforeRaw, &before); err != nil { t.Fatal(err) }
	if err := json.Unmarshal(afterRaw, &after); err != nil { t.Fatal(err) }
	if before["full_name"] != originalName || after["full_name"] != "Updated Integration Member" { t.Fatalf("applied snapshots before=%v after=%v", before, after) }
}

func TestMemberMutationRoleFieldAllowlist(t *testing.T) {
	f := newMemberHTTPFixture(t)
	secretaryID := f.createRoleUser(t,"sekretaris_bph","")
	psdmID := f.createRoleUser(t,"ketua_psdm","")

	number := mutationRequest(t,f,secretaryID,http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/number",
		`{"member_number":"NEW-2026-01","reason":"Correcting the member number record"}`)
	if number.Code != http.StatusOK {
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
	if psdmProfile.Code != http.StatusOK {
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


func TestAppliedAdministrativeMutationCannotEnterApprovalWorkflow(t *testing.T) {
	f := newMemberHTTPFixture(t)
	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/number",
		`{"member_number":"REV-2026-02","reason":"Correcting the member number"}`)
	if submit.Code != http.StatusOK { t.Fatalf("mutation status=%d body=%s", submit.Code, submit.Body.String()) }
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil { t.Fatal(err) }
	for _, attempt := range []struct{ actor, method, path, body string }{
		{f.pembinaID, http.MethodPost, "/api/v1/organization/member-change-requests/"+request.RequestID+"/decision", `{"decision":"approve","reason":"Reviewing a directly applied correction"}`},
		{f.ketuaID, http.MethodPut, "/api/v1/organization/member-change-requests/"+request.RequestID+"/changes/number", `{"member_number":"REV-2026-02-UPDATED","reason":"Attempting to revise an applied mutation"}`},
		{f.ketuaID, http.MethodPost, "/api/v1/organization/member-change-requests/"+request.RequestID+"/resubmit/number", `{"reason":"Attempting to resubmit an applied mutation"}`},
		{f.ketuaID, http.MethodPost, "/api/v1/organization/member-change-requests/"+request.RequestID+"/cancel", `{"reason":"Attempting to cancel an applied mutation"}`},
	} {
		response := mutationRequest(t, f, attempt.actor, attempt.method, attempt.path, attempt.body)
		if response.Code != http.StatusConflict { t.Fatalf("terminal mutation transition %s %s status=%d body=%s, want 409", attempt.method, attempt.path, response.Code, response.Body.String()) }
	}
	var status string
	if err := f.db.QueryRow("SELECT status FROM organization.member_change_requests WHERE id=$1::uuid", request.RequestID).Scan(&status); err != nil { t.Fatal(err) }
	if status != "applied" { t.Fatalf("final mutation status=%s, want applied", status) }
}

func TestDirectMutationDoesNotCreateSelfApprovalOpportunity(t *testing.T) {
	f := newMemberHTTPFixture(t)
	var pembinaRoleID string
	if err := f.db.QueryRow("SELECT id::text FROM access.roles WHERE role_code='pembina'").Scan(&pembinaRoleID); err != nil { t.Fatal(err) }
	if _, err := f.db.Exec("INSERT INTO access.user_role_assignments (user_id,role_id,scope_type,period_id) VALUES ($1::uuid,$2::uuid,'period',$3::uuid)", f.ketuaID, pembinaRoleID, f.periodID); err != nil { t.Fatal(err) }
	response := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Directly Applied Name","reason":"Testing direct administrative execution"}`)
	if response.Code != http.StatusOK { t.Fatalf("mutation status=%d body=%s", response.Code, response.Body.String()) }
	var request changeRequestResponse
	if err := json.Unmarshal(response.Body.Bytes(), &request); err != nil { t.Fatal(err) }
	approve := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"approve","reason":"Trying to approve an already applied change"}`)
	if approve.Code != http.StatusConflict { t.Fatalf("self approval status=%d body=%s, want 409", approve.Code, approve.Body.String()) }
}

func TestValidMutationReasonRejectsSecretsAndContactData(t *testing.T) {
	for _, reason := range []string{
		"Please include password reset details",
		"Contact at person@example.org for the update",
		"Call 081234567890 for confirmation",
		"Please include the MFA recovery code",
	} {
		if validMutationReason(reason) {
			t.Errorf("sensitive reason %q was accepted", reason)
		}
	}
	if !validMutationReason("Correcting the official membership record") {
		t.Fatal("ordinary administrative reason was rejected")
	}
}


func TestMemberMutationRejectsCrossPeriodTargetsAndNonOwnerCancellation(t *testing.T) {
	f := newMemberHTTPFixture(t)
	outside := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.outsideID+"/change-requests/profile",
		`{"full_name":"Cross Period Attempt","reason":"Attempting a cross period update"}`)
	if outside.Code != http.StatusForbidden { t.Fatalf("cross-period mutation status=%d body=%s, want 403", outside.Code, outside.Body.String()) }
	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Owner Mutation Test","reason":"Testing mutation ownership and history"}`)
	if submit.Code != http.StatusOK { t.Fatalf("mutation status=%d body=%s", submit.Code, submit.Body.String()) }
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil { t.Fatal(err) }
	nonOwner := mutationRequest(t, f, f.pembinaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/cancel",
		`{"reason":"Trying to cancel another user's applied mutation"}`)
	if nonOwner.Code != http.StatusForbidden { t.Fatalf("non-owner cancellation status=%d body=%s, want 403", nonOwner.Code, nonOwner.Body.String()) }
}

func TestMemberChangeRequestReadViewsSeparateSubmitterAndPembinaScope(t *testing.T) {
	f := newMemberHTTPFixture(t)
	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Read Queue Test Member","reason":"Testing private request history"}`)
	if submit.Code != http.StatusOK {
		t.Fatalf("submit status=%d body=%s", submit.Code, submit.Body.String())
	}
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil {
		t.Fatal(err)
	}

	// A second officer can submit an independent request, but it must not
	// appear in the first officer's private history.
	psdmID := f.createRoleUser(t, "ketua_psdm", "")
	secondSubmit := mutationRequest(t, f, psdmID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Second Officer Request","reason":"Testing submitter history isolation"}`)
	if secondSubmit.Code != http.StatusOK {
		t.Fatalf("second submit status=%d body=%s", secondSubmit.Code, secondSubmit.Body.String())
	}
	var secondRequest changeRequestResponse
	if err := json.Unmarshal(secondSubmit.Body.Bytes(), &secondRequest); err != nil {
		t.Fatal(err)
	}

	mine := mutationRequest(t, f, f.ketuaID, http.MethodGet,
		"/api/v1/organization/member-change-requests/mine", "")
	if mine.Code != http.StatusOK {
		t.Fatalf("submitter history status=%d body=%s", mine.Code, mine.Body.String())
	}
	if got := mine.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("submitter history Cache-Control=%q, want no-store", got)
	}
	if got := mine.Header().Get("Pragma"); got != "no-cache" {
		t.Fatalf("submitter history Pragma=%q, want no-cache", got)
	}
	var mineResult changeRequestListResponse
	if err := json.Unmarshal(mine.Body.Bytes(), &mineResult); err != nil {
		t.Fatal(err)
	}
	if mineResult.Total != 1 || len(mineResult.Items) != 1 || mineResult.Items[0].RequestID != request.RequestID || mineResult.Items[0].Status != "applied" {
		t.Fatalf("unexpected submitter history: %+v", mineResult)
	}

	queue := mutationRequest(t, f, f.pembinaID, http.MethodGet,
		"/api/v1/organization/member-change-requests/review-queue", "")
	if queue.Code != http.StatusOK {
		t.Fatalf("Pembina review queue status=%d body=%s", queue.Code, queue.Body.String())
	}
	if got := queue.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Pembina review queue Cache-Control=%q, want no-store", got)
	}
	if got := queue.Header().Get("Pragma"); got != "no-cache" {
		t.Fatalf("Pembina review queue Pragma=%q, want no-cache", got)
	}
	var queueResult changeRequestListResponse
	if err := json.Unmarshal(queue.Body.Bytes(), &queueResult); err != nil {
		t.Fatal(err)
	}
	// The integration database is shared across tests, so unrelated pending
	// membership-status requests from earlier fixtures may already be present.
	// Assert the invariant that matters: directly applied profile requests
	// from either submitter never enter the Pembina approval queue.
	for _, item := range queueResult.Items {
		if item.RequestID == request.RequestID || item.RequestID == secondRequest.RequestID {
			t.Fatalf("directly applied administrative mutation appeared in Pembina review queue: %+v", item)
		}
	}

	denied := mutationRequest(t, f, f.ketuaID, http.MethodGet,
		"/api/v1/organization/member-change-requests/review-queue", "")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("non-Pembina review queue status=%d body=%s, want 403", denied.Code, denied.Body.String())
	}
}


func TestMemberMutationRollsBackWhenAuditWriteFails(t *testing.T) {
	f := newMemberHTTPFixture(t)
	var originalName string
	if err := f.db.QueryRow("SELECT full_name FROM organization.members WHERE id=$1::uuid", f.targetID).Scan(&originalName); err != nil { t.Fatal(err) }
	_, err := f.db.Exec(`
		CREATE OR REPLACE FUNCTION public.reject_member_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'forced audit failure for atomicity test'; END;
		$$;
		CREATE TRIGGER reject_member_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'member.change.applied')
		EXECUTE FUNCTION public.reject_member_audit_for_test();
	`)
	if err != nil { t.Fatalf("install audit failure trigger: %v", err) }
	defer func() {
		_, _ = f.db.Exec("DROP TRIGGER IF EXISTS reject_member_audit_for_test ON audit.events")
		_, _ = f.db.Exec("DROP FUNCTION IF EXISTS public.reject_member_audit_for_test()")
	}()
	response := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Must Not Be Applied","reason":"Testing rollback after audit failure"}`)
	if response.Code != http.StatusServiceUnavailable { t.Fatalf("mutation status=%d body=%s, want 503 when audit storage fails", response.Code, response.Body.String()) }
	var currentName string
	if err := f.db.QueryRow("SELECT full_name FROM organization.members WHERE id=$1::uuid", f.targetID).Scan(&currentName); err != nil { t.Fatal(err) }
	if currentName != originalName { t.Fatalf("member update escaped failed transaction: got %q want %q", currentName, originalName) }
	var requestCount int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM organization.member_change_requests WHERE submitted_by=$1::uuid", f.ketuaID).Scan(&requestCount); err != nil { t.Fatal(err) }
	if requestCount != 0 { t.Fatalf("mutation record escaped failed transaction: got %d rows, want 0", requestCount) }
}


func TestMemberNumberMutationIsDirectAndAudited(t *testing.T) {
	f := newMemberHTTPFixture(t)
	response := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/number",
		`{"member_number":"DIRECT-2026-01","reason":"Correcting the official member number"}`)
	if response.Code != http.StatusOK { t.Fatalf("mutation status=%d body=%s", response.Code, response.Body.String()) }
	var result changeRequestResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil { t.Fatal(err) }
	var number, status string
	var requiresApproval, appliedAt, hasDecision bool
	if err := f.db.QueryRow("SELECT m.member_number,cr.status,cr.requires_approval,cr.applied_at IS NOT NULL,cr.decision_by IS NOT NULL FROM organization.member_change_requests cr JOIN organization.memberships ms ON ms.id=cr.membership_id JOIN organization.members m ON m.id=ms.member_id WHERE cr.id=$1::uuid", result.RequestID).Scan(&number,&status,&requiresApproval,&appliedAt,&hasDecision); err != nil { t.Fatal(err) }
	if number != "DIRECT-2026-01" || status != "applied" || requiresApproval || !appliedAt || hasDecision {
		t.Fatalf("number=%q status=%q requires_approval=%v applied=%v has_decision=%v", number,status,requiresApproval,appliedAt,hasDecision)
	}
}


func TestMembershipStatusChangeWaitsForPembinaApprovalAndPreservesAudit(t *testing.T) {
	f := newMemberHTTPFixture(t)
	var membershipID, originalStatus string
	if err := f.db.QueryRow("SELECT id::text,status FROM organization.memberships WHERE member_id=$1::uuid AND period_id=$2::uuid", f.targetID, f.periodID).Scan(&membershipID, &originalStatus); err != nil { t.Fatal(err) }
	if originalStatus != "active" { t.Fatalf("fixture membership status=%q, want active", originalStatus) }

	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
		`{"status":"inactive","reason":"Proposing a membership status transition"}`)
	if submit.Code != http.StatusAccepted { t.Fatalf("submission status=%d body=%s, want 202", submit.Code, submit.Body.String()) }
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil { t.Fatal(err) }
	if request.Status != "awaiting_approval" || !validUUID(request.RequestID) { t.Fatalf("unexpected submission response: %+v", request) }

	var currentStatus, requestStatus string
	var requiresApproval, applied bool
	if err := f.db.QueryRow("SELECT ms.status,cr.status,cr.requires_approval,cr.applied_at IS NOT NULL FROM organization.member_change_requests cr JOIN organization.memberships ms ON ms.id=cr.membership_id WHERE cr.id=$1::uuid", request.RequestID).Scan(&currentStatus,&requestStatus,&requiresApproval,&applied); err != nil { t.Fatal(err) }
	if currentStatus != "active" || requestStatus != "awaiting_approval" || !requiresApproval || applied {
		t.Fatalf("pending request changed active membership: membership=%q request=%q requires_approval=%v applied=%v", currentStatus,requestStatus,requiresApproval,applied)
	}

	approve := mutationRequest(t, f, f.pembinaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"approve","reason":"Pembina approves the membership status change"}`)
	if approve.Code != http.StatusOK { t.Fatalf("approval status=%d body=%s", approve.Code, approve.Body.String()) }
	if err := f.db.QueryRow("SELECT ms.status,cr.status,cr.applied_at IS NOT NULL FROM organization.member_change_requests cr JOIN organization.memberships ms ON ms.id=cr.membership_id WHERE cr.id=$1::uuid", request.RequestID).Scan(&currentStatus,&requestStatus,&applied); err != nil { t.Fatal(err) }
	if currentStatus != "inactive" || requestStatus != "approved" || !applied {
		t.Fatalf("approved membership state=%q request=%q applied=%v", currentStatus,requestStatus,applied)
	}
	var beforeRaw, afterRaw []byte
	if err := f.db.QueryRow("SELECT before_values,after_values FROM organization.member_change_request_events WHERE request_id=$1::uuid AND event_type='applied'", request.RequestID).Scan(&beforeRaw,&afterRaw); err != nil { t.Fatal(err) }
	var before, after map[string]string
	if err := json.Unmarshal(beforeRaw,&before); err != nil { t.Fatal(err) }
	if err := json.Unmarshal(afterRaw,&after); err != nil { t.Fatal(err) }
	if before["membership_status"] != "active" || after["membership_status"] != "inactive" {
		t.Fatalf("membership status snapshots before=%v after=%v",before,after)
	}
}

func TestMembershipStatusRequestPermissionAndRejectionBoundaries(t *testing.T) {
	f := newMemberHTTPFixture(t)
	secretaryID := f.createRoleUser(t,"sekretaris_bph","")
	psdmID := f.createRoleUser(t,"ketua_psdm","")
	// The three roles are independently allowed to submit, but only one
	// unresolved status request may exist for this membership in this period.
	first := mutationRequest(t,f,f.ketuaID,http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
		`{"status":"completed","reason":"Requesting membership completion"}`)
	if first.Code != http.StatusAccepted { t.Fatalf("authorized requester status=%d body=%s, want 202",first.Code,first.Body.String()) }
	for _, userID := range []string{psdmID,secretaryID} {
		competing := mutationRequest(t,f,userID,http.MethodPost,
			"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
			`{"status":"completed","reason":"Requesting membership completion"}`)
		if competing.Code != http.StatusConflict { t.Fatalf("competing requester %s status=%d body=%s, want 409",userID,competing.Code,competing.Body.String()) }
	}
	denied := mutationRequest(t,f,f.treasurerID,http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
		`{"status":"inactive","reason":"Unauthorized membership status change"}`)
	if denied.Code != http.StatusForbidden { t.Fatalf("unauthorized requester status=%d body=%s, want 403",denied.Code,denied.Body.String()) }

	var requestID string
	if err := f.db.QueryRow("SELECT id::text FROM organization.member_change_requests WHERE submitted_by=$1::uuid ORDER BY created_at DESC LIMIT 1", f.ketuaID).Scan(&requestID); err != nil { t.Fatal(err) }
	reject := mutationRequest(t,f,f.pembinaID,http.MethodPost,
		"/api/v1/organization/member-change-requests/"+requestID+"/decision",
		`{"decision":"reject","reason":"The submitted status change is not approved"}`)
	if reject.Code != http.StatusOK { t.Fatalf("rejection status=%d body=%s",reject.Code,reject.Body.String()) }
	var membershipStatus, requestStatus string
	if err := f.db.QueryRow("SELECT ms.status,cr.status FROM organization.member_change_requests cr JOIN organization.memberships ms ON ms.id=cr.membership_id WHERE cr.id=$1::uuid",requestID).Scan(&membershipStatus,&requestStatus); err != nil { t.Fatal(err) }
	if membershipStatus != "active" || requestStatus != "rejected" { t.Fatalf("rejected request changed active data: membership=%q request=%q",membershipStatus,requestStatus) }
}


func TestMembershipStatusRequestCanBeRevisedAndApproved(t *testing.T) {
	f := newMemberHTTPFixture(t)
	submit := mutationRequest(t,f,f.ketuaID,http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
		`{"status":"inactive","reason":"Requesting a temporary inactive status"}`)
	if submit.Code != http.StatusAccepted { t.Fatalf("submit status=%d body=%s",submit.Code,submit.Body.String()) }
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(),&request); err != nil { t.Fatal(err) }
	revision := mutationRequest(t,f,f.pembinaID,http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"needs_revision","reason":"Please clarify the intended membership end state"}`)
	if revision.Code != http.StatusOK { t.Fatalf("revision decision status=%d body=%s",revision.Code,revision.Body.String()) }
	edit := mutationRequest(t,f,f.ketuaID,http.MethodPut,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/changes/membership",
		`{"status":"completed","reason":"Clarifying that the membership period is complete"}`)
	if edit.Code != http.StatusOK { t.Fatalf("revision edit status=%d body=%s",edit.Code,edit.Body.String()) }
	resubmit := mutationRequest(t,f,f.ketuaID,http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/resubmit/membership",
		`{"reason":"Resubmitting the clarified membership completion request"}`)
	if resubmit.Code != http.StatusAccepted { t.Fatalf("resubmit status=%d body=%s",resubmit.Code,resubmit.Body.String()) }
	approve := mutationRequest(t,f,f.pembinaID,http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"approve","reason":"Pembina approves the clarified completion request"}`)
	if approve.Code != http.StatusOK { t.Fatalf("approval status=%d body=%s",approve.Code,approve.Body.String()) }
	var membershipStatus, requestStatus string
	if err := f.db.QueryRow("SELECT ms.status,cr.status FROM organization.member_change_requests cr JOIN organization.memberships ms ON ms.id=cr.membership_id WHERE cr.id=$1::uuid",request.RequestID).Scan(&membershipStatus,&requestStatus); err != nil { t.Fatal(err) }
	if membershipStatus != "completed" || requestStatus != "approved" { t.Fatalf("final membership=%q request=%q",membershipStatus,requestStatus) }
}


func TestDivisionPlacementExecutionIsPeriodBoundAtomicAndPreservesPositions(t *testing.T) {
	f := newMemberHTTPFixture(t)
	secretaryBPH := f.createRoleUser(t, "sekretaris_bph", "")
	unauthorizedPSDM := f.createRoleUser(t, "ketua_psdm", "")
	var fromDivision, otherSourceDivision, toDivision string
	for _, item := range []struct{ code, name string }{
		{fmt.Sprintf("move_from_%d", time.Now().UnixNano()), "Move From"},
		{fmt.Sprintf("move_other_%d", time.Now().UnixNano()), "Move Other Source"},
		{fmt.Sprintf("move_to_%d", time.Now().UnixNano()), "Move To"},
	} {
		var id string
		if err := f.db.QueryRow(`
			INSERT INTO organization.divisions (period_id,division_code,name,status)
			VALUES ($1::uuid,$2,$3,'active') RETURNING id::text
		`, f.periodID, item.code, item.name).Scan(&id); err != nil { t.Fatal(err) }
		if strings.HasPrefix(item.code, "move_from_") { fromDivision = id } else if strings.HasPrefix(item.code, "move_other_") { otherSourceDivision = id } else { toDivision = id }
	}
	for _, actor := range []struct{ name, userID string }{
		{"Ketua OSIS", f.ketuaID},
		{"Sekretaris BPH", secretaryBPH},
	} {
		capability := mutationRequest(t, f, actor.userID, http.MethodGet,
			"/api/v1/organization/division-placement/capability", "")
		if capability.Code != http.StatusOK {
			t.Fatalf("%s capability status=%d body=%s", actor.name, capability.Code, capability.Body.String())
		}
		var lookupName string
		if err := f.db.QueryRow("SELECT full_name FROM organization.members WHERE id=$1::uuid", f.targetID).Scan(&lookupName); err != nil { t.Fatal(err) }
		lookupRunes := []rune(lookupName)
		if len(lookupRunes) < 6 { t.Fatalf("fixture member name too short: %q", lookupName) }
		// Use the unique generated suffix so the target is not pushed out by the 10-result cap.
		lookupQuery := url.QueryEscape(string(lookupRunes[len(lookupRunes)-6:]))
		lookup := mutationRequest(t, f, actor.userID, http.MethodGet,
			"/api/v1/organization/division-placement/member-search?q="+lookupQuery, "")
		if lookup.Code != http.StatusOK { t.Fatalf("%s member search status=%d body=%s", actor.name, lookup.Code, lookup.Body.String()) }
		var lookupResult divisionPlacementMemberSearchResponse
		if err := json.Unmarshal(lookup.Body.Bytes(), &lookupResult); err != nil { t.Fatal(err) }
		foundTarget := false
		for _, item := range lookupResult.Items { if item.MemberID == f.targetID { foundTarget = true } }
		if !foundTarget || strings.Contains(lookup.Body.String(), "member_number") { t.Fatalf("%s lookup must return target identity only: %s", actor.name, lookup.Body.String()) }
		memberID := f.createMember(t, f.periodID, "active", false)
		var membershipID string
		if err := f.db.QueryRow(`
			SELECT id::text FROM organization.memberships
			WHERE member_id=$1::uuid AND period_id=$2::uuid
		`, memberID, f.periodID).Scan(&membershipID); err != nil { t.Fatal(err) }
		var positions []string
		for n := 0; n < 2; n++ {
			var positionID string
			code := fmt.Sprintf("move_pos_%d_%d", time.Now().UnixNano(), n)
			if err := f.db.QueryRow(`
				INSERT INTO organization.positions (period_id,position_code,name,status)
				VALUES ($1::uuid,$2,$3,'active') RETURNING id::text
			`, f.periodID, code, "Move Position").Scan(&positionID); err != nil { t.Fatal(err) }
			positions = append(positions, positionID)
			if _, err := f.db.Exec(`
				INSERT INTO organization.member_appointments
				  (membership_id,period_id,division_id,position_id,status,starts_on)
				VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,'active',CURRENT_DATE)
			`, membershipID, f.periodID, map[bool]string{true: fromDivision, false: otherSourceDivision}[n == 0], positionID); err != nil { t.Fatal(err) }
		}
		optionsResponse := mutationRequest(t, f, actor.userID, http.MethodGet,
			"/api/v1/organization/members/"+memberID+"/division-placement", "")
		if optionsResponse.Code != http.StatusOK {
			t.Fatalf("%s placement options status=%d body=%s", actor.name, optionsResponse.Code, optionsResponse.Body.String())
		}
		var options divisionPlacementOptionsResponse
		if err := json.Unmarshal(optionsResponse.Body.Bytes(), &options); err != nil { t.Fatal(err) }
		if options.MemberID != memberID || len(options.Appointments) != 2 || len(options.Divisions) < 3 {
			t.Fatalf("%s placement options incomplete: member=%s appointments=%d divisions=%d",
				actor.name, options.MemberID, len(options.Appointments), len(options.Divisions))
		}

		response := mutationRequest(t, f, actor.userID, http.MethodPost,
			"/api/v1/organization/members/"+memberID+"/change-requests/division-placement",
			fmt.Sprintf(`{"division_id":%q,"reason":"Moving all active appointments after organizational review"}`, toDivision))
		if response.Code != http.StatusOK { t.Fatalf("%s execution status=%d body=%s", actor.name, response.Code, response.Body.String()) }
		var result changeRequestResponse
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil { t.Fatal(err) }
		if result.Status != "applied" { t.Fatalf("%s result=%+v", actor.name, result) }

		var activeCount, endedCount, correctCount int
		if err := f.db.QueryRow(`
			SELECT COUNT(*) FILTER (WHERE status='active'),
			       COUNT(*) FILTER (WHERE status='ended'),
			       COUNT(*) FILTER (WHERE status='active' AND division_id=$2::uuid
			                         AND position_id IN ($3::uuid,$4::uuid))
			FROM organization.member_appointments
			WHERE membership_id=$1::uuid AND period_id=$5::uuid
		`, membershipID, toDivision, positions[0], positions[1], f.periodID).Scan(&activeCount,&endedCount,&correctCount); err != nil { t.Fatal(err) }
		if activeCount != 2 || endedCount != 2 || correctCount != 2 {
			t.Fatalf("%s move did not transition all appointments preserving positions: active=%d ended=%d correct=%d", actor.name, activeCount, endedCount, correctCount)
		}
		var requiresApproval bool
		if err := f.db.QueryRow("SELECT requires_approval FROM organization.member_change_requests WHERE id=$1::uuid", result.RequestID).Scan(&requiresApproval); err != nil { t.Fatal(err) }
		if requiresApproval { t.Fatalf("%s division move unexpectedly requires approval", actor.name) }
		var before, after []byte
		if err := f.db.QueryRow(`
			SELECT before_values,after_values FROM organization.member_change_request_events
			WHERE request_id=$1::uuid AND event_type='applied'
		`, result.RequestID).Scan(&before,&after); err != nil { t.Fatal(err) }
		if !json.Valid(before) || !json.Valid(after) { t.Fatalf("%s snapshots are invalid JSON", actor.name) }
	}

	deniedCapability := mutationRequest(t, f, unauthorizedPSDM, http.MethodGet,
		"/api/v1/organization/division-placement/capability", "")
	if deniedCapability.Code != http.StatusForbidden {
		t.Fatalf("PSDM capability status=%d body=%s, want 403", deniedCapability.Code, deniedCapability.Body.String())
	}
	deniedSearch := mutationRequest(t, f, unauthorizedPSDM, http.MethodGet,
		"/api/v1/organization/division-placement/member-search?q=an", "")
	if deniedSearch.Code != http.StatusForbidden { t.Fatalf("PSDM member search status=%d body=%s, want 403", deniedSearch.Code, deniedSearch.Body.String()) }
	deniedOptions := mutationRequest(t, f, unauthorizedPSDM, http.MethodGet,
		"/api/v1/organization/members/"+f.targetID+"/division-placement", "")
	if deniedOptions.Code != http.StatusForbidden {
		t.Fatalf("PSDM placement options status=%d body=%s, want 403", deniedOptions.Code, deniedOptions.Body.String())
	}
	denied := mutationRequest(t, f, unauthorizedPSDM, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/division-placement",
		fmt.Sprintf(`{"division_id":%q,"reason":"Attempting an unauthorized division placement"}`, toDivision))
	if denied.Code != http.StatusForbidden { t.Fatalf("PSDM executor status=%d body=%s, want 403", denied.Code, denied.Body.String()) }
}


func TestMemberPeriodWriteLockRejectsArchivedPeriod(t *testing.T) {
	f := newMemberHTTPFixture(t)
	var archivedPeriodID string
	code := fmt.Sprintf("m_arch_%08d", time.Now().UnixNano()%100000000)
	if err := f.db.QueryRow(`
		INSERT INTO organization.periods (period_code,name,starts_on,status)
		VALUES ($1,'Archived member lock test',CURRENT_DATE,'draft')
		RETURNING id::text
	`, code).Scan(&archivedPeriodID); err != nil {
		t.Fatalf("create member lock period: %v", err)
	}
	if err := archivePeriodFixture(context.Background(), f.db, archivedPeriodID); err != nil {
		t.Fatalf("archive member lock period through lifecycle: %v", err)
	}
	tx, err := f.db.Begin()
	if err != nil { t.Fatal(err) }
	defer func() { _ = tx.Rollback() }()
	if err := lockWritableMemberPeriod(context.Background(), tx, archivedPeriodID); err != errMemberWritablePeriodArchived {
		t.Fatalf("lock archived period error=%v, want %v", err, errMemberWritablePeriodArchived)
	}
}

func TestChangeRequestPeriodLockRejectsArchivedPeriod(t *testing.T) {
	f := newMemberHTTPFixture(t)
	code := fmt.Sprintf("m_req_arch_%08d", time.Now().UnixNano()%100000000)
	var archivedPeriodID, memberID, membershipID, requestID string
	if err := f.db.QueryRow(`
		INSERT INTO organization.periods (period_code,name,starts_on,status)
		VALUES ($1,'Archived change request lock test',CURRENT_DATE,'draft')
		RETURNING id::text
	`, code).Scan(&archivedPeriodID); err != nil {
		t.Fatalf("create archived period: %v", err)
	}
	memberID = f.createMemberRecord(t, "active")
	if err := f.db.QueryRow(`
		INSERT INTO organization.memberships (member_id,period_id,status,starts_on)
		VALUES ($1::uuid,$2::uuid,'active',CURRENT_DATE)
		RETURNING id::text
	`, memberID, archivedPeriodID).Scan(&membershipID); err != nil {
		t.Fatalf("create archived-period membership: %v", err)
	}
	if err := archivePeriodFixture(context.Background(), f.db, archivedPeriodID); err != nil {
		t.Fatalf("archive change-request test period: %v", err)
	}
	if err := f.db.QueryRow(`
		INSERT INTO organization.member_change_requests
			(membership_id,period_id,submitted_by,requested_changes,reason,requires_approval,status,submitted_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,jsonb_build_object('membership_status','inactive'),
			'Archived-period lock test',TRUE,'awaiting_approval',CURRENT_TIMESTAMP)
		RETURNING id::text
	`, membershipID, archivedPeriodID, f.ketuaID).Scan(&requestID); err != nil {
		t.Fatalf("create archived-period change request: %v", err)
	}
	tx, err := f.db.Begin()
	if err != nil { t.Fatal(err) }
	defer func() { _ = tx.Rollback() }()
	if _, err := lockChangeRequestWritablePeriod(context.Background(), tx, requestID); err != errMemberWritablePeriodArchived {
		t.Fatalf("lock archived change-request period error=%v, want %v", err, errMemberWritablePeriodArchived)
	}
}

func TestMemberPeriodWriteLockSerializesOnPeriodRow(t *testing.T) {
	f := newMemberHTTPFixture(t)
	f.db.SetMaxOpenConns(3)
	var draftPeriodID string
	if err := f.db.QueryRow(`
		SELECT ms.period_id::text
		FROM organization.memberships ms
		WHERE ms.member_id=$1::uuid
	`, f.outsideID).Scan(&draftPeriodID); err != nil {
		t.Fatalf("resolve draft period: %v", err)
	}
	closer, err := f.db.Begin()
	if err != nil { t.Fatal(err) }
	defer func() { _ = closer.Rollback() }()
	var status string
	if err := closer.QueryRow(`
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, draftPeriodID).Scan(&status); err != nil {
		t.Fatalf("lock parent period: %v", err)
	}
	if status != "draft" { t.Fatalf("fixture period status=%q, want draft", status) }

	writer, err := f.db.Begin()
	if err != nil { t.Fatal(err) }
	defer func() { _ = writer.Rollback() }()
	var writerPID int
	if err := writer.QueryRow("SELECT pg_backend_pid()").Scan(&writerPID); err != nil {
		t.Fatalf("resolve writer backend: %v", err)
	}
	result := make(chan error, 1)
	go func() {
		result <- lockWritableMemberPeriod(context.Background(), writer, draftPeriodID)
	}()

	deadline := time.Now().Add(3 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var isWaiting bool
		if err := f.db.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE pid=$1 AND wait_event_type='Lock'
			)
		`, writerPID).Scan(&isWaiting); err != nil {
			t.Fatalf("inspect writer lock wait: %v", err)
		}
		if isWaiting { waiting = true; break }
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("member writer did not wait for the authoritative period row lock")
	}
	if err := archivePeriodFixtureTx(context.Background(), closer, draftPeriodID); err != nil {
		t.Fatalf("archive period while holding parent lock: %v", err)
	}
	if err := closer.Commit(); err != nil { t.Fatalf("commit period archival: %v", err) }
	select {
	case err := <-result:
		if err != errMemberWritablePeriodArchived {
			t.Fatalf("member writer after archival won parent lock=%v, want %v", err, errMemberWritablePeriodArchived)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("member writer did not resume after period archival committed")
	}
	if err := writer.Rollback(); err != nil { t.Fatalf("rollback writer transaction: %v", err) }
	var finalStatus string
	if err := f.db.QueryRow("SELECT status FROM organization.periods WHERE id=$1::uuid", draftPeriodID).Scan(&finalStatus); err != nil {
		t.Fatalf("read period status after close race: %v", err)
	}
	if finalStatus != "archived" { t.Fatalf("period status=%q after close race, want archived", finalStatus) }
}

func TestMemberPeriodWriteLockAllowsActivePeriod(t *testing.T) {
	f := newMemberHTTPFixture(t)
	var activePeriodID string
	err := f.db.QueryRowContext(context.Background(),
		"SELECT id::text FROM organization.periods WHERE status='active' ORDER BY starts_on DESC LIMIT 1",
	).Scan(&activePeriodID)
	if errors.Is(err, sql.ErrNoRows) {
		t.Skip("no active period fixture exists in the isolated integration database")
	}
	if err != nil {
		t.Fatalf("resolve active period fixture: %v", err)
	}
	tx, err := f.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockWritableMemberPeriod(context.Background(), tx, activePeriodID); err != nil {
		t.Fatalf("lockWritableMemberPeriod(active) error=%v, want nil", err)
	}
}

func TestMemberAppliedMutationPersistsAuthenticatedActorAudit(t *testing.T) {
	f := newMemberHTTPFixture(t)

	response := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Actor Audit Member","reason":"Verifying authenticated actor provenance in audit history"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("mutation status=%d body=%s, want 200", response.Code, response.Body.String())
	}
	var result changeRequestResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}

	var domainActorID string
	if err := f.db.QueryRow(`
		SELECT actor_user_id::text
		FROM organization.member_change_request_events
		WHERE request_id=$1::uuid AND event_type='applied'
	`, result.RequestID).Scan(&domainActorID); err != nil {
		t.Fatalf("read member domain event actor: %v", err)
	}
	if domainActorID != f.ketuaID {
		t.Fatalf("domain event actor=%q, want authenticated Ketua actor %q", domainActorID, f.ketuaID)
	}

	var auditActorID, actorType, action, entityType, entityID, reasonCode string
	if err := f.db.QueryRow(`
		SELECT actor_user_id::text,actor_type,action,entity_type,entity_id::text,reason_code
		FROM audit.events
		WHERE entity_type='member_change_request' AND entity_id=$1::uuid
	`, result.RequestID).Scan(&auditActorID, &actorType, &action, &entityType, &entityID, &reasonCode); err != nil {
		t.Fatalf("read immutable member audit event: %v", err)
	}
	if auditActorID != f.ketuaID || actorType != "user" ||
		action != "member.change.applied" || entityType != "member_change_request" ||
		entityID != result.RequestID || reasonCode != "authorized_direct_mutation" {
		t.Fatalf("unexpected member audit provenance: actor=%q type=%q action=%q entity=%q/%q reason=%q",
			auditActorID, actorType, action, entityType, entityID, reasonCode)
	}
}


func TestMembershipMutationRejectsInactiveActorAndMembership(t *testing.T) {
	t.Run("inactive actor", func(t *testing.T) {
		f := newMemberHTTPFixture(t)
		if _, err := f.db.Exec("UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", f.ketuaID); err != nil { t.Fatal(err) }
		response := mutationRequest(t, f, f.ketuaID, http.MethodPost,
			"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
			`{"status":"inactive","reason":"Requesting an inactive membership status"}`)
		if response.Code != http.StatusForbidden && response.Code != http.StatusUnauthorized {
			t.Fatalf("inactive actor status=%d body=%s, want authorization denial", response.Code, response.Body.String())
		}
		var count int
		if err := f.db.QueryRow("SELECT COUNT(*) FROM organization.member_change_requests WHERE submitted_by=$1::uuid", f.ketuaID).Scan(&count); err != nil { t.Fatal(err) }
		if count != 0 { t.Fatalf("inactive actor created %d change requests", count) }
	})
	t.Run("inactive membership", func(t *testing.T) {
		f := newMemberHTTPFixture(t)
		if _, err := f.db.Exec("UPDATE organization.memberships SET status='inactive' WHERE member_id=$1::uuid AND period_id=$2::uuid", f.targetID, f.periodID); err != nil { t.Fatal(err) }
		response := mutationRequest(t, f, f.ketuaID, http.MethodPost,
			"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
			`{"status":"completed","reason":"Requesting completion of membership"}`)
		if response.Code != http.StatusForbidden {
			t.Fatalf("inactive membership submission status=%d body=%s, want 403", response.Code, response.Body.String())
		}
	})
	t.Run("future membership is not currently eligible", func(t *testing.T) {
		f := newMemberHTTPFixture(t)
		if _, err := f.db.Exec(`
			UPDATE organization.memberships
			SET starts_on=CURRENT_DATE+1,ends_on=NULL
			WHERE member_id=$1::uuid AND period_id=$2::uuid
		`, f.targetID, f.periodID); err != nil { t.Fatal(err) }
		response := mutationRequest(t, f, f.ketuaID, http.MethodPost,
			"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
			`{"status":"completed","reason":"Requesting completion of future membership"}`)
		if response.Code != http.StatusNotFound {
			t.Fatalf("future membership submission status=%d body=%s, want 404", response.Code, response.Body.String())
		}
		var count int
		if err := f.db.QueryRow("SELECT COUNT(*) FROM organization.member_change_requests WHERE membership_id=(SELECT id FROM organization.memberships WHERE member_id=$1::uuid AND period_id=$2::uuid)", f.targetID, f.periodID).Scan(&count); err != nil { t.Fatal(err) }
		if count != 0 { t.Fatalf("future membership created %d change requests", count) }
	})
	t.Run("expired membership is not currently eligible", func(t *testing.T) {
		f := newMemberHTTPFixture(t)
		if _, err := f.db.Exec(`
			UPDATE organization.memberships
			SET starts_on=NULL,ends_on=CURRENT_DATE-1
			WHERE member_id=$1::uuid AND period_id=$2::uuid
		`, f.targetID, f.periodID); err != nil { t.Fatal(err) }
		response := mutationRequest(t, f, f.ketuaID, http.MethodPost,
			"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
			`{"status":"completed","reason":"Requesting completion of expired membership"}`)
		if response.Code != http.StatusNotFound {
			t.Fatalf("expired membership submission status=%d body=%s, want 404", response.Code, response.Body.String())
		}
		var count int
		if err := f.db.QueryRow("SELECT COUNT(*) FROM organization.member_change_requests WHERE membership_id=(SELECT id FROM organization.memberships WHERE member_id=$1::uuid AND period_id=$2::uuid)", f.targetID, f.periodID).Scan(&count); err != nil { t.Fatal(err) }
		if count != 0 { t.Fatalf("expired membership created %d change requests", count) }
	})
	t.Run("same-day membership boundaries remain inclusive", func(t *testing.T) {
		f := newMemberHTTPFixture(t)
		if _, err := f.db.Exec(`
			UPDATE organization.memberships
			SET starts_on=CURRENT_DATE,ends_on=CURRENT_DATE
			WHERE member_id=$1::uuid AND period_id=$2::uuid
		`, f.targetID, f.periodID); err != nil { t.Fatal(err) }
		response := mutationRequest(t, f, f.ketuaID, http.MethodPost,
			"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
			`{"status":"completed","reason":"Requesting completion on inclusive membership boundary"}`)
		if response.Code != http.StatusAccepted {
			t.Fatalf("same-day membership submission status=%d body=%s, want 202", response.Code, response.Body.String())
		}
	})
}

func TestMembershipReviewAndCancellationSerializeWithoutDoubleTransition(t *testing.T) {
	f := newMemberHTTPFixture(t)
	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
		`{"status":"inactive","reason":"Requesting a temporary inactive status"}`)
	if submit.Code != http.StatusAccepted { t.Fatalf("submit status=%d body=%s", submit.Code, submit.Body.String()) }
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil { t.Fatal(err) }

	start := make(chan struct{})
	type outcome struct { name string; status int; body string }
	results := make(chan outcome, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		response := mutationRequest(t, f, f.pembinaID, http.MethodPost,
			"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
			`{"decision":"approve","reason":"Approving the membership status change"}`)
		results <- outcome{name:"approval", status:response.Code, body:response.Body.String()}
	}()
	go func() {
		defer wg.Done()
		<-start
		response := mutationRequest(t, f, f.ketuaID, http.MethodPost,
			"/api/v1/organization/member-change-requests/"+request.RequestID+"/cancel",
			`{"reason":"Cancelling the pending membership status change"}`)
		results <- outcome{name:"cancellation", status:response.Code, body:response.Body.String()}
	}()
	close(start)
	wg.Wait()
	close(results)
	successes, conflicts := 0, 0
	for result := range results {
		if result.status == http.StatusOK || result.status == http.StatusAccepted { successes++
		} else if result.status == http.StatusConflict || result.status == http.StatusNotFound { conflicts++
		} else { t.Fatalf("%s returned unexpected status=%d body=%s", result.name, result.status, result.body) }
	}
	if successes != 1 || conflicts != 1 { t.Fatalf("race outcomes successes=%d non-successes=%d, want exactly one winner and one terminal loser", successes, conflicts) }
	var requestStatus, membershipStatus string
	if err := f.db.QueryRow("SELECT cr.status,ms.status FROM organization.member_change_requests cr JOIN organization.memberships ms ON ms.id=cr.membership_id WHERE cr.id=$1::uuid", request.RequestID).Scan(&requestStatus, &membershipStatus); err != nil { t.Fatal(err) }
	if requestStatus == "approved" {
		if membershipStatus != "inactive" { t.Fatalf("approved request left membership status=%q, want inactive", membershipStatus) }
	} else if requestStatus == "cancelled" {
		if membershipStatus != "active" { t.Fatalf("cancelled request changed membership status=%q, want active", membershipStatus) }
	} else { t.Fatalf("unexpected terminal request status=%q membership=%q", requestStatus, membershipStatus) }
}


func TestMemberMutationRoutesRejectUntrustedOrigins(t *testing.T) {
	f := newMemberHTTPFixture(t)
	authorization, err := authz.NewServiceWithConfig(f.db, authz.Config{
		KetuaPositionCode: f.ketuaPositionCode,
		WakilPositionCode: "wakil_ketua_osis",
	})
	if err != nil { t.Fatal(err) }
	guard, err := authn.NewOriginGuard([]string{"https://oweb.example"}, "test")
	if err != nil { t.Fatal(err) }
	handler, err := NewHandler(f.db, memberSessionStub{principal: session.Principal{UserID: f.ketuaID}}, authorization, guard.Wrap)
	if err != nil { t.Fatal(err) }
	mux := http.NewServeMux()
	handler.Register(mux)

	memberID := f.targetID
	requestID := "11111111-1111-4111-8111-111111111111"
	routes := []struct{ method, path string }{
		{http.MethodPost, "/api/v1/organization/members/" + memberID + "/change-requests/division-placement"},
		{http.MethodPost, "/api/v1/organization/members/" + memberID + "/change-requests/profile"},
		{http.MethodPost, "/api/v1/organization/members/" + memberID + "/change-requests/number"},
		{http.MethodPost, "/api/v1/organization/members/" + memberID + "/change-requests/membership"},
		{http.MethodPut, "/api/v1/organization/member-change-requests/" + requestID + "/changes/membership"},
		{http.MethodPost, "/api/v1/organization/member-change-requests/" + requestID + "/resubmit/membership"},
		{http.MethodPost, "/api/v1/organization/member-change-requests/" + requestID + "/decision"},
		{http.MethodPost, "/api/v1/organization/member-change-requests/" + requestID + "/cancel"},
		{http.MethodPost, "/api/v1/organization/member-change-requests/" + requestID + "/resubmit/profile"},
		{http.MethodPost, "/api/v1/organization/member-change-requests/" + requestID + "/resubmit/number"},
		{http.MethodPut, "/api/v1/organization/member-change-requests/" + requestID + "/changes/profile"},
		{http.MethodPut, "/api/v1/organization/member-change-requests/" + requestID + "/changes/number"},
	}
	for _, route := range routes {
		request := httptest.NewRequest(route.method, route.path, strings.NewReader("{}"))
		request.Header.Set("Origin", "https://attacker.example")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "member-origin-test-session"})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Errorf("%s %s status=%d body=%s, want 403 for untrusted origin", route.method, route.path, response.Code, response.Body.String())
		}
	}

	trustedRequest := httptest.NewRequest(http.MethodPost,
		"/api/v1/organization/members/"+memberID+"/change-requests/profile",
		strings.NewReader(`{"full_name":"Trusted Origin Member","reason":"Verifying trusted origin mutation access"}`))
	trustedRequest.Header.Set("Origin", "https://oweb.example")
	trustedRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "member-origin-test-session"})
	trustedResponse := httptest.NewRecorder()
	mux.ServeHTTP(trustedResponse, trustedRequest)
	if trustedResponse.Code != http.StatusOK {
		t.Fatalf("trusted origin mutation status=%d body=%s, want 200", trustedResponse.Code, trustedResponse.Body.String())
	}
}
