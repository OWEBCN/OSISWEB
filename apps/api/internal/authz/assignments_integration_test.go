package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

func enableRoleAssignmentManagement(t *testing.T, f *fixture, periodID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO access.role_permissions (role_id, permission_id)
		SELECT $1::uuid, permission.id
		FROM access.permissions AS permission
		WHERE permission.permission_code = $2
		ON CONFLICT (role_id, permission_id) DO NOTHING
	`, f.roleID, PermissionRoleAssignmentManage); err != nil {
		t.Fatalf("grant test role assignment management permission: %v", err)
	}
	f.assign(t, ScopePeriod, periodID, "")
}

func createAssignmentTarget(t *testing.T, db *sql.DB) string {
	t.Helper()
	username := fmt.Sprintf("assignment_target_%d", time.Now().UnixNano())
	var userID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, 'integration-test-placeholder', 'active')
		RETURNING id::text
	`, username).Scan(&userID); err != nil {
		t.Fatalf("create role assignment target: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(),
			"UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", userID)
	})
	return userID
}

func createAssignmentTargetInPeriod(t *testing.T, db *sql.DB, periodID string) string {
	t.Helper()
	userID := createAssignmentTarget(t, db)
	suffix := time.Now().UnixNano()
	var memberID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO organization.members (full_name, status)
		VALUES ($1, 'active')
		RETURNING id::text
	`, fmt.Sprintf("Assignment Target %d", suffix)).Scan(&memberID); err != nil {
		t.Fatalf("create target organization member: %v", err)
	}
	if err := archivePeriodFixture(context.Background(), db, periodID); err != nil {
		t.Fatalf("archive assignment period: %v", err)
	}
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	_, err = service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Attempted role assignment after the period was archived.",
	})
	if !errors.Is(err, ErrAssignmentPeriodUnavailable) {
		t.Fatalf("AssignRole archived period error=%v, want ErrAssignmentPeriodUnavailable", err)
	}
	var count int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM access.user_role_assignments
		WHERE user_id=$1::uuid AND period_id=$2::uuid
	`, targetID, periodID).Scan(&count); err != nil { t.Fatal(err) }
	if count != 0 { t.Fatalf("archived-period assignment created %d rows", count) }
}

func TestRoleAssignmentRevokeRejectsArchivedPeriod(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_revoke_archived")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	assignmentID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Create a valid assignment before closing its period.",
	})
	if err != nil { t.Fatalf("create pre-closure assignment: %v", err) }
	if err := archivePeriodFixture(context.Background(), f.db, periodID); err != nil {
		t.Fatalf("archive assignment period: %v", err)
	}
	err = service.RevokeRoleAssignment(context.Background(), f.userID, assignmentID,
		"Attempted ordinary revocation after the period was archived.")
	if !errors.Is(err, ErrAssignmentPeriodUnavailable) {
		t.Fatalf("RevokeRoleAssignment archived period error=%v, want ErrAssignmentPeriodUnavailable", err)
	}
	var revoked bool
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT revoked_at IS NOT NULL FROM access.user_role_assignments WHERE id=$1::uuid
	`, assignmentID).Scan(&revoked); err != nil { t.Fatal(err) }
	if revoked { t.Fatal("archived-period assignment was revoked") }
}

func TestRoleAssignmentPeriodLockSerializesWithClosure(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_period_lock")
	f.db.SetMaxOpenConns(3)
	closer, err := f.db.Begin()
	if err != nil { t.Fatal(err) }
	defer func() { _ = closer.Rollback() }()
	var status string
	if err := closer.QueryRow(`
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status); err != nil { t.Fatalf("lock period for closure: %v", err) }
	if status != "draft" { t.Fatalf("fixture period status=%q, want draft", status) }

	writer, err := f.db.Begin()
	if err != nil { t.Fatal(err) }
	defer func() { _ = writer.Rollback() }()
	var writerPID int
	if err := writer.QueryRow("SELECT pg_backend_pid()").Scan(&writerPID); err != nil { t.Fatal(err) }
	result := make(chan error, 1)
	go func() { result <- lockWritableAssignmentPeriod(context.Background(), writer, periodID) }()

	deadline := time.Now().Add(3 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var isWaiting bool
		if err := f.db.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE pid=$1 AND wait_event_type='Lock'
			)
		`, writerPID).Scan(&isWaiting); err != nil { t.Fatalf("inspect writer lock wait: %v", err) }
		if isWaiting { waiting = true; break }
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting { t.Fatal("role assignment writer did not wait for the authoritative period row lock") }
	if err := closer.Commit(); err != nil { t.Fatalf("release period lock: %v", err) }
	select {
	case err := <-result:
		if err != nil { t.Fatalf("assignment period lock after release: %v", err) }
	case <-time.After(3 * time.Second):
		t.Fatal("role assignment writer did not resume after period lock release")
	}
	if err := writer.Rollback(); err != nil { t.Fatalf("rollback writer transaction: %v", err) }
}


func TestRoleAssignmentCannotBeRevokedAfterPeriodIsArchived(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "archived_revoke")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)

	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	assignmentID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Assignment created before the period was archived.",
	})
	if err != nil {
		t.Fatalf("create role assignment before archival: %v", err)
	}
	if err := archivePeriodFixture(context.Background(), f.db, periodID); err != nil {
		t.Fatalf("archive assignment period: %v", err)
	}
	if err := service.RevokeRoleAssignment(ctx, f.userID, assignmentID,
		"Ordinary revocation must not rewrite a closed period."); !errors.Is(err, ErrAssignmentPeriodUnavailable) {
		t.Fatalf("RevokeRoleAssignment after archival error=%v, want ErrAssignmentPeriodUnavailable", err)
	}
	var revokedAt sql.NullTime
	if err := f.db.QueryRowContext(context.Background(),
		"SELECT revoked_at FROM access.user_role_assignments WHERE id=$1::uuid", assignmentID,
	).Scan(&revokedAt); err != nil {
		t.Fatal(err)
	}
	if revokedAt.Valid {
		t.Fatalf("closed-period assignment was revoked at %s", revokedAt.Time)
	}
	var revokedAuditCount int
	if err := f.db.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='authz.role_assignment.revoked' AND entity_id=$2::uuid",
		f.userID, assignmentID,
	).Scan(&revokedAuditCount); err != nil {
		t.Fatal(err)
	}
	if revokedAuditCount != 0 {
		t.Fatalf("closed-period revocation audit count=%d, want 0", revokedAuditCount)
	}
}

func TestRoleAssignmentCannotBeCreatedAfterPeriodIsArchived(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "archived_create")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	if err := archivePeriodFixture(context.Background(), f.db, periodID); err != nil {
		t.Fatalf("archive assignment period: %v", err)
	}
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	_, err = service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Closed periods must reject new ordinary role assignments.",
	})
	if !errors.Is(err, ErrAssignmentPeriodUnavailable) {
		t.Fatalf("AssignRole after archival error=%v, want ErrAssignmentPeriodUnavailable", err)
	}
	var assignmentCount int
	if err := f.db.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM access.user_role_assignments WHERE user_id=$1::uuid", targetID,
	).Scan(&assignmentCount); err != nil {
		t.Fatal(err)
	}
	if assignmentCount != 0 {
		t.Fatalf("closed-period assignment created %d role rows, want 0", assignmentCount)
	}
}


func TestRoleAssignmentRevocationRequiresMatchingManagementScope(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_revoke_scope")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}

	assignmentID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Create an assignment for scoped revocation authorization testing.",
	})
	if err != nil {
		t.Fatalf("create role assignment: %v", err)
	}

	// This actor is a valid active member of the same period, but has no
	// role-assignment management grant. Knowing the assignment ID is not
	// sufficient authority to revoke it.
	unauthorizedActorID := createAssignmentTargetInPeriod(t, f.db, periodID)
	err = service.RevokeRoleAssignment(context.Background(), unauthorizedActorID, assignmentID,
		"Attempted revocation without management authority.")
	if !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("unauthorized RevokeRoleAssignment error=%v, want ErrAssignmentDenied", err)
	}

	var revokedAt sql.NullTime
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT revoked_at FROM access.user_role_assignments WHERE id=$1::uuid
	`, assignmentID).Scan(&revokedAt); err != nil {
		t.Fatal(err)
	}
	if revokedAt.Valid {
		t.Fatalf("unauthorized actor revoked assignment at %s", revokedAt.Time)
	}

	var deniedAuditCount, revokedAuditCount int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.access.denied'
		  AND reason_code='access.role_assignment.manage'
	`, unauthorizedActorID).Scan(&deniedAuditCount); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.role_assignment.revoked'
		  AND entity_id=$2::uuid
	`, unauthorizedActorID, assignmentID).Scan(&revokedAuditCount); err != nil {
		t.Fatal(err)
	}
	if deniedAuditCount != 1 || revokedAuditCount != 0 {
		t.Fatalf("unauthorized revocation audit counts denied=%d revoked=%d, want 1 and 0",
			deniedAuditCount, revokedAuditCount)
	}
}


func TestRoleAssignmentRequiresCurrentlyEffectiveTargetMembership(t *testing.T) {
	tests := []struct {
		name      string
		updateSQL string
		wantError error
	}{
		{
			name: "future membership is rejected",
			updateSQL: `UPDATE organization.memberships
				SET starts_on=CURRENT_DATE+1,ends_on=NULL
				WHERE member_id=(SELECT member_id FROM identity.users WHERE id=$1::uuid)
				  AND period_id=$2::uuid`,
			wantError: ErrAssignmentTargetScopeMismatch,
		},
		{
			name: "expired membership is rejected",
			updateSQL: `UPDATE organization.memberships
				SET starts_on=NULL,ends_on=CURRENT_DATE-1
				WHERE member_id=(SELECT member_id FROM identity.users WHERE id=$1::uuid)
				  AND period_id=$2::uuid`,
			wantError: ErrAssignmentTargetScopeMismatch,
		},
		{
			name: "same-day membership boundaries are inclusive",
			updateSQL: `UPDATE organization.memberships
				SET starts_on=CURRENT_DATE,ends_on=CURRENT_DATE
				WHERE member_id=(SELECT member_id FROM identity.users WHERE id=$1::uuid)
				  AND period_id=$2::uuid`,
			wantError: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			periodID, _ := f.periodAndDivision(t, "assignment_effective_dates")
			enableRoleAssignmentManagement(t, f, periodID)
			targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
			if _, err := f.db.ExecContext(context.Background(), tt.updateSQL, targetID, periodID); err != nil {
				t.Fatalf("set target membership effective dates: %v", err)
			}

			service, err := NewAssignmentService(f.db, NewService(f.db))
			if err != nil {
				t.Fatalf("NewAssignmentService: %v", err)
			}
			ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
			assignmentID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
				TargetUserID: targetID,
				RoleCode: "anggota",
				Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
				Reason: "Membership eligibility was verified for the target assignment.",
			})
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("AssignRole error=%v, want %v", err, tt.wantError)
				}
				var count int
				if err := f.db.QueryRowContext(context.Background(), `
					SELECT COUNT(*) FROM access.user_role_assignments
					WHERE user_id=$1::uuid AND period_id=$2::uuid
				`, targetID, periodID).Scan(&count); err != nil {
					t.Fatal(err)
				}
				if count != 0 {
					t.Fatalf("ineligible membership created %d role assignments", count)
				}
				return
			}
			if err != nil {
				t.Fatalf("AssignRole on inclusive same-day boundary: %v", err)
			}
			if !isUUIDLike(assignmentID) {
				t.Fatalf("assignment ID is not a UUID: %q", assignmentID)
			}
		})
	}
}


func TestRoleAssignmentConcurrentDuplicateCreationLeavesSingleActiveGrant(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_concurrent")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)

	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatalf("NewAssignmentService: %v", err)
	}
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	input := RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode:     "anggota",
		Scope:        Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason:       "Concurrent duplicate assignment integration test.",
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			_, assignErr := service.AssignRole(ctx, f.userID, input)
			results <- assignErr
		}()
	}
	close(start)
	wait.Wait()
	close(results)

	successes, failures := 0, 0
	for assignErr := range results {
		if assignErr == nil {
			successes++
		} else {
			failures++
		}
	}
	if successes != 1 || failures != 1 {
		t.Fatalf("concurrent assignment outcomes: successes=%d failures=%d, want exactly one success and one denial/conflict", successes, failures)
	}

	var activeAssignments, createdAuditEvents int
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM access.user_role_assignments AS assignment
		INNER JOIN access.roles AS role ON role.id=assignment.role_id
		WHERE assignment.user_id=$1::uuid
		  AND role.role_code='anggota'
		  AND assignment.scope_type='period'
		  AND assignment.period_id=$2::uuid
		  AND assignment.revoked_at IS NULL
		  AND (assignment.ends_at IS NULL OR assignment.ends_at > clock_timestamp())
	`, targetID, periodID).Scan(&activeAssignments); err != nil {
		t.Fatalf("count active duplicate assignments: %v", err)
	}
	if activeAssignments != 1 {
		t.Fatalf("active duplicate assignments=%d, want exactly 1", activeAssignments)
	}
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.role_assignment.created'
		  AND entity_type='user_role_assignment'
	`, f.userID).Scan(&createdAuditEvents); err != nil {
		t.Fatalf("count assignment creation audit events: %v", err)
	}
	if createdAuditEvents != 1 {
		t.Fatalf("successful assignment audit events=%d, want exactly 1", createdAuditEvents)
	}
}
