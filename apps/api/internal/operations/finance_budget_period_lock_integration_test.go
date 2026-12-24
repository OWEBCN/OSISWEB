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

func TestBudgetPlanCreationSerializesWithPeriodArchival(t *testing.T) {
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
	`, "budget_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create budget actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Budget close-race test role')
		RETURNING id::text
	`, "budget_close_race_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.budget.manage'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve budget manage permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test budget permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign budget permission: %v", err)
	}

	handler, err := NewHandler(
		db,
		budgetLineBoundarySession{userID: actorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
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

	path := "/api/v1/operations/periods/" + periodID + "/budgets"
	body := fmt.Sprintf(`{"scope_type":"organization","plan_key":"close_race_%s","title":"Period close race","description":"Integration test","currency_code":"IDR"}`, suffix)
	responseResult := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-budget-line-boundary-session"})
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
			t.Fatalf("inspect budget writer lock wait: %v", err)
		}
		if isWaiting {
			waiting = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("budget-plan endpoint did not wait for the authoritative parent-period lock")
	}

	if _, err := closer.ExecContext(ctx, "UPDATE organization.periods SET status='archived' WHERE id=$1::uuid", periodID); err != nil {
		t.Fatalf("archive period while holding parent lock: %v", err)
	}
	if err := closer.Commit(); err != nil {
		t.Fatalf("commit period archival: %v", err)
	}

	select {
	case response := <-responseResult:
		if response.Code != http.StatusConflict && response.Code != http.StatusServiceUnavailable {
			t.Fatalf("budget-plan creation after archival won lock race status=%d body=%s; want fail-closed 409 or serialization 503", response.Code, response.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("budget-plan endpoint did not resume after archival committed")
	}

	var planCount, revisionCount, eventCount, auditCount int
	for query, destination := range map[string]*int{
		"SELECT COUNT(*) FROM finance.budget_plans WHERE period_id=$1::uuid":     &planCount,
		"SELECT COUNT(*) FROM finance.budget_revisions WHERE period_id=$1::uuid": &revisionCount,
		"SELECT COUNT(*) FROM finance.budget_events WHERE period_id=$1::uuid":    &eventCount,
	} {
		if err := db.QueryRowContext(ctx, query, periodID).Scan(destination); err != nil {
			t.Fatalf("verify no budget side effects (%s): %v", query, err)
		}
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.budget.created'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("verify no budget audit side effect: %v", err)
	}
	if planCount != 0 || revisionCount != 0 || eventCount != 0 || auditCount != 0 {
		t.Fatalf("archived-period race left side effects: plans=%d revisions=%d events=%d audit=%d; want all zero",
			planCount, revisionCount, eventCount, auditCount)
	}
	var finalStatus string
	if err := db.QueryRowContext(ctx, "SELECT status FROM organization.periods WHERE id=$1::uuid", periodID).Scan(&finalStatus); err != nil {
		t.Fatal(err)
	}
	if finalStatus != "archived" {
		t.Fatalf("period status=%q after race, want archived", finalStatus)
	}
}
