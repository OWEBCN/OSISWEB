package database

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestCashbookLedgerAndEventHistoryRejectMutationAndTruncation(t *testing.T) {
	db := openAuditIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin cashbook immutability fixture: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID, periodID, transactionID, eventID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "cashbook_immutable_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create cashbook actor: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.periods(period_code,name,starts_on,status)
		VALUES($1,'Cashbook immutability integration test',CURRENT_DATE,'draft')
		RETURNING id::text
	`, "cbi_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create cashbook period: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'income','in',1250,'IDR','cash','donation',
			'Immutable cashbook fixture',CURRENT_TIMESTAMP,$2,$3::uuid)
		RETURNING id::text
	`, periodID, "cashbook_immutable_"+suffix, actorID).Scan(&transactionID); err != nil {
		t.Fatalf("create cashbook ledger transaction: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT id::text FROM finance.cashbook_events
		WHERE transaction_id=$1::uuid AND period_id=$2::uuid
	`, transactionID, periodID).Scan(&eventID); err != nil {
		t.Fatalf("resolve automatically recorded cashbook event: %v", err)
	}

	assertRejected := func(t *testing.T, query string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, "SAVEPOINT cashbook_history_immutability"); err != nil {
			t.Fatalf("create cashbook immutability savepoint: %v", err)
		}
		_, operationErr := tx.ExecContext(ctx, query, args...)
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT cashbook_history_immutability"); err != nil {
			t.Fatalf("rollback rejected cashbook operation to savepoint: %v", err)
		}
		if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT cashbook_history_immutability"); err != nil {
			t.Fatalf("release cashbook immutability savepoint: %v", err)
		}
		if operationErr == nil {
			t.Fatalf("operation unexpectedly succeeded: %s", query)
		}
	}

	t.Run("ledger_update_is_rejected", func(t *testing.T) {
		assertRejected(t, `
			UPDATE finance.cashbook_transactions
			SET description='rewritten original entry'
			WHERE id=$1::uuid
		`, transactionID)
	})
	t.Run("ledger_delete_is_rejected", func(t *testing.T) {
		assertRejected(t, `
			DELETE FROM finance.cashbook_transactions WHERE id=$1::uuid
		`, transactionID)
	})
	t.Run("ledger_truncate_is_rejected", func(t *testing.T) {
		assertRejected(t, "TRUNCATE finance.cashbook_transactions")
	})
	t.Run("event_update_is_rejected", func(t *testing.T) {
		assertRejected(t, `
			UPDATE finance.cashbook_events
			SET event_type='reversed'
			WHERE id=$1::uuid
		`, eventID)
	})
	t.Run("event_delete_is_rejected", func(t *testing.T) {
		assertRejected(t, `
			DELETE FROM finance.cashbook_events WHERE id=$1::uuid
		`, eventID)
	})
	t.Run("event_truncate_is_rejected", func(t *testing.T) {
		assertRejected(t, "TRUNCATE finance.cashbook_events")
	})
	t.Run("zero_amount_is_rejected", func(t *testing.T) {
		assertRejected(t, `
			INSERT INTO finance.cashbook_transactions(
				period_id,transaction_type,direction,amount,currency_code,account_code,
				category_code,description,occurred_at,idempotency_key,created_by
			) VALUES($1::uuid,'income','in',0,'IDR','cash','donation',
				'Invalid zero amount',CURRENT_TIMESTAMP,$2,$3::uuid)
		`, periodID, "cashbook_zero_amount_"+suffix, actorID)
	})
	t.Run("negative_amount_is_rejected", func(t *testing.T) {
		assertRejected(t, `
			INSERT INTO finance.cashbook_transactions(
				period_id,transaction_type,direction,amount,currency_code,account_code,
				category_code,description,occurred_at,idempotency_key,created_by
			) VALUES($1::uuid,'income','in',-1,'IDR','cash','donation',
				'Invalid negative amount',CURRENT_TIMESTAMP,$2,$3::uuid)
		`, periodID, "cashbook_negative_amount_"+suffix, actorID)
	})
	t.Run("lowercase_currency_code_is_rejected", func(t *testing.T) {
		assertRejected(t, `
			INSERT INTO finance.cashbook_transactions(
				period_id,transaction_type,direction,amount,currency_code,account_code,
				category_code,description,occurred_at,idempotency_key,created_by
			) VALUES($1::uuid,'income','in',1,'idr','cash','donation',
				'Invalid lowercase currency',CURRENT_TIMESTAMP,$2,$3::uuid)
		`, periodID, "cashbook_lower_currency_"+suffix, actorID)
	})
	t.Run("non_alpha_currency_code_is_rejected", func(t *testing.T) {
		assertRejected(t, `
			INSERT INTO finance.cashbook_transactions(
				period_id,transaction_type,direction,amount,currency_code,account_code,
				category_code,description,occurred_at,idempotency_key,created_by
			) VALUES($1::uuid,'income','in',1,'1DR','cash','donation',
				'Invalid non-alphabetic currency',CURRENT_TIMESTAMP,$2,$3::uuid)
		`, periodID, "cashbook_bad_currency_"+suffix, actorID)
	})
	t.Run("invalid_direction_is_rejected", func(t *testing.T) {
		assertRejected(t, `
			INSERT INTO finance.cashbook_transactions(
				period_id,transaction_type,direction,amount,currency_code,account_code,
				category_code,description,occurred_at,idempotency_key,created_by
			) VALUES($1::uuid,'income','sideways',1,'IDR','cash','donation',
				'Invalid direction',CURRENT_TIMESTAMP,$2,$3::uuid)
		`, periodID, "cashbook_bad_direction_"+suffix, actorID)
	})
	t.Run("income_outflow_shape_is_rejected", func(t *testing.T) {
		assertRejected(t, `
			INSERT INTO finance.cashbook_transactions(
				period_id,transaction_type,direction,amount,currency_code,account_code,
				category_code,description,occurred_at,idempotency_key,created_by
			) VALUES($1::uuid,'income','out',1,'IDR','cash','donation',
				'Invalid income direction',CURRENT_TIMESTAMP,$2,$3::uuid)
		`, periodID, "cashbook_income_out_"+suffix, actorID)
	})

	var ledgerRows, eventRows int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions WHERE id=$1::uuid
	`, transactionID).Scan(&ledgerRows); err != nil {
		t.Fatalf("count original ledger row: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events WHERE id=$1::uuid
	`, eventID).Scan(&eventRows); err != nil {
		t.Fatalf("count original cashbook event: %v", err)
	}
	if ledgerRows != 1 || eventRows != 1 {
		t.Fatalf("cashbook rows after rejected mutations: ledger=%d event=%d, want exactly 1 each", ledgerRows, eventRows)
	}
}
