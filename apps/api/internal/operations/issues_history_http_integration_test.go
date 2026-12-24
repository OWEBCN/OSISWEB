package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type issueHistoryIntegrationSession struct{ userID string }

func (s issueHistoryIntegrationSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "issue-history-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestProkerIssueHistoryHTTPEnforcesExactProjectScope(t *testing.T) {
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
			t.Fatalf("create %s actor: %v", prefix, err)
		}
		return id
	}
	actorA := createUser("issue_history_project_a")
	actorB := createUser("issue_history_project_b")
	periodA := createPeriodLockFixture(t, db, "draft")
	periodB := createPeriodLockFixture(t, db, "draft")
	projectA := createProjectPeriodLockFixture(t, db, periodA)
	projectB := createProjectPeriodLockFixture(t, db, periodB)

	createIssue := func(projectID, periodID, title string) (string, string) {
		t.Helper()
		var issueID, eventID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.issues(proker_id,period_id,title,description,severity,reported_by)
			VALUES($1::uuid,$2::uuid,$3,'Project-scoped history fixture','high',$4::uuid)
			RETURNING id::text
		`, projectID, periodID, title, actorA).Scan(&issueID); err != nil {
			t.Fatalf("create issue %s: %v", title, err)
		}
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.issue_events(issue_id,actor_user_id,event_type,after_state)
			VALUES($1::uuid,$2::uuid,'reported',$3::jsonb)
			RETURNING id::text
		`, issueID, actorA, `{"title":"`+title+`","classification":"private-history-fixture"}`).Scan(&eventID); err != nil {
			t.Fatalf("create issue history %s: %v", title, err)
		}
		return issueID, eventID
	}
	issueA, _ := createIssue(projectA, periodA, "Project A confidential issue")
	issueB, _ := createIssue(projectB, periodB, "Project B unrelated confidential issue")

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Issue history project read test role')
		RETURNING id::text
	`, "issue_history_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create issue history role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='proker.read'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve Proker read permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test Proker read permission: %v", err)
	}
	for _, assignment := range []struct{ userID, periodID string }{
		{actorA, periodA},
		{actorB, periodB},
	} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, assignment.userID, roleID, assignment.periodID); err != nil {
			t.Fatalf("assign period-scoped Proker read permission: %v", err)
		}
	}

	authorization := authz.NewService(db)
	projectDecision, projectAuthErr := authorization.Authorize(ctx, actorA, "proker.read", authz.Scope{Type: authz.ScopeProject, ProjectID: projectA})
	if projectAuthErr != nil || !projectDecision.Allowed {
		t.Fatalf("project-scope authorization fixture denied before HTTP: decision=%+v err=%v project=%s period=%s actor=%s", projectDecision, projectAuthErr, projectA, periodA, actorA)
	}
	periodDecision, periodAuthErr := authorization.Authorize(ctx, actorA, "proker.read", authz.Scope{Type: authz.ScopePeriod, PeriodID: periodA})
	if periodAuthErr != nil || !periodDecision.Allowed {
		t.Fatalf("period-scope authorization fixture denied before HTTP: decision=%+v err=%v period=%s actor=%s", periodDecision, periodAuthErr, periodA, actorA)
	}

	call := func(userID string, authenticated bool, projectID, issueID string) *httptest.ResponseRecorder {
		t.Helper()
		handler, err := NewHandler(
			db,
			issueHistoryIntegrationSession{userID: userID},
			authz.NewService(db),
			func(next http.Handler) http.Handler { return next },
		)
		if err != nil {
			t.Fatalf("create operations handler: %v", err)
		}
		mux := http.NewServeMux()
		handler.Register(mux)
		path := "/api/v1/operations/prokers/" + projectID + "/issues/" + issueID + "/history"
		request := httptest.NewRequest(http.MethodGet, path, strings.NewReader(""))
		if authenticated {
			request.AddCookie(&http.Cookie{
				Name: session.CookieName, Value: "issue-history-integration-session",
			})
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	authorized := call(actorA, true, projectA, issueA)
	if authorized.Code != http.StatusOK {
		t.Fatalf("authorized issue history status=%d body=%s, want 200", authorized.Code, authorized.Body.String())
	}
	if got := authorized.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("issue history Cache-Control=%q, want no-store", got)
	}
	var payload struct {
		Items []struct {
			EventType  string          `json:"event_type"`
			ActorUserID string         `json:"actor_user_id"`
			AfterState json.RawMessage `json:"after_state"`
		} `json:"items"`
	}
	if err := json.Unmarshal(authorized.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode authorized issue history: %v", err)
	}
	if len(payload.Items) != 1 || payload.Items[0].EventType != "reported" || payload.Items[0].ActorUserID != actorA ||
		!strings.Contains(string(payload.Items[0].AfterState), "Project A confidential issue") {
		t.Fatalf("authorized issue history=%+v, want only the Project A reported event", payload.Items)
	}
	if strings.Contains(authorized.Body.String(), "Project B unrelated confidential issue") {
		t.Fatalf("authorized issue history leaked another project's event: %s", authorized.Body.String())
	}

	substituted := call(actorA, true, projectA, issueB)
	if substituted.Code != http.StatusNotFound {
		t.Fatalf("cross-project issue ID substitution status=%d body=%s, want 404", substituted.Code, substituted.Body.String())
	}
	if strings.Contains(substituted.Body.String(), "Project B unrelated confidential issue") {
		t.Fatalf("cross-project issue ID substitution disclosed history: %s", substituted.Body.String())
	}

	wrongProjectActor := call(actorB, true, projectA, issueA)
	if wrongProjectActor.Code != http.StatusForbidden {
		t.Fatalf("unrelated-project actor status=%d body=%s, want 403", wrongProjectActor.Code, wrongProjectActor.Body.String())
	}
	unauthenticated := call("", false, projectA, issueA)
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated issue history status=%d body=%s, want 401", unauthenticated.Code, unauthenticated.Body.String())
	}
}
