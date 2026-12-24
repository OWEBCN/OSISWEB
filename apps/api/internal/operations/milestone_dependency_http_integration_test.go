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

type milestoneDependencyHTTPIntegrationSession struct{ userID string }

func (s milestoneDependencyHTTPIntegrationSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "milestone-dependency-http-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestMilestoneDependencyHTTPRejectsCyclesAndCrossProjectIDs(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "milestone_dependency_http_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create milestone dependency actor: %v", err)
	}
	periodA := createPeriodLockFixture(t, db, "draft")
	periodB := createPeriodLockFixture(t, db, "draft")
	projectA := createProjectPeriodLockFixture(t, db, periodA)
	projectB := createProjectPeriodLockFixture(t, db, periodB)

	for _, project := range []struct{ id string }{{projectA}, {projectB}} {
		var workflowStatus string
		if _, err := db.ExecContext(ctx, `
			UPDATE operations.prokers
			SET workflow_status='approved',status='planned',updated_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid
		`, project.id); err != nil {
			t.Fatalf("prepare approved test Proker %s: %v", project.id, err)
		}
		if err := db.QueryRowContext(ctx, `
			SELECT workflow_status FROM operations.prokers WHERE id=$1::uuid
		`, project.id).Scan(&workflowStatus); err != nil {
			t.Fatalf("verify approved test Proker %s: %v", project.id, err)
		}
		if workflowStatus != "approved" {
			t.Fatalf("test Proker %s workflow_status=%q, want approved", project.id, workflowStatus)
		}
	}

	createMilestone := func(projectID, title string) string {
		t.Helper()
		var id string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.proker_milestones(proker_id,title,created_by)
			VALUES($1::uuid,$2,$3::uuid)
			RETURNING id::text
		`, projectID, title, actorID).Scan(&id); err != nil {
			t.Fatalf("create milestone %s: %v", title, err)
		}
		return id
	}
	milestoneA := createMilestone(projectA, "Milestone dependency A")
	milestoneB := createMilestone(projectA, "Milestone dependency B")
	milestoneC := createMilestone(projectA, "Milestone dependency C")
	foreignMilestone := createMilestone(projectB, "Foreign project milestone")

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Milestone dependency HTTP test role')
		RETURNING id::text
	`, "mdep_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create milestone test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='milestone.manage'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve milestone.manage permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only milestone.manage: %v", err)
	}
	for _, periodID := range []string{periodA, periodB} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, actorID, roleID, periodID); err != nil {
			t.Fatalf("assign test-only milestone.manage to period: %v", err)
		}
	}

	decision, err := authz.NewService(db).Authorize(ctx, actorID, "milestone.manage", authz.Scope{Type: authz.ScopeProject, ProjectID: projectA})
	if err != nil || !decision.Allowed {
		t.Fatalf("milestone project-scope authorization preflight denied: decision=%+v err=%v", decision, err)
	}
	handler, err := NewHandler(
		db,
		milestoneDependencyHTTPIntegrationSession{userID: actorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	call := func(authenticated bool, method, projectID, sourceID, targetID string) *httptest.ResponseRecorder {
		t.Helper()
		path := "/api/v1/operations/prokers/" + projectID +
			"/milestones/" + sourceID + "/dependencies/" + targetID
		request := httptest.NewRequest(method, path, strings.NewReader(""))
		if authenticated {
			request.AddCookie(&http.Cookie{
				Name: session.CookieName, Value: "milestone-dependency-http-integration-session",
			})
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	added := call(true, http.MethodPost, projectA, milestoneA, milestoneB)
	if added.Code != http.StatusCreated {
		t.Fatalf("valid milestone dependency add status=%d body=%s, want 201", added.Code, added.Body.String())
	}
	if got := added.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("milestone dependency response Cache-Control=%q, want no-store", got)
	}
	var payload map[string]string
	if err := json.Unmarshal(added.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode milestone dependency response: %v", err)
	}
	if payload["milestone_id"] != milestoneA || payload["depends_on_milestone_id"] != milestoneB {
		t.Fatalf("milestone dependency response mismatch: %+v", payload)
	}

	cycle := call(true, http.MethodPost, projectA, milestoneB, milestoneA)
	if cycle.Code != http.StatusConflict {
		t.Fatalf("cycle-forming dependency add status=%d body=%s, want 409", cycle.Code, cycle.Body.String())
	}
	crossProject := call(true, http.MethodPost, projectA, milestoneA, foreignMilestone)
	if crossProject.Code != http.StatusBadRequest {
		t.Fatalf("cross-project dependency add status=%d body=%s, want 400", crossProject.Code, crossProject.Body.String())
	}
	duplicate := call(true, http.MethodPost, projectA, milestoneA, milestoneB)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate dependency add status=%d body=%s, want 409", duplicate.Code, duplicate.Body.String())
	}
	anonymous := call(false, http.MethodPost, projectA, milestoneA, milestoneC)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous dependency add status=%d body=%s, want 401", anonymous.Code, anonymous.Body.String())
	}

	var dependencyCount, dependencyEventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.milestone_dependencies
		WHERE proker_id=$1::uuid AND removed_at IS NULL
	`, projectA).Scan(&dependencyCount); err != nil {
		t.Fatalf("count active milestone dependencies: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.milestone_events
		WHERE milestone_id=$1::uuid AND event_type='dependency_added'
	`, milestoneA).Scan(&dependencyEventCount); err != nil {
		t.Fatalf("count dependency-added history: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='operations.milestone.dependency_added'
		  AND entity_type='milestone' AND entity_id=$2::uuid AND outcome='success'
	`, actorID, milestoneA).Scan(&auditCount); err != nil {
		t.Fatalf("count dependency success audits: %v", err)
	}
	if dependencyCount != 1 || dependencyEventCount != 1 || auditCount != 1 {
		t.Fatalf("denied/replayed requests changed successful records: dependencies=%d history=%d audit=%d, want exactly one each", dependencyCount, dependencyEventCount, auditCount)
	}

	removed := call(true, http.MethodDelete, projectA, milestoneA, milestoneB)
	if removed.Code != http.StatusOK {
		t.Fatalf("valid dependency removal status=%d body=%s, want 200", removed.Code, removed.Body.String())
	}
	repeatedRemoval := call(true, http.MethodDelete, projectA, milestoneA, milestoneB)
	if repeatedRemoval.Code != http.StatusNotFound {
		t.Fatalf("repeated dependency removal status=%d body=%s, want 404", repeatedRemoval.Code, repeatedRemoval.Body.String())
	}
	var retainedCount, removedEvents int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.milestone_dependencies
		WHERE milestone_id=$1::uuid AND depends_on_milestone_id=$2::uuid
		  AND proker_id=$3::uuid AND removed_at IS NOT NULL AND removed_by=$4::uuid
	`, milestoneA, milestoneB, projectA, actorID).Scan(&retainedCount); err != nil {
		t.Fatalf("verify dependency retirement provenance: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.milestone_events
		WHERE milestone_id=$1::uuid AND event_type='dependency_removed'
	`, milestoneA).Scan(&removedEvents); err != nil {
		t.Fatalf("count dependency removal history: %v", err)
	}
	if retainedCount != 1 || removedEvents != 1 {
		t.Fatalf("dependency removal did not retain exactly one terminal history: retained=%d events=%d", retainedCount, removedEvents)
	}
}
