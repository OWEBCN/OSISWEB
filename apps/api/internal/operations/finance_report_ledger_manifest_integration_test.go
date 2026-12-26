package operations

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestFinanceReportSnapshotLedgerManifestUsesStableLedgerSnapshot(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(4)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "report_ledger_manifest_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create report manifest actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")

	insertLedgerEntry := func(key, description string, amount int64) string {
		t.Helper()
		var entryID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO finance.cashbook_transactions(
				period_id,transaction_type,direction,amount,currency_code,account_code,
				category_code,description,occurred_at,idempotency_key,created_by
			) VALUES($1::uuid,'income','in',$2,'IDR','cash-main','donation',$3,
				CURRENT_TIMESTAMP,$4,$5::uuid)
			RETURNING id::text
		`, periodID, amount, description, key, actorID).Scan(&entryID); err != nil {
			t.Fatalf("insert %s ledger entry: %v", description, err)
		}
		return entryID
	}
	firstEntryID := insertLedgerEntry("manifest-first-"+suffix, "First manifest entry", 1000)

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatalf("begin report snapshot transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	firstSnapshot, err := financeReportSnapshot(ctx, tx, periodID)
	if err != nil {
		t.Fatalf("create first report snapshot: %v", err)
	}

	secondEntryID := insertLedgerEntry("manifest-second-"+suffix, "Concurrent later entry", 2500)
	secondSnapshot, err := financeReportSnapshot(ctx, tx, periodID)
	if err != nil {
		t.Fatalf("create second report snapshot in same transaction: %v", err)
	}

	type ledgerManifest struct {
		CutoffAt   string   `json:"cutoff_at"`
		EntryCount int      `json:"entry_count"`
		EntryIDs   []string `json:"entry_ids"`
	}
	type reportSnapshot struct {
		LedgerManifest ledgerManifest `json:"ledger_manifest"`
	}
	var first, second reportSnapshot
	if err := json.Unmarshal(firstSnapshot, &first); err != nil {
		t.Fatalf("decode first report snapshot: %v", err)
	}
	if err := json.Unmarshal(secondSnapshot, &second); err != nil {
		t.Fatalf("decode second report snapshot: %v", err)
	}
	if first.LedgerManifest.CutoffAt == "" {
		t.Fatal("report snapshot ledger cutoff is empty")
	}
	if first.LedgerManifest.EntryCount != 1 || len(first.LedgerManifest.EntryIDs) != 1 ||
		first.LedgerManifest.EntryIDs[0] != firstEntryID {
		t.Fatalf("first ledger manifest count/ids=%d/%v, want one entry %s",
			first.LedgerManifest.EntryCount, first.LedgerManifest.EntryIDs, firstEntryID)
	}
	if second.LedgerManifest.CutoffAt != first.LedgerManifest.CutoffAt {
		t.Fatalf("ledger cutoff changed inside one transaction: first=%q second=%q",
			first.LedgerManifest.CutoffAt, second.LedgerManifest.CutoffAt)
	}
	if second.LedgerManifest.EntryCount != 1 || len(second.LedgerManifest.EntryIDs) != 1 ||
		second.LedgerManifest.EntryIDs[0] != firstEntryID {
		t.Fatalf("second ledger manifest count/ids=%d/%v, want the same one-entry snapshot %s",
			second.LedgerManifest.EntryCount, second.LedgerManifest.EntryIDs, firstEntryID)
	}
	for _, id := range second.LedgerManifest.EntryIDs {
		if id == secondEntryID {
			t.Fatalf("later concurrent ledger entry %s leaked into the existing report snapshot", secondEntryID)
		}
	}

	var committedEntries int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions WHERE period_id=$1::uuid
	`, periodID).Scan(&committedEntries); err != nil {
		t.Fatalf("count ledger entries outside report snapshot: %v", err)
	}
	if committedEntries != 2 {
		t.Fatalf("committed ledger entry count=%d, want 2 after concurrent append", committedEntries)
	}
}
