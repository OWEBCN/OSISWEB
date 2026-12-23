package authz

import (
	"context"
	"testing"
)

func TestListRoleAssignmentsFiltersRevokedHistoryAndPaginates(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_list_status_pagination")
	enableRoleAssignmentManagement(t, f, periodID)

	targetA := createAssignmentTargetInPeriod(t, f.db, periodID)
	targetB := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	scope := Scope{Type: ScopePeriod, PeriodID: periodID}

	activeID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetA,
		RoleCode: "anggota",
		Scope: scope,
		Reason: "Active assignment for status and pagination integration coverage.",
	})
	if err != nil {
		t.Fatalf("create active assignment: %v", err)
	}
	revokedID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetB,
		RoleCode: "anggota",
		Scope: scope,
		Reason: "Assignment to verify revoked history filtering.",
	})
	if err != nil {
		t.Fatalf("create assignment to revoke: %v", err)
	}
	if err := service.RevokeRoleAssignment(ctx, f.userID, revokedID,
		"Revoke assignment for history filter integration coverage."); err != nil {
		t.Fatalf("revoke assignment: %v", err)
	}

	active, err := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
		Scope: scope, Status: "active",
	})
	if err != nil {
		t.Fatalf("list active assignments: %v", err)
	}
	if len(active.Items) != 1 || active.Items[0].AssignmentID != activeID {
		t.Fatalf("active filter returned %+v, want only %s", active.Items, activeID)
	}

	revoked, err := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
		Scope: scope, Status: "revoked",
	})
	if err != nil {
		t.Fatalf("list revoked assignments: %v", err)
	}
	if len(revoked.Items) != 1 || revoked.Items[0].AssignmentID != revokedID ||
		revoked.Items[0].RevokedAt == nil || revoked.Items[0].RevokedBy != f.userID {
		t.Fatalf("revoked filter did not preserve revocation history: %+v", revoked.Items)
	}

	all, err := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
		Scope: scope, Status: "all",
	})
	if err != nil {
		t.Fatalf("list all assignments: %v", err)
	}
	if len(all.Items) != 2 {
		t.Fatalf("all filter returned %d items, want 2: %+v", len(all.Items), all.Items)
	}

	firstPage, err := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
		Scope: scope, Status: "all", Limit: 1, Offset: 0,
	})
	if err != nil {
		t.Fatalf("list first page: %v", err)
	}
	secondPage, err := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
		Scope: scope, Status: "all", Limit: 1, Offset: 1,
	})
	if err != nil {
		t.Fatalf("list second page: %v", err)
	}
	if len(firstPage.Items) != 1 || len(secondPage.Items) != 1 ||
		firstPage.Limit != 1 || secondPage.Limit != 1 ||
		firstPage.Offset != 0 || secondPage.Offset != 1 {
		t.Fatalf("unexpected page metadata/items: first=%+v second=%+v", firstPage, secondPage)
	}
	if firstPage.Items[0].AssignmentID == secondPage.Items[0].AssignmentID {
		t.Fatalf("pagination returned duplicate assignment %s on both pages", firstPage.Items[0].AssignmentID)
	}
}
