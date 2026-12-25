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
