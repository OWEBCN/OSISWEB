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

func TestFundRequestReviewAuditFailureRollsBackReviewAndEvent(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var id string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
		`, prefix+"_"+suffix).Scan(&id); err != nil {
			t.Fatalf("create %s: %v", prefix, err)
		}
		return id
	}
	ownerID := createUser("fund_request_review_owner")
	reviewerID := createUser("fund_request_review_reviewer")
	periodID := createPeriodLockFixture(t, db, "draft")
	requestID := createFundRequestReadFixture(t, db, periodID, ownerID, suffix, "review-audit", "IDR", 1000)

	var roleID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Fund Request review audit test role') RETURNING id::text
	`, "fund_request_review_audit_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create role: %v", err)
	}
	for _, permissionCode := range []string{"finance.fund_request.create", "finance.fund_request.review"} {
		var permissionID string
		if err := db.QueryRowContext(ctx, `
			SELECT id::text FROM access.permissions WHERE permission_code=$1
		`, permissionCode).Scan(&permissionID); err != nil {
			t.Fatalf("resolve %s: %v", permissionCode, err)
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
		`, roleID, permissionID); err != nil {
			t.Fatalf("grant %s: %v", permissionCode, err)
		}
	}
	for _, userID := range []string{ownerID, reviewerID} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, userID, roleID, periodID); err != nil {
			t.Fatalf("assign scoped Fund Request permission: %v", err)
		}
	}

	newMux := func(userID string) *http.ServeMux {
		t.Helper()
		handler, err := NewHandler(db, fundRequestReadIntegrationSession{userID: userID},
			authz.NewService(db), func(next http.Handler) http.Handler { return next })
		if err != nil {
			t.Fatalf("create operations handler: %v", err)
		}
		mux := http.NewServeMux()
		handler.Register(mux)
		return mux
	}
	ownerMux := newMux(ownerID)
	reviewerMux := newMux(reviewerID)
	submitRequest := httptest.NewRequest(http.MethodPost,
		"/api/v1/operations/periods/"+periodID+"/fund-requests/"+requestID+"/submit", nil)
	submitRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-fund-request-read-integration-session"})
	submitResponse := httptest.NewRecorder()
	ownerMux.ServeHTTP(submitResponse, submitRequest)
	if submitResponse.Code != http.StatusOK {
		t.Fatalf("submit fixture status=%d body=%s, want 200", submitResponse.Code, submitResponse.Body.String())
	}

	_, err := db.ExecContext(ctx, `
		CREATE OR REPLACE FUNCTION public.reject_fund_request_review_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
			RAISE EXCEPTION ''forced Fund Request review audit failure'';
		END;';
		CREATE TRIGGER reject_fund_request_review_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'finance.fund_request.reviewed')
		EXECUTE FUNCTION public.reject_fund_request_review_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install Fund Request review audit failure trigger: %v", err)
	}
	removeTrigger := func() {
		_, _ = db.ExecContext(context.Background(), "DROP TRIGGER IF EXISTS reject_fund_request_review_audit_for_test ON audit.events")
		_, _ = db.ExecContext(context.Background(), "DROP FUNCTION IF EXISTS public.reject_fund_request_review_audit_for_test()")
	}
	defer removeTrigger()

	reviewRequest := httptest.NewRequest(http.MethodPost,
		"/api/v1/operations/periods/"+periodID+"/fund-requests/"+requestID+"/review",
		strings.NewReader(`{"action":"review","reason":"Review audit atomicity regression"}`))
	reviewRequest.Header.Set("Content-Type", "application/json")
	reviewRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-fund-request-read-integration-session"})
	reviewResponse := httptest.NewRecorder()
	reviewerMux.ServeHTTP(reviewResponse, reviewRequest)
	if reviewResponse.Code != http.StatusServiceUnavailable {
		t.Fatalf("Fund Request review with failed audit status=%d body=%s, want 503", reviewResponse.Code, reviewResponse.Body.String())
	}

	var status string
	if err := db.QueryRowContext(ctx, `
		SELECT status FROM finance.fund_requests WHERE id=$1::uuid AND period_id=$2::uuid
	`, requestID, periodID).Scan(&status); err != nil {
		t.Fatalf("read Fund Request status after review audit failure: %v", err)
	}
	if status != "submitted" {
		t.Fatalf("Fund Request status after failed review=%q, want submitted", status)
	}
	var reviewedEvents, auditEvents int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_events
		WHERE fund_request_id=$1::uuid AND event_type='reviewed'
	`, requestID).Scan(&reviewedEvents); err != nil {
		t.Fatalf("count review events after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.fund_request.reviewed'
		  AND entity_id=$2::uuid
	`, reviewerID, requestID).Scan(&auditEvents); err != nil {
		t.Fatalf("count review audit after forced failure: %v", err)
	}
	if reviewedEvents != 0 || auditEvents != 0 {
		t.Fatalf("failed review left event/audit=%d/%d; want 0/0", reviewedEvents, auditEvents)
	}
	var submittedEvents int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_events
		WHERE fund_request_id=$1::uuid AND event_type='submitted'
	`, requestID).Scan(&submittedEvents); err != nil {
		t.Fatalf("verify committed submit event: %v", err)
	}
	if submittedEvents != 1 {
		t.Fatalf("committed submit event count=%d, want 1", submittedEvents)
	}
}
