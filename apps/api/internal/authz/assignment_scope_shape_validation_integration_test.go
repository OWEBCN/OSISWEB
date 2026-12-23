package authz

import (
	"context"
	"errors"
	"testing"
)

func TestRoleAssignmentCreationRejectsUnsupportedAndCrossShapedScopes(t *testing.T) {
	f := newFixture(t)
	periodID, divisionID := f.periodAndDivision(t, "assignment_invalid_scope_shapes")
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }

	cases := []struct {
		name  string
		scope Scope
	}{
		{name: "global scope unsupported", scope: Scope{Type: ScopeGlobal}},
		{name: "project scope unsupported", scope: Scope{Type: ScopeProject, ProjectID: f.userID}},
		{name: "period scope with division identifier", scope: Scope{Type: ScopePeriod, PeriodID: periodID, DivisionID: divisionID}},
		{name: "division scope without division identifier", scope: Scope{Type: ScopeDivision, PeriodID: periodID}},
		{name: "period scope without period identifier", scope: Scope{Type: ScopePeriod}},
		{name: "malformed period identifier", scope: Scope{Type: ScopePeriod, PeriodID: "not-a-uuid"}},
		{name: "malformed division identifier", scope: Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: "not-a-uuid"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
				TargetUserID: targetID,
				RoleCode: "anggota",
				Scope: testCase.scope,
				Reason: "Invalid scope shape must be rejected before authorization.",
			})
			if !errors.Is(err, ErrInvalidAssignment) {
				t.Fatalf("AssignRole scope=%+v error=%v, want ErrInvalidAssignment", testCase.scope, err)
			}
		})
	}

	var assignmentCount int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM access.user_role_assignments
		WHERE user_id=$1::uuid
		  AND role_id=(SELECT id FROM access.roles WHERE role_code='anggota')
	`, targetID).Scan(&assignmentCount); err != nil { t.Fatal(err) }
	if assignmentCount != 0 {
		t.Fatalf("invalid scope requests created %d assignments, want zero", assignmentCount)
	}
}
