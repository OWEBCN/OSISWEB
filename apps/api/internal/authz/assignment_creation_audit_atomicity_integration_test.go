package authz

import (
	"context"
	"testing"
)

func TestRoleAssignmentCreationRollsBackWhenAuditWriteFails(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_create_audit_atomicity")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}

	_, err = f.db.Exec(`
		CREATE OR REPLACE FUNCTION public.reject_role_assignment_create_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'forced role assignment creation audit failure'; END;
		$$;
		CREATE TRIGGER reject_role_assignment_create_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'authz.role_assignment.created')
		EXECUTE FUNCTION public.reject_role_assignment_create_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install creation audit failure trigger: %v", err)
	}
	defer func() {
		_, _ = f.db.Exec("DROP TRIGGER IF EXISTS reject_role_assignment_create_audit_for_test ON audit.events")
		_, _ = f.db.Exec("DROP FUNCTION IF EXISTS public.reject_role_assignment_create_audit_for_test()")
	}()

	_, err = service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Attempt assignment creation while audit storage is unavailable.",
	})
	if err == nil {
		t.Fatal("assignment creation succeeded while its required audit write failed")
	}

	var assignmentCount, creationAuditCount int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM access.user_role_assignments
		WHERE user_id=$1::uuid
		  AND role_id=(SELECT id FROM access.roles WHERE role_code='anggota')
		  AND period_id=$2::uuid
	`, targetID, periodID).Scan(&assignmentCount); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE action='authz.role_assignment.created'
		  AND actor_user_id=$1::uuid
	`, f.userID).Scan(&creationAuditCount); err != nil {
		t.Fatal(err)
	}
	if assignmentCount != 0 || creationAuditCount != 0 {
		t.Fatalf("failed creation escaped transaction: assignments=%d audit=%d, want both zero",
			assignmentCount, creationAuditCount)
	}
}
