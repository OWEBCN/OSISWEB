package auditlog

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
)

func TestWriterPersistsEventInTransaction(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("OWEB_TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("set OWEB_TEST_DATABASE_URL to a dedicated PostgreSQL database ending in _test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open audit integration database: %v", err)
	}
	defer db.Close()

	var databaseName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		t.Fatalf("read current database name: %v", err)
	}
	if !strings.HasSuffix(databaseName, "_test") {
		t.Fatalf("refusing to run audit writer integration test against database %q: database name must end in _test", databaseName)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin test transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	requestID := fmt.Sprintf("audit-writer-test-%d", time.Now().UnixNano())
	writer := NewWriter(tx)
	if err := writer.Write(ctx, Event{
		ActorType: ActorSystem,
		Action:    "integration_test.writer_persist",
		Outcome:   OutcomeSuccess,
		RequestID: requestID,
	}); err != nil {
		t.Fatalf("write audit event: %v", err)
	}

	var count int
	if err := tx.QueryRowContext(ctx,
		"SELECT count(*) FROM audit.events WHERE request_id = $1",
		requestID,
	).Scan(&count); err != nil {
		t.Fatalf("verify persisted audit event: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected one persisted audit event, got %d", count)
	}
}
