package authz

import (
	"context"
	"database/sql"
	"testing"
)

func TestRoleAssignmentRevocationRollsBackWhenAuditWriteFails(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_revoke_audit_atomicity")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}

	assignmentID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Create an assignment for revocation audit atomicity testing.",
	})
	if err != nil {
		t.Fatalf("create role assignment: %v", err)
	}

	_, err = f.db.Exec(`
		CREATE OR REPLACE FUNCTION public.reject_role_assignment_revoke_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'forced role assignment revocation audit failure'; END;
		$$;
		CREATE TRIGGER reject_role_assignment_revoke_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'authz.role_assignment.revoked')
		EXECUTE FUNCTION public.reject_role_assignment_revoke_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install revocation audit failure trigger: %v", err)
	}
	defer func() {
		_, _ = f.db.Exec("DROP TRIGGER IF EXISTS reject_role_assignment_revoke_audit_for_test ON audit.events")
		_, _ = f.db.Exec("DROP FUNCTION IF EXISTS public.reject_role_assignment_revoke_audit_for_test()")
	}()

	err = service.RevokeRoleAssignment(context.Background(), f.userID, assignmentID,
		"Revoke attempt while audit storage is unavailable.")
	if err == nil {
		t.Fatal("revocation succeeded while its required audit write failed")
	}

	var revokedAt sql.NullTime
	var revokedBy sql.NullString
	var reason sql.NullString
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT revoked_at, revoked_by::text, revocation_reason
		FROM access.user_role_assignments
		WHERE id=$1::uuid
	`, assignmentID).Scan(&revokedAt, &revokedBy, &reason); err != nil {
		t.Fatal(err)
	}
	if revokedAt.Valid || revokedBy.Valid || reason.Valid {
		t.Fatalf("failed revocation escaped transaction: revoked_at=%v revoked_by=%v reason=%v",
			revokedAt, revokedBy, reason)
	}

	var revokedAuditCount int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE action='authz.role_assignment.revoked'
		  AND entity_id=$1::uuid
	`, assignmentID).Scan(&revokedAuditCount); err != nil {
		t.Fatal(err)
	}
	if revokedAuditCount != 0 {
		t.Fatalf("failed revocation left %d success audit events, want zero", revokedAuditCount)
	}
}
