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

func TestCashbookReversalCloseRaceLeavesNoEventSideEffects(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(5)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "cashbook_reversal_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create adjustment actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	originalID := createCashbookIncomeFixture(t, db, periodID, actorID, "cashbook_reversal_original_"+suffix, "Original income before close", 18000, time.Now().UTC())
	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Cashbook reversal close-race role')
		RETURNING id::text
	`, "cashbook_reversal_close_race_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create adjustment test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.cashbook.adjust'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve adjustment permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant adjustment permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign adjustment permission: %v", err)
	}

	handler, err := NewHandler(db, cashbookReadIntegrationSession{userID: actorID},
		authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	closer, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closer.Rollback() }()
	var status string
	if err := closer.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status); err != nil {
		t.Fatalf("lock period for archival: %v", err)
	}
	if status != "draft" {
		t.Fatalf("fixture status=%q, want draft", status)
	}

	path := "/api/v1/operations/periods/" + periodID + "/cashbook/" + originalID + "/reverse"
	body := `{"reason":"Correction blocked by period archival","occurred_at":"2026-12-26T11:00:00Z","idempotency_key":"reversal-close-race"}`
	responseResult := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-cashbook-read-integration-session"})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		responseResult <- response
	}()

	deadline := time.Now().Add(5 * time.Second)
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
			t.Fatalf("inspect adjustment writer lock wait: %v", err)
		}
		if isWaiting {
			waiting = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("cashbook reversal endpoint did not wait for the authoritative parent-period lock")
	}

	if err := archivePeriodFixtureTx(ctx, closer, periodID); err != nil {
		t.Fatalf("archive period while holding parent lock: %v", err)
	}
	if err := closer.Commit(); err != nil {
		t.Fatalf("commit period archival: %v", err)
	}

	select {
	case response := <-responseResult:
		if response.Code != http.StatusConflict {
			t.Fatalf("reversal after archival won lock race status=%d body=%s; want HTTP 409 Conflict", response.Code, response.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cashbook reversal endpoint did not resume after archival committed")
	}

	var ledgerCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM finance.cashbook_transactions WHERE period_id=$1::uuid AND reverses_transaction_id=$2::uuid", periodID, originalID).Scan(&ledgerCount); err != nil {
		t.Fatalf("count reversal ledger side effects: %v", err)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM finance.cashbook_events e JOIN finance.cashbook_transactions c ON c.id=e.transaction_id WHERE e.period_id=$1::uuid AND c.reverses_transaction_id=$2::uuid", periodID, originalID).Scan(&eventCount); err != nil {
		t.Fatalf("count reversal event side effects: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.reversed'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("count reversal audit side effects: %v", err)
	}
	if ledgerCount != 0 || eventCount != 0 || auditCount != 0 {
		t.Fatalf("archived-period reversal race left side effects: ledger=%d events=%d audit=%d; want all zero", ledgerCount, eventCount, auditCount)
	}
	var finalStatus string
	if err := db.QueryRowContext(ctx, "SELECT status FROM organization.periods WHERE id=$1::uuid", periodID).Scan(&finalStatus); err != nil {
		t.Fatal(err)
	}
	if finalStatus != "archived" {
		t.Fatalf("period status=%q after race, want archived", finalStatus)
	}
}
