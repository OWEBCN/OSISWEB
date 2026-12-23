package authz

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestListRoleAssignmentsIncludesOnlyExactDivisionAndPeriodAssignments(t *testing.T) {
	f := newFixture(t)
	periodID, divisionA := f.periodAndDivision(t, "assignment_list_division_scope")
	divisionB := f.divisionInPeriod(t, periodID)
	enableRoleAssignmentManagement(t, f, periodID)

	makeDivisionTarget := func(divisionID string) string {
		t.Helper()
		targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
		var membershipID string
		if err := f.db.QueryRowContext(context.Background(), `
			SELECT membership.id::text
			FROM identity.users AS account
			INNER JOIN organization.members AS member ON member.id=account.member_id
			INNER JOIN organization.memberships AS membership ON membership.member_id=member.id
			WHERE account.id=$1::uuid AND membership.period_id=$2::uuid
		`, targetID, periodID).Scan(&membershipID); err != nil {
			t.Fatalf("load target membership: %v", err)
		}
		positionCode := fmt.Sprintf("list_%d", time.Now().UnixNano())
		var positionID string
		if err := f.db.QueryRowContext(context.Background(), `
			INSERT INTO organization.positions (period_id, position_code, name, status)
			VALUES ($1::uuid, $2, $2, 'active')
			RETURNING id::text
		`, periodID, positionCode).Scan(&positionID); err != nil {
			t.Fatalf("create target division position: %v", err)
		}
		if _, err := f.db.ExecContext(context.Background(), `
			INSERT INTO organization.member_appointments (
				membership_id, period_id, division_id, position_id, status, starts_on
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'active', CURRENT_DATE)
		`, membershipID, periodID, divisionID, positionID); err != nil {
			t.Fatalf("create target division appointment: %v", err)
		}
		return targetID
	}

	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	targetA := makeDivisionTarget(divisionA)
	targetB := makeDivisionTarget(divisionB)
	targetPeriod := createAssignmentTargetInPeriod(t, f.db, periodID)

	assign := func(targetID string, scope Scope, reason string) string {
		t.Helper()
		id, assignErr := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
			TargetUserID: targetID,
			RoleCode: "anggota",
			Scope: scope,
			Reason: reason,
		})
		if assignErr != nil {
			t.Fatalf("create scoped assignment: %v", assignErr)
		}
		return id
	}
	assignmentA := assign(targetA, Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: divisionA},
		"Assignment scoped to Division A for list isolation testing.")
	assignmentB := assign(targetB, Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: divisionB},
		"Assignment scoped to Division B for list isolation testing.")
	periodAssignment := assign(targetPeriod, Scope{Type: ScopePeriod, PeriodID: periodID},
		"Period-wide assignment should appear in both division lists.")

	list := func(divisionID string) map[string]bool {
		t.Helper()
		result, listErr := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
			Scope: Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: divisionID},
			Status: "all",
		})
		if listErr != nil {
			t.Fatalf("list assignments for division %s: %v", divisionID, listErr)
		}
		ids := make(map[string]bool, len(result.Items))
		for _, item := range result.Items {
			ids[item.AssignmentID] = true
		}
		return ids
	}

	listA := list(divisionA)
	if len(listA) != 2 || !listA[assignmentA] || !listA[periodAssignment] || listA[assignmentB] {
		t.Fatalf("Division A list leaked or omitted assignments: %v", listA)
	}
	listB := list(divisionB)
	if len(listB) != 2 || !listB[assignmentB] || !listB[periodAssignment] || listB[assignmentA] {
		t.Fatalf("Division B list leaked or omitted assignments: %v", listB)
	}
}
