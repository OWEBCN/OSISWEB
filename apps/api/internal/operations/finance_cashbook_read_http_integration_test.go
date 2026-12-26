package operations

import (
	"context"
	"database/sql"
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

type cashbookReadIntegrationSession struct {
	userID string
}

func (s cashbookReadIntegrationSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "finance-cashbook-read-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func createCashbookIncomeFixture(t *testing.T, db *sql.DB, periodID, actorID, key, description string, amount int64, occurredAt time.Time) string {
	t.Helper()
	var transactionID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'income','in',$2,'IDR','cash','donation',$3,$4,$5,$6::uuid)
		RETURNING id::text
	`, periodID, amount, description, occurredAt, key, actorID).Scan(&transactionID); err != nil {
		t.Fatalf("create %s cashbook income fixture: %v", key, err)
	}
	return transactionID
}

func TestCashbookListAndHistoryReadsStayWithinAuthorizedPeriod(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var userID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active')
			RETURNING id::text
		`, prefix+"_"+suffix).Scan(&userID); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return userID
	}
	ownerID := createUser("cashbook_read_owner")
	otherPeriodUserID := createUser("cashbook_read_other_period")
	periodID := createPeriodLockFixture(t, db, "draft")
	unrelatedPeriodID := createPeriodLockFixture(t, db, "draft")

	now := time.Now().UTC()
	firstID := createCashbookIncomeFixture(t, db, periodID, ownerID, "cb_read_a1_"+suffix, "First period-A income", 100, now.Add(-2*time.Minute))
	secondID := createCashbookIncomeFixture(t, db, periodID, ownerID, "cb_read_a2_"+suffix, "Second period-A income", 200, now.Add(-time.Minute))
	unrelatedID := createCashbookIncomeFixture(t, db, unrelatedPeriodID, otherPeriodUserID, "cb_read_b_"+suffix, "Unrelated period-B income", 999, now)
	var highPrecisionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'income','in',9007199254740993,'IDR','vault','donation',
			'Above JavaScript safe integer', $2, $3, $4::uuid)
		RETURNING id::text
	`, periodID, now.Add(time.Minute), "cb_read_high_precision_"+suffix, ownerID).Scan(&highPrecisionID); err != nil {
		t.Fatalf("create high-precision cashbook income fixture: %v", err)
	}
	var foreignCurrencyID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'income','in',7000,'EUR','cash-main','donation',
			'Same account, separate currency', $2, $3, $4::uuid)
		RETURNING id::text
	`, periodID, now.Add(2*time.Minute), "cb_read_eur_"+suffix, ownerID).Scan(&foreignCurrencyID); err != nil {
		t.Fatalf("create foreign-currency cashbook fixture: %v", err)
	}
	// More than one page of older entries proves that paging reaches the full
	// period ledger without changing balances in the existing cash account.
	for i := 0; i < 101; i++ {
		_, err := db.ExecContext(ctx, `
			INSERT INTO finance.cashbook_transactions(
				period_id,transaction_type,direction,amount,currency_code,account_code,
				category_code,description,occurred_at,idempotency_key,created_by
			) VALUES($1::uuid,'income','in',1,'IDR','history-page','donation',$2,$3,$4,$5::uuid)
		`, periodID, fmt.Sprintf("Historical page row %03d", i),
			now.Add(-3*time.Minute-time.Duration(i)*time.Second),
			fmt.Sprintf("cb_read_page_%s_%03d", suffix, i), ownerID)
		if err != nil {
			t.Fatalf("create historical cashbook page fixture %d: %v", i, err)
		}
	}

	var roleID, readPermissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Finance cashbook read integration role')
		RETURNING id::text
	`, "cb_read_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.cashbook.read'
	`).Scan(&readPermissionID); err != nil {
		t.Fatalf("resolve cashbook read permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, readPermissionID); err != nil {
		t.Fatalf("grant test-only cashbook read permission: %v", err)
	}
	for _, assignment := range []struct{ userID, periodID string }{
		{ownerID, periodID},
		{otherPeriodUserID, unrelatedPeriodID},
	} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, assignment.userID, roleID, assignment.periodID); err != nil {
			t.Fatalf("assign cashbook read permission: %v", err)
		}
	}

	call := func(userID string, authenticated bool, method, path string) *httptest.ResponseRecorder {
		t.Helper()
		handler, err := NewHandler(
			db,
			cashbookReadIntegrationSession{userID: userID},
			authz.NewService(db),
			func(next http.Handler) http.Handler { return next },
		)
		if err != nil {
			t.Fatalf("create operations handler: %v", err)
		}
		mux := http.NewServeMux()
		handler.Register(mux)
		request := httptest.NewRequest(method, path, strings.NewReader(""))
		if authenticated {
			request.AddCookie(&http.Cookie{
				Name:  session.CookieName,
				Value: "finance-cashbook-read-integration-session",
			})
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	periodPath := "/api/v1/operations/periods/" + periodID
	listed := call(ownerID, true, http.MethodGet, periodPath+"/cashbook")
	if listed.Code != http.StatusOK {
		t.Fatalf("cashbook list status=%d body=%s, want 200", listed.Code, listed.Body.String())
	}
	if got := listed.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("cashbook list Cache-Control=%q, want no-store", got)
	}
	var listPayload struct {
		Items []struct {
			ID              string `json:"id"`
			Amount          string `json:"amount"`
			RunningBalance  string `json:"running_balance"`
			AccountCode     string `json:"account_code"`
			CurrencyCode    string `json:"currency_code"`
		} `json:"items"`
		Limit int `json:"limit"`
		Offset int `json:"offset"`
		HasMore bool `json:"has_more"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &listPayload); err != nil {
		t.Fatalf("decode cashbook list: %v", err)
	}
	if len(listPayload.Items) != 100 || listPayload.Limit != 100 || listPayload.Offset != 0 || !listPayload.HasMore ||
		listPayload.Items[0].ID != foreignCurrencyID || listPayload.Items[0].Amount != "7000" ||
		listPayload.Items[0].RunningBalance != "7000" || listPayload.Items[0].CurrencyCode != "EUR" ||
		listPayload.Items[1].ID != highPrecisionID ||
		listPayload.Items[1].Amount != "9007199254740993" || listPayload.Items[1].RunningBalance != "9007199254740993" ||
		listPayload.Items[2].ID != secondID || listPayload.Items[2].Amount != "200" || listPayload.Items[2].RunningBalance != "300" ||
		listPayload.Items[3].ID != firstID || listPayload.Items[3].Amount != "100" ||
		listPayload.Items[3].RunningBalance != "100" {
		t.Fatalf("first cashbook page=%+v, want separate EUR/IDR running balances, stable rows, and exact BIGINT values", listPayload)
	}
	if strings.Contains(listed.Body.String(), unrelatedID) {
		t.Fatalf("cashbook list leaked unrelated-period transaction ID: %s", listed.Body.String())
	}
	secondPage := call(ownerID, true, http.MethodGet, periodPath+"/cashbook?limit=100&offset=100")
	if secondPage.Code != http.StatusOK {
		t.Fatalf("cashbook second page status=%d body=%s, want 200", secondPage.Code, secondPage.Body.String())
	}
	var secondPagePayload struct {
		Items []struct { ID string `json:"id"` } `json:"items"`
		Limit int `json:"limit"`
		Offset int `json:"offset"`
		HasMore bool `json:"has_more"`
	}
	if err := json.Unmarshal(secondPage.Body.Bytes(), &secondPagePayload); err != nil {
		t.Fatalf("decode second cashbook page: %v", err)
	}
	if len(secondPagePayload.Items) != 5 || secondPagePayload.Limit != 100 || secondPagePayload.Offset != 100 || secondPagePayload.HasMore {
		t.Fatalf("second cashbook page=%+v, want remaining five rows and has_more=false", secondPagePayload)
	}
	seen := map[string]bool{}
	for _, item := range listPayload.Items { seen[item.ID] = true }
	for _, item := range secondPagePayload.Items {
		if seen[item.ID] { t.Fatalf("cashbook pagination duplicated transaction %s", item.ID) }
		seen[item.ID] = true
	}
	for _, invalidPath := range []string{periodPath+"/cashbook?limit=101", periodPath+"/cashbook?limit=0", periodPath+"/cashbook?offset=10001", periodPath+"/cashbook?offset=-1"} {
		invalid := call(ownerID, true, http.MethodGet, invalidPath)
		if invalid.Code != http.StatusBadRequest {
			t.Fatalf("invalid cashbook pagination %q status=%d body=%s, want 400", invalidPath, invalid.Code, invalid.Body.String())
		}
	}

	for _, duplicatePath := range []string{
		periodPath+"/cashbook?limit=10&limit=20",
		periodPath+"/cashbook?offset=1&offset=2",
	} {
		invalid := call(ownerID, true, http.MethodGet, duplicatePath)
		if invalid.Code != http.StatusBadRequest {
			t.Fatalf("duplicate cashbook pagination %q status=%d body=%s, want 400", duplicatePath, invalid.Code, invalid.Body.String())
		}
	}

	historyPath := periodPath + "/cashbook/" + firstID + "/history"
	history := call(ownerID, true, http.MethodGet, historyPath)
	if history.Code != http.StatusOK {
		t.Fatalf("cashbook transaction history status=%d body=%s, want 200", history.Code, history.Body.String())
	}
	if got := history.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("cashbook history Cache-Control=%q, want no-store", got)
	}
	var historyPayload struct {
		TransactionID string `json:"transaction_id"`
		PeriodID      string `json:"period_id"`
		Items         []struct {
			EventType string         `json:"event_type"`
			ActorID   string         `json:"actor_user_id"`
			After     map[string]any `json:"after_state"`
		} `json:"items"`
	}
	if err := json.Unmarshal(history.Body.Bytes(), &historyPayload); err != nil {
		t.Fatalf("decode cashbook history: %v", err)
	}
	if historyPayload.TransactionID != firstID || historyPayload.PeriodID != periodID ||
		len(historyPayload.Items) != 1 || historyPayload.Items[0].EventType != "posted" ||
		historyPayload.Items[0].ActorID != ownerID || historyPayload.Items[0].After["description"] != "First period-A income" {
		t.Fatalf("cashbook history=%+v, want one period-A posted event by authenticated creator", historyPayload)
	}

	crossPeriodHistory := call(ownerID, true, http.MethodGet,
		periodPath+"/cashbook/"+unrelatedID+"/history")
	if crossPeriodHistory.Code != http.StatusNotFound {
		t.Fatalf("cross-period cashbook history status=%d body=%s, want 404", crossPeriodHistory.Code, crossPeriodHistory.Body.String())
	}
	denied := call(otherPeriodUserID, true, http.MethodGet, periodPath+"/cashbook")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("unrelated-period cashbook list status=%d body=%s, want 403", denied.Code, denied.Body.String())
	}
	unauthenticated := call("", false, http.MethodGet, periodPath+"/cashbook")
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated cashbook list status=%d body=%s, want 401", unauthenticated.Code, unauthenticated.Body.String())
	}
}
