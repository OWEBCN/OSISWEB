package member

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"testing"
)

func TestInactivePembinaCannotDecideMembershipChangeRequest(t *testing.T) {
	f := newMemberHTTPFixture(t)

	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
		`{"status":"inactive","reason":"Requesting a temporary inactive membership status"}`)
	if submit.Code != http.StatusAccepted {
		t.Fatalf("submission status=%d body=%s, want 202", submit.Code, submit.Body.String())
	}
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil {
		t.Fatal(err)
	}

	if _, err := f.db.Exec("UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", f.pembinaID); err != nil {
		t.Fatal(err)
	}
	decision := mutationRequest(t, f, f.pembinaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"approve","reason":"Attempting to approve while the Pembina account is disabled"}`)
	if decision.Code != http.StatusForbidden && decision.Code != http.StatusUnauthorized {
		t.Fatalf("disabled Pembina decision status=%d body=%s, want authorization denial", decision.Code, decision.Body.String())
	}

	var requestStatus, membershipStatus string
	var decisionBy sql.NullString
	if err := f.db.QueryRow(`
		SELECT cr.status, ms.status, cr.decision_by::text
		FROM organization.member_change_requests cr
		JOIN organization.memberships ms ON ms.id=cr.membership_id AND ms.period_id=cr.period_id
		WHERE cr.id=$1::uuid
	`, request.RequestID).Scan(&requestStatus, &membershipStatus, &decisionBy); err != nil {
		t.Fatal(err)
	}
	if requestStatus != "awaiting_approval" || membershipStatus != "active" || decisionBy.Valid {
		t.Fatalf("disabled Pembina changed workflow state: request=%q membership=%q decision_by=%v",
			requestStatus, membershipStatus, decisionBy)
	}

	var domainDecisionEvents int
	if err := f.db.QueryRow(`
		SELECT COUNT(*)
		FROM organization.member_change_request_events
		WHERE request_id=$1::uuid
		  AND event_type IN ('approved','rejected','revision_requested','applied')
	`, request.RequestID).Scan(&domainDecisionEvents); err != nil {
		t.Fatal(err)
	}
	if domainDecisionEvents != 0 {
		t.Fatalf("disabled Pembina created %d decision/application domain events", domainDecisionEvents)
	}

	var successfulAuditEvents int
	if err := f.db.QueryRow(`
		SELECT COUNT(*)
		FROM audit.events
		WHERE entity_type='member_change_request'
		  AND entity_id=$1::uuid
		  AND action IN ('member.change_request.approved','member.change_request.rejected','member.change_request.revision_requested')
	`, request.RequestID).Scan(&successfulAuditEvents); err != nil {
		t.Fatal(err)
	}
	if successfulAuditEvents != 0 {
		t.Fatalf("disabled Pembina created %d successful decision audit events", successfulAuditEvents)
	}
}
