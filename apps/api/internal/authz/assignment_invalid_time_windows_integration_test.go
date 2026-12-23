package authz

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRoleAssignmentRejectsInvalidTimeWindows(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_invalid_time_windows")
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	now := time.Now().UTC()
	equalStart, equalEnd := now.Add(time.Hour), now.Add(time.Hour)
	reversedStart, reversedEnd := now.Add(2*time.Hour), now.Add(time.Hour)
	pastEnd := now.Add(-time.Hour)

	cases := []struct {
		name string
		startsAt, endsAt *time.Time
	}{
		{name: "end equals start", startsAt: &equalStart, endsAt: &equalEnd},
		{name: "end precedes start", startsAt: &reversedStart, endsAt: &reversedEnd},
		{name: "end is in past without explicit start", endsAt: &pastEnd},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
				TargetUserID: targetID,
				RoleCode: "anggota",
				Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
				StartsAt: testCase.startsAt,
				EndsAt: testCase.endsAt,
				Reason: "Invalid assignment time window must be rejected.",
			})
			if !errors.Is(err, ErrInvalidAssignment) {
				t.Fatalf("AssignRole time window error=%v, want ErrInvalidAssignment", err)
			}
		})
	}

	var assignmentCount int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM access.user_role_assignments
		WHERE user_id=$1::uuid
		  AND role_id=(SELECT id FROM access.roles WHERE role_code='anggota')
		  AND period_id=$2::uuid
	`, targetID, periodID).Scan(&assignmentCount); err != nil { t.Fatal(err) }
	if assignmentCount != 0 {
		t.Fatalf("invalid time windows created %d assignments, want zero", assignmentCount)
	}
}
