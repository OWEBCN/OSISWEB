package operations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
)

func openPeriodLockIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()
	databaseURL := strings.TrimSpace(os.Getenv("OWEB_TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("set OWEB_TEST_DATABASE_URL to a dedicated PostgreSQL database ending in _test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open period-lock integration database: %v", err)
	}
	var databaseName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if !strings.HasSuffix(databaseName, "_test") {
		_ = db.Close()
		t.Fatalf("refusing to run period-lock integration test against database %q", databaseName)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func createPeriodLockFixture(t *testing.T, db *sql.DB, status string) string {
	t.Helper()
	if status != "draft" && status != "active" && status != "archived" {
		t.Fatalf("unsupported test period status %q", status)
	}
	var id string
	code := fmt.Sprintf("opl_%d", time.Now().UnixNano())
	insertStatus := status
	if status == "archived" {
		insertStatus = "draft"
	}
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO organization.periods(period_code,name,starts_on,status)
		VALUES($1,'Operations period-lock integration test',CURRENT_DATE,$2)
		RETURNING id::text
	`, code, insertStatus).Scan(&id); err != nil {
		t.Fatalf("create %s period fixture: %v", status, err)
	}
	if status == "archived" {
		if err := archivePeriodFixture(context.Background(), db, id); err != nil {
			t.Fatalf("archive operations period fixture through lifecycle: %v", err)
		}
	}
	return id
}

func TestLockWritablePeriodAllowsDraftAndActive(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	draftPeriodID := createPeriodLockFixture(t, db, "draft")
	t.Run("draft", func(t *testing.T) {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if err := lockWritablePeriod(context.Background(), tx, draftPeriodID); err != nil {
			t.Fatalf("lockWritablePeriod(draft) error=%v, want nil", err)
		}
	})

	// The schema intentionally permits only one active period. Reuse the
	// repository's active fixture rather than creating a competing one.
	var activePeriodID string
	err := db.QueryRowContext(context.Background(),
		"SELECT id::text FROM organization.periods WHERE status='active' ORDER BY starts_on DESC LIMIT 1",
	).Scan(&activePeriodID)
	if errors.Is(err, sql.ErrNoRows) {
		t.Skip("no active period fixture exists in the isolated integration database")
	}
	if err != nil {
		t.Fatalf("resolve existing active period fixture: %v", err)
	}
	t.Run("active", func(t *testing.T) {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if err := lockWritablePeriod(context.Background(), tx, activePeriodID); err != nil {
			t.Fatalf("lockWritablePeriod(active) error=%v, want nil", err)
		}
	})
}

func TestLockWritablePeriodRejectsArchived(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	periodID := createPeriodLockFixture(t, db, "archived")
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockWritablePeriod(context.Background(), tx, periodID); !errors.Is(err, errWritablePeriodArchived) {
		t.Fatalf("lockWritablePeriod(archived) error=%v, want errWritablePeriodArchived", err)
	}
}

func TestLockWritablePeriodSerializesWithArchival(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(4)
	periodID := createPeriodLockFixture(t, db, "draft")

	closer, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closer.Rollback() }()
	var status string
	if err := closer.QueryRow(`
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status); err != nil {
		t.Fatalf("lock period for archival: %v", err)
	}
	if status != "draft" {
		t.Fatalf("fixture status=%q, want draft", status)
	}

	writer, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = writer.Rollback() }()
	var writerPID int
	if err := writer.QueryRow("SELECT pg_backend_pid()").Scan(&writerPID); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { result <- lockWritablePeriod(context.Background(), writer, periodID) }()

	deadline := time.Now().Add(3 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var isWaiting bool
		if err := db.QueryRow(`
			SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid=$1 AND wait_event_type='Lock')
		`, writerPID).Scan(&isWaiting); err != nil {
			t.Fatalf("inspect period writer lock wait: %v", err)
		}
		if isWaiting {
			waiting = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("period-bound writer did not wait for the authoritative period row lock")
	}
	if err := archivePeriodFixtureTx(context.Background(), closer, periodID); err != nil {
		t.Fatalf("archive period while holding parent lock: %v", err)
	}
	if err := closer.Commit(); err != nil {
		t.Fatalf("commit period archival: %v", err)
	}
	select {
	case err := <-result:
		if !errors.Is(err, errWritablePeriodArchived) {
			t.Fatalf("writer result after archival won lock race=%v, want errWritablePeriodArchived", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("period writer did not resume after archival committed")
	}
	if err := writer.Rollback(); err != nil {
		t.Fatalf("rollback writer transaction: %v", err)
	}
}
