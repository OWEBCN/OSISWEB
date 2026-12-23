package authz

import (
	"context"
	"errors"
	"sync"
	"testing"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestConcurrentRoleAssignmentRevocationWritesExactlyOneSuccess(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_concurrent_revoke")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	assignmentID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Assignment for concurrent revocation race integration coverage.",
	})
	if err != nil { t.Fatalf("create assignment: %v", err) }

	type outcome struct { err error }
	start := make(chan struct{})
	results := make(chan outcome, 2)
	var workers sync.WaitGroup
	for i := 0; i < 2; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			results <- outcome{err: service.RevokeRoleAssignment(
				context.Background(), f.userID, assignmentID,
				"Concurrent revocation race integration coverage.",
			)}
		}()
	}
	close(start)
	workers.Wait()
	close(results)

	successes, alreadyRevoked := 0, 0
	for result := range results {
		switch {
		case result.err == nil:
			successes++
		case errors.Is(result.err, ErrAssignmentNotActive) || isRevocationSerializationFailure(result.err):
			alreadyRevoked++
		default:
			t.Fatalf("unexpected concurrent revocation error: %v", result.err)
		}
	}
	if successes != 1 || alreadyRevoked != 1 {
		t.Fatalf("concurrent revoke outcomes: successes=%d already-revoked=%d, want 1 each",
			successes, alreadyRevoked)
	}

	var revokedAtCount, successAuditCount int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM access.user_role_assignments
		WHERE id=$1::uuid AND revoked_at IS NOT NULL
	`, assignmentID).Scan(&revokedAtCount); err != nil { t.Fatal(err) }
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.role_assignment.revoked'
		  AND entity_id=$2::uuid
	`, f.userID, assignmentID).Scan(&successAuditCount); err != nil { t.Fatal(err) }
	if revokedAtCount != 1 || successAuditCount != 1 {
		t.Fatalf("concurrent revoke persisted revoked rows=%d success audits=%d, want 1 each",
			revokedAtCount, successAuditCount)
	}
}


func isRevocationSerializationFailure(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40001"
}
