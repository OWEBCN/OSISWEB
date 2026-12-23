package authz

import (
	"context"
	"errors"
	"sync"
	"testing"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestConcurrentRoleAssignmentCreationAllowsOnlyOneOverlappingGrant(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_concurrent_duplicate")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }

	input := RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Concurrent duplicate assignment race integration coverage.",
	}
	type outcome struct { id string; err error }
	start := make(chan struct{})
	results := make(chan outcome, 2)
	var workers sync.WaitGroup
	for i := 0; i < 2; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			id, assignErr := service.AssignRole(context.Background(), f.userID, input)
			results <- outcome{id: id, err: assignErr}
		}()
	}
	close(start)
	workers.Wait()
	close(results)

	successes, duplicates := 0, 0
	for result := range results {
		switch {
		case result.err == nil:
			successes++
			if !isUUIDLike(result.id) { t.Fatalf("successful assignment returned invalid ID %q", result.id) }
		case errors.Is(result.err, ErrAssignmentAlreadyExists) || isAssignmentSerializationFailure(result.err):
			duplicates++
		default:
			t.Fatalf("unexpected concurrent assignment error: %v", result.err)
		}
	}
	if successes != 1 || duplicates != 1 {
		t.Fatalf("concurrent assignment outcomes: successes=%d duplicates=%d, want 1 each", successes, duplicates)
	}

	var assignmentCount, successAuditCount int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM access.user_role_assignments
		WHERE user_id=$1::uuid
		  AND role_id=(SELECT id FROM access.roles WHERE role_code='anggota')
		  AND period_id=$2::uuid
		  AND revoked_at IS NULL
	`, targetID, periodID).Scan(&assignmentCount); err != nil { t.Fatal(err) }
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.role_assignment.created'
	`, f.userID).Scan(&successAuditCount); err != nil { t.Fatal(err) }
	if assignmentCount != 1 || successAuditCount != 1 {
		t.Fatalf("concurrent create persisted assignments=%d success audits=%d, want 1 each",
			assignmentCount, successAuditCount)
	}
}


func isAssignmentSerializationFailure(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40001"
}
