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

func TestBudgetPlanCreationAuditFailureRollsBackPlanRevisionAndEvent(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "budget_audit_atomicity_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create budget actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Budget audit atomicity test role') RETURNING id::text
	`, "budget_audit_atomicity_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create budget role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.budget.manage'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve finance.budget.manage: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only budget permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign budget permission: %v", err)
	}

	handler, err := NewHandler(db, budgetLineBoundarySession{userID: actorID},
		authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	_, err = db.ExecContext(ctx, `
		CREATE OR REPLACE FUNCTION public.reject_budget_plan_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
			RAISE EXCEPTION ''forced budget plan audit failure'';
		END;';
		CREATE TRIGGER reject_budget_plan_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'finance.budget.created')
		EXECUTE FUNCTION public.reject_budget_plan_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install budget audit failure trigger: %v", err)
	}
	removeTrigger := func() {
		_, _ = db.ExecContext(context.Background(), "DROP TRIGGER IF EXISTS reject_budget_plan_audit_for_test ON audit.events")
		_, _ = db.ExecContext(context.Background(), "DROP FUNCTION IF EXISTS public.reject_budget_plan_audit_for_test()")
	}
	defer removeTrigger()

	planKey := "audit-failure-" + suffix
	body := fmt.Sprintf(`{"scope_type":"organization","plan_key":%q,"title":"Budget audit rollback fixture","description":"Synthetic PostgreSQL integration test","currency_code":"IDR"}`, planKey)
	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/operations/periods/"+periodID+"/budgets",
		strings.NewReader(body)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-budget-line-boundary-session"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("budget plan creation with failed audit status=%d body=%s, want 503", response.Code, response.Body.String())
	}

	var planCount, revisionCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.budget_plans
		WHERE period_id=$1::uuid AND plan_key=$2
	`, periodID, planKey).Scan(&planCount); err != nil {
		t.Fatalf("count budget plans after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.budget_revisions r
		INNER JOIN finance.budget_plans p ON p.id=r.budget_plan_id
		WHERE p.period_id=$1::uuid AND p.plan_key=$2
	`, periodID, planKey).Scan(&revisionCount); err != nil {
		t.Fatalf("count budget revisions after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.budget_events e
		INNER JOIN finance.budget_plans p ON p.id=e.budget_plan_id
		WHERE p.period_id=$1::uuid AND p.plan_key=$2
	`, periodID, planKey).Scan(&eventCount); err != nil {
		t.Fatalf("count budget events after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.budget.created'
		  AND entity_type='budget_plan'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("count budget audit rows after forced failure: %v", err)
	}
	if planCount != 0 || revisionCount != 0 || eventCount != 0 || auditCount != 0 {
		t.Fatalf("budget audit failure escaped transaction: plans/revisions/events/audit=%d/%d/%d/%d; want 0/0/0/0",
			planCount, revisionCount, eventCount, auditCount)
	}
}
