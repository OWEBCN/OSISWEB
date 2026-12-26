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

func TestBudgetRevisionCreationAuditFailureRollsBackRevisionLinesAndEvent(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "budget_revision_audit_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create budget revision actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	planID, revisionID, lineID := createBudgetReadFixture(t, db, periodID, actorID, suffix, "revision-audit")
	for _, statement := range []string{
		`UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,
		`UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,
		`UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,
	} {
		if _, err := db.ExecContext(ctx, statement, revisionID, actorID); err != nil {
			t.Fatalf("prepare approved budget revision fixture: %v", err)
		}
	}

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Budget revision audit test role') RETURNING id::text
	`, "budget_revision_audit_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create budget revision role: %v", err)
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
		CREATE OR REPLACE FUNCTION public.reject_budget_revision_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
			RAISE EXCEPTION ''forced budget revision audit failure'';
		END;';
		CREATE TRIGGER reject_budget_revision_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'finance.budget.revision_created')
		EXECUTE FUNCTION public.reject_budget_revision_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install budget revision audit failure trigger: %v", err)
	}
	removeTrigger := func() {
		_, _ = db.ExecContext(context.Background(), "DROP TRIGGER IF EXISTS reject_budget_revision_audit_for_test ON audit.events")
		_, _ = db.ExecContext(context.Background(), "DROP FUNCTION IF EXISTS public.reject_budget_revision_audit_for_test()")
	}
	defer removeTrigger()

	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/operations/periods/"+periodID+"/budgets/"+planID+"/revisions",
		strings.NewReader(`{"change_reason":"Audit atomicity regression"}`)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-budget-line-boundary-session"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("budget revision creation with failed audit status=%d body=%s, want 503", response.Code, response.Body.String())
	}

	var revisionCount, clonedLineCount, revisionEventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.budget_revisions
		WHERE budget_plan_id=$1::uuid AND period_id=$2::uuid
	`, planID, periodID).Scan(&revisionCount); err != nil {
		t.Fatalf("count revisions after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.budget_lines l
		INNER JOIN finance.budget_revisions r ON r.id=l.budget_revision_id
		WHERE r.budget_plan_id=$1::uuid AND r.period_id=$2::uuid AND r.revision_number=2
	`, planID, periodID).Scan(&clonedLineCount); err != nil {
		t.Fatalf("count cloned revision lines after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.budget_events
		WHERE budget_plan_id=$1::uuid AND event_type='revision_created'
	`, planID).Scan(&revisionEventCount); err != nil {
		t.Fatalf("count revision events after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.budget.revision_created'
		  AND entity_type='budget_revision'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("count revision audit rows after forced failure: %v", err)
	}
	if revisionCount != 1 || clonedLineCount != 0 || revisionEventCount != 0 || auditCount != 0 {
		t.Fatalf("revision audit failure escaped transaction: revisions/cloned-lines/events/audit=%d/%d/%d/%d; want 1/0/0/0",
			revisionCount, clonedLineCount, revisionEventCount, auditCount)
	}
	var originalLineCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.budget_lines WHERE id=$1::uuid AND budget_revision_id=$2::uuid
	`, lineID, revisionID).Scan(&originalLineCount); err != nil {
		t.Fatalf("verify original budget line remains: %v", err)
	}
	if originalLineCount != 1 {
		t.Fatalf("original budget line count=%d, want 1", originalLineCount)
	}
}
