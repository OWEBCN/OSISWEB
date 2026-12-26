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

func TestCashbookReversalAuditFailureRollsBackLedgerAndEvent(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "cashbook_reversal_audit_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create reversal actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	originalID := createCashbookIncomeFixture(t, db, periodID, actorID,
		"cashbook_reversal_audit_original_"+suffix, "Original contribution", 42000, time.Now().UTC())

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Cashbook reversal audit-failure role') RETURNING id::text
	`, "cashbook_reversal_audit_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create reversal role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.cashbook.adjust'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve Cashbook adjustment permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only reversal permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign reversal permission: %v", err)
	}

	handler, err := NewHandler(db, cashbookReadIntegrationSession{userID: actorID},
		authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	_, err = db.ExecContext(ctx, `
		CREATE OR REPLACE FUNCTION public.reject_cashbook_reversal_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
			RAISE EXCEPTION ''forced Cashbook reversal audit failure'';
		END;';
		CREATE TRIGGER reject_cashbook_reversal_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'finance.cashbook.reversed')
		EXECUTE FUNCTION public.reject_cashbook_reversal_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install reversal audit failure trigger: %v", err)
	}
	removeTrigger := func() {
		_, _ = db.ExecContext(context.Background(), "DROP TRIGGER IF EXISTS reject_cashbook_reversal_audit_for_test ON audit.events")
		_, _ = db.ExecContext(context.Background(), "DROP FUNCTION IF EXISTS public.reject_cashbook_reversal_audit_for_test()")
	}
	defer removeTrigger()

	body := `{"reason":"Duplicate income correction","occurred_at":"2026-12-26T11:00:00Z","idempotency_key":"reversal-audit-failure"}`
	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/operations/periods/"+periodID+"/cashbook/"+originalID+"/reverse",
		strings.NewReader(body)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-cashbook-read-integration-session"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("reversal with failed mandatory audit status=%d body=%s, want 503", response.Code, response.Body.String())
	}

	var originalCount, reversalCount, reversalEventCount, reversalAuditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE id=$1::uuid AND period_id=$2::uuid AND transaction_type='income'
		  AND direction='in' AND amount=42000 AND description='Original contribution'
	`, originalID, periodID).Scan(&originalCount); err != nil {
		t.Fatalf("verify original ledger row: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid AND reverses_transaction_id=$2::uuid
	`, periodID, originalID).Scan(&reversalCount); err != nil {
		t.Fatalf("count reversal ledger rows after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events e
		JOIN finance.cashbook_transactions c ON c.id=e.transaction_id
		WHERE e.period_id=$1::uuid AND c.reverses_transaction_id=$2::uuid
		  AND e.event_type='reversed'
	`, periodID, originalID).Scan(&reversalEventCount); err != nil {
		t.Fatalf("count reversal events after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.reversed'
	`, actorID).Scan(&reversalAuditCount); err != nil {
		t.Fatalf("count reversal audit rows after forced failure: %v", err)
	}
	if originalCount != 1 || reversalCount != 0 || reversalEventCount != 0 || reversalAuditCount != 0 {
		t.Fatalf("audit failure escaped transaction: original/reversal/event/audit=%d/%d/%d/%d; want 1/0/0/0",
			originalCount, reversalCount, reversalEventCount, reversalAuditCount)
	}
}
