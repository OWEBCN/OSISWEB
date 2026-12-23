package authz

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestListRoleAssignmentsExcludesSiblingDivisionAssignments(t *testing.T) {
	f := newFixture(t)
	periodID, divisionA := f.periodAndDivision(t, "assignment_list_division_isolation")
	divisionB := f.divisionInPeriod(t, periodID)
	enableRoleAssignmentManagement(t, f, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	ctx := context.Background()

	createDivisionTarget := func(divisionID, suffix string) string {
		t.Helper()
		userID := createAssignmentTargetInPeriod(t, f.db, periodID)
		var membershipID string
		if err := f.db.QueryRowContext(ctx, `
			SELECT membership.id::text
			FROM identity.users AS account
			JOIN organization.members AS member ON member.id=account.member_id
			JOIN organization.memberships AS membership ON membership.member_id=member.id
			WHERE account.id=$1::uuid AND membership.period_id=$2::uuid
		`, userID, periodID).Scan(&membershipID); err != nil { t.Fatalf("find target membership: %v", err) }
		positionCode := fmt.Sprintf("al%s%08x", suffix, uint64(time.Now().UnixNano())&0xffffffff)
		var positionID string
		if err := f.db.QueryRowContext(ctx, `
			INSERT INTO organization.positions (period_id, position_code, name, status)
			VALUES ($1::uuid, $2, $2, 'active') RETURNING id::text
		`, periodID, positionCode).Scan(&positionID); err != nil { t.Fatalf("create target position: %v", err) }
		if _, err := f.db.ExecContext(ctx, `
			INSERT INTO organization.member_appointments
				(membership_id, period_id, division_id, position_id, status, starts_on)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'active', CURRENT_DATE)
		`, membershipID, periodID, divisionID, positionID); err != nil { t.Fatalf("create target division appointment: %v", err) }
		return userID
	}
	targetA := createDivisionTarget(divisionA, "a")
	targetB := createDivisionTarget(divisionB, "b")
	assignmentA, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetA, RoleCode: "anggota",
		Scope: Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: divisionA},
		Reason: "Division A assignment for sibling-division isolation test.",
	})
	if err != nil { t.Fatalf("create Division A assignment: %v", err) }
	assignmentB, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetB, RoleCode: "anggota",
		Scope: Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: divisionB},
		Reason: "Division B assignment for sibling-division isolation test.",
	})
	if err != nil { t.Fatalf("create Division B assignment: %v", err) }

	result, err := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
		Scope: Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: divisionA}, Status: "all",
	})
	if err != nil { t.Fatalf("list Division A assignments: %v", err) }
	if len(result.Items) != 1 || result.Items[0].AssignmentID != assignmentA {
		t.Fatalf("Division A list leaked sibling assignments: %+v (sibling=%s)", result.Items, assignmentB)
	}
	if result.Items[0].DivisionID != divisionA {
		t.Fatalf("listed assignment division=%q, want %q", result.Items[0].DivisionID, divisionA)
	}
}
