package authz

import (
	"context"
	"testing"
	"time"
)

func TestListRoleAssignmentsActiveFilterExcludesExpiredAndScheduled(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_list_time_windows")
	enableRoleAssignmentManagement(t, f, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	scope := Scope{Type: ScopePeriod, PeriodID: periodID}
	now := time.Now().UTC()
	expiredTarget := createAssignmentTargetInPeriod(t, f.db, periodID)
	scheduledTarget := createAssignmentTargetInPeriod(t, f.db, periodID)

	expiredStart, expiredEnd := now.Add(-2*time.Hour), now.Add(-time.Hour)
	expiredID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: expiredTarget,
		RoleCode: "anggota",
		Scope: scope,
		StartsAt: &expiredStart,
		EndsAt: &expiredEnd,
		Reason: "Expired assignment for time-window filter integration coverage.",
	})
	if err != nil {
		t.Fatalf("create expired assignment: %v", err)
	}
	futureStart := now.Add(time.Hour)
	scheduledID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: scheduledTarget,
		RoleCode: "anggota",
		Scope: scope,
		StartsAt: &futureStart,
		Reason: "Scheduled assignment for time-window filter integration coverage.",
	})
	if err != nil {
		t.Fatalf("create scheduled assignment: %v", err)
	}

	active, err := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
		Scope: scope, Status: "active",
	})
	if err != nil {
		t.Fatalf("list active assignments: %v", err)
	}
	if len(active.Items) != 0 {
		t.Fatalf("active filter included expired or scheduled assignments: %+v", active.Items)
	}

	revoked, err := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
		Scope: scope, Status: "revoked",
	})
	if err != nil {
		t.Fatalf("list revoked assignments: %v", err)
	}
	if len(revoked.Items) != 0 {
		t.Fatalf("revoked filter included assignments that were not revoked: %+v", revoked.Items)
	}

	all, err := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
		Scope: scope, Status: "all",
	})
	if err != nil {
		t.Fatalf("list all assignments: %v", err)
	}
	if len(all.Items) != 2 {
		t.Fatalf("all filter returned %d items, want both historical records: %+v", len(all.Items), all.Items)
	}
	seen := map[string]bool{}
	for _, item := range all.Items {
		seen[item.AssignmentID] = true
	}
	if !seen[expiredID] || !seen[scheduledID] {
		t.Fatalf("all filter omitted expired or scheduled history: %+v", all.Items)
	}
}
