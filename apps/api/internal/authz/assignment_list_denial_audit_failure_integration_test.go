package authz

import (
	"context"
	"errors"
	"testing"
)

func TestListRoleAssignmentsFailsClosedWhenDenialAuditCannotBeWritten(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_list_denial_audit_failure")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	unauthorizedActorID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }

	if _, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Existing record for denial-audit fail-closed integration coverage.",
	}); err != nil { t.Fatalf("create fixture assignment: %v", err) }

	if _, err := f.db.Exec(`
		CREATE OR REPLACE FUNCTION public.reject_assignment_list_denial_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'forced assignment-list denial audit failure'; END;
		$$;
		CREATE TRIGGER reject_assignment_list_denial_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (
			NEW.action = 'authz.access.denied'
			AND NEW.reason_code = 'access.role_assignment.manage'
		)
		EXECUTE FUNCTION public.reject_assignment_list_denial_audit_for_test();
	`); err != nil { t.Fatalf("install denial audit failure trigger: %v", err) }
	defer func() {
		_, _ = f.db.Exec("DROP TRIGGER IF EXISTS reject_assignment_list_denial_audit_for_test ON audit.events")
		_, _ = f.db.Exec("DROP FUNCTION IF EXISTS public.reject_assignment_list_denial_audit_for_test()")
	}()

	result, err := service.ListRoleAssignments(context.Background(), unauthorizedActorID, RoleAssignmentListFilter{
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID}, Status: "all",
	})
	if err == nil || errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("list error=%v, want underlying denial-audit storage error", err)
	}
	if len(result.Items) != 0 {
		t.Fatalf("list returned records after denial-audit failure: %+v", result.Items)
	}
}
