package operations

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestCashbookIncomeWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(6)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "cashbook_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create cashbook close-race actor: %v", err)
	}

	periodID := createPeriodLockFixture(t, db, "draft")
	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Cashbook income close-race integration role')
		RETURNING id::text
	`, "cashbook_close_race_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create cashbook close-race role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions
		WHERE permission_code='finance.cashbook.post'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve cashbook post permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only cashbook post permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign test-only cashbook post permission: %v", err)
	}

	handler, err := NewHandler(
		db,
		cashbookReadIntegrationSession{userID: actorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create cashbook handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	const idempotencyKey = "cashbook-close-race-integration"
	body := `{"amount":"2500","currency_code":"IDR","account_code":"cash-main","category_code":"donation","description":"Must not post after close wins","occurred_at":"2026-12-26T10:30:00Z","idempotency_key":"` + idempotencyKey + `"}`
	response := make(chan *httptest.ResponseRecorder, 1)

	closer, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin period close transaction: %v", err)
	}
	defer func() { _ = closer.Rollback() }()
	var status string
	if err := closer.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status); err != nil {
		t.Fatalf("lock period before archival: %v", err)
	}
	if status != "draft" {
		t.Fatalf("period status=%q, want draft fixture", status)
	}

	go func() {
		request := httptest.NewRequest(http.MethodPost,
			"/api/v1/operations/periods/"+periodID+"/cashbook/income",
			strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-cashbook-read-integration-session"})
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, request)
		response <- recorder
	}()

	// Prove the real HTTP handler has reached and is waiting on the same
	// authoritative period row lock held by the closer before committing close.
	deadline := time.Now().Add(3 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var isWaiting bool
		if err := db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE pid <> pg_backend_pid()
				  AND datname = current_database()
				  AND wait_event_type = 'Lock'
				  AND query ILIKE '%organization.periods%'
				  AND query ILIKE '%FOR UPDATE%'
			)
		`).Scan(&isWaiting); err != nil {
			t.Fatalf("inspect Cashbook income period-lock wait: %v", err)
		}
		if isWaiting {
			waiting = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("Cashbook income HTTP handler did not wait for the period row lock")
	}

	if err := archivePeriodFixtureTx(ctx, closer, periodID); err != nil {
		t.Fatalf("archive period while holding close-race lock: %v", err)
	}
	if err := closer.Commit(); err != nil {
		t.Fatalf("commit period close: %v", err)
	}

	select {
	case result := <-response:
		if result.Code != http.StatusConflict {
			t.Fatalf("Cashbook income after close status=%d body=%s, want 409", result.Code, result.Body.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Cashbook income handler did not resume after period closure")
	}

	var ledgerCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid AND idempotency_key=$2
	`, periodID, idempotencyKey).Scan(&ledgerCount); err != nil {
		t.Fatalf("count Cashbook income rows after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.income_posted'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("count Cashbook income audit events after close race: %v", err)
	}
	if ledgerCount != 0 || auditCount != 0 {
		t.Fatalf("period close lost to Cashbook income writer: ledger/audit=%d/%d, want 0/0", ledgerCount, auditCount)
	}
}


func TestCashbookReversalWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(6)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "cashbook_reverse_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create cashbook reversal close-race actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	originalID := createCashbookIncomeFixture(t, db, periodID, actorID,
		"cashbook_reverse_close_race_"+suffix, "Original income before close", 2500, time.Now().UTC())

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Cashbook reversal close-race integration role')
		RETURNING id::text
	`, "cashbook_reverse_close_race_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create cashbook reversal close-race role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions
		WHERE permission_code='finance.cashbook.adjust'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve cashbook adjust permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only cashbook adjust permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign test-only cashbook adjust permission: %v", err)
	}

	handler, err := NewHandler(
		db,
		cashbookReadIntegrationSession{userID: actorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create cashbook reversal handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	const idempotencyKey = "cashbook-reverse-close-race-integration"
	body := `{"reason":"Correction before period closure","occurred_at":"2026-12-26T10:30:00Z","idempotency_key":"` + idempotencyKey + `"}`
	response := make(chan *httptest.ResponseRecorder, 1)
	closer, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin period close transaction: %v", err)
	}
	defer func() { _ = closer.Rollback() }()
	var status string
	if err := closer.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status); err != nil {
		t.Fatalf("lock period before archival: %v", err)
	}
	if status != "draft" {
		t.Fatalf("period status=%q, want draft fixture", status)
	}

	go func() {
		request := httptest.NewRequest(http.MethodPost,
			"/api/v1/operations/periods/"+periodID+"/cashbook/"+originalID+"/reverse",
			strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-cashbook-read-integration-session"})
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, request)
		response <- recorder
	}()

	deadline := time.Now().Add(3 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var isWaiting bool
		if err := db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE pid <> pg_backend_pid()
				  AND datname = current_database()
				  AND wait_event_type = 'Lock'
				  AND query ILIKE '%organization.periods%'
				  AND query ILIKE '%FOR UPDATE%'
			)
		`).Scan(&isWaiting); err != nil {
			t.Fatalf("inspect Cashbook reversal period-lock wait: %v", err)
		}
		if isWaiting {
			waiting = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("Cashbook reversal HTTP handler did not wait for the period row lock")
	}
	if err := archivePeriodFixtureTx(ctx, closer, periodID); err != nil {
		t.Fatalf("archive period while holding close-race lock: %v", err)
	}
	if err := closer.Commit(); err != nil {
		t.Fatalf("commit period close: %v", err)
	}

	select {
	case result := <-response:
		if result.Code != http.StatusConflict {
			t.Fatalf("Cashbook reversal after close status=%d body=%s, want 409", result.Code, result.Body.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Cashbook reversal handler did not resume after period closure")
	}

	var reversalCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid AND reverses_transaction_id=$2::uuid
	`, periodID, originalID).Scan(&reversalCount); err != nil {
		t.Fatalf("count Cashbook reversal rows after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.reversed'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("count Cashbook reversal audit events after close race: %v", err)
	}
	if reversalCount != 0 || auditCount != 0 {
		t.Fatalf("period close lost to Cashbook reversal writer: reversal/audit=%d/%d, want 0/0", reversalCount, auditCount)
	}
}
