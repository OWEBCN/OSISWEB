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

type rundownConcurrencyIntegrationSession struct{ userID string }

func (s rundownConcurrencyIntegrationSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "rundown-concurrency-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestActivityRundownUpdateRejectsStaleTimestampWithoutDuplicateHistoryOrAudit(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "rundown_concurrency_actor_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create rundown concurrency actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	projectID := createProjectPeriodLockFixture(t, db, periodID)
	if _, err := db.ExecContext(ctx, `
		UPDATE operations.prokers
		SET workflow_status='approved',status='planned',updated_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, projectID); err != nil {
		t.Fatalf("prepare approved rundown test Proker: %v", err)
	}

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Activity rundown concurrency integration role')
		RETURNING id::text
	`, "rundown_concurrency_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create activity role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='activity.manage'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve activity.manage permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only activity.manage: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign activity.manage to exact test period: %v", err)
	}

	var activityID, rundownID, oldUpdatedAt string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.activities(proker_id,period_id,title,concept,created_by)
		VALUES($1::uuid,$2::uuid,'Rundown concurrency activity','',$3::uuid)
		RETURNING id::text
	`, projectID, periodID, actorID).Scan(&activityID); err != nil {
		t.Fatalf("create activity fixture: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.activity_rundown_items(
			activity_id,title,description,location,sort_order,created_by
		) VALUES($1::uuid,'Original rundown item','Original description','Room A',1,$2::uuid)
		RETURNING id::text,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`, activityID, actorID).Scan(&rundownID, &oldUpdatedAt); err != nil {
		t.Fatalf("create rundown fixture: %v", err)
	}

	handler, err := NewHandler(
		db,
		rundownConcurrencyIntegrationSession{userID: actorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	path := "/api/v1/operations/prokers/" + projectID + "/activities/" + activityID + "/rundown/" + rundownID
	body := `{"title":"Updated rundown item","description":"Updated description","starts_at":null,"ends_at":null,"location":"Room B","sort_order":2,"expected_updated_at":"` + oldUpdatedAt + `"}`
	call := func() *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{
			Name: session.CookieName, Value: "rundown-concurrency-integration-session",
		})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	first := call()
	if first.Code != http.StatusOK {
		t.Fatalf("first rundown update status=%d body=%s, want 200", first.Code, first.Body.String())
	}
	if got := first.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("rundown update Cache-Control=%q, want no-store", got)
	}
	var updated struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		UpdatedAt string `json:"updated_at"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode first rundown update: %v", err)
	}
	if updated.ID != rundownID || updated.Title != "Updated rundown item" ||
		updated.UpdatedAt == "" || updated.UpdatedAt == oldUpdatedAt {
		t.Fatalf("first rundown update response did not advance revision: %+v old=%s", updated, oldUpdatedAt)
	}

	stale := call()
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale rundown update status=%d body=%s, want 409", stale.Code, stale.Body.String())
	}

	var persistedTitle, persistedLocation, persistedUpdatedAt string
	if err := db.QueryRowContext(ctx, `
		SELECT title,location,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.activity_rundown_items WHERE id=$1::uuid
	`, rundownID).Scan(&persistedTitle, &persistedLocation, &persistedUpdatedAt); err != nil {
		t.Fatalf("read rundown after stale replay: %v", err)
	}
	if persistedTitle != "Updated rundown item" || persistedLocation != "Room B" ||
		persistedUpdatedAt != updated.UpdatedAt {
		t.Fatalf("stale replay changed rundown: title=%q location=%q updated_at=%q, first response=%+v",
			persistedTitle, persistedLocation, persistedUpdatedAt, updated)
	}
	var eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.activity_events
		WHERE activity_id=$1::uuid AND event_type='rundown_updated' AND actor_user_id=$2::uuid
	`, activityID, actorID).Scan(&eventCount); err != nil {
		t.Fatalf("count rundown update history: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='operations.activity.rundown_updated'
		  AND entity_type='activity_rundown' AND entity_id=$2::uuid AND outcome='success'
	`, actorID, rundownID).Scan(&auditCount); err != nil {
		t.Fatalf("count rundown update audits: %v", err)
	}
	if eventCount != 1 || auditCount != 1 {
		t.Fatalf("stale rundown replay duplicated history/audit: events=%d audits=%d, want 1 each", eventCount, auditCount)
	}
}
