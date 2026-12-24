package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestFinancePeriodCatalogOnlyReturnsCashbookReadablePeriods(t *testing.T) {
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
	actorID := createUser("cashbook_period_catalog_actor")
	deniedID := createUser("cashbook_period_catalog_denied")
	budgetActorID := createUser("cashbook_period_catalog_budget")
	periodID := createPeriodLockFixture(t, db, "draft")
	unrelatedPeriodID := createPeriodLockFixture(t, db, "draft")

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Cashbook period catalog integration role')
		RETURNING id::text
	`, "cashbook_period_catalog_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.cashbook.read'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve cashbook read permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only cashbook read permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign test-only cashbook read permission: %v", err)
	}

	var budgetRoleID, budgetPermissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Budget period catalog integration role')
		RETURNING id::text
	`, "budget_period_catalog_"+suffix).Scan(&budgetRoleID); err != nil {
		t.Fatalf("create budget test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.budget.read'
	`).Scan(&budgetPermissionID); err != nil {
		t.Fatalf("resolve budget read permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, budgetRoleID, budgetPermissionID); err != nil {
		t.Fatalf("grant test-only budget read permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, budgetActorID, budgetRoleID, unrelatedPeriodID); err != nil {
		t.Fatalf("assign test-only budget read permission: %v", err)
	}
	call := func(userID, token, permission string) *httptest.ResponseRecorder {
		t.Helper()
		h, err := NewHandler(db, cashbookReadIntegrationSession{userID: userID},
			authz.NewService(db), func(next http.Handler) http.Handler { return next })
		if err != nil {
			t.Fatalf("create handler: %v", err)
		}
		mux := http.NewServeMux()
		h.Register(mux)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/operations/finance/periods?permission="+permission, nil)
		if token != "" {
			req.AddCookie(&http.Cookie{Name: session.CookieName, Value: token})
		}
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res
	}

	response := call(actorID, "finance-cashbook-read-integration-session", "finance.cashbook.read")
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("period catalog status=%d cache=%q body=%s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}
	var result struct {
		Items []authz.OrganizationPeriod `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode period catalog: %v", err)
	}
	if len(result.Items) != 1 || result.Items[0].ID != periodID {
		t.Fatalf("authorized period catalog=%+v, want only period %s (not %s)", result.Items, periodID, unrelatedPeriodID)
	}

	denied := call(deniedID, "finance-cashbook-read-integration-session", "finance.cashbook.read")
	if denied.Code != http.StatusOK {
		t.Fatalf("denied actor period catalog status=%d body=%s, want empty 200", denied.Code, denied.Body.String())
	}
	var deniedResult struct {
		Items []authz.OrganizationPeriod `json:"items"`
	}
	if err := json.Unmarshal(denied.Body.Bytes(), &deniedResult); err != nil {
		t.Fatalf("decode denied period catalog: %v", err)
	}
	if len(deniedResult.Items) != 0 {
		t.Fatalf("denied actor received periods: %+v", deniedResult.Items)
	}


	budgetResponse := call(budgetActorID, "finance-cashbook-read-integration-session", "finance.budget.read")
	if budgetResponse.Code != http.StatusOK {
		t.Fatalf("budget period catalog status=%d body=%s, want 200", budgetResponse.Code, budgetResponse.Body.String())
	}
	var budgetResult struct {
		Items []authz.OrganizationPeriod `json:"items"`
	}
	if err := json.Unmarshal(budgetResponse.Body.Bytes(), &budgetResult); err != nil {
		t.Fatalf("decode budget period catalog: %v", err)
	}
	if len(budgetResult.Items) != 1 || budgetResult.Items[0].ID != unrelatedPeriodID {
		t.Fatalf("budget reader periods=%+v, want only %s", budgetResult.Items, unrelatedPeriodID)
	}
	invalidPermission := call(actorID, "finance-cashbook-read-integration-session", "member.read")
	if invalidPermission.Code != http.StatusBadRequest {
		t.Fatalf("unsupported permission status=%d body=%s, want 400", invalidPermission.Code, invalidPermission.Body.String())
	}

	anonymous := call("", "", "finance.cashbook.read")
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous period catalog status=%d body=%s, want 401", anonymous.Code, anonymous.Body.String())
	}
}
