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

func TestActivityCreationWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(5)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	periodID := createPeriodLockFixture(t, db, "draft")
	projectID := createProjectPeriodLockFixture(t, db, periodID)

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
	`, "activity_create_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create activity actor: %v", err)
	}
	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Activity close-race test role')
		RETURNING id::text
	`, "activity_create_close_race_"+suffix).Scan(&roleID); err != nil {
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
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/activities", guard(http.HandlerFunc(handler.createProkerActivity)))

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

	path := "/api/v1/operations/prokers/" + projectID + "/activities"
	body := `{"title":"Activity close race","concept":"Integration test","venue":"Test venue"}`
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
			t.Fatalf("inspect activity writer lock wait: %v", err)
		}
		if isWaiting {
			waiting = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("activity creation endpoint did not wait for the authoritative parent-period lock")
	}

	if err := archivePeriodFixtureTx(ctx, closer, periodID); err != nil {
		t.Fatalf("archive period while holding parent lock: %v", err)
	}
	if err := closer.Commit(); err != nil {
		t.Fatalf("commit period archival: %v", err)
	}

	select {
	case response := <-responseResult:
		if response.Code != http.StatusConflict {
			t.Fatalf("activity creation after archival won lock race status=%d body=%s; want HTTP 409 Conflict", response.Code, response.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("activity creation endpoint did not resume after archival committed")
	}

	var activityCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.activities WHERE proker_id=$1::uuid
	`, projectID).Scan(&activityCount); err != nil {
		t.Fatalf("verify no activity side effect: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.activity_events e
		JOIN operations.activities a ON a.id=e.activity_id
		WHERE a.proker_id=$1::uuid
	`, projectID).Scan(&eventCount); err != nil {
		t.Fatalf("verify no activity event side effect: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='operations.activity.created'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("verify no activity audit side effect: %v", err)
	}
	if activityCount != 0 || eventCount != 0 || auditCount != 0 {
		t.Fatalf("archived-period race left side effects: activities=%d events=%d audit=%d; want all zero",
			activityCount, eventCount, auditCount)
	}
}
