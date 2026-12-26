package operations

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func installBudgetAuditFailureTrigger(t *testing.T, db *sql.DB, suffix, action string) func() {
	t.Helper()
	name := "budget_lifecycle_audit_" + suffix
	_, err := db.ExecContext(context.Background(), fmt.Sprintf(`
		CREATE OR REPLACE FUNCTION public.reject_%s()
		RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
			RAISE EXCEPTION ''forced Budget lifecycle audit failure'';
		END;';
		CREATE TRIGGER reject_%s
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = '%s')
		EXECUTE FUNCTION public.reject_%s();
	`, name, name, action, name))
	if err != nil {
		t.Fatalf("install audit failure trigger for %s: %v", action, err)
	}
	return func() {
		_, _ = db.ExecContext(context.Background(), fmt.Sprintf("DROP TRIGGER IF EXISTS reject_%s ON audit.events", name))
		_, _ = db.ExecContext(context.Background(), fmt.Sprintf("DROP FUNCTION IF EXISTS public.reject_%s()", name))
	}
}

func TestBudgetRevisionLifecycleAuditFailuresRollbackEachTransition(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var id string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
		`, prefix+"_"+suffix).Scan(&id); err != nil {
			t.Fatalf("create %s: %v", prefix, err)
		}
		return id
	}
	ownerID := createUser("budget_lifecycle_owner")
	reviewerID := createUser("budget_lifecycle_reviewer")
	deciderID := createUser("budget_lifecycle_decider")
	periodID := createPeriodLockFixture(t, db, "draft")
	_, revisionID, _ := createBudgetReadFixture(t, db, periodID, ownerID, suffix, "lifecycle-audit")

	var roleID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Budget lifecycle audit test role') RETURNING id::text
	`, "budget_lifecycle_audit_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create Budget lifecycle role: %v", err)
	}
	for _, permissionCode := range []string{"finance.budget.manage", "finance.budget.review", "finance.budget.decide"} {
		var permissionID string
		if err := db.QueryRowContext(ctx, `
			SELECT id::text FROM access.permissions WHERE permission_code=$1
		`, permissionCode).Scan(&permissionID); err != nil {
			t.Fatalf("resolve %s: %v", permissionCode, err)
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
		`, roleID, permissionID); err != nil {
			t.Fatalf("grant %s: %v", permissionCode, err)
		}
	}
	for _, userID := range []string{ownerID, reviewerID, deciderID} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, userID, roleID, periodID); err != nil {
			t.Fatalf("assign Budget lifecycle permission: %v", err)
		}
	}
	newMux := func(userID string) *http.ServeMux {
		t.Helper()
		handler, err := NewHandler(db, budgetLineBoundarySession{userID: userID},
			authz.NewService(db), func(next http.Handler) http.Handler { return next })
		if err != nil {
			t.Fatalf("create operations handler: %v", err)
		}
		mux := http.NewServeMux()
		handler.Register(mux)
		return mux
	}
	call := func(mux *http.ServeMux, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-budget-line-boundary-session"})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}
	ownerMux, reviewerMux, deciderMux := newMux(ownerID), newMux(reviewerID), newMux(deciderID)
	base := "/api/v1/operations/periods/" + periodID + "/budget-revisions/" + revisionID

	removeSubmitTrigger := installBudgetAuditFailureTrigger(t, db, suffix+"_submit", "finance.budget.submitted")
	defer removeSubmitTrigger()
	if response := call(ownerMux, base+"/submit", ""); response.Code != http.StatusServiceUnavailable {
		t.Fatalf("submit with failed audit status=%d body=%s, want 503", response.Code, response.Body.String())
	}
	removeSubmitTrigger()
	var status string
	if err := db.QueryRowContext(ctx, "SELECT status FROM finance.budget_revisions WHERE id=$1::uuid", revisionID).Scan(&status); err != nil {
		t.Fatalf("read revision after submit audit failure: %v", err)
	}
	if status != "draft" {
		t.Fatalf("revision status after failed submit=%q, want draft", status)
	}
	if err := assertBudgetAuditFailureCounts(ctx, db, revisionID, ownerID, "submitted", "finance.budget.submitted", 0, 0); err != nil {
		t.Fatal(err)
	}
	if response := call(ownerMux, base+"/submit", ""); response.Code != http.StatusOK {
		t.Fatalf("submit retry status=%d body=%s, want 200", response.Code, response.Body.String())
	}

	removeReviewTrigger := installBudgetAuditFailureTrigger(t, db, suffix+"_review", "finance.budget.reviewed")
	defer removeReviewTrigger()
	if response := call(reviewerMux, base+"/review", `{"action":"review","reason":"Review audit atomicity regression"}`); response.Code != http.StatusServiceUnavailable {
		t.Fatalf("review with failed audit status=%d body=%s, want 503", response.Code, response.Body.String())
	}
	removeReviewTrigger()
	if err := db.QueryRowContext(ctx, "SELECT status FROM finance.budget_revisions WHERE id=$1::uuid", revisionID).Scan(&status); err != nil {
		t.Fatalf("read revision after review audit failure: %v", err)
	}
	if status != "submitted" {
		t.Fatalf("revision status after failed review=%q, want submitted", status)
	}
	if err := assertBudgetAuditFailureCounts(ctx, db, revisionID, reviewerID, "reviewed", "finance.budget.reviewed", 0, 0); err != nil {
		t.Fatal(err)
	}
	if response := call(reviewerMux, base+"/review", `{"action":"review","reason":"Review retry after audit storage recovered"}`); response.Code != http.StatusOK {
		t.Fatalf("review retry status=%d body=%s, want 200", response.Code, response.Body.String())
	}

	removeDecisionTrigger := installBudgetAuditFailureTrigger(t, db, suffix+"_decision", "finance.budget.decided")
	defer removeDecisionTrigger()
	if response := call(deciderMux, base+"/decision", `{"decision":"approve","reason":"Decision audit atomicity regression"}`); response.Code != http.StatusServiceUnavailable {
		t.Fatalf("decision with failed audit status=%d body=%s, want 503", response.Code, response.Body.String())
	}
	removeDecisionTrigger()
	if err := db.QueryRowContext(ctx, "SELECT status FROM finance.budget_revisions WHERE id=$1::uuid", revisionID).Scan(&status); err != nil {
		t.Fatalf("read revision after decision audit failure: %v", err)
	}
	if status != "submitted" {
		t.Fatalf("revision status after failed decision=%q, want submitted", status)
	}
	if err := assertBudgetAuditFailureCounts(ctx, db, revisionID, deciderID, "approved", "finance.budget.decided", 0, 0); err != nil {
		t.Fatal(err)
	}
	var submitted, reviewed, approved int
	for query, destination := range map[string]*int{
		`SELECT COUNT(*) FROM finance.budget_events WHERE budget_revision_id=$1::uuid AND event_type='submitted'`: &submitted,
		`SELECT COUNT(*) FROM finance.budget_events WHERE budget_revision_id=$1::uuid AND event_type='reviewed'`: &reviewed,
		`SELECT COUNT(*) FROM finance.budget_events WHERE budget_revision_id=$1::uuid AND event_type='approved'`: &approved,
	} {
		if err := db.QueryRowContext(ctx, query, revisionID).Scan(destination); err != nil {
			t.Fatalf("count prior Budget lifecycle event: %v", err)
		}
	}
	if submitted != 1 || reviewed != 1 || approved != 0 {
		t.Fatalf("Budget lifecycle events submitted/reviewed/approved=%d/%d/%d; want 1/1/0",
			submitted, reviewed, approved)
	}
}

func assertBudgetAuditFailureCounts(ctx context.Context, db *sql.DB, revisionID, actorID, eventType, auditAction string, wantEvents, wantAudit int) error {
	var events, audit int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.budget_events
		WHERE budget_revision_id=$1::uuid AND event_type=$2
	`, revisionID, eventType).Scan(&events); err != nil {
		return fmt.Errorf("count Budget %s events: %w", eventType, err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action=$2 AND entity_type='budget_revision'
		  AND entity_id=$3::uuid
	`, actorID, auditAction, revisionID).Scan(&audit); err != nil {
		return fmt.Errorf("count Budget %s audit events: %w", auditAction, err)
	}
	if events != wantEvents || audit != wantAudit {
		return fmt.Errorf("Budget %s events/audit=%d/%d, want %d/%d", eventType, events, audit, wantEvents, wantAudit)
	}
	return nil
}
