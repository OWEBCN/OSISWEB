package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestCashbookIncomePostingIsAtomicPeriodScopedAndIdempotent(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var id string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active')
			RETURNING id::text
		`, prefix+"_"+suffix).Scan(&id); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return id
	}
	actorID := createUser("cashbook_income_actor")
	deniedID := createUser("cashbook_income_denied")
	periodID := createPeriodLockFixture(t, db, "draft")
	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Cashbook income integration role')
		RETURNING id::text
	`, "cashbook_income_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.cashbook.post'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve cashbook post permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only cashbook post permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign test-only cashbook post permission: %v", err)
	}
	call := func(userID, token, payload string) *httptest.ResponseRecorder {
		t.Helper()
		h, err := NewHandler(db, cashbookReadIntegrationSession{userID: userID},
			authz.NewService(db), func(next http.Handler) http.Handler { return next })
		if err != nil { t.Fatalf("create handler: %v", err) }
		mux := http.NewServeMux()
		h.Register(mux)
		path := "/api/v1/operations/periods/" + periodID + "/cashbook/income"
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if token != "" { req.AddCookie(&http.Cookie{Name: session.CookieName, Value: token}) }
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res
	}
	body := "{\"amount\":125000,\"currency_code\":\"IDR\",\"account_code\":\"cash-main\",\"category_code\":\"donation\",\"description\":\"Voluntary contribution received\",\"occurred_at\":\"2026-12-24T10:30:00Z\",\"idempotency_key\":\"income-2026-12-24-001\"}"
	first := call(actorID, "finance-cashbook-read-integration-session", body)
	if first.Code != http.StatusCreated {
		t.Fatalf("income post status=%d body=%s, want 201", first.Code, first.Body.String())
	}
	if first.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("income post Cache-Control=%q, want no-store", first.Header().Get("Cache-Control"))
	}
	var result struct {
		ID string `json:"id"`
		TransactionNumber int64 `json:"transaction_number"`
		TransactionType string `json:"transaction_type"`
		Direction string `json:"direction"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode income response: %v", err)
	}
	if result.ID == "" || result.TransactionNumber <= 0 || result.TransactionType != "income" || result.Direction != "in" {
		t.Fatalf("unexpected income response: %+v", result)
	}
	var ledgerCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE id=$1::uuid AND period_id=$2::uuid AND transaction_type='income'
		  AND direction='in' AND amount=125000 AND currency_code='IDR'
		  AND account_code='cash-main' AND category_code='donation' AND created_by=$3::uuid
	`, result.ID, periodID, actorID).Scan(&ledgerCount); err != nil {
		t.Fatalf("count income ledger row: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events
		WHERE transaction_id=$1::uuid AND period_id=$2::uuid AND actor_user_id=$3::uuid
		  AND event_type='posted'
	`, result.ID, periodID, actorID).Scan(&eventCount); err != nil {
		t.Fatalf("count generated cashbook event: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.income_posted'
		  AND entity_type='cashbook_transaction' AND entity_id=$2::uuid
	`, actorID, result.ID).Scan(&auditCount); err != nil {
		t.Fatalf("count income audit event: %v", err)
	}
	if ledgerCount != 1 || eventCount != 1 || auditCount != 1 {
		t.Fatalf("income side effects ledger/event/audit=%d/%d/%d, want 1/1/1", ledgerCount, eventCount, auditCount)
	}

	// Decimal-string input must preserve the full signed BIGINT range without
	// passing through a browser/JSON floating-point number.
	maximumBody := strings.Replace(body, `"amount":125000`, `"amount":"9223372036854775807"`, 1)
	maximumBody = strings.Replace(maximumBody, "income-2026-12-24-001", "income-2026-12-24-maximum", 1)
	maximum := call(actorID, "finance-cashbook-read-integration-session", maximumBody)
	if maximum.Code != http.StatusCreated {
		t.Fatalf("maximum BIGINT income status=%d body=%s, want 201", maximum.Code, maximum.Body.String())
	}
	var maximumAmount int64
	if err := db.QueryRowContext(ctx, `
		SELECT amount FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid AND idempotency_key='income-2026-12-24-maximum'
	`, periodID).Scan(&maximumAmount); err != nil {
		t.Fatalf("read maximum BIGINT income amount: %v", err)
	}
	if maximumAmount != 9223372036854775807 {
		t.Fatalf("maximum BIGINT income amount=%d, want 9223372036854775807", maximumAmount)
	}
	overflowBody := strings.Replace(maximumBody, "9223372036854775807", "9223372036854775808", 1)
	overflowBody = strings.Replace(overflowBody, "income-2026-12-24-maximum", "income-2026-12-24-overflow", 1)
	overflow := call(actorID, "finance-cashbook-read-integration-session", overflowBody)
	if overflow.Code != http.StatusBadRequest {
		t.Fatalf("overflow income status=%d body=%s, want 400", overflow.Code, overflow.Body.String())
	}
	retry := call(actorID, "finance-cashbook-read-integration-session", body)
	if retry.Code != http.StatusConflict {
		t.Fatalf("duplicate income post status=%d body=%s, want 409", retry.Code, retry.Body.String())
	}
	denied := call(deniedID, "finance-cashbook-read-integration-session", body)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("unauthorized income post status=%d body=%s, want 403", denied.Code, denied.Body.String())
	}
	anonymous := call("", "", body)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous income post status=%d body=%s, want 401", anonymous.Code, anonymous.Body.String())
	}
	invalid := call(actorID, "finance-cashbook-read-integration-session", strings.Replace(body, "\"amount\":125000", "\"amount\":0", 1))
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid income amount status=%d body=%s, want 400", invalid.Code, invalid.Body.String())
	}
	invalidCases := []struct {
		name string
		old  string
		new  string
	}{
		{"negative-amount", `"amount":125000`, `"amount":-1`},
		{"decimal-amount", `"amount":125000`, `"amount":12.5`},
		{"currency-short", `"currency_code":"IDR"`, `"currency_code":"ID"`},
		{"currency-nonalphabetic", `"currency_code":"IDR"`, `"currency_code":"I1R"`},
		{"account-empty", `"account_code":"cash-main"`, `"account_code":""`},
		{"account-too-long", `"account_code":"cash-main"`, `"account_code":"` + strings.Repeat("a", 49) + `"`},
		{"category-empty", `"category_code":"donation"`, `"category_code":""`},
		{"category-too-long", `"category_code":"donation"`, `"category_code":"` + strings.Repeat("c", 49) + `"`},
		{"description-empty", `"description":"Voluntary contribution received"`, `"description":""`},
		{"description-too-long", `"description":"Voluntary contribution received"`, `"description":"` + strings.Repeat("d", 2001) + `"`},
		{"timestamp-invalid", `"occurred_at":"2026-12-24T10:30:00Z"`, `"occurred_at":"yesterday"`},
		{"idempotency-empty", `"idempotency_key":"income-2026-12-24-001"`, `"idempotency_key":""`},
		{"idempotency-too-long", `"idempotency_key":"income-2026-12-24-001"`, `"idempotency_key":"` + strings.Repeat("k", 121) + `"`},
	}
	for _, tc := range invalidCases {
		t.Run("invalid_"+tc.name, func(t *testing.T) {
			payload := strings.Replace(body, tc.old, tc.new, 1)
			if tc.name != "idempotency-empty" && tc.name != "idempotency-too-long" {
				payload = strings.Replace(payload, `"idempotency_key":"income-2026-12-24-001"`, `"idempotency_key":"income-invalid-`+tc.name+`"`, 1)
			}
			response := call(actorID, "finance-cashbook-read-integration-session", payload)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("invalid %s status=%d body=%s, want 400", tc.name, response.Code, response.Body.String())
			}
		})
	}
	var ledgerAfterInvalid, eventsAfterInvalid, auditAfterInvalid int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid AND idempotency_key IN ('income-2026-12-24-001','income-2026-12-24-maximum')
	`, periodID).Scan(&ledgerAfterInvalid); err != nil {
		t.Fatalf("count income ledger after invalid matrix: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events e
		JOIN finance.cashbook_transactions t ON t.id=e.transaction_id
		WHERE t.period_id=$1::uuid AND t.idempotency_key IN ('income-2026-12-24-001','income-2026-12-24-maximum')
	`, periodID).Scan(&eventsAfterInvalid); err != nil {
		t.Fatalf("count income events after invalid matrix: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.income_posted'
		  AND entity_type='cashbook_transaction'
		  AND entity_id IN (SELECT id FROM finance.cashbook_transactions WHERE period_id=$2::uuid
		    AND idempotency_key IN ('income-2026-12-24-001','income-2026-12-24-maximum'))
	`, actorID, periodID).Scan(&auditAfterInvalid); err != nil {
		t.Fatalf("count income audit after invalid matrix: %v", err)
	}
	if ledgerAfterInvalid != 2 || eventsAfterInvalid != 2 || auditAfterInvalid != 2 {
		t.Fatalf("invalid income requests changed ledger/event/audit=%d/%d/%d; want unchanged 2/2/2", ledgerAfterInvalid, eventsAfterInvalid, auditAfterInvalid)
	}
	var finalCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid AND idempotency_key='income-2026-12-24-001'
	`, periodID).Scan(&finalCount); err != nil {
		t.Fatalf("count final idempotent ledger row: %v", err)
	}
	if finalCount != 1 {
		t.Fatalf("income ledger row count after retry/denials=%d, want 1", finalCount)
	}
}
