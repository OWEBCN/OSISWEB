package member

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestMembershipApprovalPersistsPembinaActorInDomainAndAuditEvents(t *testing.T) {
	f := newMemberHTTPFixture(t)

	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
		`{"status":"inactive","reason":"Requesting a membership status change for review"}`)
	if submit.Code != http.StatusAccepted {
		t.Fatalf("submission status=%d body=%s, want 202", submit.Code, submit.Body.String())
	}
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil {
		t.Fatal(err)
	}

	approve := mutationRequest(t, f, f.pembinaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"approve","reason":"Pembina approves the requested membership status change"}`)
	if approve.Code != http.StatusOK {
		t.Fatalf("approval status=%d body=%s, want 200", approve.Code, approve.Body.String())
	}

	var submitterID, decisionMakerID, requestStatus string
	if err := f.db.QueryRow(`
		SELECT submitted_by::text, decision_by::text, status
		FROM organization.member_change_requests
		WHERE id=$1::uuid
	`, request.RequestID).Scan(&submitterID, &decisionMakerID, &requestStatus); err != nil {
		t.Fatal(err)
	}
	if submitterID != f.ketuaID || decisionMakerID != f.pembinaID || requestStatus != "approved" {
		t.Fatalf("request actor provenance submitter=%q decision_maker=%q status=%q",
			submitterID, decisionMakerID, requestStatus)
	}

	rows, err := f.db.Query(`
		SELECT event_type, actor_user_id::text
		FROM organization.member_change_request_events
		WHERE request_id=$1::uuid AND event_type IN ('approved','applied')
	`, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var eventType, actorID string
		if err := rows.Scan(&eventType, &actorID); err != nil {
			t.Fatal(err)
		}
		if actorID != f.pembinaID {
			t.Fatalf("domain event %q actor=%q, want Pembina %q", eventType, actorID, f.pembinaID)
		}
		seen[eventType] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !seen["approved"] || !seen["applied"] {
		t.Fatalf("missing approval/application domain events: %v", seen)
	}

	var auditActorID, actorType, action, entityType, entityID, reasonCode string
	if err := f.db.QueryRow(`
		SELECT actor_user_id::text, actor_type, action, entity_type, entity_id::text, reason_code
		FROM audit.events
		WHERE entity_type='member_change_request'
		  AND entity_id=$1::uuid
		  AND action='member.change_request.approved'
	`, request.RequestID).Scan(&auditActorID, &actorType, &action, &entityType, &entityID, &reasonCode); err != nil {
		t.Fatalf("read immutable Pembina approval audit event: %v", err)
	}
	if auditActorID != f.pembinaID || actorType != "user" ||
		action != "member.change_request.approved" || entityType != "member_change_request" ||
		entityID != request.RequestID || reasonCode != "pembina_approve" {
		t.Fatalf("unexpected Pembina approval audit provenance: actor=%q type=%q action=%q entity=%q/%q reason=%q",
			auditActorID, actorType, action, entityType, entityID, reasonCode)
	}
}
