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

type taskConcurrencyIntegrationSession struct{ userID string }

func (s taskConcurrencyIntegrationSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "task-concurrency-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestProkerTaskUpdateRejectsStaleTimestampWithoutDuplicateHistoryOrAudit(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "task_concurrency_actor_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create task concurrency actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	projectID := createProjectPeriodLockFixture(t, db, periodID)
	if _, err := db.ExecContext(ctx, `
		UPDATE operations.prokers
		SET workflow_status='approved',status='planned',updated_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, projectID); err != nil {
		t.Fatalf("prepare approved task test Proker: %v", err)
	}

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Task concurrency integration role')
		RETURNING id::text
	`, "task_concurrency_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create task role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='task.manage'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve task.manage permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only task.manage: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign task.manage to exact test period: %v", err)
	}

	var taskID, oldUpdatedAt string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.tasks(
			proker_id,period_id,title,description,created_by,priority,status,progress_percent
		) VALUES($1::uuid,$2::uuid,'Original task title','Original description',$3::uuid,'normal','todo',0)
		RETURNING id::text,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`, projectID, periodID, actorID).Scan(&taskID, &oldUpdatedAt); err != nil {
		t.Fatalf("create task fixture: %v", err)
	}

	handler, err := NewHandler(
		db,
		taskConcurrencyIntegrationSession{userID: actorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	path := "/api/v1/operations/prokers/" + projectID + "/tasks/" + taskID
	body := `{"title":"Updated task title","description":"Updated description","assignee_membership_id":null,"priority":"high","status":"in_progress","progress_percent":40,"due_at":null,"expected_updated_at":"` + oldUpdatedAt + `"}`
	call := func() *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{
			Name: session.CookieName, Value: "task-concurrency-integration-session",
		})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	first := call()
	if first.Code != http.StatusOK {
		t.Fatalf("first task update status=%d body=%s, want 200", first.Code, first.Body.String())
	}
	if got := first.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("task update Cache-Control=%q, want no-store", got)
	}
	var updated struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		UpdatedAt string `json:"updated_at"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode first task update: %v", err)
	}
	if updated.ID != taskID || updated.Title != "Updated task title" || updated.UpdatedAt == "" || updated.UpdatedAt == oldUpdatedAt {
		t.Fatalf("first task update response did not advance the revision: %+v old=%s", updated, oldUpdatedAt)
	}

	stale := call()
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale task update status=%d body=%s, want 409", stale.Code, stale.Body.String())
	}

	var persistedTitle, persistedUpdatedAt string
	if err := db.QueryRowContext(ctx, `
		SELECT title,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.tasks WHERE id=$1::uuid
	`, taskID).Scan(&persistedTitle, &persistedUpdatedAt); err != nil {
		t.Fatalf("read persisted task after stale replay: %v", err)
	}
	if persistedTitle != "Updated task title" || persistedUpdatedAt != updated.UpdatedAt {
		t.Fatalf("stale replay changed task: title=%q updated_at=%q, first response=%+v", persistedTitle, persistedUpdatedAt, updated)
	}
	var eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.task_events
		WHERE task_id=$1::uuid AND event_type='updated' AND actor_user_id=$2::uuid
	`, taskID, actorID).Scan(&eventCount); err != nil {
		t.Fatalf("count task update history: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='operations.task.updated'
		  AND entity_type='task' AND entity_id=$2::uuid AND outcome='success'
	`, actorID, taskID).Scan(&auditCount); err != nil {
		t.Fatalf("count task update audits: %v", err)
	}
	if eventCount != 1 || auditCount != 1 {
		t.Fatalf("stale task replay duplicated history/audit: events=%d audits=%d, want 1 each", eventCount, auditCount)
	}
}
