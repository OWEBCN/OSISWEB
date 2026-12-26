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

func TestFundRequestCancellationAuditFailureRollsBackStatusAndEvent(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "fund_request_cancel_audit_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create Fund Request owner: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	requestID := createFundRequestReadFixture(t, db, periodID, actorID, suffix, "cancel-audit", "IDR", 1000)

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Fund Request cancel audit test role') RETURNING id::text
	`, "fund_request_cancel_audit_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create cancel role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.fund_request.create'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve Fund Request create permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only cancel permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign cancel permission: %v", err)
	}

	handler, err := NewHandler(db, fundRequestReadIntegrationSession{userID: actorID},
		authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	_, err = db.ExecContext(ctx, `
		CREATE OR REPLACE FUNCTION public.reject_fund_request_cancel_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
			RAISE EXCEPTION ''forced Fund Request cancellation audit failure'';
		END;';
		CREATE TRIGGER reject_fund_request_cancel_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'finance.fund_request.cancelled')
		EXECUTE FUNCTION public.reject_fund_request_cancel_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install Fund Request cancellation audit failure trigger: %v", err)
	}
	removeTrigger := func() {
		_, _ = db.ExecContext(context.Background(), "DROP TRIGGER IF EXISTS reject_fund_request_cancel_audit_for_test ON audit.events")
		_, _ = db.ExecContext(context.Background(), "DROP FUNCTION IF EXISTS public.reject_fund_request_cancel_audit_for_test()")
	}
	defer removeTrigger()

	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/operations/periods/"+periodID+"/fund-requests/"+requestID+"/cancel",
		strings.NewReader(`{"reason":"Cancellation audit atomicity regression"}`)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-fund-request-read-integration-session"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("Fund Request cancel with failed audit status=%d body=%s, want 503", response.Code, response.Body.String())
	}

	var status string
	if err := db.QueryRowContext(ctx, `
		SELECT status FROM finance.fund_requests WHERE id=$1::uuid AND period_id=$2::uuid
	`, requestID, periodID).Scan(&status); err != nil {
		t.Fatalf("read Fund Request status after cancellation audit failure: %v", err)
	}
	if status != "draft" {
		t.Fatalf("Fund Request status after failed cancellation=%q, want draft", status)
	}
	var cancelledEvents, auditEvents int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_events
		WHERE fund_request_id=$1::uuid AND event_type='cancelled'
	`, requestID).Scan(&cancelledEvents); err != nil {
		t.Fatalf("count cancellation events after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.fund_request.cancelled'
		  AND entity_id=$2::uuid
	`, actorID, requestID).Scan(&auditEvents); err != nil {
		t.Fatalf("count cancellation audit after forced failure: %v", err)
	}
	if cancelledEvents != 0 || auditEvents != 0 {
		t.Fatalf("failed cancellation left event/audit=%d/%d; want 0/0", cancelledEvents, auditEvents)
	}
	var createdEvents int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_events
		WHERE fund_request_id=$1::uuid AND event_type='created'
	`, requestID).Scan(&createdEvents); err != nil {
		t.Fatalf("verify original create event: %v", err)
	}
	if createdEvents != 1 {
		t.Fatalf("original create event count=%d, want 1", createdEvents)
	}
}
