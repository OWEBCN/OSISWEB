package authz

import (
	"context"
	"testing"
	"time"
)

func TestListRoleAssignmentsDefaultsToCurrentlyActiveOnly(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_list_default_status")
	enableRoleAssignmentManagement(t, f, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	ctx := context.Background()
	scope := Scope{Type: ScopePeriod, PeriodID: periodID}

	activeTarget := createAssignmentTargetInPeriod(t, f.db, periodID)
	activeID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: activeTarget, RoleCode: "anggota", Scope: scope,
		Reason: "Currently active assignment for default listing semantics.",
	})
	if err != nil { t.Fatalf("create active assignment: %v", err) }

	revokedTarget := createAssignmentTargetInPeriod(t, f.db, periodID)
	revokedID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: revokedTarget, RoleCode: "anggota", Scope: scope,
		Reason: "Assignment that will be revoked for default listing semantics.",
	})
	if err != nil { t.Fatalf("create assignment to revoke: %v", err) }
	if err := service.RevokeRoleAssignment(ctx, f.userID, revokedID,
		"Revoke assignment for default list status test."); err != nil {
		t.Fatalf("revoke assignment: %v", err)
	}

	expiredTarget := createAssignmentTargetInPeriod(t, f.db, periodID)
	startsAt, endsAt := time.Now().UTC().Add(-2*time.Hour), time.Now().UTC().Add(-time.Hour)
	if _, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: expiredTarget, RoleCode: "anggota", Scope: scope,
		StartsAt: &startsAt, EndsAt: &endsAt,
		Reason: "Expired assignment for default listing semantics.",
	}); err != nil { t.Fatalf("create expired assignment: %v", err) }

	result, err := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{Scope: scope})
	if err != nil { t.Fatalf("list assignments with omitted status: %v", err) }
	if len(result.Items) != 1 || result.Items[0].AssignmentID != activeID {
		t.Fatalf("omitted status returned non-active history: %+v (revoked=%s)", result.Items, revokedID)
	}
	if result.Limit != defaultAssignmentListLimit || result.Offset != 0 {
		t.Fatalf("default pagination metadata=%+v, want limit=%d offset=0", result, defaultAssignmentListLimit)
	}
}
