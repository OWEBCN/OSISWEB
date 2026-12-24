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

type operationalReadScopeSession struct {
	userID string
}

func (s operationalReadScopeSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "operational-read-scope-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func createOperationalReadScopeUser(t *testing.T, db *sql.DB, prefix, suffix string) string {
	t.Helper()
	var userID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, prefix+"_"+suffix).Scan(&userID); err != nil {
		t.Fatalf("create %s actor: %v", prefix, err)
	}
	return userID
}

func assignOperationalReadPermission(t *testing.T, db *sql.DB, permissionCode, rolePrefix, suffix string, assignments ...struct{ userID, periodID string }) {
	t.Helper()
	var roleID, permissionID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Operational read-scope integration role')
		RETURNING id::text
	`, rolePrefix+"_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create %s test role: %v", permissionCode, err)
	}
	if err := db.QueryRowContext(context.Background(), `
		SELECT id::text FROM access.permissions WHERE permission_code=$1
	`, permissionCode).Scan(&permissionID); err != nil {
		t.Fatalf("resolve %s permission: %v", permissionCode, err)
	}
	if _, err := db.ExecContext(context.Background(), `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only %s permission: %v", permissionCode, err)
	}
	for _, assignment := range assignments {
		if _, err := db.ExecContext(context.Background(), `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, assignment.userID, roleID, assignment.periodID); err != nil {
			t.Fatalf("assign %s permission to exact period: %v", permissionCode, err)
		}
	}
}

func operationalReadScopeRequest(t *testing.T, db *sql.DB, userID string, authenticated bool, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	handler, err := NewHandler(
		db,
		operationalReadScopeSession{userID: userID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(method, path, strings.NewReader(""))
	if authenticated {
		request.AddCookie(&http.Cookie{
			Name: session.CookieName, Value: "operational-read-scope-integration-session",
		})
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	return response
}

func TestProkerTaskListAndHistoryEnforceExactProjectScope(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	actorA := createOperationalReadScopeUser(t, db, "task_scope_actor_a", suffix)
	actorB := createOperationalReadScopeUser(t, db, "task_scope_actor_b", suffix)
	periodA := createPeriodLockFixture(t, db, "draft")
	periodB := createPeriodLockFixture(t, db, "draft")
	projectA := createProjectPeriodLockFixture(t, db, periodA)
	projectB := createProjectPeriodLockFixture(t, db, periodB)

	createTask := func(projectID, periodID, title, actorID string) (string, string) {
		t.Helper()
		var taskID, eventID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.tasks(
				proker_id,period_id,title,description,created_by,priority,status,progress_percent
			) VALUES($1::uuid,$2::uuid,$3,'Project-scoped task fixture',$4::uuid,'normal','todo',0)
			RETURNING id::text
		`, projectID, periodID, title, actorID).Scan(&taskID); err != nil {
			t.Fatalf("create task %s: %v", title, err)
		}
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.task_events(task_id,actor_user_id,event_type,note,after_state)
			VALUES($1::uuid,$2::uuid,'created','scope fixture',$3::jsonb)
			RETURNING id::text
		`, taskID, actorID, `{"title":"`+title+`"}`).Scan(&eventID); err != nil {
			t.Fatalf("create task history %s: %v", title, err)
		}
		return taskID, eventID
	}
	taskA, _ := createTask(projectA, periodA, "Project A private task", actorA)
	taskB, _ := createTask(projectB, periodB, "Project B unrelated private task", actorB)

	assignOperationalReadPermission(t, db, "task.read", "tskread", suffix,
		struct{ userID, periodID string }{actorA, periodA},
		struct{ userID, periodID string }{actorB, periodB},
	)
	decision, err := authz.NewService(db).Authorize(ctx, actorA, "task.read", authz.Scope{Type: authz.ScopeProject, ProjectID: projectA})
	if err != nil || !decision.Allowed {
		t.Fatalf("task project-scope authorization preflight denied: decision=%+v err=%v", decision, err)
	}

	pathA := "/api/v1/operations/prokers/" + projectA + "/tasks"
	pathB := "/api/v1/operations/prokers/" + projectB + "/tasks"
	authorized := operationalReadScopeRequest(t, db, actorA, true, http.MethodGet, pathA)
	if authorized.Code != http.StatusOK {
		t.Fatalf("authorized task list status=%d body=%s, want 200", authorized.Code, authorized.Body.String())
	}
	if got := authorized.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("task list Cache-Control=%q, want no-store", got)
	}
	var taskPayload struct {
		Items []struct {
			ID       string `json:"id"`
			ProkerID string `json:"proker_id"`
			PeriodID string `json:"period_id"`
			Title    string `json:"title"`
		} `json:"items"`
	}
	if err := json.Unmarshal(authorized.Body.Bytes(), &taskPayload); err != nil {
		t.Fatalf("decode authorized task list: %v", err)
	}
	if len(taskPayload.Items) != 1 || taskPayload.Items[0].ID != taskA ||
		taskPayload.Items[0].ProkerID != projectA || taskPayload.Items[0].PeriodID != periodA ||
		taskPayload.Items[0].Title != "Project A private task" {
		t.Fatalf("authorized task list crossed project/period boundary: %+v", taskPayload.Items)
	}

	unrelated := operationalReadScopeRequest(t, db, actorA, true, http.MethodGet, pathB)
	if unrelated.Code != http.StatusForbidden {
		t.Fatalf("unrelated-period task list status=%d body=%s, want 403", unrelated.Code, unrelated.Body.String())
	}
	if strings.Contains(unrelated.Body.String(), "Project B unrelated private task") || strings.Contains(unrelated.Body.String(), taskB) {
		t.Fatalf("unrelated-period task list disclosed private task data: %s", unrelated.Body.String())
	}
	otherOwner := operationalReadScopeRequest(t, db, actorB, true, http.MethodGet, pathB)
	if otherOwner.Code != http.StatusOK {
		t.Fatalf("exact-period task list status=%d body=%s, want 200", otherOwner.Code, otherOwner.Body.String())
	}
	anonymous := operationalReadScopeRequest(t, db, "", false, http.MethodGet, pathA)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous task list status=%d body=%s, want 401", anonymous.Code, anonymous.Body.String())
	}

	historyPath := "/api/v1/operations/prokers/" + projectA + "/tasks/" + taskA + "/history"
	history := operationalReadScopeRequest(t, db, actorA, true, http.MethodGet, historyPath)
	if history.Code != http.StatusOK {
		t.Fatalf("authorized task history status=%d body=%s, want 200", history.Code, history.Body.String())
	}
	if got := history.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("task history Cache-Control=%q, want no-store", got)
	}
	var historyPayload struct {
		Items []struct {
			ActorUserID string `json:"actor_user_id"`
			AfterState  struct {
				Title string `json:"title"`
			} `json:"after_state"`
		} `json:"items"`
	}
	if err := json.Unmarshal(history.Body.Bytes(), &historyPayload); err != nil {
		t.Fatalf("decode authorized task history: %v", err)
	}
	if len(historyPayload.Items) != 1 || historyPayload.Items[0].ActorUserID != actorA ||
		historyPayload.Items[0].AfterState.Title != "Project A private task" {
		t.Fatalf("task history actor/content mismatch: %+v", historyPayload.Items)
	}

	substitutedHistory := operationalReadScopeRequest(t, db, actorA, true, http.MethodGet,
		"/api/v1/operations/prokers/"+projectA+"/tasks/"+taskB+"/history")
	if substitutedHistory.Code != http.StatusOK {
		t.Fatalf("cross-project task history substitution status=%d body=%s, want empty 200", substitutedHistory.Code, substitutedHistory.Body.String())
	}
	var substitutedPayload struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(substitutedHistory.Body.Bytes(), &substitutedPayload); err != nil {
		t.Fatalf("decode cross-project task history response: %v", err)
	}
	if len(substitutedPayload.Items) != 0 || strings.Contains(substitutedHistory.Body.String(), "Project B unrelated private task") ||
		strings.Contains(substitutedHistory.Body.String(), actorB) {
		t.Fatalf("cross-project task ID substitution disclosed history: %s", substitutedHistory.Body.String())
	}
}

func TestProkerMilestoneListEnforcesExactProjectScopeAndDependencyProjection(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	actorA := createOperationalReadScopeUser(t, db, "milestone_scope_actor_a", suffix)
	actorB := createOperationalReadScopeUser(t, db, "milestone_scope_actor_b", suffix)
	periodA := createPeriodLockFixture(t, db, "draft")
	periodB := createPeriodLockFixture(t, db, "draft")
	projectA := createProjectPeriodLockFixture(t, db, periodA)
	projectB := createProjectPeriodLockFixture(t, db, periodB)

	createMilestone := func(projectID, title string, sortOrder int, actorID string) string {
		t.Helper()
		var milestoneID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.proker_milestones(proker_id,title,description,sort_order,created_by)
			VALUES($1::uuid,$2,'Project-scoped milestone fixture',$3,$4::uuid)
			RETURNING id::text
		`, projectID, title, sortOrder, actorID).Scan(&milestoneID); err != nil {
			t.Fatalf("create milestone %s: %v", title, err)
		}
		return milestoneID
	}
	milestoneA1 := createMilestone(projectA, "Project A prerequisite", 1, actorA)
	milestoneA2 := createMilestone(projectA, "Project A dependent", 2, actorA)
	milestoneB := createMilestone(projectB, "Project B unrelated milestone", 1, actorB)
	if _, err := db.ExecContext(ctx, `
		INSERT INTO operations.milestone_dependencies(milestone_id,depends_on_milestone_id,proker_id,created_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid)
	`, milestoneA2, milestoneA1, projectA, actorA); err != nil {
		t.Fatalf("create same-project milestone dependency: %v", err)
	}

	assignOperationalReadPermission(t, db, "milestone.read", "msread", suffix,
		struct{ userID, periodID string }{actorA, periodA},
		struct{ userID, periodID string }{actorB, periodB},
	)
	decision, err := authz.NewService(db).Authorize(ctx, actorA, "milestone.read", authz.Scope{Type: authz.ScopeProject, ProjectID: projectA})
	if err != nil || !decision.Allowed {
		t.Fatalf("milestone project-scope authorization preflight denied: decision=%+v err=%v", decision, err)
	}

	pathA := "/api/v1/operations/prokers/" + projectA + "/milestones"
	pathB := "/api/v1/operations/prokers/" + projectB + "/milestones"
	authorized := operationalReadScopeRequest(t, db, actorA, true, http.MethodGet, pathA)
	if authorized.Code != http.StatusOK {
		t.Fatalf("authorized milestone list status=%d body=%s, want 200", authorized.Code, authorized.Body.String())
	}
	if got := authorized.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("milestone list Cache-Control=%q, want no-store", got)
	}
	var milestonePayload struct {
		Items []struct {
			ID        string   `json:"id"`
			ProkerID  string   `json:"proker_id"`
			Title     string   `json:"title"`
			DependsOn []string `json:"depends_on"`
		} `json:"items"`
	}
	if err := json.Unmarshal(authorized.Body.Bytes(), &milestonePayload); err != nil {
		t.Fatalf("decode authorized milestone list: %v", err)
	}
	if len(milestonePayload.Items) != 2 || milestonePayload.Items[0].ID != milestoneA1 ||
		milestonePayload.Items[1].ID != milestoneA2 || milestonePayload.Items[0].ProkerID != projectA ||
		len(milestonePayload.Items[0].DependsOn) != 0 || len(milestonePayload.Items[1].DependsOn) != 1 ||
		milestonePayload.Items[1].DependsOn[0] != milestoneA1 {
		t.Fatalf("authorized milestone list or dependency projection mismatch: %+v", milestonePayload.Items)
	}
	if strings.Contains(authorized.Body.String(), "Project B unrelated milestone") || strings.Contains(authorized.Body.String(), milestoneB) {
		t.Fatalf("authorized milestone list exposed another project: %s", authorized.Body.String())
	}

	unrelated := operationalReadScopeRequest(t, db, actorA, true, http.MethodGet, pathB)
	if unrelated.Code != http.StatusForbidden {
		t.Fatalf("unrelated-period milestone list status=%d body=%s, want 403", unrelated.Code, unrelated.Body.String())
	}
	if strings.Contains(unrelated.Body.String(), "Project B unrelated milestone") || strings.Contains(unrelated.Body.String(), milestoneB) {
		t.Fatalf("unrelated-period milestone list disclosed private data: %s", unrelated.Body.String())
	}
	otherOwner := operationalReadScopeRequest(t, db, actorB, true, http.MethodGet, pathB)
	if otherOwner.Code != http.StatusOK {
		t.Fatalf("exact-period milestone list status=%d body=%s, want 200", otherOwner.Code, otherOwner.Body.String())
	}
	anonymous := operationalReadScopeRequest(t, db, "", false, http.MethodGet, pathA)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous milestone list status=%d body=%s, want 401", anonymous.Code, anonymous.Body.String())
	}
}
