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

func TestFundRequestCreationAuditFailureRollsBackRequestAndEvent(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "fund_request_audit_atomicity_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create fund-request actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	existingRequestID := createFundRequestReadFixture(t, db, periodID, actorID, suffix, "audit-fixture", "IDR", 1000)

	var revisionID, lineID string
	if err := db.QueryRowContext(ctx, `
		SELECT budget_revision_id::text,budget_line_id::text
		FROM finance.fund_requests WHERE id=$1::uuid AND period_id=$2::uuid
	`, existingRequestID, periodID).Scan(&revisionID, &lineID); err != nil {
		t.Fatalf("resolve approved budget fixture: %v", err)
	}

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Fund request audit atomicity test role') RETURNING id::text
	`, "fund_request_audit_atomicity_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create fund-request role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.fund_request.create'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve fund-request create permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only fund-request permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign fund-request permission: %v", err)
	}

	handler, err := NewHandler(db, fundRequestReadIntegrationSession{userID: actorID},
		authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	_, err = db.ExecContext(ctx, `
		CREATE OR REPLACE FUNCTION public.reject_fund_request_create_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
			RAISE EXCEPTION ''forced Fund Request creation audit failure'';
		END;';
		CREATE TRIGGER reject_fund_request_create_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'finance.fund_request.created')
		EXECUTE FUNCTION public.reject_fund_request_create_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install Fund Request audit failure trigger: %v", err)
	}
	removeTrigger := func() {
		_, _ = db.ExecContext(context.Background(), "DROP TRIGGER IF EXISTS reject_fund_request_create_audit_for_test ON audit.events")
		_, _ = db.ExecContext(context.Background(), "DROP FUNCTION IF EXISTS public.reject_fund_request_create_audit_for_test()")
	}
	defer removeTrigger()

	body := fmt.Sprintf(`{"budget_revision_id":%q,"budget_line_id":%q,"purpose":"Request must roll back when audit fails","category_code":"facility","requested_amount":"500"}`, revisionID, lineID)
	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/operations/periods/"+periodID+"/fund-requests",
		strings.NewReader(body)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-fund-request-read-integration-session"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("Fund Request creation with failed audit status=%d body=%s, want 503", response.Code, response.Body.String())
	}

	var requestCount, eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_requests
		WHERE period_id=$1::uuid AND purpose='Request must roll back when audit fails'
	`, periodID).Scan(&requestCount); err != nil {
		t.Fatalf("count Fund Requests after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_events e
		INNER JOIN finance.fund_requests r ON r.id=e.fund_request_id
		WHERE r.period_id=$1::uuid AND r.purpose='Request must roll back when audit fails'
	`, periodID).Scan(&eventCount); err != nil {
		t.Fatalf("count Fund Request events after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.fund_request.created'
		  AND entity_type='fund_request'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("count Fund Request audit rows after forced failure: %v", err)
	}
	if requestCount != 0 || eventCount != 0 || auditCount != 0 {
		t.Fatalf("Fund Request audit failure escaped transaction: requests/events/audit=%d/%d/%d; want 0/0/0",
			requestCount, eventCount, auditCount)
	}
	var existingCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_requests WHERE id=$1::uuid AND period_id=$2::uuid
	`, existingRequestID, periodID).Scan(&existingCount); err != nil {
		t.Fatalf("verify original budget fixture request remains: %v", err)
	}
	if existingCount != 1 {
		t.Fatalf("pre-existing request count=%d, want 1", existingCount)
	}
}
