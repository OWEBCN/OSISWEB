package authz

import (
	"context"
	"errors"
	"testing"
)

func TestOrdinaryMemberCannotCreateOrRevokeRoleAssignments(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_ordinary_member_denied")
	enableRoleAssignmentManagement(t, f, periodID)
	existingTarget := createAssignmentTargetInPeriod(t, f.db, periodID)
	newTarget := createAssignmentTargetInPeriod(t, f.db, periodID)
	ordinaryMemberID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }

	existingAssignmentID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: existingTarget,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Existing assignment for ordinary-member default-deny coverage.",
	})
	if err != nil { t.Fatalf("create manager-owned fixture assignment: %v", err) }

	_, err = service.AssignRole(context.Background(), ordinaryMemberID, RoleAssignmentInput{
		TargetUserID: newTarget,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Attempted ordinary-member role assignment must be denied.",
	})
	if !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("ordinary member create error=%v, want ErrAssignmentDenied", err)
	}

	err = service.RevokeRoleAssignment(context.Background(), ordinaryMemberID, existingAssignmentID,
		"Attempted ordinary-member role revocation must be denied.")
	if !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("ordinary member revoke error=%v, want ErrAssignmentDenied", err)
	}

	var newAssignmentCount, existingRevokedCount, denialCount int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM access.user_role_assignments
		WHERE user_id=$1::uuid AND role_id=(SELECT id FROM access.roles WHERE role_code='anggota')
		  AND period_id=$2::uuid
	`, newTarget, periodID).Scan(&newAssignmentCount); err != nil { t.Fatal(err) }
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM access.user_role_assignments
		WHERE id=$1::uuid AND revoked_at IS NOT NULL
	`, existingAssignmentID).Scan(&existingRevokedCount); err != nil { t.Fatal(err) }
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.access.denied'
		  AND reason_code='access.role_assignment.manage'
	`, ordinaryMemberID).Scan(&denialCount); err != nil { t.Fatal(err) }

	if newAssignmentCount != 0 || existingRevokedCount != 0 || denialCount != 2 {
		t.Fatalf("ordinary-member denial state: new_assignments=%d revoked_existing=%d denial_audits=%d, want 0, 0, 2",
			newAssignmentCount, existingRevokedCount, denialCount)
	}
}
