package operations

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestActivityNeedAndRundownCreationWaitForPeriodClose(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(6)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	periodID := createPeriodLockFixture(t, db, "draft")
	projectID, activityID := createActivityPeriodLockFixture(t, db, periodID)

	if _, err := db.ExecContext(ctx, `
		UPDATE operations.prokers
		SET workflow_status='approved',status='planned',updated_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, projectID); err != nil {
		t.Fatalf("approve Proker test fixture: %v", err)
	}

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "activity_subresource_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create activity subresource actor: %v", err)
	}
	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Activity subresource close-race test role')
		RETURNING id::text
	`, "activity_subresource_close_race_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='activity.manage'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve activity manage permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test activity permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign activity permission: %v", err)
	}

	sessions := budgetLineBoundarySession{userID: actorID}
	handler, err := NewHandler(
		db,
		sessions,
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	guard := authz.RequirePermission(sessions, handler.authorization, "activity.manage", handler.projectScope)
	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/activities/{activityID}/needs", guard(http.HandlerFunc(handler.createActivityNeed)))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/activities/{activityID}/rundown", guard(http.HandlerFunc(handler.createActivityRundown)))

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

	type routeResult struct {
		name string
		response *httptest.ResponseRecorder
	}
	results := make(chan routeResult, 2)
	routes := []struct {
		name string
		path string
		body string
	}{
		{
			name: "activity need",
			path: "/api/v1/operations/prokers/" + projectID + "/activities/" + activityID + "/needs",
			body: `{"item_name":"Close-race item","description":"Integration test","status":"needed"}`,
		},
		{
			name: "activity rundown",
			path: "/api/v1/operations/prokers/" + projectID + "/activities/" + activityID + "/rundown",
			body: `{"title":"Close-race rundown","description":"Integration test","sort_order":1}`,
		},
	}
	var wg sync.WaitGroup
	for _, route := range routes {
		route := route
		wg.Add(1)
		go func() {
			defer wg.Done()
			request := httptest.NewRequest(http.MethodPost, route.path, strings.NewReader(route.body)).WithContext(ctx)
			request.Header.Set("Content-Type", "application/json")
			request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-budget-line-boundary-session"})
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			results <- routeResult{name: route.name, response: response}
		}()
	}

	deadline := time.Now().Add(6 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var waitingWriters int
		if err := db.QueryRowContext(ctx, `
			SELECT COUNT(*)
			FROM pg_stat_activity
			WHERE pid <> pg_backend_pid()
			  AND datname = current_database()
			  AND wait_event_type = 'Lock'
			  AND query ILIKE '%organization.periods%'
			  AND query ILIKE '%FOR UPDATE%'
		`).Scan(&waitingWriters); err != nil {
			t.Fatalf("inspect activity subresource lock waits: %v", err)
		}
		if waitingWriters >= 2 {
			waiting = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("both activity subresource writers did not wait for the authoritative parent-period lock")
	}

	if err := archivePeriodFixtureTx(ctx, closer, periodID); err != nil {
		t.Fatalf("archive period while holding parent lock: %v", err)
	}
	if err := closer.Commit(); err != nil {
		t.Fatalf("commit period archival: %v", err)
	}

	wg.Wait()
	close(results)
	seen := make(map[string]bool, 2)
	for result := range results {
		seen[result.name] = true
		if result.response.Code != http.StatusConflict {
			t.Errorf("%s after archival won lock race status=%d body=%s; want HTTP 409 Conflict", result.name, result.response.Code, result.response.Body.String())
		}
	}
	if !seen["activity need"] || !seen["activity rundown"] {
		t.Fatalf("missing route responses: %+v", seen)
	}

	var needCount, rundownCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.activity_needs WHERE activity_id=$1::uuid
	`, activityID).Scan(&needCount); err != nil {
		t.Fatalf("verify no activity need side effect: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.activity_rundown_items WHERE activity_id=$1::uuid
	`, activityID).Scan(&rundownCount); err != nil {
		t.Fatalf("verify no activity rundown side effect: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.activity_events
		WHERE activity_id=$1::uuid AND event_type IN ('need_created','rundown_created')
	`, activityID).Scan(&eventCount); err != nil {
		t.Fatalf("verify no activity event side effect: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action IN ('operations.activity.need_created','operations.activity.rundown_created')
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("verify no activity audit side effect: %v", err)
	}
	if needCount != 0 || rundownCount != 0 || eventCount != 0 || auditCount != 0 {
		t.Fatalf("archived-period race left side effects: needs=%d rundown=%d events=%d audit=%d; want all zero",
			needCount, rundownCount, eventCount, auditCount)
	}
}
