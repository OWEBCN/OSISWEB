package member

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestMembershipRequesterCannotApproveOwnRequestEvenWithApprovalPermission(t *testing.T) {
	f := newMemberHTTPFixture(t)

	var roleID, approvalPermissionID string
	if err := f.db.QueryRow("SELECT id::text FROM access.roles WHERE role_code='ketua_osis'").Scan(&roleID); err != nil {
		t.Fatalf("resolve Ketua role: %v", err)
	}
	if err := f.db.QueryRow("SELECT id::text FROM access.permissions WHERE permission_code='member.change.approve'").Scan(&approvalPermissionID); err != nil {
		t.Fatalf("resolve membership approval permission: %v", err)
	}
	grantResult, err := f.db.Exec("INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid) ON CONFLICT DO NOTHING", roleID, approvalPermissionID)
	if err != nil {
		t.Fatalf("add test-only approval permission to requester role: %v", err)
	}
	inserted, err := grantResult.RowsAffected()
	if err != nil {
		t.Fatalf("inspect test-only approval permission grant: %v", err)
	}
	if inserted == 1 {
		t.Cleanup(func() {
			_, _ = f.db.Exec("DELETE FROM access.role_permissions WHERE role_id=$1::uuid AND permission_id=$2::uuid", roleID, approvalPermissionID)
		})
	}

	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
		`{"status":"inactive","reason":"Submitting a membership status change for independent review"}`)
	if submit.Code != http.StatusAccepted {
		t.Fatalf("membership request status=%d body=%s, want 202", submit.Code, submit.Body.String())
	}
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil {
		t.Fatalf("decode membership request: %v", err)
	}
	if !validUUID(request.RequestID) || request.Status != "awaiting_approval" {
		t.Fatalf("unexpected membership request response: %+v", request)
	}

	selfApproval := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/member-change-requests/"+request.RequestID+"/decision",
		`{"decision":"approve","reason":"Attempting to approve the request I submitted"}`)
	if selfApproval.Code != http.StatusConflict {
		t.Fatalf("requester self-approval status=%d body=%s, want 409", selfApproval.Code, selfApproval.Body.String())
	}

	var membershipStatus, requestStatus string
	var decisionRecorded bool
	if err := f.db.QueryRow(`
		SELECT membership.status,request.status,request.decision_by IS NOT NULL
		FROM organization.member_change_requests request
		JOIN organization.memberships membership
		  ON membership.id=request.membership_id AND membership.period_id=request.period_id
		WHERE request.id=$1::uuid
	`, request.RequestID).Scan(&membershipStatus, &requestStatus, &decisionRecorded); err != nil {
		t.Fatalf("read state after rejected self-approval: %v", err)
	}
	if membershipStatus != "active" || requestStatus != "awaiting_approval" || decisionRecorded {
		t.Fatalf("self-approval changed state: membership=%q request=%q decisionRecorded=%v", membershipStatus, requestStatus, decisionRecorded)
	}

	var approvalAuditCount int
	if err := f.db.QueryRow(`
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='member.change_request.approved'
		  AND entity_type='member_change_request'
		  AND entity_id=$2::uuid
	`, f.ketuaID, request.RequestID).Scan(&approvalAuditCount); err != nil {
		t.Fatalf("count self-approval audit events: %v", err)
	}
	if approvalAuditCount != 0 {
		t.Fatalf("self-approval success audit count=%d, want 0", approvalAuditCount)
	}
}
