package operations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"
)

func createActivityPeriodLockFixture(t *testing.T, db *sql.DB, periodID string) (string, string) {
	t.Helper()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID, projectID, activityID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "activity_lock_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create activity-lock actor: %v", err)
	}
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO operations.prokers(period_id,code,title,created_by)
		VALUES($1::uuid,$2,'Activity period-lock integration test',$3::uuid)
		RETURNING id::text
	`, periodID, "activity_lock_"+suffix, actorID).Scan(&projectID); err != nil {
		t.Fatalf("create activity-lock Proker: %v", err)
	}
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO operations.activities(proker_id,period_id,title,created_by)
		VALUES($1::uuid,$2::uuid,'Activity period-lock integration test',$3::uuid)
		RETURNING id::text
	`, projectID, periodID, actorID).Scan(&activityID); err != nil {
		t.Fatalf("create activity-lock activity: %v", err)
	}
	return projectID, activityID
}

func TestLockWritableActivitySerializesWithArchival(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(4)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	periodID := createPeriodLockFixture(t, db, "draft")
	projectID, activityID := createActivityPeriodLockFixture(t, db, periodID)

	probe, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin writable activity probe: %v", err)
	}
	gotPeriodID, approved, err := lockWritableActivity(ctx, probe, activityID, projectID)
	if err != nil {
		_ = probe.Rollback()
		t.Fatalf("lockWritableActivity(draft): %v", err)
	}
	if gotPeriodID != periodID || approved {
		_ = probe.Rollback()
		t.Fatalf("draft activity lock=(period %q, approved %v), want period %q and not approved", gotPeriodID, approved, periodID)
	}
	if err := probe.Rollback(); err != nil {
		t.Fatalf("rollback writable activity probe: %v", err)
	}

	archiver, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin archiver transaction: %v", err)
	}
	defer func() { _ = archiver.Rollback() }()
	var status string
	if err := archiver.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status); err != nil {
		t.Fatalf("lock period for archival: %v", err)
	}
	if status != "draft" {
		t.Fatalf("fixture period status=%q, want draft", status)
	}

	writer, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin activity writer transaction: %v", err)
	}
	defer func() { _ = writer.Rollback() }()
	var writerPID int
	if err := writer.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&writerPID); err != nil {
		t.Fatalf("read activity writer backend PID: %v", err)
	}

	type lockResult struct {
		periodID string
		approved bool
		err      error
	}
	result := make(chan lockResult, 1)
	go func() {
		lockedPeriodID, isApproved, lockErr := lockWritableActivity(ctx, writer, activityID, projectID)
		result <- lockResult{periodID: lockedPeriodID, approved: isApproved, err: lockErr}
	}()

	deadline := time.Now().Add(3 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var isWaiting bool
		if err := db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE pid=$1 AND wait_event_type='Lock'
			)
		`, writerPID).Scan(&isWaiting); err != nil {
			t.Fatalf("inspect activity writer lock wait: %v", err)
		}
		if isWaiting {
			waiting = true
			break
		}
		select {
		case result := <-result:
			t.Fatalf("activity writer completed before parent period lock was released: %+v", result)
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("activity writer did not wait for the authoritative period row lock")
	}

	if _, err := archiver.ExecContext(ctx, `
		UPDATE organization.periods SET status='archived' WHERE id=$1::uuid
	`, periodID); err != nil {
		t.Fatalf("archive period while holding parent lock: %v", err)
	}
	if err := archiver.Commit(); err != nil {
		t.Fatalf("commit period archival: %v", err)
	}

	select {
	case result := <-result:
		if !errors.Is(result.err, errWritablePeriodArchived) {
			t.Fatalf("activity writer after archival result=%+v, want errWritablePeriodArchived", result)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("activity writer did not resume after archival committed")
	}
	if err := writer.Rollback(); err != nil {
		t.Fatalf("rollback activity writer transaction: %v", err)
	}
}


func TestLockWritableActivityRejectsCrossProjectActivity(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	periodID := createPeriodLockFixture(t, db, "draft")
	projectA, activityA := createActivityPeriodLockFixture(t, db, periodID)
	projectB, _ := createActivityPeriodLockFixture(t, db, periodID)
	if projectA == projectB {
		t.Fatal("fixture projects unexpectedly share an ID")
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin cross-project activity probe: %v", err)
	}
	defer tx.Rollback()

	_, _, err = lockWritableActivity(ctx, tx, activityA, projectB)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("lockWritableActivity(activity from project A, project B scope) error=%v, want sql.ErrNoRows", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback cross-project activity probe: %v", err)
	}
}
