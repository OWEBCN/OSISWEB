package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

const auditTestDatabaseEnv = "OWEB_TEST_DATABASE_URL"

func openAuditIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()

	databaseURL := strings.TrimSpace(os.Getenv(auditTestDatabaseEnv))
	if databaseURL == "" {
		t.Skipf("set %s to a dedicated PostgreSQL database ending in _test to run audit integration tests", auditTestDatabaseEnv)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open audit integration database: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	var databaseName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		t.Fatalf("read current database name: %v", err)
	}
	if !strings.HasSuffix(databaseName, "_test") {
		t.Fatalf("refusing to run audit integration tests against database %q: database name must end in _test", databaseName)
	}

	var auditTable sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('audit.events')").Scan(&auditTable); err != nil {
		t.Fatalf("check audit.events table: %v", err)
	}
	if !auditTable.Valid {
		t.Fatal("audit.events does not exist; apply database migrations to the dedicated test database first")
	}

	return db
}

func insertSystemAuditEvent(t *testing.T, ctx context.Context, tx *sql.Tx) string {
	t.Helper()

	var eventID string
	err := tx.QueryRowContext(ctx, `
		INSERT INTO audit.events (actor_type, action, outcome)
		VALUES ('system', 'integration_test.insert', 'success')
		RETURNING id::text
	`).Scan(&eventID)
	if err != nil {
		t.Fatalf("insert system audit event: %v", err)
	}
	return eventID
}

func TestAuditEventsAreAppendOnly(t *testing.T) {
	db := openAuditIntegrationDB(t)

	tests := []struct {
		name string
		run  func(context.Context, *sql.Tx, string) error
	}{
		{
			name: "update",
			run: func(ctx context.Context, tx *sql.Tx, eventID string) error {
				_, err := tx.ExecContext(ctx,
					"UPDATE audit.events SET action = 'integration_test.modified' WHERE id = $1",
					eventID,
				)
				return err
			},
		},
		{
			name: "delete",
			run: func(ctx context.Context, tx *sql.Tx, eventID string) error {
				_, err := tx.ExecContext(ctx, "DELETE FROM audit.events WHERE id = $1", eventID)
				return err
			},
		},
		{
			name: "truncate",
			run: func(ctx context.Context, tx *sql.Tx, _ string) error {
				_, err := tx.ExecContext(ctx, "TRUNCATE TABLE audit.events")
				return err
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatalf("begin test transaction: %v", err)
			}
			defer func() { _ = tx.Rollback() }()

			eventID := insertSystemAuditEvent(t, ctx, tx)
			if err := test.run(ctx, tx, eventID); err == nil {
				t.Fatalf("expected %s to be rejected by append-only protection", test.name)
			}
		})
	}
}

func TestAuditEventActorConstraints(t *testing.T) {
	db := openAuditIntegrationDB(t)

	t.Run("valid_system_actor", func(t *testing.T) {
		assertAuditInsertAccepted(t, db, nil, "system")
	})

	t.Run("valid_anonymous_actor", func(t *testing.T) {
		assertAuditInsertAccepted(t, db, nil, "anonymous")
	})

	t.Run("valid_user_actor", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatalf("begin test transaction: %v", err)
		}
		defer func() { _ = tx.Rollback() }()

		username := fmt.Sprintf("audit_test_%d", time.Now().UnixNano())
		var userID string
		err = tx.QueryRowContext(ctx, `
			INSERT INTO identity.users (username, password_hash, status)
			VALUES ($1, 'integration-test-only-placeholder', 'active')
			RETURNING id::text
		`, username).Scan(&userID)
		if err != nil {
			t.Fatalf("insert temporary identity user: %v", err)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO audit.events (actor_user_id, actor_type, action, outcome)
			VALUES ($1, 'user', 'integration_test.user_actor', 'success')
		`, userID); err != nil {
			t.Fatalf("valid user actor insert was rejected: %v", err)
		}
	})

	invalidCases := []struct {
		name        string
		actorUserID any
		actorType   string
		action      string
		outcome     string
	}{
		{
			name:      "unknown_actor_type",
			actorType: "robot",
			action:    "integration_test.invalid_actor",
			outcome:   "success",
		},
		{
			name:      "user_without_user_id",
			actorType: "user",
			action:    "integration_test.invalid_actor",
			outcome:   "success",
		},
		{
			name:        "system_with_user_id",
			actorUserID: "00000000-0000-4000-8000-000000000001",
			actorType:   "system",
			action:      "integration_test.invalid_actor",
			outcome:     "success",
		},
		{
			name:        "anonymous_with_user_id",
			actorUserID: "00000000-0000-4000-8000-000000000001",
			actorType:   "anonymous",
			action:      "integration_test.invalid_actor",
			outcome:     "success",
		},
	}

	for _, test := range invalidCases {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatalf("begin test transaction: %v", err)
			}
			defer func() { _ = tx.Rollback() }()

			_, err = tx.ExecContext(ctx, `
				INSERT INTO audit.events (actor_user_id, actor_type, action, outcome)
				VALUES ($1, $2, $3, $4)
			`, test.actorUserID, test.actorType, test.action, test.outcome)
			if err == nil {
				t.Fatalf("expected invalid actor combination %q to be rejected", test.name)
			}
		})
	}
}

func assertAuditInsertAccepted(t *testing.T, db *sql.DB, actorUserID any, actorType string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin test transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit.events (actor_user_id, actor_type, action, outcome)
		VALUES ($1, $2, 'integration_test.valid_actor', 'success')
	`, actorUserID, actorType)
	if err != nil {
		t.Fatalf("valid %s actor insert was rejected: %v", actorType, err)
	}
}
