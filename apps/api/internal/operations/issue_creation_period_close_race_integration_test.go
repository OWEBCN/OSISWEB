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

type issueCloseRaceIntegrationSession struct{ userID string }

func (s issueCloseRaceIntegrationSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "issue-close-race-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestIssueCreationWaitsForPeriodCloseAndIsRejected(t *testing.T) {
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
	`, "issue_create_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create issue actor: %v", err)
	}
	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Issue close-race test role')
		RETURNING id::text
	`, "issue_create_close_race_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create issue test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='issue.manage'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve issue.manage permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test issue permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign issue permission: %v", err)
	}

	sessions := issueCloseRaceIntegrationSession{userID: actorID}
	handler, err := NewHandler(db, sessions, authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	guard := authz.RequirePermission(sessions, handler.authorization, "issue.manage", handler.projectScope)
	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/issues", guard(http.HandlerFunc(handler.createProkerIssue)))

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

	path := "/api/v1/operations/prokers/" + projectID + "/issues"
	body := `{"title":"Issue close race","description":"Integration test","severity":"high","follow_up":"Test follow-up"}`
	responseResult := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "issue-close-race-integration-session"})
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
			t.Fatalf("inspect issue writer lock wait: %v", err)
		}
		if isWaiting {
			waiting = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("issue creation endpoint did not wait for the authoritative parent-period lock")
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
			t.Fatalf("issue creation after archival won lock race status=%d body=%s; want HTTP 409 Conflict", response.Code, response.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("issue creation endpoint did not resume after archival committed")
	}

	var issueCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.issues WHERE proker_id=$1::uuid
	`, projectID).Scan(&issueCount); err != nil {
		t.Fatalf("verify no issue side effect: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.issue_events e
		JOIN operations.issues i ON i.id=e.issue_id
		WHERE i.proker_id=$1::uuid
	`, projectID).Scan(&eventCount); err != nil {
		t.Fatalf("verify no issue event side effect: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='operations.issue.reported'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("verify no issue audit side effect: %v", err)
	}
	if issueCount != 0 || eventCount != 0 || auditCount != 0 {
		t.Fatalf("archived-period race left side effects: issues=%d events=%d audit=%d; want all zero",
			issueCount, eventCount, auditCount)
	}
}
