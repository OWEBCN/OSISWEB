package authz

import (
	"context"
	"testing"
)

func TestGlobalRoleAssignmentManagerListsOnlyRequestedPeriod(t *testing.T) {
	f := newFixture(t)
	periodA, _ := f.periodAndDivision(t, "assignment_list_global_a")
	periodB, _ := f.periodAndDivision(t, "assignment_list_global_b")
	if _, err := f.db.ExecContext(context.Background(), `
		INSERT INTO access.role_permissions (role_id, permission_id)
		SELECT $1::uuid, permission.id
		FROM access.permissions AS permission
		WHERE permission.permission_code=$2
		ON CONFLICT (role_id, permission_id) DO NOTHING
	`, f.roleID, PermissionRoleAssignmentManage); err != nil {
		t.Fatalf("grant global assignment manager permission: %v", err)
	}
	f.assign(t, ScopeGlobal, "", "")

	targetA := createAssignmentTargetInPeriod(t, f.db, periodA)
	targetB := createAssignmentTargetInPeriod(t, f.db, periodB)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	assignmentA, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetA,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodA},
		Reason: "Period A assignment for global manager isolation coverage.",
	})
	if err != nil {
		t.Fatalf("create Period A assignment: %v", err)
	}
	assignmentB, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetB,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodB},
		Reason: "Period B assignment for global manager isolation coverage.",
	})
	if err != nil {
		t.Fatalf("create Period B assignment: %v", err)
	}

	for _, testCase := range []struct {
		name, periodID, expectedID string
		unexpectedID               string
	}{
		{name: "Period A", periodID: periodA, expectedID: assignmentA, unexpectedID: assignmentB},
		{name: "Period B", periodID: periodB, expectedID: assignmentB, unexpectedID: assignmentA},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			result, listErr := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
				Scope: Scope{Type: ScopePeriod, PeriodID: testCase.periodID},
				Status: "all",
			})
			if listErr != nil {
				t.Fatalf("list %s assignments: %v", testCase.name, listErr)
			}
			if len(result.Items) != 1 || result.Items[0].AssignmentID != testCase.expectedID {
				t.Fatalf("%s list returned unexpected records: %+v", testCase.name, result.Items)
			}
			if result.Items[0].AssignmentID == testCase.unexpectedID {
				t.Fatalf("%s list leaked assignment from another period", testCase.name)
			}
		})
	}
}
