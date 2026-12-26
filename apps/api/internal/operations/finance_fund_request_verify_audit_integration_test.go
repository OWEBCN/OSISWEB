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

func TestFundRequestVerificationAuditFailureRollsBackVerificationAndEvent(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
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
	ownerID := createUser("fund_request_verify_owner")
	reviewerID := createUser("fund_request_verify_reviewer")
	deciderID := createUser("fund_request_verify_decider")
	verifierID := createUser("fund_request_verify_verifier")
	periodID := createPeriodLockFixture(t, db, "draft")
	requestID := createFundRequestReadFixture(t, db, periodID, ownerID, suffix, "verify-audit", "IDR", 1000)

	var roleID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Fund Request verification audit test role') RETURNING id::text
	`, "fund_request_verify_audit_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create role: %v", err)
	}
	for _, permissionCode := range []string{
		"finance.fund_request.create",
		"finance.fund_request.review",
		"finance.fund_request.decide",
		"finance.fund_request.verify",
	} {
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
	for _, userID := range []string{ownerID, reviewerID, deciderID, verifierID} {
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
	call := func(mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-fund-request-read-integration-session"})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}
	base := "/api/v1/operations/periods/" + periodID + "/fund-requests/" + requestID
	ownerMux, reviewerMux, deciderMux, verifierMux := newMux(ownerID), newMux(reviewerID), newMux(deciderID), newMux(verifierID)
	if response := call(ownerMux, http.MethodPost, base+"/submit", ""); response.Code != http.StatusOK {
		t.Fatalf("submit fixture status=%d body=%s, want 200", response.Code, response.Body.String())
	}
	if response := call(reviewerMux, http.MethodPost, base+"/review", `{"action":"review","reason":"Distinct reviewer completed review"}`); response.Code != http.StatusOK {
		t.Fatalf("review fixture status=%d body=%s, want 200", response.Code, response.Body.String())
	}
	if response := call(deciderMux, http.MethodPost, base+"/decision", `{"decision":"approve","reason":"Distinct Pembina-style final approval fixture"}`); response.Code != http.StatusOK {
		t.Fatalf("approve fixture status=%d body=%s, want 200", response.Code, response.Body.String())
	}

	_, err := db.ExecContext(ctx, `
		CREATE OR REPLACE FUNCTION public.reject_fund_request_verify_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
			RAISE EXCEPTION ''forced Fund Request verification audit failure'';
		END;';
		CREATE TRIGGER reject_fund_request_verify_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'finance.fund_request.verified')
		EXECUTE FUNCTION public.reject_fund_request_verify_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install Fund Request verification audit failure trigger: %v", err)
	}
	removeTrigger := func() {
		_, _ = db.ExecContext(context.Background(), "DROP TRIGGER IF EXISTS reject_fund_request_verify_audit_for_test ON audit.events")
		_, _ = db.ExecContext(context.Background(), "DROP FUNCTION IF EXISTS public.reject_fund_request_verify_audit_for_test()")
	}
	defer removeTrigger()

	verification := call(verifierMux, http.MethodPost, base+"/verify", "")
	if verification.Code != http.StatusServiceUnavailable {
		t.Fatalf("Fund Request verification with failed audit status=%d body=%s, want 503", verification.Code, verification.Body.String())
	}
	var status string
	if err := db.QueryRowContext(ctx, `
		SELECT status FROM finance.fund_requests WHERE id=$1::uuid AND period_id=$2::uuid
	`, requestID, periodID).Scan(&status); err != nil {
		t.Fatalf("read Fund Request status after verification audit failure: %v", err)
	}
	if status != "approved" {
		t.Fatalf("Fund Request status after failed verification=%q, want approved", status)
	}
	var verifiedEvents, auditEvents int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_events
		WHERE fund_request_id=$1::uuid AND event_type='verified'
	`, requestID).Scan(&verifiedEvents); err != nil {
		t.Fatalf("count verification events after audit failure: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.fund_request.verified'
		  AND entity_id=$2::uuid
	`, verifierID, requestID).Scan(&auditEvents); err != nil {
		t.Fatalf("count verification audit after forced failure: %v", err)
	}
	if verifiedEvents != 0 || auditEvents != 0 {
		t.Fatalf("failed verification left event/audit=%d/%d; want 0/0", verifiedEvents, auditEvents)
	}
	var submitEvents, reviewEvents, approvalEvents int
	for query, destination := range map[string]*int{
		`SELECT COUNT(*) FROM finance.fund_request_events WHERE fund_request_id=$1::uuid AND event_type='submitted'`: &submitEvents,
		`SELECT COUNT(*) FROM finance.fund_request_events WHERE fund_request_id=$1::uuid AND event_type='reviewed'`: &reviewEvents,
		`SELECT COUNT(*) FROM finance.fund_request_events WHERE fund_request_id=$1::uuid AND event_type='approved'`: &approvalEvents,
	} {
		if err := db.QueryRowContext(ctx, query, requestID).Scan(destination); err != nil {
			t.Fatalf("verify prior workflow event: %v", err)
		}
	}
	if submitEvents != 1 || reviewEvents != 1 || approvalEvents != 1 {
		t.Fatalf("prior workflow events submit/review/approval=%d/%d/%d; want 1/1/1",
			submitEvents, reviewEvents, approvalEvents)
	}
}
