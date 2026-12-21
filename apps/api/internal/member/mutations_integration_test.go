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
	var originalName string
	if err:=f.db.QueryRow("SELECT full_name FROM organization.members WHERE id=$1::uuid",f.targetID).Scan(&originalName);err!=nil {t.Fatal(err)}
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
	var beforeRaw, afterRaw []byte
	if err := f.db.QueryRow("SELECT before_values,after_values FROM organization.member_change_request_events WHERE request_id=$1::uuid AND event_type='applied'", submitted.RequestID).Scan(&beforeRaw,&afterRaw); err != nil { t.Fatal(err) }
	var before, after map[string]string
	if err := json.Unmarshal(beforeRaw,&before); err != nil { t.Fatal(err) }
	if err := json.Unmarshal(afterRaw,&after); err != nil { t.Fatal(err) }
	if before["full_name"] != originalName || after["full_name"] != "Updated Integration Member" {
		t.Fatalf("applied snapshots before=%v after=%v",before,after)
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


func TestMemberChangeRequestRevisionResubmissionAndCancellation(t *testing.T) {
	f := newMemberHTTPFixture(t)
	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/number",
		`{"member_number":"REV-2026-02","reason":"Correcting the member number"}`)
	if submit.Code != http.StatusAccepted { t.Fatalf("submit status=%d body=%s",submit.Code,submit.Body.String()) }
	var request changeRequestResponse
	if err:=json.Unmarshal(submit.Body.Bytes(),&request);err!=nil {t.Fatal(err)}

	revision:=mutationRequest(t,f,f.pembinaID,http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"needs_revision","reason":"Please provide the supporting membership record"}`)
	if revision.Code!=http.StatusOK {t.Fatalf("revision status=%d body=%s",revision.Code,revision.Body.String())}
	edit:=mutationRequest(t,f,f.ketuaID,http.MethodPut,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/changes/number",
		`{"member_number":"REV-2026-02-UPDATED","reason":"Correcting the number as requested by Pembina"}`)
	if edit.Code!=http.StatusOK {t.Fatalf("revision edit status=%d body=%s",edit.Code,edit.Body.String())}
	resubmit:=mutationRequest(t,f,f.ketuaID,http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/resubmit/number",
		`{"reason":"The supporting membership record has now been checked"}`)
	if resubmit.Code!=http.StatusAccepted {t.Fatalf("resubmit status=%d body=%s",resubmit.Code,resubmit.Body.String())}
	cancel:=mutationRequest(t,f,f.ketuaID,http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/cancel",
		`{"reason":"The correction is no longer required"}`)
	if cancel.Code!=http.StatusOK {t.Fatalf("cancel status=%d body=%s",cancel.Code,cancel.Body.String())}
	cancelAgain:=mutationRequest(t,f,f.ketuaID,http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/cancel",
		`{"reason":"Trying to cancel the final request again"}`)
	if cancelAgain.Code!=http.StatusConflict {t.Fatalf("second cancel status=%d body=%s, want 409",cancelAgain.Code,cancelAgain.Body.String())}
	var status string
	if err:=f.db.QueryRow("SELECT status FROM organization.member_change_requests WHERE id=$1::uuid",request.RequestID).Scan(&status);err!=nil {t.Fatal(err)}
	if status!="cancelled" {t.Fatalf("final request status=%s, want cancelled",status)}
	var requested []byte
	if err:=f.db.QueryRow("SELECT requested_changes FROM organization.member_change_requests WHERE id=$1::uuid",request.RequestID).Scan(&requested);err!=nil {t.Fatal(err)}
	var revised map[string]string
	if err:=json.Unmarshal(requested,&revised);err!=nil {t.Fatal(err)}
	if revised["member_number"]!="REV-2026-02-UPDATED" {t.Fatalf("revised request values=%v",revised)}
}

func TestMemberChangeRequestSubmitterCannotApproveOwnRequest(t *testing.T) {
	f:=newMemberHTTPFixture(t)
	var pembinaRoleID string
	if err:=f.db.QueryRow("SELECT id::text FROM access.roles WHERE role_code='pembina'").Scan(&pembinaRoleID);err!=nil {t.Fatal(err)}
	if _,err:=f.db.Exec("INSERT INTO access.user_role_assignments (user_id,role_id,scope_type,period_id) VALUES ($1::uuid,$2::uuid,'period',$3::uuid)",f.ketuaID,pembinaRoleID,f.periodID);err!=nil {t.Fatal(err)}
	submit:=mutationRequest(t,f,f.ketuaID,http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Self Approval Attempt","reason":"Testing separation of duties"}`)
	if submit.Code!=http.StatusAccepted {t.Fatalf("submit status=%d body=%s",submit.Code,submit.Body.String())}
	var request changeRequestResponse
	if err:=json.Unmarshal(submit.Body.Bytes(),&request);err!=nil {t.Fatal(err)}
	approve:=mutationRequest(t,f,f.ketuaID,http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"approve","reason":"Trying to approve my own submitted change"}`)
	if approve.Code!=http.StatusConflict {t.Fatalf("self approval status=%d body=%s, want 409",approve.Code,approve.Body.String())}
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


func TestMemberChangeRequestRejectsCrossPeriodTargetsAndNonOwnerCancellation(t *testing.T) {
	f:=newMemberHTTPFixture(t)
	outside:=mutationRequest(t,f,f.ketuaID,http.MethodPost,
		"/api/v1/organization/members/"+f.outsideID+"/change-requests/profile",
		`{"full_name":"Cross Period Attempt","reason":"Attempting a cross period update"}`)
	if outside.Code!=http.StatusForbidden {
		t.Fatalf("cross-period submission status=%d body=%s, want 403",outside.Code,outside.Body.String())
	}
	submit:=mutationRequest(t,f,f.ketuaID,http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Owner Cancellation Test","reason":"Testing cancellation ownership"}`)
	if submit.Code!=http.StatusAccepted {t.Fatalf("submit status=%d body=%s",submit.Code,submit.Body.String())}
	var request changeRequestResponse
	if err:=json.Unmarshal(submit.Body.Bytes(),&request);err!=nil {t.Fatal(err)}
	nonOwner:=mutationRequest(t,f,f.pembinaID,http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/cancel",
		`{"reason":"Trying to cancel another user's request"}`)
	if nonOwner.Code!=http.StatusForbidden {
		t.Fatalf("non-owner cancellation status=%d body=%s, want 403",nonOwner.Code,nonOwner.Body.String())
	}
}


func TestMemberChangeRequestReadViewsSeparateSubmitterAndPembinaScope(t *testing.T) {
	f := newMemberHTTPFixture(t)
	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Read Queue Test Member","reason":"Testing private request history"}`)
	if submit.Code != http.StatusAccepted {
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
	if secondSubmit.Code != http.StatusAccepted {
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
	var mineResult changeRequestListResponse
	if err := json.Unmarshal(mine.Body.Bytes(), &mineResult); err != nil {
		t.Fatal(err)
	}
	if mineResult.Total != 1 || len(mineResult.Items) != 1 || mineResult.Items[0].RequestID != request.RequestID {
		t.Fatalf("unexpected submitter history: %+v", mineResult)
	}

	queue := mutationRequest(t, f, f.pembinaID, http.MethodGet,
		"/api/v1/organization/member-change-requests/review-queue", "")
	if queue.Code != http.StatusOK {
		t.Fatalf("Pembina review queue status=%d body=%s", queue.Code, queue.Body.String())
	}
	var queueResult changeRequestListResponse
	if err := json.Unmarshal(queue.Body.Bytes(), &queueResult); err != nil {
		t.Fatal(err)
	}
	foundInQueue := false
	for _, item := range queueResult.Items {
		if item.RequestID == request.RequestID {
			foundInQueue = true
			break
		}
	}
	if !foundInQueue {
		t.Fatalf("submitted request missing from Pembina queue: %+v", queueResult)
	}
	foundSecondInQueue := false
	for _, item := range queueResult.Items {
		if item.RequestID == secondRequest.RequestID {
			foundSecondInQueue = true
			break
		}
	}
	if !foundSecondInQueue {
		t.Fatalf("second officer request missing from Pembina queue: %+v", queueResult)
	}

	denied := mutationRequest(t, f, f.ketuaID, http.MethodGet,
		"/api/v1/organization/member-change-requests/review-queue", "")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("non-Pembina review queue status=%d body=%s, want 403", denied.Code, denied.Body.String())
	}
}


func TestMemberChangeApprovalRollsBackWhenAuditWriteFails(t *testing.T) {
	f := newMemberHTTPFixture(t)
	var originalName string
	if err := f.db.QueryRow("SELECT full_name FROM organization.members WHERE id=$1::uuid", f.targetID).Scan(&originalName); err != nil {
		t.Fatal(err)
	}

	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Must Not Be Applied","reason":"Testing rollback after audit failure"}`)
	if submit.Code != http.StatusAccepted {
		t.Fatalf("submit status=%d body=%s", submit.Code, submit.Body.String())
	}
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil {
		t.Fatal(err)
	}

	// Force the final audit insert to fail after the service has attempted
	// the member update, request decision, and immutable event writes.
	_, err := f.db.Exec(`
		CREATE OR REPLACE FUNCTION public.reject_member_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'forced audit failure for atomicity test';
		END;
		$$;
		CREATE TRIGGER reject_member_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW
		WHEN (NEW.action = 'member.change_request.approved')
		EXECUTE FUNCTION public.reject_member_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install audit failure trigger: %v", err)
	}
	defer func() {
		_, _ = f.db.Exec("DROP TRIGGER IF EXISTS reject_member_audit_for_test ON audit.events")
		_, _ = f.db.Exec("DROP FUNCTION IF EXISTS public.reject_member_audit_for_test()")
	}()

	approve := mutationRequest(t, f, f.pembinaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"approve","reason":"Approving after review of supporting records"}`)
	if approve.Code != http.StatusServiceUnavailable {
		t.Fatalf("approval status=%d body=%s, want 503 when audit storage fails", approve.Code, approve.Body.String())
	}

	var currentName, status string
	if err := f.db.QueryRow("SELECT full_name FROM organization.members WHERE id=$1::uuid", f.targetID).Scan(&currentName); err != nil {
		t.Fatal(err)
	}
	if currentName != originalName {
		t.Fatalf("member update escaped failed transaction: got %q want %q", currentName, originalName)
	}
	var appliedAt bool
	if err := f.db.QueryRow("SELECT status, applied_at IS NOT NULL FROM organization.member_change_requests WHERE id=$1::uuid", request.RequestID).Scan(&status, &appliedAt); err != nil {
		t.Fatal(err)
	}
	if status != "awaiting_approval" || appliedAt {
		t.Fatalf("request decision escaped failed transaction: status=%s applied=%v", status, appliedAt)
	}
	var eventCount int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM organization.member_change_request_events WHERE request_id=$1::uuid", request.RequestID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if eventCount != 1 {
		t.Fatalf("partial decision events escaped failed transaction: got %d want only the original submitted event", eventCount)
	}
}


func TestMemberChangeDecisionAndCancellationSerializeOnRequestRow(t *testing.T) {
	f := newMemberHTTPFixture(t)
	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/profile",
		`{"full_name":"Concurrent Transition Member","reason":"Testing concurrent request transitions"}`)
	if submit.Code != http.StatusAccepted {
		t.Fatalf("submit status=%d body=%s", submit.Code, submit.Body.String())
	}
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	type result struct {
		name string
		code int
		body string
	}
	results := make(chan result, 2)
	go func() {
		<-start
		response := mutationRequest(t, f, f.pembinaID, http.MethodPost,
			"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
			`{"decision":"approve","reason":"Pembina reviewed the concurrent request"}`)
		results <- result{name: "approval", code: response.Code, body: response.Body.String()}
	}()
	go func() {
		<-start
		response := mutationRequest(t, f, f.ketuaID, http.MethodPost,
			"/api/v1/organization/member-change-requests/"+request.RequestID+"/cancel",
			`{"reason":"Submitter attempted concurrent cancellation"}`)
		results <- result{name: "cancellation", code: response.Code, body: response.Body.String()}
	}()
	close(start)

	first, second := <-results, <-results
	codes := map[string]int{first.name: first.code, second.name: second.code}
	if !((codes["approval"] == http.StatusOK && codes["cancellation"] == http.StatusConflict) ||
		(codes["approval"] == http.StatusConflict && codes["cancellation"] == http.StatusOK)) {
		t.Fatalf("expected exactly one transition to win and the other to conflict; approval=%d (%s), cancellation=%d (%s)",
			codes["approval"], first.body, codes["cancellation"], second.body)
	}

	var status string
	var decisionCount, cancellationCount int
	if err := f.db.QueryRow("SELECT status FROM organization.member_change_requests WHERE id=$1::uuid", request.RequestID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow("SELECT COUNT(*) FILTER (WHERE event_type IN ('approved','rejected','revision_requested')), COUNT(*) FILTER (WHERE event_type='cancelled') FROM organization.member_change_request_events WHERE request_id=$1::uuid", request.RequestID).Scan(&decisionCount, &cancellationCount); err != nil {
		t.Fatal(err)
	}
	if decisionCount+cancellationCount != 1 {
		t.Fatalf("expected exactly one terminal transition event, got decisions=%d cancellations=%d", decisionCount, cancellationCount)
	}
	if (status == "approved" && (decisionCount != 1 || cancellationCount != 0)) ||
		(status == "cancelled" && (decisionCount != 0 || cancellationCount != 1)) {
		t.Fatalf("final status %q does not match terminal event counts: decisions=%d cancellations=%d", status, decisionCount, cancellationCount)
	}
	if status != "approved" && status != "cancelled" {
		t.Fatalf("unexpected final status after concurrent transition: %q", status)
	}
}


func TestMemberChangeRequestCanBeApprovedAfterRevisionAndResubmission(t *testing.T) {
	f := newMemberHTTPFixture(t)
	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/number",
		`{"member_number":"REV-APPROVE-01","reason":"Correcting the official member number"}`)
	if submit.Code != http.StatusAccepted {
		t.Fatalf("submit status=%d body=%s", submit.Code, submit.Body.String())
	}
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil {
		t.Fatal(err)
	}

	revision := mutationRequest(t, f, f.pembinaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"needs_revision","reason":"Please verify the supporting member register"}`)
	if revision.Code != http.StatusOK {
		t.Fatalf("revision status=%d body=%s", revision.Code, revision.Body.String())
	}
	edit := mutationRequest(t, f, f.ketuaID, http.MethodPut,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/changes/number",
		`{"member_number":"REV-APPROVE-02","reason":"Updated the number after checking the register"}`)
	if edit.Code != http.StatusOK {
		t.Fatalf("revision edit status=%d body=%s", edit.Code, edit.Body.String())
	}
	resubmit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/resubmit/number",
		`{"reason":"The corrected number now matches the member register"}`)
	if resubmit.Code != http.StatusAccepted {
		t.Fatalf("resubmit status=%d body=%s", resubmit.Code, resubmit.Body.String())
	}

	approve := mutationRequest(t, f, f.pembinaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"approve","reason":"The revised member number is verified and approved"}`)
	if approve.Code != http.StatusOK {
		t.Fatalf("approval after resubmission status=%d body=%s", approve.Code, approve.Body.String())
	}

	var memberNumber, status string
	var appliedAt bool
	if err := f.db.QueryRow("SELECT member_number FROM organization.members WHERE id=$1::uuid", f.targetID).Scan(&memberNumber); err != nil {
		t.Fatal(err)
	}
	if memberNumber != "REV-APPROVE-02" {
		t.Fatalf("member_number=%q, want revised value to be applied", memberNumber)
	}
	if err := f.db.QueryRow("SELECT status, applied_at IS NOT NULL FROM organization.member_change_requests WHERE id=$1::uuid", request.RequestID).Scan(&status, &appliedAt); err != nil {
		t.Fatal(err)
	}
	if status != "approved" || !appliedAt {
		t.Fatalf("request status=%s applied=%v, want approved/applied", status, appliedAt)
	}
	var appliedEvents int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM organization.member_change_request_events WHERE request_id=$1::uuid AND event_type='applied'", request.RequestID).Scan(&appliedEvents); err != nil {
		t.Fatal(err)
	}
	if appliedEvents != 1 {
		t.Fatalf("applied event count=%d, want exactly one", appliedEvents)
	}
}
