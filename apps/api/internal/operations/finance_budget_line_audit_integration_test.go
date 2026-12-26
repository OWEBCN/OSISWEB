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

func TestBudgetLineCreationAuditFailureRollsBackLineAndEvent(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "budget_line_audit_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create budget-line actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	_, revisionID, _ := createBudgetReadFixture(t, db, periodID, actorID, suffix, "line-audit")

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Budget line audit test role') RETURNING id::text
	`, "budget_line_audit_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create budget-line role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.budget.manage'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve budget manage permission: %v", err)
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
		CREATE OR REPLACE FUNCTION public.reject_budget_line_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
			RAISE EXCEPTION ''forced budget line audit failure'';
		END;';
		CREATE TRIGGER reject_budget_line_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'finance.budget.line_created')
		EXECUTE FUNCTION public.reject_budget_line_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install budget-line audit failure trigger: %v", err)
	}
	removeTrigger := func() {
		_, _ = db.ExecContext(context.Background(), "DROP TRIGGER IF EXISTS reject_budget_line_audit_for_test ON audit.events")
		_, _ = db.ExecContext(context.Background(), "DROP FUNCTION IF EXISTS public.reject_budget_line_audit_for_test()")
	}
	defer removeTrigger()

	const lineKey = "audit-failure-line"
	body := `{"line_key":"audit-failure-line","category_code":"facility","description":"Line must roll back when audit fails","planned_amount":"42000","sort_order":9}`
	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/operations/periods/"+periodID+"/budget-revisions/"+revisionID+"/lines",
		strings.NewReader(body)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-budget-line-boundary-session"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("budget-line creation with failed audit status=%d body=%s, want 503", response.Code, response.Body.String())
	}

	var lineCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.budget_lines
		WHERE budget_revision_id=$1::uuid AND line_key=$2
	`, revisionID, lineKey).Scan(&lineCount); err != nil {
		t.Fatalf("count budget lines after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.budget_events
		WHERE budget_revision_id=$1::uuid AND event_type='line_added'
		  AND after_state->>'line_key'=$2
	`, revisionID, lineKey).Scan(&eventCount); err != nil {
		t.Fatalf("count budget-line events after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.budget.line_created'
		  AND entity_type='budget_line'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("count budget-line audit rows after forced failure: %v", err)
	}
	if lineCount != 0 || eventCount != 0 || auditCount != 0 {
		t.Fatalf("budget-line audit failure escaped transaction: lines/events/audit=%d/%d/%d; want 0/0/0",
			lineCount, eventCount, auditCount)
	}
	var originalLineCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.budget_lines WHERE budget_revision_id=$1::uuid
	`, revisionID).Scan(&originalLineCount); err != nil {
		t.Fatalf("verify original budget line remains: %v", err)
	}
	if originalLineCount != 1 {
		t.Fatalf("original budget line count=%d, want 1", originalLineCount)
	}
}
