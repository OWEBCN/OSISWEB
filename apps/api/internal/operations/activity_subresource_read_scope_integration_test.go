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

type activitySubresourceReadSession struct{ userID string }

func (s activitySubresourceReadSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "activity-subresource-read-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func createActivitySubresourceReadActor(t *testing.T, db *sql.DB, label, suffix string) string {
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

func assignActivitySubresourceRead(t *testing.T, db *sql.DB, suffix string, assignments ...struct{ userID, periodID string }) {
	t.Helper()
	var roleID, permissionID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Activity subresource read integration role')
		RETURNING id::text
	`, "actsubread_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create activity read role: %v", err)
	}
	if err := db.QueryRowContext(context.Background(), `
		SELECT id::text FROM access.permissions WHERE permission_code='activity.read'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve activity.read permission: %v", err)
	}
	if _, err := db.ExecContext(context.Background(), `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only activity.read: %v", err)
	}
	for _, assignment := range assignments {
		if _, err := db.ExecContext(context.Background(), `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, assignment.userID, roleID, assignment.periodID); err != nil {
			t.Fatalf("assign activity.read to exact test period: %v", err)
		}
	}
}

func callActivitySubresourceRead(t *testing.T, db *sql.DB, actorID string, authenticated bool, path string) *httptest.ResponseRecorder {
	t.Helper()
	handler, err := NewHandler(
		db,
		activitySubresourceReadSession{userID: actorID},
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
			Name: session.CookieName, Value: "activity-subresource-read-integration-session",
		})
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	return response
}

func TestActivityNeedsAndRundownReadsBindActivityToAuthorizedProject(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	actorA := createActivitySubresourceReadActor(t, db, "activity_subread_actor_a", suffix)
	actorB := createActivitySubresourceReadActor(t, db, "activity_subread_actor_b", suffix)
	periodA := createPeriodLockFixture(t, db, "draft")
	periodB := createPeriodLockFixture(t, db, "draft")
	projectA := createProjectPeriodLockFixture(t, db, periodA)
	projectB := createProjectPeriodLockFixture(t, db, periodB)

	createActivity := func(projectID, periodID, title, actorID string) string {
		t.Helper()
		var id string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.activities(proker_id,period_id,title,created_by)
			VALUES($1::uuid,$2::uuid,$3,$4::uuid)
			RETURNING id::text
		`, projectID, periodID, title, actorID).Scan(&id); err != nil {
			t.Fatalf("create activity %s: %v", title, err)
		}
		return id
	}
	activityA := createActivity(projectA, periodA, "Project A activity", actorA)
	activityB := createActivity(projectB, periodB, "Project B private activity", actorB)

	var needA, needB, rundownA, rundownB string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.activity_needs(activity_id,period_id,item_name,description,quantity,unit)
		VALUES($1::uuid,$2::uuid,'Project A projector','Project A private need',1,'unit')
		RETURNING id::text
	`, activityA, periodA).Scan(&needA); err != nil {
		t.Fatalf("create activity A need: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.activity_needs(activity_id,period_id,item_name,description,quantity,unit)
		VALUES($1::uuid,$2::uuid,'Project B private sound system','Project B private need',2,'unit')
		RETURNING id::text
	`, activityB, periodB).Scan(&needB); err != nil {
		t.Fatalf("create activity B need: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.activity_rundown_items(activity_id,title,description,location,sort_order,created_by)
		VALUES($1::uuid,'Project A opening','Private rundown A','Hall A',1,$2::uuid)
		RETURNING id::text
	`, activityA, actorA).Scan(&rundownA); err != nil {
		t.Fatalf("create activity A rundown: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.activity_rundown_items(activity_id,title,description,location,sort_order,created_by)
		VALUES($1::uuid,'Project B confidential rundown','Private rundown B','Hall B',1,$2::uuid)
		RETURNING id::text
	`, activityB, actorB).Scan(&rundownB); err != nil {
		t.Fatalf("create activity B rundown: %v", err)
	}

	assignActivitySubresourceRead(t, db, suffix,
		struct{ userID, periodID string }{actorA, periodA},
		struct{ userID, periodID string }{actorB, periodB},
	)
	decision, err := authz.NewService(db).Authorize(ctx, actorA, "activity.read", authz.Scope{Type: authz.ScopeProject, ProjectID: projectA})
	if err != nil || !decision.Allowed {
		t.Fatalf("activity subresource project-scope preflight denied: decision=%+v err=%v", decision, err)
	}

	needsPath := "/api/v1/operations/prokers/" + projectA + "/activities/" + activityA + "/needs"
	needs := callActivitySubresourceRead(t, db, actorA, true, needsPath)
	if needs.Code != http.StatusOK {
		t.Fatalf("authorized activity needs status=%d body=%s, want 200", needs.Code, needs.Body.String())
	}
	if got := needs.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("activity needs Cache-Control=%q, want no-store", got)
	}
	var needsPayload struct {
		Items []struct {
			ID       string `json:"id"`
			ItemName string `json:"item_name"`
		} `json:"items"`
	}
	if err := json.Unmarshal(needs.Body.Bytes(), &needsPayload); err != nil {
		t.Fatalf("decode activity needs: %v", err)
	}
	if len(needsPayload.Items) != 1 || needsPayload.Items[0].ID != needA ||
		needsPayload.Items[0].ItemName != "Project A projector" {
		t.Fatalf("activity needs crossed resource boundary: %+v", needsPayload.Items)
	}

	rundownPath := "/api/v1/operations/prokers/" + projectA + "/activities/" + activityA + "/rundown"
	rundown := callActivitySubresourceRead(t, db, actorA, true, rundownPath)
	if rundown.Code != http.StatusOK {
		t.Fatalf("authorized activity rundown status=%d body=%s, want 200", rundown.Code, rundown.Body.String())
	}
	if got := rundown.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("activity rundown Cache-Control=%q, want no-store", got)
	}
	var rundownPayload struct {
		Items []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rundown.Body.Bytes(), &rundownPayload); err != nil {
		t.Fatalf("decode activity rundown: %v", err)
	}
	if len(rundownPayload.Items) != 1 || rundownPayload.Items[0].ID != rundownA ||
		rundownPayload.Items[0].Title != "Project A opening" {
		t.Fatalf("activity rundown crossed resource boundary: %+v", rundownPayload.Items)
	}

	for _, suffix := range []struct {
		name, route string
	}{
		{"need", "needs"},
		{"rundown", "rundown"},
	} {
		response := callActivitySubresourceRead(t, db, actorA, true,
			"/api/v1/operations/prokers/"+projectA+"/activities/"+activityB+"/"+suffix.route)
		if response.Code != http.StatusOK {
			t.Fatalf("cross-project %s ID substitution status=%d body=%s, want empty 200", suffix.name, response.Code, response.Body.String())
		}
		if strings.Contains(response.Body.String(), "Project B private") ||
			strings.Contains(response.Body.String(), "Project B confidential") ||
			strings.Contains(response.Body.String(), needB) ||
			strings.Contains(response.Body.String(), rundownB) {
			t.Fatalf("cross-project activity ID substitution disclosed private %s: %s", suffix.name, response.Body.String())
		}
	}
	unrelated := callActivitySubresourceRead(t, db, actorA, true,
		"/api/v1/operations/prokers/"+projectB+"/activities/"+activityB+"/needs")
	if unrelated.Code != http.StatusForbidden {
		t.Fatalf("unrelated-period activity subresource status=%d body=%s, want 403", unrelated.Code, unrelated.Body.String())
	}
	anonymous := callActivitySubresourceRead(t, db, "", false, needsPath)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous activity subresource status=%d body=%s, want 401", anonymous.Code, anonymous.Body.String())
	}
}
