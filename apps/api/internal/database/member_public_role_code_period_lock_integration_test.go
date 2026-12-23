package database

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestPublicRoleCodeConfigurationSerializesWithPeriodArchival(t *testing.T) {
	db := openAuditIntegrationDB(t)
	db.SetMaxOpenConns(4)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var periodID, positionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.periods(period_code, name, starts_on, status)
		VALUES ($1, 'Public role-code lock integration test', CURRENT_DATE, 'draft')
		RETURNING id::text
	`, "role_lock_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create period: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.positions(period_id, position_code, name, status)
		VALUES ($1::uuid, $2, 'Public role-code lock test position', 'active')
		RETURNING id::text
	`, periodID, "role_lock_"+suffix).Scan(&positionID); err != nil {
		t.Fatalf("create position: %v", err)
	}

	archiver, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin archiver transaction: %v", err)
	}
	defer func() { _ = archiver.Rollback() }()
	var status string
	if err := archiver.QueryRowContext(ctx, `
		SELECT status
		FROM organization.periods
		WHERE id=$1::uuid
		FOR UPDATE
	`, periodID).Scan(&status); err != nil {
		t.Fatalf("lock period for archival: %v", err)
	}
	if status != "draft" {
		t.Fatalf("fixture period status=%q, want draft", status)
	}

	writer, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin role-code writer transaction: %v", err)
	}
	defer func() { _ = writer.Rollback() }()
	var writerPID int
	if err := writer.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&writerPID); err != nil {
		t.Fatalf("read role-code writer backend PID: %v", err)
	}

	result := make(chan error, 1)
	go func() {
		_, updateErr := writer.ExecContext(ctx, `
			UPDATE organization.positions
			SET public_role_code='KO'
			WHERE id=$1::uuid
		`, positionID)
		result <- updateErr
	}()

	deadline := time.Now().Add(3 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var isWaiting bool
		if err := db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM pg_stat_activity
				WHERE pid=$1 AND wait_event_type='Lock'
			)
		`, writerPID).Scan(&isWaiting); err != nil {
			t.Fatalf("inspect role-code writer lock wait: %v", err)
		}
		if isWaiting {
			waiting = true
			break
		}
		select {
		case updateErr := <-result:
			t.Fatalf("role-code update completed before parent period lock was released: %v", updateErr)
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("role-code writer did not wait for the authoritative period row lock")
	}

	if _, err := archiver.ExecContext(ctx, `
		UPDATE organization.periods
		SET status='archived'
		WHERE id=$1::uuid
	`, periodID); err != nil {
		t.Fatalf("archive period while holding parent lock: %v", err)
	}
	if err := archiver.Commit(); err != nil {
		t.Fatalf("commit period archival: %v", err)
	}

	select {
	case updateErr := <-result:
		if updateErr == nil {
			t.Fatal("role-code update must be rejected after archival wins the parent lock")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("role-code writer did not resume after archival committed")
	}

	if err := writer.Rollback(); err != nil {
		t.Fatalf("rollback rejected role-code writer: %v", err)
	}
	var publicRoleCode string
	err = db.QueryRowContext(ctx, `
		SELECT COALESCE(public_role_code, '')
		FROM organization.positions
		WHERE id=$1::uuid
	`, positionID).Scan(&publicRoleCode)
	if err != nil {
		t.Fatalf("read role code after archival race: %v", err)
	}
	if publicRoleCode != "" {
		t.Fatalf("archived period position received public role code %q", publicRoleCode)
	}
}
