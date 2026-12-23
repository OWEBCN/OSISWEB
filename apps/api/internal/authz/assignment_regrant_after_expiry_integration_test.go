package authz

import (
	"context"
	"testing"
	"time"
)

func TestRoleAssignmentCanBeGrantedAgainAfterPriorAssignmentExpires(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_regrant_after_expiry")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	scope := Scope{Type: ScopePeriod, PeriodID: periodID}
	startsAt, endsAt := time.Now().UTC().Add(-2*time.Hour), time.Now().UTC().Add(-time.Hour)

	expiredID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID, RoleCode: "anggota", Scope: scope,
		StartsAt: &startsAt, EndsAt: &endsAt,
		Reason: "Prior assignment that has expired before the new grant.",
	})
	if err != nil { t.Fatalf("create prior expired assignment: %v", err) }

	currentID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID, RoleCode: "anggota", Scope: scope,
		Reason: "New assignment after the prior assignment expiry.",
	})
	if err != nil { t.Fatalf("grant role after prior expiry: %v", err) }
	if expiredID == currentID {
		t.Fatalf("reassignment reused prior assignment ID %s", expiredID)
	}

	var total, active int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*), COUNT(*) FILTER (
			WHERE revoked_at IS NULL
			  AND starts_at <= clock_timestamp()
			  AND (ends_at IS NULL OR ends_at > clock_timestamp())
		)
		FROM access.user_role_assignments
		WHERE user_id=$1::uuid
		  AND role_id=(SELECT id FROM access.roles WHERE role_code='anggota')
		  AND period_id=$2::uuid
	`, targetID, periodID).Scan(&total, &active); err != nil { t.Fatal(err) }
	if total != 2 || active != 1 {
		t.Fatalf("assignment history total=%d active=%d, want 2 and 1", total, active)
	}
}
