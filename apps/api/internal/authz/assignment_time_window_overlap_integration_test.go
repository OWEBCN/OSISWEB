package authz

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRoleAssignmentRejectsOverlappingTimeWindowsButAllowsAdjacentWindows(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_time_window_overlap")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	scope := Scope{Type: ScopePeriod, PeriodID: periodID}
	now := time.Now().UTC()
	firstStart, firstEnd := now.Add(2*time.Hour), now.Add(4*time.Hour)

	firstID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID, RoleCode: "anggota", Scope: scope,
		StartsAt: &firstStart, EndsAt: &firstEnd,
		Reason: "First scheduled assignment for time-window overlap coverage.",
	})
	if err != nil { t.Fatalf("create first scheduled assignment: %v", err) }

	overlapStart, overlapEnd := now.Add(3*time.Hour), now.Add(5*time.Hour)
	_, err = service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID, RoleCode: "anggota", Scope: scope,
		StartsAt: &overlapStart, EndsAt: &overlapEnd,
		Reason: "Overlapping scheduled assignment must be rejected.",
	})
	if !errors.Is(err, ErrAssignmentAlreadyExists) {
		t.Fatalf("overlapping assignment error=%v, want ErrAssignmentAlreadyExists", err)
	}

	adjacentStart, adjacentEnd := firstEnd, now.Add(6*time.Hour)
	adjacentID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID, RoleCode: "anggota", Scope: scope,
		StartsAt: &adjacentStart, EndsAt: &adjacentEnd,
		Reason: "Adjacent non-overlapping assignment window should be allowed.",
	})
	if err != nil { t.Fatalf("create adjacent assignment window: %v", err) }
	if !isUUIDLike(firstID) || !isUUIDLike(adjacentID) || firstID == adjacentID {
		t.Fatalf("unexpected assignment IDs: first=%q adjacent=%q", firstID, adjacentID)
	}

	var count int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM access.user_role_assignments
		WHERE user_id=$1::uuid
		  AND role_id=(SELECT id FROM access.roles WHERE role_code='anggota')
		  AND period_id=$2::uuid
		  AND revoked_at IS NULL
	`, targetID, periodID).Scan(&count); err != nil { t.Fatal(err) }
	if count != 2 {
		t.Fatalf("time-window assignment count=%d, want 2 (overlap rejected)", count)
	}
}
