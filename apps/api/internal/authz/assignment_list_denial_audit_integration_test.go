package authz

import (
	"context"
	"errors"
	"testing"
)

func TestListRoleAssignmentsDenialIsAuditedWithoutReturningRecords(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_list_denial_audit")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	unauthorizedActorID := createAssignmentTargetInPeriod(t, f.db, periodID)

	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	assignmentID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Assignment exists to verify unauthorized list access is denied.",
	})
	if err != nil {
		t.Fatalf("create fixture assignment: %v", err)
	}

	result, err := service.ListRoleAssignments(context.Background(), unauthorizedActorID, RoleAssignmentListFilter{
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Status: "all",
	})
	if !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("unauthorized list error=%v, want ErrAssignmentDenied", err)
	}
	if len(result.Items) != 0 {
		t.Fatalf("unauthorized list returned assignment records: %+v", result.Items)
	}

	var deniedCount, successfulListCount int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.access.denied'
		  AND reason_code='access.role_assignment.manage'
	`, unauthorizedActorID).Scan(&deniedCount); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.role_assignment.listed'
		  AND entity_id=$2::uuid
	`, unauthorizedActorID, assignmentID).Scan(&successfulListCount); err != nil {
		t.Fatal(err)
	}
	if deniedCount != 1 || successfulListCount != 0 {
		t.Fatalf("unauthorized list audit counts denied=%d listed=%d, want 1 and 0",
			deniedCount, successfulListCount)
	}
}
