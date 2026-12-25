package operations

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestCashbookIncomeConcurrentIdempotencyCreatesOneLedgerEventAndAudit(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "cashbook_income_concurrent_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create concurrent income actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Cashbook income concurrency integration role')
		RETURNING id::text
	`, "cashbook_income_concurrent_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create concurrent income role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.cashbook.post'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve cashbook post permission: %v", err)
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
		t.Fatalf("assign test-only income permission: %v", err)
	}

	const idempotencyKey = "cashbook-income-concurrent-" + "integration"
	body := `{"amount":"125000","currency_code":"IDR","account_code":"cash-main","category_code":"donation","description":"Concurrent income idempotency test","occurred_at":"2026-12-26T10:30:00Z","idempotency_key":"` + idempotencyKey + `"}`
	h, err := NewHandler(db, cashbookReadIntegrationSession{userID: actorID},
		authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatalf("create concurrent income handler: %v", err)
	}
	mux := http.NewServeMux()
	h.Register(mux)
	call := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost,
			"/api/v1/operations/periods/"+periodID+"/cashbook/income", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-cashbook-read-integration-session"})
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res
	}

	const attempts = 8
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, attempts)
	var workers sync.WaitGroup
	workers.Add(attempts)
	for i := 0; i < attempts; i++ {
		go func() {
			defer workers.Done()
			<-start
			responses <- call()
		}()
	}
	close(start)
	workers.Wait()
	close(responses)

	successes := 0
	for response := range responses {
		if response.Code == http.StatusCreated {
			successes++
		} else if response.Code != http.StatusConflict && response.Code != http.StatusServiceUnavailable {
			t.Fatalf("concurrent income status=%d body=%s; want 201 once and then 409/503",
				response.Code, response.Body.String())
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent income successes=%d, want exactly 1", successes)
	}

	// A later retry must deterministically observe the committed idempotency key.
	retry := call()
	if retry.Code != http.StatusConflict {
		t.Fatalf("concurrent income retry status=%d body=%s, want 409", retry.Code, retry.Body.String())
	}

	var ledgerCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid AND idempotency_key=$2
	`, periodID, idempotencyKey).Scan(&ledgerCount); err != nil {
		t.Fatalf("count concurrent income ledger row: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events e
		JOIN finance.cashbook_transactions t ON t.id=e.transaction_id
		WHERE t.period_id=$1::uuid AND t.idempotency_key=$2 AND e.event_type='posted'
	`, periodID, idempotencyKey).Scan(&eventCount); err != nil {
		t.Fatalf("count concurrent income event: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.income_posted'
		  AND entity_type='cashbook_transaction'
		  AND entity_id IN (SELECT id FROM finance.cashbook_transactions
		    WHERE period_id=$2::uuid AND idempotency_key=$3)
	`, actorID, periodID, idempotencyKey).Scan(&auditCount); err != nil {
		t.Fatalf("count concurrent income audit: %v", err)
	}
	if ledgerCount != 1 || eventCount != 1 || auditCount != 1 {
		t.Fatalf("concurrent income side effects ledger/event/audit=%d/%d/%d, want 1/1/1",
			ledgerCount, eventCount, auditCount)
	}
}
