package operations

import (
	"context"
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

func TestFinanceReportAuditFailuresRollBackPreparationVersionAndTransition(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID, reviewerID, pembinaID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "finance_report_audit_atomicity_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create report actor: %v", err)
	}
	for _, item := range []struct { username string; target *string }{{"finance_report_audit_reviewer_"+suffix, &reviewerID}, {"finance_report_audit_pembina_"+suffix, &pembinaID}} {
		if err := db.QueryRowContext(ctx, `INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text`, item.username).Scan(item.target); err != nil { t.Fatalf("create report workflow actor: %v", err) }
	}
	periodID := createPeriodLockFixture(t, db, "draft")

	var roleID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Finance report audit atomicity integration role') RETURNING id::text
	`, "finance_report_audit_atomicity_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create report role: %v", err)
	}
	for _, code := range []string{"finance.report.read", "finance.report.prepare", "finance.report.review", "finance.report.approve", "finance.budget.read", "finance.cashbook.read"} {
		var permissionID string
		if err := db.QueryRowContext(ctx, `SELECT id::text FROM access.permissions WHERE permission_code=$1`, code).Scan(&permissionID); err != nil {
			t.Fatalf("resolve %s permission: %v", code, err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`, roleID, permissionID); err != nil {
			t.Fatalf("grant test-only %s permission: %v", code, err)
		}
	}
	for _, userID := range []string{actorID, reviewerID, pembinaID} {
		if _, err := db.ExecContext(ctx, `INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`, userID, roleID, periodID); err != nil { t.Fatalf("assign report permissions: %v", err) }
	}
	base := "/api/v1/operations/periods/" + periodID + "/finance-reports"
	callAs := func(userID, method, path, payload string) *httptest.ResponseRecorder {
		t.Helper()
		handler, err := NewHandler(db, cashbookReadIntegrationSession{userID: userID}, authz.NewService(db), func(next http.Handler) http.Handler { return next })
		if err != nil { t.Fatalf("create operations handler: %v", err) }
		mux := http.NewServeMux(); handler.Register(mux)
		req := httptest.NewRequest(method, path, strings.NewReader(payload)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-cashbook-read-integration-session"})
		res := httptest.NewRecorder(); mux.ServeHTTP(res, req); return res
	}
	installAuditFailure := func(action string) {
		t.Helper()
		_, err := db.ExecContext(ctx, `
			CREATE OR REPLACE FUNCTION public.reject_finance_report_audit_for_test()
			RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
				RAISE EXCEPTION ''forced Finance report audit failure'';
			END;';
			DROP TRIGGER IF EXISTS reject_finance_report_audit_for_test ON audit.events;
			CREATE TRIGGER reject_finance_report_audit_for_test
			BEFORE INSERT ON audit.events
			FOR EACH ROW WHEN (NEW.action = '`+action+`')
			EXECUTE FUNCTION public.reject_finance_report_audit_for_test();
		`)
		if err != nil {
			t.Fatalf("install audit failure for %s: %v", action, err)
		}
	}
	removeAuditFailure := func() {
		t.Helper()
		_, err := db.ExecContext(ctx, `
			DROP TRIGGER IF EXISTS reject_finance_report_audit_for_test ON audit.events;
			DROP FUNCTION IF EXISTS public.reject_finance_report_audit_for_test();
		`)
		if err != nil {
			t.Fatalf("remove Finance report audit failure trigger: %v", err)
		}
	}
	defer func() { _, _ = db.ExecContext(context.Background(), `DROP TRIGGER IF EXISTS reject_finance_report_audit_for_test ON audit.events; DROP FUNCTION IF EXISTS public.reject_finance_report_audit_for_test()`) }()

	// A failed mandatory preparation audit must not leave a report identity,
	// version, generated report event, or audit row behind.
	installAuditFailure("finance.report.prepared")
	preparedFailure := callAs(actorID, http.MethodPost, base, `{"report_key":"audit-atomicity","title":"Audit atomicity","change_reason":"Initial preparation"}`)
	if preparedFailure.Code != http.StatusServiceUnavailable {
		t.Fatalf("prepare with failed audit status=%d body=%s, want 503", preparedFailure.Code, preparedFailure.Body.String())
	}
	removeAuditFailure()
	var reportCount, versionCount, reportEventCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.reports WHERE period_id=$1::uuid`, periodID).Scan(&reportCount); err != nil {
		t.Fatalf("count reports after failed preparation: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.report_versions WHERE period_id=$1::uuid`, periodID).Scan(&versionCount); err != nil {
		t.Fatalf("count versions after failed preparation: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.report_events WHERE period_id=$1::uuid`, periodID).Scan(&reportEventCount); err != nil {
		t.Fatalf("count report events after failed preparation: %v", err)
	}
	if reportCount != 0 || versionCount != 0 || reportEventCount != 0 {
		t.Fatalf("failed preparation left report side effects: reports/versions/events=%d/%d/%d, want 0/0/0", reportCount, versionCount, reportEventCount)
	}

	created := callAs(actorID, http.MethodPost, base, `{"report_key":"audit-atomicity","title":"Audit atomicity","change_reason":"Initial preparation"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create baseline report status=%d body=%s", created.Code, created.Body.String())
	}
	var prepared struct {
		ReportID string `json:"report_id"`
		VersionID string `json:"version_id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &prepared); err != nil {
		t.Fatalf("decode baseline report: %v", err)
	}
	if prepared.ReportID == "" || prepared.VersionID == "" {
		t.Fatalf("baseline report response missing identifiers: %s", created.Body.String())
	}

	// Complete the baseline report workflow with distinct preparer, reviewer, and approver actors.
	if res := callAs(actorID, http.MethodPost, base+"/versions/"+prepared.VersionID+"/submit", `{"reason":"Submit baseline snapshot"}`); res.Code != http.StatusOK { t.Fatalf("submit baseline report status=%d body=%s", res.Code, res.Body.String()) }
	if res := callAs(reviewerID, http.MethodPost, base+"/versions/"+prepared.VersionID+"/review", `{"action":"reviewed","reason":"Chair reviewed baseline snapshot"}`); res.Code != http.StatusOK { t.Fatalf("review baseline report status=%d body=%s", res.Code, res.Body.String()) }
	if res := callAs(pembinaID, http.MethodPost, base+"/versions/"+prepared.VersionID+"/decision", `{"decision":"approve","reason":"Pembina approved baseline snapshot"}`); res.Code != http.StatusOK { t.Fatalf("approve baseline report status=%d body=%s", res.Code, res.Body.String()) }

	// A failed version-creation audit must roll back both the new version and its generated report event.
	installAuditFailure("finance.report.version_created")
	versionFailure := callAs(actorID, http.MethodPost, base+"/"+prepared.ReportID+"/versions", `{"change_reason":"New snapshot version"}`)
	if versionFailure.Code != http.StatusServiceUnavailable { t.Fatalf("create version with failed audit status=%d body=%s, want 503", versionFailure.Code, versionFailure.Body.String()) }
	removeAuditFailure()
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.report_versions WHERE report_id=$1::uuid AND period_id=$2::uuid`, prepared.ReportID, periodID).Scan(&versionCount); err != nil { t.Fatalf("count versions after failed version audit: %v", err) }
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.report_events WHERE report_id=$1::uuid AND period_id=$2::uuid`, prepared.ReportID, periodID).Scan(&reportEventCount); err != nil { t.Fatalf("count report events after failed version audit: %v", err) }
	if versionCount != 1 || reportEventCount != 4 { t.Fatalf("failed version creation escaped transaction: versions/events=%d/%d, want 1/4", versionCount, reportEventCount) }

	// Create a valid correction version, then fail its submit audit and prove the transition/event rollback.
	versionCreated := callAs(actorID, http.MethodPost, base+"/"+prepared.ReportID+"/versions", `{"change_reason":"Retry after audit outage"}`)
	if versionCreated.Code != http.StatusCreated { t.Fatalf("create correction version status=%d body=%s", versionCreated.Code, versionCreated.Body.String()) }
	var correction struct { VersionID string `json:"version_id"` }
	if err := json.Unmarshal(versionCreated.Body.Bytes(), &correction); err != nil || correction.VersionID == "" { t.Fatalf("decode correction version response: id=%q err=%v", correction.VersionID, err) }
	installAuditFailure("finance.report.submitted")
	submitFailure := callAs(actorID, http.MethodPost, base+"/versions/"+correction.VersionID+"/submit", `{"reason":"Submit correction snapshot"}`)
	if submitFailure.Code != http.StatusServiceUnavailable { t.Fatalf("submit with failed audit status=%d body=%s, want 503", submitFailure.Code, submitFailure.Body.String()) }
	removeAuditFailure()
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM finance.report_versions WHERE id=$1::uuid AND period_id=$2::uuid`, correction.VersionID, periodID).Scan(&status); err != nil { t.Fatalf("read report status after failed submit audit: %v", err) }
	if status != "draft" { t.Fatalf("failed submit audit changed report status to %q, want draft", status) }
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.report_events WHERE report_id=$1::uuid AND period_id=$2::uuid`, prepared.ReportID, periodID).Scan(&reportEventCount); err != nil { t.Fatalf("count report events after failed submit audit: %v", err) }
	if reportEventCount != 5 { t.Fatalf("failed submit audit left report events=%d, want four baseline events and one correction version_created", reportEventCount) }
}
