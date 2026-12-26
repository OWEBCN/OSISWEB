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

func TestCashbookIncomeAuditFailureRollsBackLedgerAndEvent(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "cashbook_income_audit_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create income actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Cashbook income audit-failure role') RETURNING id::text
	`, "cashbook_income_audit_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create income role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.cashbook.post'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve Cashbook post permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only income permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign income permission: %v", err)
	}

	handler, err := NewHandler(db, cashbookReadIntegrationSession{userID: actorID},
		authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	_, err = db.ExecContext(ctx, `
		CREATE OR REPLACE FUNCTION public.reject_cashbook_income_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
			RAISE EXCEPTION ''forced Cashbook income audit failure'';
		END;';
		CREATE TRIGGER reject_cashbook_income_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'finance.cashbook.income_posted')
		EXECUTE FUNCTION public.reject_cashbook_income_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install income audit failure trigger: %v", err)
	}
	removeTrigger := func() {
		_, _ = db.ExecContext(context.Background(), "DROP TRIGGER IF EXISTS reject_cashbook_income_audit_for_test ON audit.events")
		_, _ = db.ExecContext(context.Background(), "DROP FUNCTION IF EXISTS public.reject_cashbook_income_audit_for_test()")
	}
	defer removeTrigger()

	body := `{"amount":"42000","currency_code":"IDR","account_code":"cash-main","category_code":"donation","description":"Income must roll back when audit fails","occurred_at":"2026-12-26T11:00:00Z","idempotency_key":"income-audit-failure"}`
	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/operations/periods/"+periodID+"/cashbook/income",
		strings.NewReader(body)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-cashbook-read-integration-session"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("income with failed mandatory audit status=%d body=%s, want 503", response.Code, response.Body.String())
	}

	var ledgerCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid AND idempotency_key='income-audit-failure'
	`, periodID).Scan(&ledgerCount); err != nil {
		t.Fatalf("count income ledger rows after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events e
		JOIN finance.cashbook_transactions c ON c.id=e.transaction_id
		WHERE c.period_id=$1::uuid AND c.idempotency_key='income-audit-failure'
	`, periodID).Scan(&eventCount); err != nil {
		t.Fatalf("count income events after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.income_posted'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("count income audit rows after forced failure: %v", err)
	}
	if ledgerCount != 0 || eventCount != 0 || auditCount != 0 {
		t.Fatalf("income audit failure escaped transaction: ledger/event/audit=%d/%d/%d; want 0/0/0",
			ledgerCount, eventCount, auditCount)
	}
}
