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

func TestCashbookAdjustmentPostingIsAtomicPeriodScopedAndIdempotent(t *testing.T) {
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
	actorID := createUser("cashbook_adjustment_actor")
	deniedID := createUser("cashbook_adjustment_denied")
	periodID := createPeriodLockFixture(t, db, "draft")
	archivedPeriodID := createPeriodLockFixture(t, db, "archived")

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Cashbook adjustment integration role')
		RETURNING id::text
	`, "cashbook_adjustment_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.cashbook.adjust'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve cashbook adjust permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only cashbook adjust permission: %v", err)
	}
	for _, targetPeriod := range []string{periodID, archivedPeriodID} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, actorID, roleID, targetPeriod); err != nil {
			t.Fatalf("assign test-only cashbook adjust permission: %v", err)
		}
	}
	call := func(targetPeriodID, userID, token, payload string) *httptest.ResponseRecorder {
		t.Helper()
		h, err := NewHandler(db, cashbookReadIntegrationSession{userID: userID},
			authz.NewService(db), func(next http.Handler) http.Handler { return next })
		if err != nil {
			t.Fatalf("create handler: %v", err)
		}
		mux := http.NewServeMux()
		h.Register(mux)
		path := "/api/v1/operations/periods/" + targetPeriodID + "/cashbook/adjustments"
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.AddCookie(&http.Cookie{Name: session.CookieName, Value: token})
		}
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res
	}
	body := `{"amount":"25000","direction":"out","currency_code":"IDR","account_code":"cash-main","category_code":"correction","description":"Penyesuaian saldo kas","reason":"Koreksi berdasarkan berita acara pemeriksaan","occurred_at":"2026-12-26T10:30:00Z","idempotency_key":"cashbook-adjustment-001"}`
	first := call(periodID, actorID, "finance-cashbook-read-integration-session", body)
	if first.Code != http.StatusCreated {
		t.Fatalf("adjustment post status=%d body=%s, want 201", first.Code, first.Body.String())
	}
	if first.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("adjustment Cache-Control=%q, want no-store", first.Header().Get("Cache-Control"))
	}
	var result struct {
		ID string `json:"id"`
		TransactionNumber int64 `json:"transaction_number"`
		TransactionType string `json:"transaction_type"`
		Direction string `json:"direction"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode adjustment response: %v", err)
	}
	if result.ID == "" || result.TransactionNumber <= 0 || result.TransactionType != "adjustment" || result.Direction != "out" {
		t.Fatalf("unexpected adjustment response: %+v", result)
	}
	var ledgerCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE id=$1::uuid AND period_id=$2::uuid AND transaction_type='adjustment'
		  AND direction='out' AND amount=25000 AND currency_code='IDR'
		  AND account_code='cash-main' AND category_code='correction'
		  AND description='Penyesuaian saldo kas | Alasan penyesuaian: Koreksi berdasarkan berita acara pemeriksaan'
		  AND created_by=$3::uuid
	`, result.ID, periodID, actorID).Scan(&ledgerCount); err != nil {
		t.Fatalf("count adjustment ledger row: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events
		WHERE transaction_id=$1::uuid AND period_id=$2::uuid
		  AND actor_user_id=$3::uuid AND event_type='posted'
	`, result.ID, periodID, actorID).Scan(&eventCount); err != nil {
		t.Fatalf("count generated adjustment event: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.adjusted'
		  AND entity_type='cashbook_transaction' AND entity_id=$2::uuid
		  AND reason_code='manual_adjustment'
	`, actorID, result.ID).Scan(&auditCount); err != nil {
		t.Fatalf("count adjustment audit event: %v", err)
	}
	if ledgerCount != 1 || eventCount != 1 || auditCount != 1 {
		t.Fatalf("adjustment side effects ledger/event/audit=%d/%d/%d, want 1/1/1", ledgerCount, eventCount, auditCount)
	}

	retry := call(periodID, actorID, "finance-cashbook-read-integration-session", body)
	if retry.Code != http.StatusConflict {
		t.Fatalf("duplicate adjustment retry status=%d body=%s, want 409", retry.Code, retry.Body.String())
	}

	// The ledger stores signed PostgreSQL BIGINT values. Accept the exact
	// positive maximum without float conversion and reject zero, negative, and
	// overflowing decimal strings before any ledger/event/audit side effect.
	maxAmountBody := strings.Replace(body, `"amount":"25000"`, `"amount":"9223372036854775807"`, 1)
	maxAmountBody = strings.Replace(maxAmountBody, `"idempotency_key":"cashbook-adjustment-001"`, `"idempotency_key":"cashbook-adjustment-max"`, 1)
	if response := call(periodID, actorID, "finance-cashbook-read-integration-session", maxAmountBody); response.Code != http.StatusCreated {
		t.Fatalf("maximum positive BIGINT adjustment status=%d body=%s, want 201", response.Code, response.Body.String())
	}
	for _, amount := range []string{"0", "-1", "9223372036854775808"} {
		invalidAmount := strings.Replace(body, `"amount":"25000"`, `"amount":"`+amount+`"`, 1)
		invalidAmount = strings.Replace(invalidAmount, `"idempotency_key":"cashbook-adjustment-001"`, `"idempotency_key":"cashbook-adjustment-invalid-`+strings.ReplaceAll(amount, "-", "neg")+`"`, 1)
		if response := call(periodID, actorID, "finance-cashbook-read-integration-session", invalidAmount); response.Code != http.StatusBadRequest {
			t.Fatalf("invalid adjustment amount %q status=%d body=%s, want 400", amount, response.Code, response.Body.String())
		}
	}
	invalidCurrency := strings.Replace(body, `"currency_code":"IDR"`, `"currency_code":"ID"`, 1)
	invalidCurrency = strings.Replace(invalidCurrency, `"idempotency_key":"cashbook-adjustment-001"`, `"idempotency_key":"cashbook-adjustment-invalid-currency"`, 1)
	if response := call(periodID, actorID, "finance-cashbook-read-integration-session", invalidCurrency); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid adjustment currency status=%d body=%s, want 400", response.Code, response.Body.String())
	}

	// Concurrent retries with one period-scoped idempotency key may yield one
	// successful insert and conflict/serialization responses, but never more
	// than one ledger row, generated event, or audit record.
	concurrentBody := strings.Replace(body, `"idempotency_key":"cashbook-adjustment-001"`, `"idempotency_key":"cashbook-adjustment-concurrent"`, 1)
	const concurrentAttempts = 8
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, concurrentAttempts)
	for i := 0; i < concurrentAttempts; i++ {
		go func() {
			<-start
			responses <- call(periodID, actorID, "finance-cashbook-read-integration-session", concurrentBody)
		}()
	}
	close(start)
	successes := 0
	for i := 0; i < concurrentAttempts; i++ {
		response := <-responses
		if response.Code == http.StatusCreated {
			successes++
		} else if response.Code != http.StatusConflict && response.Code != http.StatusServiceUnavailable {
			t.Fatalf("concurrent duplicate adjustment status=%d body=%s; want 201 once and then 409/503", response.Code, response.Body.String())
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent idempotent adjustment successes=%d, want exactly 1", successes)
	}
	var concurrentLedger, concurrentEvents, concurrentAudit int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid AND idempotency_key='cashbook-adjustment-concurrent'
	`, periodID).Scan(&concurrentLedger); err != nil {
		t.Fatalf("count concurrent adjustment ledger rows: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events
		WHERE period_id=$1::uuid AND transaction_id IN (
			SELECT id FROM finance.cashbook_transactions
			WHERE period_id=$1::uuid AND idempotency_key='cashbook-adjustment-concurrent'
		)
	`, periodID).Scan(&concurrentEvents); err != nil {
		t.Fatalf("count concurrent adjustment events: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.adjusted'
		  AND entity_id IN (
			SELECT id FROM finance.cashbook_transactions
			WHERE period_id=$2::uuid AND idempotency_key='cashbook-adjustment-concurrent'
		  )
	`, actorID, periodID).Scan(&concurrentAudit); err != nil {
		t.Fatalf("count concurrent adjustment audit events: %v", err)
	}
	if concurrentLedger != 1 || concurrentEvents != 1 || concurrentAudit != 1 {
		t.Fatalf("concurrent duplicate side effects ledger/event/audit=%d/%d/%d; want 1/1/1", concurrentLedger, concurrentEvents, concurrentAudit)
	}
	// Exercise each independent request-field boundary. Invalid payloads must
	// fail before opening a ledger/event/audit write transaction.
	invalidCases := []struct {
		name string
		old  string
		new  string
	}{
		{"account-empty", `"account_code":"cash-main"`, `"account_code":""`},
		{"account-too-long", `"account_code":"cash-main"`, `"account_code":"` + strings.Repeat("a", 49) + `"`},
		{"category-empty", `"category_code":"correction"`, `"category_code":""`},
		{"category-too-long", `"category_code":"correction"`, `"category_code":"` + strings.Repeat("c", 49) + `"`},
		{"description-empty", `"description":"Penyesuaian saldo kas"`, `"description":""`},
		{"description-too-long", `"description":"Penyesuaian saldo kas"`, `"description":"` + strings.Repeat("d", 1401) + `"`},
		{"reason-too-long", `"reason":"Koreksi berdasarkan berita acara pemeriksaan"`, `"reason":"` + strings.Repeat("r", 501) + `"`},
		{"timestamp-invalid", `"occurred_at":"2026-12-26T10:30:00Z"`, `"occurred_at":"yesterday"`},
		{"idempotency-empty", `"idempotency_key":"cashbook-adjustment-001"`, `"idempotency_key":""`},
		{"idempotency-too-long", `"idempotency_key":"cashbook-adjustment-001"`, `"idempotency_key":"` + strings.Repeat("k", 121) + `"`},
		{"currency-nonalphabetic", `"currency_code":"IDR"`, `"currency_code":"I1R"`},
		{"amount-decimal", `"amount":"25000"`, `"amount":"25.5"`},
		{"direction-null", `"direction":"out"`, `"direction":null`},
		{"amount-null", `"amount":"25000"`, `"amount":null`},
		{"currency-null", `"currency_code":"IDR"`, `"currency_code":null`},
		{"account-null", `"account_code":"cash-main"`, `"account_code":null`},
		{"category-null", `"category_code":"correction"`, `"category_code":null`},
		{"description-null", `"description":"Penyesuaian saldo kas"`, `"description":null`},
		{"reason-null", `"reason":"Koreksi berdasarkan berita acara pemeriksaan"`, `"reason":null`},
		{"timestamp-null", `"occurred_at":"2026-12-26T10:30:00Z"`, `"occurred_at":null`},
		{"idempotency-null", `"idempotency_key":"cashbook-adjustment-001"`, `"idempotency_key":null`},
		{"currency-too-long", `"currency_code":"IDR"`, `"currency_code":"IDRR"`},
	}
	for _, tc := range invalidCases {
		t.Run("invalid_"+tc.name, func(t *testing.T) {
			payload := strings.Replace(body, tc.old, tc.new, 1)
			if tc.name != "idempotency-empty" && tc.name != "idempotency-too-long" {
				payload = strings.Replace(payload, `"idempotency_key":"cashbook-adjustment-001"`, `"idempotency_key":"cashbook-adjustment-invalid-`+tc.name+`"`, 1)
			}
			response := call(periodID, actorID, "finance-cashbook-read-integration-session", payload)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("invalid %s status=%d body=%s, want 400", tc.name, response.Code, response.Body.String())
			}
		})
	}
	positiveCases := []struct {
		name string
		old  string
		new  string
	}{
		{"minimum-amount", `"amount":"25000"`, `"amount":"1"`},
		{"maximum-account-code", `"account_code":"cash-main"`, `"account_code":"` + strings.Repeat("a", 48) + `"`},
		{"maximum-category-code", `"category_code":"correction"`, `"category_code":"` + strings.Repeat("c", 48) + `"`},
		{"maximum-description", `"description":"Penyesuaian saldo kas"`, `"description":"` + strings.Repeat("d", 1400) + `"`},
		{"maximum-reason", `"reason":"Koreksi berdasarkan berita acara pemeriksaan"`, `"reason":"` + strings.Repeat("r", 500) + `"`},
		{"maximum-idempotency-key", `"idempotency_key":"cashbook-adjustment-001"`, `"idempotency_key":"` + strings.Repeat("k", 120) + `"`},
		{"lowercase-currency-normalized", `"currency_code":"IDR"`, `"currency_code":"idr"`},
		{"rfc3339-nanosecond-timestamp", `"occurred_at":"2026-12-26T10:30:00Z"`, `"occurred_at":"2026-12-26T10:30:00.123456789Z"`},
	}
	for _, tc := range positiveCases {
		t.Run("valid_"+tc.name, func(t *testing.T) {
			payload := strings.Replace(body, tc.old, tc.new, 1)
			if tc.name != "maximum-idempotency-key" {
				payload = strings.Replace(payload, `"idempotency_key":"cashbook-adjustment-001"`, `"idempotency_key":"cashbook-adjustment-valid-`+tc.name+`"`, 1)
			}
			response := call(periodID, actorID, "finance-cashbook-read-integration-session", payload)
			if response.Code != http.StatusCreated {
				t.Fatalf("valid %s status=%d body=%s, want 201", tc.name, response.Code, response.Body.String())
			}
		})
	}
	var invalidLedgerCount, invalidEventCount, invalidAuditCount int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM finance.cashbook_transactions WHERE period_id=$1::uuid", periodID).Scan(&invalidLedgerCount); err != nil {
		t.Fatalf("count ledger after invalid adjustment matrix: %v", err)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM finance.cashbook_events WHERE period_id=$1::uuid", periodID).Scan(&invalidEventCount); err != nil {
		t.Fatalf("count events after invalid adjustment matrix: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.adjusted'
	`, actorID).Scan(&invalidAuditCount); err != nil {
		t.Fatalf("count audit after invalid adjustment matrix: %v", err)
	}
	if invalidLedgerCount != 11 || invalidEventCount != 11 || invalidAuditCount != 11 {
		t.Fatalf("invalid adjustment requests caused side effects ledger/event/audit=%d/%d/%d; want 11/11/11", invalidLedgerCount, invalidEventCount, invalidAuditCount)
	}
	invalidDirection := strings.Replace(body, `"direction":"out"`, `"direction":"sideways"`, 1)
	if response := call(periodID, actorID, "finance-cashbook-read-integration-session", invalidDirection); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid adjustment direction status=%d body=%s, want 400", response.Code, response.Body.String())
	}
	missingReason := strings.Replace(body, `"reason":"Koreksi berdasarkan berita acara pemeriksaan"`, `"reason":""`, 1)
	if response := call(periodID, actorID, "finance-cashbook-read-integration-session", missingReason); response.Code != http.StatusBadRequest {
		t.Fatalf("missing adjustment reason status=%d body=%s, want 400", response.Code, response.Body.String())
	}
	if response := call(periodID, deniedID, "finance-cashbook-read-integration-session", body); response.Code != http.StatusForbidden {
		t.Fatalf("unauthorized adjustment status=%d body=%s, want 403", response.Code, response.Body.String())
	}
	if response := call(periodID, actorID, "", body); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous adjustment status=%d body=%s, want 401", response.Code, response.Body.String())
	}
	if response := call(archivedPeriodID, actorID, "finance-cashbook-read-integration-session", body); response.Code != http.StatusConflict {
		t.Fatalf("archived-period adjustment status=%d body=%s, want 409", response.Code, response.Body.String())
	}
	var finalCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid AND idempotency_key='cashbook-adjustment-001'
	`, periodID).Scan(&finalCount); err != nil {
		t.Fatalf("count final adjustment ledger row: %v", err)
	}
	if finalCount != 1 {
		t.Fatalf("adjustment ledger row count after retry/denials=%d, want 1", finalCount)
	}
}


func TestCashbookAdjustmentPostingSerializesWithPeriodArchival(t *testing.T) {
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
	`, "cashbook_adjustment_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create adjustment actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Cashbook adjustment close-race role')
		RETURNING id::text
	`, "cashbook_adjustment_close_race_"+suffix).Scan(&roleID); err != nil {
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

	path := "/api/v1/operations/periods/" + periodID + "/cashbook/adjustments"
	body := `{"amount":"18000","direction":"in","currency_code":"IDR","account_code":"cash-main","category_code":"correction","description":"Adjustment close race","reason":"Concurrency regression test","occurred_at":"2026-12-26T11:00:00Z","idempotency_key":"adjustment-close-race"}`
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
		t.Fatal("cashbook adjustment endpoint did not wait for the authoritative parent-period lock")
	}

	if err := archivePeriodFixtureTx(ctx, closer, periodID); err != nil {
		t.Fatalf("archive period while holding parent lock: %v", err)
	}
	if err := closer.Commit(); err != nil {
		t.Fatalf("commit period archival: %v", err)
	}

	select {
	case response := <-responseResult:
		if response.Code != http.StatusConflict && response.Code != http.StatusServiceUnavailable {
			t.Fatalf("adjustment after archival won lock race status=%d body=%s; want fail-closed 409 or serialization 503", response.Code, response.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cashbook adjustment endpoint did not resume after archival committed")
	}

	var ledgerCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM finance.cashbook_transactions WHERE period_id=$1::uuid", periodID).Scan(&ledgerCount); err != nil {
		t.Fatalf("count adjustment ledger side effects: %v", err)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM finance.cashbook_events WHERE period_id=$1::uuid", periodID).Scan(&eventCount); err != nil {
		t.Fatalf("count adjustment event side effects: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.adjusted'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("count adjustment audit side effects: %v", err)
	}
	if ledgerCount != 0 || eventCount != 0 || auditCount != 0 {
		t.Fatalf("archived-period race left side effects: ledger=%d events=%d audit=%d; want all zero", ledgerCount, eventCount, auditCount)
	}
	var finalStatus string
	if err := db.QueryRowContext(ctx, "SELECT status FROM organization.periods WHERE id=$1::uuid", periodID).Scan(&finalStatus); err != nil {
		t.Fatal(err)
	}
	if finalStatus != "archived" {
		t.Fatalf("period status=%q after race, want archived", finalStatus)
	}
}
