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

func TestCashbookReversalIsExactSingleAppendOnlyOffset(t *testing.T) {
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
	actorID := createUser("cashbook_reversal_actor")
	deniedID := createUser("cashbook_reversal_denied")
	periodID := createPeriodLockFixture(t, db, "draft")
	originalID := createCashbookIncomeFixture(t, db, periodID, actorID,
		"cashbook_reversal_original_"+suffix, "Original contribution", 75000, time.Now().UTC())

	var adjustmentID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'adjustment','out',2500,'IDR','cash','manual-adjustment',
			'Manual adjustment fixture',CURRENT_TIMESTAMP,$2,$3::uuid)
		RETURNING id::text
	`, periodID, "cashbook_reversal_adjustment_"+suffix, actorID).Scan(&adjustmentID); err != nil {
		t.Fatalf("create adjustment fixture: %v", err)
	}

	archivedPeriodID := createPeriodLockFixture(t, db, "archived")
	archivedOriginalID := createCashbookIncomeFixture(t, db, archivedPeriodID, actorID,
		"cashbook_reversal_archived_"+suffix, "Archived contribution", 12000, time.Now().UTC())

	foreignPeriodID := createPeriodLockFixture(t, db, "draft")
	foreignOriginalID := createCashbookIncomeFixture(t, db, foreignPeriodID, actorID,
		"cashbook_reversal_foreign_"+suffix, "Foreign-period contribution", 18000, time.Now().UTC())

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Cashbook reversal integration role')
		RETURNING id::text
	`, "cashbook_reversal_"+suffix).Scan(&roleID); err != nil {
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
	call := func(targetPeriodID, transactionID, userID, token, payload string) *httptest.ResponseRecorder {
		t.Helper()
		h, err := NewHandler(db, cashbookReadIntegrationSession{userID: userID},
			authz.NewService(db), func(next http.Handler) http.Handler { return next })
		if err != nil { t.Fatalf("create handler: %v", err) }
		mux := http.NewServeMux()
		h.Register(mux)
		path := "/api/v1/operations/periods/" + targetPeriodID + "/cashbook/" + transactionID + "/reverse"
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if token != "" { req.AddCookie(&http.Cookie{Name: session.CookieName, Value: token}) }
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res
	}
	body := "{\"reason\":\"Duplicate income entry correction\",\"occurred_at\":\"2026-12-24T11:15:00Z\",\"idempotency_key\":\"cashbook-reversal-001\"}"
	invalidCases := []struct {
		name string
		old  string
		new  string
	}{
		{"empty-reason", `"reason":"Duplicate income entry correction"`, `"reason":""`},
		{"oversized-reason", `"reason":"Duplicate income entry correction"`, `"reason":"` + strings.Repeat("r", 1901) + `"`},
		{"invalid-timestamp", `"occurred_at":"2026-12-24T11:15:00Z"`, `"occurred_at":"yesterday"`},
		{"empty-idempotency", `"idempotency_key":"cashbook-reversal-001"`, `"idempotency_key":""`},
		{"oversized-idempotency", `"idempotency_key":"cashbook-reversal-001"`, `"idempotency_key":"` + strings.Repeat("k", 121) + `"`},
	}
	for _, tc := range invalidCases {
		t.Run("invalid_"+tc.name, func(t *testing.T) {
			payload := strings.Replace(body, tc.old, tc.new, 1)
			if tc.name != "empty-idempotency" && tc.name != "oversized-idempotency" {
				payload = strings.Replace(payload, `"idempotency_key":"cashbook-reversal-001"`, `"idempotency_key":"cashbook-reversal-invalid-`+tc.name+`"`, 1)
			}
			response := call(periodID, originalID, actorID, "finance-cashbook-read-integration-session", payload)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("invalid %s status=%d body=%s, want 400", tc.name, response.Code, response.Body.String())
			}
		})
	}
	var invalidReversalCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid AND reverses_transaction_id=$2::uuid
	`, periodID, originalID).Scan(&invalidReversalCount); err != nil {
		t.Fatalf("count reversal after invalid payload matrix: %v", err)
	}
	if invalidReversalCount != 0 {
		t.Fatalf("invalid reversal requests created %d ledger rows, want 0", invalidReversalCount)
	}
	first := call(periodID, originalID, actorID, "finance-cashbook-read-integration-session", body)
	if first.Code != http.StatusCreated {
		t.Fatalf("reversal status=%d body=%s, want 201", first.Code, first.Body.String())
	}
	var result struct {
		ID string `json:"id"`
		TransactionType string `json:"transaction_type"`
		Direction string `json:"direction"`
		ReversesTransactionID string `json:"reverses_transaction_id"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode reversal response: %v", err)
	}
	if result.ID == "" || result.TransactionType != "reversal" || result.Direction != "out" || result.ReversesTransactionID != originalID {
		t.Fatalf("unexpected reversal response: %+v", result)
	}
	var reversalCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE id=$1::uuid AND period_id=$2::uuid AND transaction_type='reversal'
		  AND direction='out' AND amount=75000 AND currency_code='IDR'
		  AND account_code='cash' AND category_code='donation'
		  AND reverses_transaction_id=$3::uuid AND created_by=$4::uuid
		  AND description LIKE '%Duplicate income entry correction'
	`, result.ID, periodID, originalID, actorID).Scan(&reversalCount); err != nil {
		t.Fatalf("verify exact reversal row: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events
		WHERE transaction_id=$1::uuid AND period_id=$2::uuid
		  AND actor_user_id=$3::uuid AND event_type='reversed'
	`, result.ID, periodID, actorID).Scan(&eventCount); err != nil {
		t.Fatalf("verify immutable reversal event: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.reversed'
		  AND entity_type='cashbook_transaction' AND entity_id=$2::uuid
		  AND reason_code='manual_reversal'
	`, actorID, result.ID).Scan(&auditCount); err != nil {
		t.Fatalf("verify reversal audit event: %v", err)
	}
	if reversalCount != 1 || eventCount != 1 || auditCount != 1 {
		t.Fatalf("reversal side effects row/event/audit=%d/%d/%d, want 1/1/1", reversalCount, eventCount, auditCount)
	}

	retry := call(periodID, originalID, actorID, "finance-cashbook-read-integration-session", body)
	if retry.Code != http.StatusConflict {
		t.Fatalf("duplicate reversal retry status=%d body=%s, want 409", retry.Code, retry.Body.String())
	}
	secondReversal := strings.Replace(body, "cashbook-reversal-001", "cashbook-reversal-002", 1)
	duplicate := call(periodID, originalID, actorID, "finance-cashbook-read-integration-session", secondReversal)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("second reversal status=%d body=%s, want 409", duplicate.Code, duplicate.Body.String())
	}
	unsupported := call(periodID, adjustmentID, actorID, "finance-cashbook-read-integration-session", body)
	if unsupported.Code != http.StatusConflict {
		t.Fatalf("adjustment reversal status=%d body=%s, want 409 until adjustment policy is defined", unsupported.Code, unsupported.Body.String())
	}
	reverseReversal := call(periodID, result.ID, actorID, "finance-cashbook-read-integration-session", body)
	if reverseReversal.Code != http.StatusConflict {
		t.Fatalf("reversal-of-reversal status=%d body=%s, want 409", reverseReversal.Code, reverseReversal.Body.String())
	}
	denied := call(periodID, originalID, deniedID, "finance-cashbook-read-integration-session", body)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("unauthorized reversal status=%d body=%s, want 403", denied.Code, denied.Body.String())
	}
	anonymous := call(periodID, originalID, "", "", body)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous reversal status=%d body=%s, want 401", anonymous.Code, anonymous.Body.String())
	}
	crossPeriod := call(periodID, foreignOriginalID, actorID, "finance-cashbook-read-integration-session", body)
	if crossPeriod.Code != http.StatusNotFound {
		t.Fatalf("cross-period original status=%d body=%s, want 404", crossPeriod.Code, crossPeriod.Body.String())
	}
	archived := call(archivedPeriodID, archivedOriginalID, actorID, "finance-cashbook-read-integration-session", body)
	if archived.Code != http.StatusConflict {
		t.Fatalf("archived-period reversal status=%d body=%s, want 409", archived.Code, archived.Body.String())
	}
	var archivedReversals int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions WHERE reverses_transaction_id=$1::uuid
	`, archivedOriginalID).Scan(&archivedReversals); err != nil {
		t.Fatalf("count archived period reversals: %v", err)
	}
	if archivedReversals != 0 {
		t.Fatalf("archived period received %d reversal rows, want 0", archivedReversals)
	}
}
