package operations

import (
	"context"
	"database/sql"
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

type activityIssueReadScopeSession struct{ userID string }

func (s activityIssueReadScopeSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "activity-issue-read-scope-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func createActivityIssueReadActor(t *testing.T, db *sql.DB, label, suffix string) string {
	t.Helper()
	var userID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, label+"_"+suffix).Scan(&userID); err != nil {
		t.Fatalf("create actor %s: %v", label, err)
	}
	return userID
}

func assignActivityIssueReadPermission(t *testing.T, db *sql.DB, permission, roleCode, suffix string, users ...struct{ userID, periodID string }) {
	t.Helper()
	var roleID, permissionID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Activity and issue read integration role')
		RETURNING id::text
	`, roleCode+"_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create %s test role: %v", permission, err)
	}
	if err := db.QueryRowContext(context.Background(), `
		SELECT id::text FROM access.permissions WHERE permission_code=$1
	`, permission).Scan(&permissionID); err != nil {
		t.Fatalf("resolve %s permission: %v", permission, err)
	}
	if _, err := db.ExecContext(context.Background(), `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only %s permission: %v", permission, err)
	}
	for _, item := range users {
		if _, err := db.ExecContext(context.Background(), `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, item.userID, roleID, item.periodID); err != nil {
			t.Fatalf("assign %s to exact test period: %v", permission, err)
		}
	}
}

func callActivityIssueReadRoute(t *testing.T, db *sql.DB, userID string, authenticated bool, path string) *httptest.ResponseRecorder {
	t.Helper()
	handler, err := NewHandler(
		db,
		activityIssueReadScopeSession{userID: userID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if authenticated {
		request.AddCookie(&http.Cookie{
			Name: session.CookieName, Value: "activity-issue-read-scope-integration-session",
		})
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	return response
}

func TestProkerActivityListEnforcesExactProjectPeriodReadScope(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	actorA := createActivityIssueReadActor(t, db, "activity_read_actor_a", suffix)
	actorB := createActivityIssueReadActor(t, db, "activity_read_actor_b", suffix)
	periodA := createPeriodLockFixture(t, db, "draft")
	periodB := createPeriodLockFixture(t, db, "draft")
	projectA := createProjectPeriodLockFixture(t, db, periodA)
	projectB := createProjectPeriodLockFixture(t, db, periodB)

	createActivity := func(projectID, periodID, title, actorID string) string {
		t.Helper()
		var activityID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.activities(proker_id,period_id,title,concept,venue,created_by)
			VALUES($1::uuid,$2::uuid,$3,'Private activity scope fixture','Restricted fixture venue',$4::uuid)
			RETURNING id::text
		`, projectID, periodID, title, actorID).Scan(&activityID); err != nil {
			t.Fatalf("create activity %s: %v", title, err)
		}
		return activityID
	}
	activityA := createActivity(projectA, periodA, "Project A confidential activity", actorA)
	activityB := createActivity(projectB, periodB, "Project B unrelated confidential activity", actorB)
	assignActivityIssueReadPermission(t, db, "activity.read", "actread", suffix,
		struct{ userID, periodID string }{actorA, periodA},
		struct{ userID, periodID string }{actorB, periodB},
	)
	decision, err := authz.NewService(db).Authorize(ctx, actorA, "activity.read", authz.Scope{Type: authz.ScopeProject, ProjectID: projectA})
	if err != nil || !decision.Allowed {
		t.Fatalf("activity project-scope authorization preflight denied: decision=%+v err=%v", decision, err)
	}

	pathA := "/api/v1/operations/prokers/" + projectA + "/activities"
	pathB := "/api/v1/operations/prokers/" + projectB + "/activities"
	authorized := callActivityIssueReadRoute(t, db, actorA, true, pathA)
	if authorized.Code != http.StatusOK {
		t.Fatalf("authorized activity list status=%d body=%s, want 200", authorized.Code, authorized.Body.String())
	}
	if got := authorized.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("activity list Cache-Control=%q, want no-store", got)
	}
	var payload struct {
		Items []struct {
			ID       string `json:"id"`
			ProkerID string `json:"proker_id"`
			Title    string `json:"title"`
			Venue    string `json:"venue"`
		} `json:"items"`
	}
	if err := json.Unmarshal(authorized.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode activity list: %v", err)
	}
	if len(payload.Items) != 1 || payload.Items[0].ID != activityA ||
		payload.Items[0].ProkerID != projectA || payload.Items[0].Title != "Project A confidential activity" {
		t.Fatalf("activity list crossed its project boundary: %+v", payload.Items)
	}

	unrelated := callActivityIssueReadRoute(t, db, actorA, true, pathB)
	if unrelated.Code != http.StatusForbidden {
		t.Fatalf("unrelated-period activity read status=%d body=%s, want 403", unrelated.Code, unrelated.Body.String())
	}
	if strings.Contains(unrelated.Body.String(), "Project B unrelated confidential activity") ||
		strings.Contains(unrelated.Body.String(), activityB) {
		t.Fatalf("unrelated-period actor received private activity data: %s", unrelated.Body.String())
	}
	otherOwner := callActivityIssueReadRoute(t, db, actorB, true, pathB)
	if otherOwner.Code != http.StatusOK {
		t.Fatalf("exact-period activity read status=%d body=%s, want 200", otherOwner.Code, otherOwner.Body.String())
	}
	anonymous := callActivityIssueReadRoute(t, db, "", false, pathA)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous activity read status=%d body=%s, want 401", anonymous.Code, anonymous.Body.String())
	}
}

func TestProkerIssueListEnforcesExactProjectPeriodReadScope(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	actorA := createActivityIssueReadActor(t, db, "issue_read_actor_a", suffix)
	actorB := createActivityIssueReadActor(t, db, "issue_read_actor_b", suffix)
	periodA := createPeriodLockFixture(t, db, "draft")
	periodB := createPeriodLockFixture(t, db, "draft")
	projectA := createProjectPeriodLockFixture(t, db, periodA)
	projectB := createProjectPeriodLockFixture(t, db, periodB)

	createIssue := func(projectID, periodID, title, actorID string) string {
		t.Helper()
		var issueID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.issues(proker_id,period_id,title,description,severity,reported_by)
			VALUES($1::uuid,$2::uuid,$3,'Private issue scope fixture','high',$4::uuid)
			RETURNING id::text
		`, projectID, periodID, title, actorID).Scan(&issueID); err != nil {
			t.Fatalf("create issue %s: %v", title, err)
		}
		return issueID
	}
	issueA := createIssue(projectA, periodA, "Project A confidential issue", actorA)
	issueB := createIssue(projectB, periodB, "Project B unrelated confidential issue", actorB)
	assignActivityIssueReadPermission(t, db, "proker.read", "issread", suffix,
		struct{ userID, periodID string }{actorA, periodA},
		struct{ userID, periodID string }{actorB, periodB},
	)
	decision, err := authz.NewService(db).Authorize(ctx, actorA, "proker.read", authz.Scope{Type: authz.ScopeProject, ProjectID: projectA})
	if err != nil || !decision.Allowed {
		t.Fatalf("issue project-scope authorization preflight denied: decision=%+v err=%v", decision, err)
	}

	pathA := "/api/v1/operations/prokers/" + projectA + "/issues"
	pathB := "/api/v1/operations/prokers/" + projectB + "/issues"
	authorized := callActivityIssueReadRoute(t, db, actorA, true, pathA)
	if authorized.Code != http.StatusOK {
		t.Fatalf("authorized issue list status=%d body=%s, want 200", authorized.Code, authorized.Body.String())
	}
	if got := authorized.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("issue list Cache-Control=%q, want no-store", got)
	}
	var payload struct {
		Items []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"items"`
	}
	if err := json.Unmarshal(authorized.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode issue list: %v", err)
	}
	if len(payload.Items) != 1 || payload.Items[0].ID != issueA ||
		payload.Items[0].Title != "Project A confidential issue" {
		t.Fatalf("issue list crossed its project boundary: %+v", payload.Items)
	}

	unrelated := callActivityIssueReadRoute(t, db, actorA, true, pathB)
	if unrelated.Code != http.StatusForbidden {
		t.Fatalf("unrelated-period issue read status=%d body=%s, want 403", unrelated.Code, unrelated.Body.String())
	}
	if strings.Contains(unrelated.Body.String(), "Project B unrelated confidential issue") ||
		strings.Contains(unrelated.Body.String(), issueB) {
		t.Fatalf("unrelated-period actor received private issue data: %s", unrelated.Body.String())
	}
	otherOwner := callActivityIssueReadRoute(t, db, actorB, true, pathB)
	if otherOwner.Code != http.StatusOK {
		t.Fatalf("exact-period issue read status=%d body=%s, want 200", otherOwner.Code, otherOwner.Body.String())
	}
	anonymous := callActivityIssueReadRoute(t, db, "", false, pathA)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous issue read status=%d body=%s, want 401", anonymous.Code, anonymous.Body.String())
	}
}
