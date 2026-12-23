package authz

import (
	"context"
	"errors"
	"testing"
)

func TestListRoleAssignmentsRejectsDivisionFromAnotherPeriodAfterAuthorization(t *testing.T) {
	f := newFixture(t)
	periodA, _ := f.periodAndDivision(t, "assignment_list_binding_a")
	periodB, divisionB := f.periodAndDivision(t, "assignment_list_binding_b")
	enableRoleAssignmentManagement(t, f, periodA)
	unauthorizedActorID := createAssignmentTargetInPeriod(t, f.db, periodA)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }

	mismatchedScope := RoleAssignmentListFilter{
		Scope: Scope{Type: ScopeDivision, PeriodID: periodA, DivisionID: divisionB},
		Status: "all",
	}
	_, err = service.ListRoleAssignments(context.Background(), f.userID, mismatchedScope)
	if !errors.Is(err, ErrInvalidAssignment) {
		t.Fatalf("authorized mismatched division error=%v, want ErrInvalidAssignment", err)
	}

	_, err = service.ListRoleAssignments(context.Background(), unauthorizedActorID, mismatchedScope)
	if !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("unauthorized mismatched division error=%v, want ErrAssignmentDenied", err)
	}
	var deniedCount int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.access.denied'
		  AND reason_code='access.role_assignment.manage'
	`, unauthorizedActorID).Scan(&deniedCount); err != nil { t.Fatal(err) }
	if deniedCount != 1 {
		t.Fatalf("unauthorized scope probe denial audit count=%d, want 1", deniedCount)
	}
	if periodA == periodB {
		t.Fatal("fixture periods unexpectedly match")
	}
}
