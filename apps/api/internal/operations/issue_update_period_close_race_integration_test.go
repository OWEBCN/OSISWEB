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

type issueUpdateCloseRaceSession struct{ userID string }

func (s issueUpdateCloseRaceSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "issue-update-close-race-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestIssueUpdateWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(5)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	periodID := createPeriodLockFixture(t, db, "draft")
	projectID := createProjectPeriodLockFixture(t, db, periodID)
	if _, err := db.ExecContext(ctx, `
		UPDATE operations.prokers SET workflow_status='approved',status='planned',updated_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, projectID); err != nil {
		t.Fatalf("approve Proker fixture: %v", err)
	}
	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "issue_update_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create issue actor: %v", err)
	}
	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name) VALUES($1,'Issue update close-race role') RETURNING id::text
	`, "issue_update_close_race_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create issue role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='issue.manage'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve issue.manage: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant issue.manage: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign issue.manage: %v", err)
	}

	var issueID, expectedUpdatedAt string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.issues(proker_id,period_id,title,description,severity,reported_by)
		VALUES($1::uuid,$2::uuid,'Before close race','Initial issue state','high',$3::uuid)
		RETURNING id::text,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`, projectID, periodID, actorID).Scan(&issueID, &expectedUpdatedAt); err != nil {
		t.Fatalf("create issue fixture: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO operations.issue_events(issue_id,actor_user_id,event_type,after_state)
		VALUES($1::uuid,$2::uuid,'reported','{"title":"Before close race"}'::jsonb)
	`, issueID, actorID); err != nil {
		t.Fatalf("create initial issue event: %v", err)
	}

	sessions := issueUpdateCloseRaceSession{userID: actorID}
	handler, err := NewHandler(db, sessions, authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	guard := authz.RequirePermission(sessions, handler.authorization, "issue.manage", handler.projectScope)
	mux := http.NewServeMux()
	mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/issues/{issueID}", guard(http.HandlerFunc(handler.updateProkerIssue)))

	closer, err := db.BeginTx(ctx, nil)
	if err != nil { t.Fatal(err) }
	defer func() { _ = closer.Rollback() }()
	var status string
	if err := closer.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status); err != nil {
		t.Fatalf("lock period for archival: %v", err)
	}
	if status != "draft" { t.Fatalf("fixture status=%q, want draft", status) }

	path := "/api/v1/operations/prokers/" + projectID + "/issues/" + issueID
	body := fmt.Sprintf(`{"title":"After close race","description":"Must not persist","severity":"critical","status":"open","follow_up":"","expected_updated_at":%q}`, expectedUpdatedAt)
	responseResult := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		request := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "issue-update-close-race-session"})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		responseResult <- response
	}()

	deadline := time.Now().Add(5*time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var isWaiting bool
		if err := db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE pid <> pg_backend_pid() AND datname=current_database()
				  AND wait_event_type='Lock' AND query ILIKE '%organization.periods%'
				  AND query ILIKE '%FOR UPDATE%'
			)
		`).Scan(&isWaiting); err != nil { t.Fatalf("inspect issue update lock wait: %v", err) }
		if isWaiting { waiting=true; break }
		time.Sleep(10*time.Millisecond)
	}
	if !waiting { t.Fatal("issue update did not wait for authoritative parent-period lock") }
	if err := archivePeriodFixtureTx(ctx, closer, periodID); err != nil {
		t.Fatalf("archive period: %v", err)
	}
	if err := closer.Commit(); err != nil { t.Fatalf("commit archival: %v", err) }

	select {
	case response := <-responseResult:
		if response.Code != http.StatusConflict {
			t.Fatalf("issue update status=%d body=%s; want HTTP 409", response.Code, response.Body.String())
		}
	case <-time.After(5*time.Second):
		t.Fatal("issue update did not resume after archival")
	}

	var title, description, severity string
	if err := db.QueryRowContext(ctx, `
		SELECT title,description,severity FROM operations.issues WHERE id=$1::uuid
	`, issueID).Scan(&title,&description,&severity); err != nil {
		t.Fatalf("read issue after race: %v", err)
	}
	if title!="Before close race" || description!="Initial issue state" || severity!="high" {
		t.Fatalf("issue mutated after archival: title=%q description=%q severity=%q",title,description,severity)
	}
	var eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.issue_events WHERE issue_id=$1::uuid
	`, issueID).Scan(&eventCount); err != nil { t.Fatalf("count issue events: %v",err) }
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='operations.issue.updated'
	`, actorID).Scan(&auditCount); err != nil { t.Fatalf("count issue audit: %v",err) }
	if eventCount!=1 || auditCount!=0 {
		t.Fatalf("unexpected issue update side effects: events=%d audit=%d; want initial event only and no update audit",eventCount,auditCount)
	}
}
