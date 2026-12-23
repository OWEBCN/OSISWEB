package member

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"testing"
)

func TestMembershipApprovalRollsBackWhenAuditWriteFails(t *testing.T) {
	f := newMemberHTTPFixture(t)

	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
		`{"status":"inactive","reason":"Requesting a membership status change for atomicity test"}`)
	if submit.Code != http.StatusAccepted {
		t.Fatalf("submission status=%d body=%s, want 202", submit.Code, submit.Body.String())
	}
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil {
		t.Fatal(err)
	}

	_, err := f.db.Exec(`
		CREATE OR REPLACE FUNCTION public.reject_member_approval_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'forced membership approval audit failure'; END;
		$$;
		CREATE TRIGGER reject_member_approval_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'member.change_request.approved')
		EXECUTE FUNCTION public.reject_member_approval_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install approval audit failure trigger: %v", err)
	}
	defer func() {
		_, _ = f.db.Exec("DROP TRIGGER IF EXISTS reject_member_approval_audit_for_test ON audit.events")
		_, _ = f.db.Exec("DROP FUNCTION IF EXISTS public.reject_member_approval_audit_for_test()")
	}()

	approve := mutationRequest(t, f, f.pembinaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"approve","reason":"Attempting approval while audit storage is unavailable"}`)
	if approve.Code != http.StatusServiceUnavailable {
		t.Fatalf("approval status=%d body=%s, want 503 when audit storage fails", approve.Code, approve.Body.String())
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
		t.Fatalf("failed approval escaped transaction: request=%q membership=%q decision_by=%v",
			requestStatus, membershipStatus, decisionBy)
	}

	var domainEvents, auditEvents int
	if err := f.db.QueryRow(`
		SELECT COUNT(*)
		FROM organization.member_change_request_events
		WHERE request_id=$1::uuid AND event_type IN ('approved','applied')
	`, request.RequestID).Scan(&domainEvents); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(`
		SELECT COUNT(*)
		FROM audit.events
		WHERE entity_type='member_change_request'
		  AND entity_id=$1::uuid
		  AND action='member.change_request.approved'
	`, request.RequestID).Scan(&auditEvents); err != nil {
		t.Fatal(err)
	}
	if domainEvents != 0 || auditEvents != 0 {
		t.Fatalf("failed approval left events: domain=%d audit=%d, want both zero", domainEvents, auditEvents)
	}
}
