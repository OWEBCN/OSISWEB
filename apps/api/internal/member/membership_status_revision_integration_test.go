package member

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestMembershipStatusRequestRevisionAndResubmissionPreserveActorHistory(t *testing.T) {
	f := newMemberHTTPFixture(t)
	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
		`{"status":"inactive","reason":"Requesting a temporary inactive membership status"}`)
	if submit.Code != http.StatusAccepted {
		t.Fatalf("submit status=%d body=%s, want 202", submit.Code, submit.Body.String())
	}
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil {
		t.Fatalf("decode submitted request: %v", err)
	}
	if !validUUID(request.RequestID) || request.Status != "awaiting_approval" {
		t.Fatalf("unexpected submitted request: %+v", request)
	}

	revision := mutationRequest(t, f, f.pembinaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"needs_revision","reason":"Please correct the requested membership status"}`)
	if revision.Code != http.StatusOK {
		t.Fatalf("request revision decision status=%d body=%s, want 200", revision.Code, revision.Body.String())
	}

	updated := mutationRequest(t, f, f.ketuaID, http.MethodPut,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/changes/membership",
		`{"status":"completed","reason":"Correcting the requested status after Pembina feedback"}`)
	if updated.Code != http.StatusOK {
		t.Fatalf("request revision update status=%d body=%s, want 200", updated.Code, updated.Body.String())
	}

	resubmitted := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/resubmit/membership",
		`{"reason":"Resubmitting the corrected membership status for independent review"}`)
	if resubmitted.Code != http.StatusAccepted {
		t.Fatalf("request resubmission status=%d body=%s, want 202", resubmitted.Code, resubmitted.Body.String())
	}
	var resubmission changeRequestResponse
	if err := json.Unmarshal(resubmitted.Body.Bytes(), &resubmission); err != nil {
		t.Fatalf("decode resubmitted request: %v", err)
	}
	if resubmission.RequestID != request.RequestID || resubmission.Status != "awaiting_approval" {
		t.Fatalf("resubmission created a different request or wrong state: %+v", resubmission)
	}

	var requestStatus, requestedStatus string
	var decisionRecorded bool
	if err := f.db.QueryRow(`
		SELECT request.status,request.requested_changes->>'membership_status',request.decision_by IS NOT NULL
		FROM organization.member_change_requests request
		WHERE request.id=$1::uuid
	`, request.RequestID).Scan(&requestStatus, &requestedStatus, &decisionRecorded); err != nil {
		t.Fatalf("read resubmitted request: %v", err)
	}
	if requestStatus != "awaiting_approval" || requestedStatus != "completed" || decisionRecorded {
		t.Fatalf("resubmitted request state=%q requested=%q decisionRecorded=%v", requestStatus, requestedStatus, decisionRecorded)
	}
	var membershipStatus string
	if err := f.db.QueryRow("SELECT status FROM organization.memberships WHERE member_id=$1::uuid AND period_id=$2::uuid", f.targetID, f.periodID).Scan(&membershipStatus); err != nil {
		t.Fatalf("read membership before final approval: %v", err)
	}
	if membershipStatus != "active" {
		t.Fatalf("membership changed before final Pembina approval: %q", membershipStatus)
	}

	for _, check := range []struct {
		eventType string
		actorID   string
	}{
		{eventType: "revision_requested", actorID: f.pembinaID},
		{eventType: "changes_updated", actorID: f.ketuaID},
		{eventType: "resubmitted", actorID: f.ketuaID},
	} {
		var count int
		if err := f.db.QueryRow(`
			SELECT COUNT(*) FROM organization.member_change_request_events
			WHERE request_id=$1::uuid AND event_type=$2 AND actor_user_id=$3::uuid
		`, request.RequestID, check.eventType, check.actorID).Scan(&count); err != nil {
			t.Fatalf("count %s event: %v", check.eventType, err)
		}
		if count != 1 {
			t.Fatalf("%s event count=%d for actor %s, want 1", check.eventType, count, check.actorID)
		}
	}

	approval := mutationRequest(t, f, f.pembinaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"approve","reason":"Approving the corrected membership status"}`)
	if approval.Code != http.StatusOK {
		t.Fatalf("final approval status=%d body=%s, want 200", approval.Code, approval.Body.String())
	}
	if err := f.db.QueryRow("SELECT status FROM organization.memberships WHERE member_id=$1::uuid AND period_id=$2::uuid", f.targetID, f.periodID).Scan(&membershipStatus); err != nil {
		t.Fatalf("read membership after final approval: %v", err)
	}
	if membershipStatus != "completed" {
		t.Fatalf("final approved membership status=%q, want completed", membershipStatus)
	}
}
