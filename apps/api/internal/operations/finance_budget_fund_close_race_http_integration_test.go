package operations

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/evidencescan"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func waitForPeriodCloseToWinHTTPMutation(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	periodID string,
	mutate func(*httptest.ResponseRecorder),
) *httptest.ResponseRecorder {
	t.Helper()

	closer, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin period close transaction: %v", err)
	}
	defer func() { _ = closer.Rollback() }()

	var status string
	if err := closer.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status); err != nil {
		t.Fatalf("lock period before archival: %v", err)
	}
	if status != "draft" {
		t.Fatalf("period status=%q, want draft fixture", status)
	}

	response := make(chan *httptest.ResponseRecorder, 1)
	go func() { recorder := httptest.NewRecorder(); mutate(recorder); response <- recorder }()

	deadline := time.Now().Add(3 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var isWaiting bool
		if err := db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE pid <> pg_backend_pid()
				  AND datname = current_database()
				  AND wait_event_type = 'Lock'
				  AND query ILIKE '%organization.periods%'
				  AND query ILIKE '%FOR UPDATE%'
			)
		`).Scan(&isWaiting); err != nil {
			t.Fatalf("inspect period-lock wait: %v", err)
		}
		if isWaiting {
			waiting = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("HTTP mutation did not wait for the authoritative period row lock")
	}

	if err := archivePeriodFixtureTx(ctx, closer, periodID); err != nil {
		t.Fatalf("archive period while holding close-race lock: %v", err)
	}
	if err := closer.Commit(); err != nil {
		t.Fatalf("commit period close: %v", err)
	}

	select {
	case result := <-response:
		return result
	case <-time.After(3 * time.Second):
		t.Fatal("HTTP mutation did not resume after period closure")
		return nil
	}
}


func TestBudgetPlanHTTPCreateWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(6)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID, roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "budget_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create budget close-race actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Budget close-race integration role')
		RETURNING id::text
	`, "budget_close_race_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create budget close-race role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.budget.manage'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve finance.budget.manage: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only budget manage permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign test-only budget manage permission: %v", err)
	}

	handler, err := NewHandler(
		db,
		budgetReadIntegrationSession{userID: actorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create budget handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	planKey := "must-not-create-after-close-" + suffix
	body := `{"scope_type":"organization","plan_key":"` + planKey + `","title":"Must not create after close","description":"close-wins test","currency_code":"IDR"}`
	result := waitForPeriodCloseToWinHTTPMutation(t, ctx, db, periodID, func(recorder *httptest.ResponseRecorder) {
		request := httptest.NewRequest(http.MethodPost,
			"/api/v1/operations/periods/"+periodID+"/budgets",
			strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-budget-read-integration-session"})
		mux.ServeHTTP(recorder, request)
	})
	if result.Code != http.StatusConflict {
		t.Fatalf("budget create after close status=%d body=%s, want 409", result.Code, result.Body.String())
	}

	var plans, revisions, events, audits int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.budget_plans WHERE period_id=$1::uuid AND plan_key=$2`, periodID, planKey).Scan(&plans); err != nil {
		t.Fatalf("count budget plans after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.budget_revisions WHERE period_id=$1::uuid AND budget_plan_id IN (SELECT id FROM finance.budget_plans WHERE plan_key=$2)`, periodID, planKey).Scan(&revisions); err != nil {
		t.Fatalf("count budget revisions after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.budget_events WHERE period_id=$1::uuid AND event_type='created' AND actor_user_id=$2::uuid`, periodID, actorID).Scan(&events); err != nil {
		t.Fatalf("count budget events after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='finance.budget.created'`, actorID).Scan(&audits); err != nil {
		t.Fatalf("count budget audit events after close race: %v", err)
	}
	if plans != 0 || revisions != 0 || events != 0 || audits != 0 {
		t.Fatalf("budget close lost to writer: plans/revisions/events/audits=%d/%d/%d/%d, want all zero", plans, revisions, events, audits)
	}
}

func TestFundRequestHTTPCreateWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(6)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID, roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "fund_request_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create Fund Request close-race actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")

	var planID, revisionID, lineID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,created_by)
		VALUES($1::uuid,'organization',$2,'Fund Request close-race budget',$3::uuid)
		RETURNING id::text
	`, periodID, "fund_request_close_race_"+suffix, actorID).Scan(&planID); err != nil {
		t.Fatalf("create approved budget plan fixture: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by)
		VALUES($1::uuid,$2::uuid,1,'IDR',$3::uuid)
		RETURNING id::text
	`, planID, periodID, actorID).Scan(&revisionID); err != nil {
		t.Fatalf("create approved budget revision fixture: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_lines(budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount)
		VALUES($1::uuid,$2::uuid,$3::uuid,'close-race-line','facility','Close-race test line',250000)
		RETURNING id::text
	`, revisionID, planID, periodID).Scan(&lineID); err != nil {
		t.Fatalf("create approved budget line fixture: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, actorID); err != nil {
		t.Fatalf("submit approved budget fixture: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, actorID); err != nil {
		t.Fatalf("review approved budget fixture: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, actorID); err != nil {
		t.Fatalf("approve budget fixture: %v", err)
	}

	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Fund Request close-race integration role')
		RETURNING id::text
	`, "fund_request_close_race_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create Fund Request close-race role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.fund_request.create'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve finance.fund_request.create: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only Fund Request create permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign test-only Fund Request create permission: %v", err)
	}

	handler, err := NewHandler(
		db,
		fundRequestReadIntegrationSession{userID: actorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create Fund Request handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	purpose := "Must not create after close " + suffix
	body := `{"budget_revision_id":"` + revisionID + `","budget_line_id":"` + lineID + `","purpose":"` + purpose + `","category_code":"facility","requested_amount":"2500"}`
	result := waitForPeriodCloseToWinHTTPMutation(t, ctx, db, periodID, func(recorder *httptest.ResponseRecorder) {
		request := httptest.NewRequest(http.MethodPost,
			"/api/v1/operations/periods/"+periodID+"/fund-requests",
			strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-fund-request-read-integration-session"})
		mux.ServeHTTP(recorder, request)
	})
	if result.Code != http.StatusConflict {
		t.Fatalf("Fund Request create after close status=%d body=%s, want 409", result.Code, result.Body.String())
	}

	var requests, events, audits int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.fund_requests WHERE period_id=$1::uuid AND purpose=$2`, periodID, purpose).Scan(&requests); err != nil {
		t.Fatalf("count Fund Requests after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.fund_request_events WHERE period_id=$1::uuid AND actor_user_id=$2::uuid AND event_type='created'`, periodID, actorID).Scan(&events); err != nil {
		t.Fatalf("count Fund Request events after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='finance.fund_request.created'`, actorID).Scan(&audits); err != nil {
		t.Fatalf("count Fund Request audit events after close race: %v", err)
	}
	if requests != 0 || events != 0 || audits != 0 {
		t.Fatalf("period close lost to Fund Request writer: requests/events/audits=%d/%d/%d, want all zero", requests, events, audits)
	}
}


func TestCashbookAdjustmentHTTPPostWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(6)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID, roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "cashbook_adjust_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create Cashbook adjustment close-race actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Cashbook adjustment close-race integration role')
		RETURNING id::text
	`, "cashbook_adjust_close_race_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create Cashbook adjustment close-race role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.cashbook.adjust'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve finance.cashbook.adjust: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only Cashbook adjust permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign test-only Cashbook adjust permission: %v", err)
	}

	handler, err := NewHandler(
		db,
		cashbookReadIntegrationSession{userID: actorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create Cashbook adjustment handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	idempotencyKey := "cashbook-adjust-close-race-" + suffix
	body := `{"amount":"2500","direction":"out","currency_code":"IDR","account_code":"cash-main","category_code":"facility","description":"Must not adjust after close","reason":"close-wins integration test","occurred_at":"` + time.Now().UTC().Format(time.RFC3339Nano) + `","idempotency_key":"` + idempotencyKey + `"}`
	result := waitForPeriodCloseToWinHTTPMutation(t, ctx, db, periodID, func(recorder *httptest.ResponseRecorder) {
		request := httptest.NewRequest(http.MethodPost,
			"/api/v1/operations/periods/"+periodID+"/cashbook/adjustments",
			strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-cashbook-read-integration-session"})
		mux.ServeHTTP(recorder, request)
	})
	if result.Code != http.StatusConflict {
		t.Fatalf("Cashbook adjustment after close status=%d body=%s, want 409", result.Code, result.Body.String())
	}

	var transactions, events, audits int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid AND idempotency_key=$2
	`, periodID, idempotencyKey).Scan(&transactions); err != nil {
		t.Fatalf("count Cashbook adjustments after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events e
		JOIN finance.cashbook_transactions t ON t.id=e.transaction_id AND t.period_id=e.period_id
		WHERE e.period_id=$1::uuid AND t.idempotency_key=$2
	`, periodID, idempotencyKey).Scan(&events); err != nil {
		t.Fatalf("count Cashbook adjustment events after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.cashbook.adjusted'
	`, actorID).Scan(&audits); err != nil {
		t.Fatalf("count Cashbook adjustment audit events after close race: %v", err)
	}
	if transactions != 0 || events != 0 || audits != 0 {
		t.Fatalf("period close lost to Cashbook adjustment: transactions/events/audits=%d/%d/%d, want all zero", transactions, events, audits)
	}
}


func TestFinanceReportHTTPPrepareWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(6)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID, roleID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "finance_report_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create Finance report close-race actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Finance report close-race integration role')
		RETURNING id::text
	`, "finance_report_close_race_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create Finance report close-race role: %v", err)
	}
	for _, permissionCode := range []string{
		"finance.report.read",
		"finance.report.prepare",
		"finance.budget.read",
		"finance.cashbook.read",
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
			t.Fatalf("grant test-only %s: %v", permissionCode, err)
		}
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign test-only Finance report permissions: %v", err)
	}

	handler, err := NewHandler(
		db,
		cashbookReadIntegrationSession{userID: actorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create Finance report handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	reportKey := "must-not-prepare-after-close-" + suffix
	body := `{"report_key":"` + reportKey + `","title":"Must not prepare after close","change_reason":"close-wins integration test"}`
	result := waitForPeriodCloseToWinHTTPMutation(t, ctx, db, periodID, func(recorder *httptest.ResponseRecorder) {
		request := httptest.NewRequest(http.MethodPost,
			"/api/v1/operations/periods/"+periodID+"/finance-reports",
			strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-cashbook-read-integration-session"})
		mux.ServeHTTP(recorder, request)
	})
	if result.Code != http.StatusConflict {
		t.Fatalf("Finance report prepare after close status=%d body=%s, want 409", result.Code, result.Body.String())
	}

	var reports, versions, events, audits int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.reports WHERE period_id=$1::uuid AND report_key=$2`, periodID, reportKey).Scan(&reports); err != nil {
		t.Fatalf("count Finance reports after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.report_versions WHERE period_id=$1::uuid AND report_id IN (SELECT id FROM finance.reports WHERE report_key=$2)`, periodID, reportKey).Scan(&versions); err != nil {
		t.Fatalf("count Finance report versions after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.report_events WHERE period_id=$1::uuid AND report_id IN (SELECT id FROM finance.reports WHERE report_key=$2)`, periodID, reportKey).Scan(&events); err != nil {
		t.Fatalf("count Finance report events after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='finance.report.prepared'`, actorID).Scan(&audits); err != nil {
		t.Fatalf("count Finance report audit events after close race: %v", err)
	}
	if reports != 0 || versions != 0 || events != 0 || audits != 0 {
		t.Fatalf("period close lost to Finance report writer: reports/versions/events/audits=%d/%d/%d/%d, want all zero", reports, versions, events, audits)
	}
}


func TestFundRequestDisbursementHTTPWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(8)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var userID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active')
			RETURNING id::text
		`, prefix+"_"+suffix).Scan(&userID); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return userID
	}
	creatorID := createUser("fund_disbursement_close_creator")
	submitterID := createUser("fund_disbursement_close_submitter")
	reviewerID := createUser("fund_disbursement_close_reviewer")
	pembinaID := createUser("fund_disbursement_close_pembina")
	verifierID := createUser("fund_disbursement_close_verifier")
	disburserID := createUser("fund_disbursement_close_treasurer")
	periodID := createPeriodLockFixture(t, db, "draft")
	requestID := createFundRequestReadFixture(t, db, periodID, creatorID, suffix, "close-race", "IDR", 2500)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin Fund Request close-race workflow fixture: %v", err)
	}
	var evidenceID, evidenceVersionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by)
		VALUES($1::uuid,$2::uuid,'Payment receipt',$3::uuid)
		RETURNING id::text
	`, requestID, periodID, creatorID).Scan(&evidenceID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("create Fund Request evidence metadata: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence_versions(
			evidence_id,fund_request_id,period_id,version_number,storage_object_id,
			original_file_name,media_type,byte_size,checksum_sha256,uploaded_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,1,gen_random_uuid(),'receipt.pdf',
			'application/pdf',1234,repeat('b',64),$4::uuid)
		RETURNING id::text
	`, evidenceID, requestID, periodID, creatorID).Scan(&evidenceVersionID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("create clean evidence version fixture: %v", err)
	}
	if err := evidencescan.RecordTerminalResult(ctx, tx, evidenceVersionID, evidencescan.VerdictClean); err != nil {
		_ = tx.Rollback()
		t.Fatalf("record clean evidence scan: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_requests
		SET evidence_status='provided',status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, requestID, submitterID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("submit evidenced Fund Request: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_requests SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, requestID, reviewerID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("record Fund Request review: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_requests
		SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, requestID, pembinaID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("approve Fund Request: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_requests
		SET status='verified',verified_by=$2::uuid,verified_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, requestID, verifierID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("verify Fund Request: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit verified Fund Request fixture: %v", err)
	}

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Fund Request disbursement close-race role')
		RETURNING id::text
	`, "fund_disbursement_close_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create Fund Request disbursement role: %v", err)
	}
	for _, permissionCode := range []string{"finance.fund_request.disburse", "finance.cashbook.read"} {
		if err := db.QueryRowContext(ctx, `
			SELECT id::text FROM access.permissions WHERE permission_code=$1
		`, permissionCode).Scan(&permissionID); err != nil {
			t.Fatalf("resolve %s: %v", permissionCode, err)
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
		`, roleID, permissionID); err != nil {
			t.Fatalf("grant test-only %s: %v", permissionCode, err)
		}
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, disburserID, roleID, periodID); err != nil {
		t.Fatalf("assign test-only Fund Request disbursement permission: %v", err)
	}

	handler, err := NewHandler(
		db,
		fundRequestReadIntegrationSession{userID: disburserID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create Fund Request disbursement handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	result := waitForPeriodCloseToWinHTTPMutation(t, ctx, db, periodID, func(recorder *httptest.ResponseRecorder) {
		request := httptest.NewRequest(http.MethodPost,
			"/api/v1/operations/periods/"+periodID+"/fund-requests/"+requestID+"/disburse",
			strings.NewReader(`{"reference":"CLOSE-RACE-001","account_code":"cash-main"}`)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-fund-request-read-integration-session"})
		mux.ServeHTTP(recorder, request)
	})
	if result.Code != http.StatusConflict {
		t.Fatalf("Fund Request disbursement after close status=%d body=%s, want 409", result.Code, result.Body.String())
	}

	var requestStatus string
	if err := db.QueryRowContext(ctx, `
		SELECT status FROM finance.fund_requests WHERE id=$1::uuid AND period_id=$2::uuid
	`, requestID, periodID).Scan(&requestStatus); err != nil {
		t.Fatalf("read Fund Request after close race: %v", err)
	}
	var ledgerRows, cashbookEvents, disbursementEvents, audits int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE source_fund_request_id=$1::uuid AND period_id=$2::uuid
	`, requestID, periodID).Scan(&ledgerRows); err != nil {
		t.Fatalf("count disbursement ledger rows after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events e
		JOIN finance.cashbook_transactions c ON c.id=e.transaction_id AND c.period_id=e.period_id
		WHERE c.source_fund_request_id=$1::uuid AND c.period_id=$2::uuid
	`, requestID, periodID).Scan(&cashbookEvents); err != nil {
		t.Fatalf("count Cashbook events after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_events
		WHERE fund_request_id=$1::uuid AND period_id=$2::uuid AND event_type='disbursed'
	`, requestID, periodID).Scan(&disbursementEvents); err != nil {
		t.Fatalf("count Fund Request disbursement events after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.fund_request.disbursed'
	`, disburserID).Scan(&audits); err != nil {
		t.Fatalf("count Fund Request disbursement audit events after close race: %v", err)
	}
	if requestStatus != "verified" || ledgerRows != 0 || cashbookEvents != 0 || disbursementEvents != 0 || audits != 0 {
		t.Fatalf("period close lost to disbursement: status/ledger/cashbook-events/request-events/audits=%s/%d/%d/%d/%d, want verified and all zero", requestStatus, ledgerRows, cashbookEvents, disbursementEvents, audits)
	}
}


func TestBudgetLineMutationHTTPWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	cases := []struct {
		name, method, lineKey, body, eventType, auditAction string
	}{
		{
			name: "create", method: http.MethodPost, lineKey: "must-not-create-after-close",
			body: `{"line_key":"must-not-create-after-close","category_code":"facility","description":"Must not create after close","planned_amount":"500","sort_order":2}`,
			eventType: "line_added", auditAction: "finance.budget.line_created",
		},
		{
			name: "update", method: http.MethodPut, lineKey: "line-a",
			body: `{"line_key":"must-not-update-after-close","category_code":"facility","description":"Must not update after close","planned_amount":"500","sort_order":2}`,
			eventType: "line_updated", auditAction: "finance.budget.line_updated",
		},
		{
			name: "delete", method: http.MethodDelete, lineKey: "line-a",
			eventType: "line_removed", auditAction: "finance.budget.line_removed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openPeriodLockIntegrationDB(t)
			db.SetMaxOpenConns(6)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()

			suffix := fmt.Sprintf("%d", time.Now().UnixNano())
			var actorID, roleID, permissionID string
			if err := db.QueryRowContext(ctx, `
				INSERT INTO identity.users(username,password_hash,status)
				VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
			`, "budget_line_close_race_"+tc.name+"_"+suffix).Scan(&actorID); err != nil {
				t.Fatalf("create Budget line close-race actor: %v", err)
			}
			periodID := createPeriodLockFixture(t, db, "draft")
			_, revisionID, lineID := createBudgetReadFixture(t, db, periodID, actorID, suffix, "line-"+tc.name)

			if err := db.QueryRowContext(ctx, `
				INSERT INTO access.roles(role_code,name)
				VALUES($1,'Budget line close-race integration role') RETURNING id::text
			`, "budget_line_close_race_"+tc.name+"_"+suffix).Scan(&roleID); err != nil {
				t.Fatalf("create Budget line close-race role: %v", err)
			}
			if err := db.QueryRowContext(ctx, `
				SELECT id::text FROM access.permissions WHERE permission_code='finance.budget.manage'
			`).Scan(&permissionID); err != nil {
				t.Fatalf("resolve finance.budget.manage: %v", err)
			}
			if _, err := db.ExecContext(ctx, `
				INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
			`, roleID, permissionID); err != nil {
				t.Fatalf("grant test-only Budget line permission: %v", err)
			}
			if _, err := db.ExecContext(ctx, `
				INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
				VALUES($1::uuid,$2::uuid,'period',$3::uuid)
			`, actorID, roleID, periodID); err != nil {
				t.Fatalf("assign test-only Budget line permission: %v", err)
			}

			handler, err := NewHandler(db, budgetReadIntegrationSession{userID: actorID},
				authz.NewService(db), func(next http.Handler) http.Handler { return next })
			if err != nil {
				t.Fatalf("create Budget line handler: %v", err)
			}
			mux := http.NewServeMux()
			handler.Register(mux)

			requestPath := "/api/v1/operations/periods/" + periodID +
				"/budget-revisions/" + revisionID + "/lines"
			if tc.method != http.MethodPost {
				requestPath += "/" + lineID
			}
			response := waitForPeriodCloseToWinHTTPMutation(t, ctx, db, periodID, func(recorder *httptest.ResponseRecorder) {
				request := httptest.NewRequest(tc.method, requestPath, strings.NewReader(tc.body)).WithContext(ctx)
				request.Header.Set("Content-Type", "application/json")
				request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-budget-read-integration-session"})
				mux.ServeHTTP(recorder, request)
			})
			if response.Code != http.StatusConflict {
				t.Fatalf("Budget line %s after close status=%d body=%s, want 409", tc.name, response.Code, response.Body.String())
			}

			var lineCount, targetLineCount, eventCount, auditCount int
			if err := db.QueryRowContext(ctx, `
				SELECT COUNT(*) FROM finance.budget_lines WHERE budget_revision_id=$1::uuid
			`, revisionID).Scan(&lineCount); err != nil {
				t.Fatalf("count Budget lines after close race: %v", err)
			}
			if err := db.QueryRowContext(ctx, `
				SELECT COUNT(*) FROM finance.budget_lines
				WHERE budget_revision_id=$1::uuid AND line_key=$2
			`, revisionID, tc.lineKey).Scan(&targetLineCount); err != nil {
				t.Fatalf("count target Budget line after close race: %v", err)
			}
			if err := db.QueryRowContext(ctx, `
				SELECT COUNT(*) FROM finance.budget_events
				WHERE budget_revision_id=$1::uuid AND event_type=$2
			`, revisionID, tc.eventType).Scan(&eventCount); err != nil {
				t.Fatalf("count Budget line event after close race: %v", err)
			}
			if err := db.QueryRowContext(ctx, `
				SELECT COUNT(*) FROM audit.events
				WHERE actor_user_id=$1::uuid AND action=$2
			`, actorID, tc.auditAction).Scan(&auditCount); err != nil {
				t.Fatalf("count Budget line audit after close race: %v", err)
			}
			if lineCount != 1 || eventCount != 0 || auditCount != 0 {
				t.Fatalf("Budget line %s close race left lines/events/audits=%d/%d/%d; want 1/0/0",
					tc.name, lineCount, eventCount, auditCount)
			}
			if tc.method == http.MethodPost && targetLineCount != 0 {
				t.Fatalf("Budget line create survived close race: target count=%d, want 0", targetLineCount)
			}
			if tc.method == http.MethodPut && targetLineCount != 1 {
				t.Fatalf("Budget line update changed original key: count=%d, want 1", targetLineCount)
			}
			if tc.method == http.MethodDelete && targetLineCount != 1 {
				t.Fatalf("Budget line delete removed original row: count=%d, want 1", targetLineCount)
			}
		})
	}
}

func TestBudgetRevisionSubmitHTTPWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(6)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID, roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "budget_submit_close_race_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create Budget submit close-race actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	_, revisionID, _ := createBudgetReadFixture(t, db, periodID, actorID, suffix, "submit")

	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Budget submit close-race integration role') RETURNING id::text
	`, "budget_submit_close_race_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create Budget submit close-race role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.budget.manage'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve finance.budget.manage: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only Budget submit permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign test-only Budget submit permission: %v", err)
	}

	handler, err := NewHandler(db, budgetReadIntegrationSession{userID: actorID},
		authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatalf("create Budget submit handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	response := waitForPeriodCloseToWinHTTPMutation(t, ctx, db, periodID, func(recorder *httptest.ResponseRecorder) {
		request := httptest.NewRequest(http.MethodPost,
			"/api/v1/operations/periods/"+periodID+"/budget-revisions/"+revisionID+"/submit",
			strings.NewReader("")).WithContext(ctx)
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-budget-read-integration-session"})
		mux.ServeHTTP(recorder, request)
	})
	if response.Code != http.StatusConflict {
		t.Fatalf("Budget revision submit after close status=%d body=%s, want 409", response.Code, response.Body.String())
	}

	var status string
	if err := db.QueryRowContext(ctx, `
		SELECT status FROM finance.budget_revisions WHERE id=$1::uuid AND period_id=$2::uuid
	`, revisionID, periodID).Scan(&status); err != nil {
		t.Fatalf("read Budget revision after close race: %v", err)
	}
	if status != "draft" {
		t.Fatalf("Budget revision status after close race=%q, want draft", status)
	}
	var submittedEvents, auditEvents int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.budget_events
		WHERE budget_revision_id=$1::uuid AND event_type='submitted'
	`, revisionID).Scan(&submittedEvents); err != nil {
		t.Fatalf("count Budget submit events after close race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.budget.submitted'
	`, actorID).Scan(&auditEvents); err != nil {
		t.Fatalf("count Budget submit audit after close race: %v", err)
	}
	if submittedEvents != 0 || auditEvents != 0 {
		t.Fatalf("Budget submit close race left events/audits=%d/%d; want 0/0", submittedEvents, auditEvents)
	}
}

func TestFundRequestMutationHTTPWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	cases := []struct {
		name, method, suffix, body, expectedStatus, eventType, auditAction string
	}{
		{name: "update", method: http.MethodPut, suffix: "", body: `{"purpose":"Updated after close must fail","category_code":"facility","requested_amount":"2000"}`,
			expectedStatus: "draft", eventType: "updated", auditAction: "finance.fund_request.updated"},
		{name: "submit", method: http.MethodPost, suffix: "/submit",
			expectedStatus: "draft", eventType: "submitted", auditAction: "finance.fund_request.submitted"},
		{name: "cancel", method: http.MethodPost, suffix: "/cancel", body: `{"reason":"Cancellation must not pass a winning period close"}`,
			expectedStatus: "draft", eventType: "cancelled", auditAction: "finance.fund_request.cancelled"},
		{name: "review", method: http.MethodPost, suffix: "/review", body: `{"action":"review","reason":"Review close-wins regression"}`,
			expectedStatus: "submitted", eventType: "reviewed", auditAction: "finance.fund_request.reviewed"},
		{name: "decision", method: http.MethodPost, suffix: "/decision", body: `{"decision":"approve","reason":"Decision close-wins regression"}`,
			expectedStatus: "submitted", eventType: "approved", auditAction: "finance.fund_request.decided"},
		{name: "verify", method: http.MethodPost, suffix: "/verify",
			expectedStatus: "approved", eventType: "verified", auditAction: "finance.fund_request.verified"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openPeriodLockIntegrationDB(t)
			db.SetMaxOpenConns(8)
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
			ownerID := createUser("fund_request_close_owner")
			reviewerID := createUser("fund_request_close_reviewer")
			deciderID := createUser("fund_request_close_decider")
			verifierID := createUser("fund_request_close_verifier")
			periodID := createPeriodLockFixture(t, db, "draft")
			requestID := createFundRequestReadFixture(t, db, periodID, ownerID, suffix, "close-"+tc.name, "IDR", 1000)

			var roleID string
			if err := db.QueryRowContext(ctx, `
				INSERT INTO access.roles(role_code,name)
				VALUES($1,'Fund Request close-race integration role') RETURNING id::text
			`, "fund_request_close_race_"+tc.name+"_"+suffix).Scan(&roleID); err != nil {
				t.Fatalf("create Fund Request close-race role: %v", err)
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
					t.Fatalf("grant test-only %s: %v", permissionCode, err)
				}
			}
			for _, userID := range []string{ownerID, reviewerID, deciderID, verifierID} {
				if _, err := db.ExecContext(ctx, `
					INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
					VALUES($1::uuid,$2::uuid,'period',$3::uuid)
				`, userID, roleID, periodID); err != nil {
					t.Fatalf("assign test-only Fund Request permission: %v", err)
				}
			}

			newMux := func(userID string) *http.ServeMux {
				t.Helper()
				handler, err := NewHandler(db, fundRequestReadIntegrationSession{userID: userID},
					authz.NewService(db), func(next http.Handler) http.Handler { return next })
				if err != nil {
					t.Fatalf("create Fund Request handler: %v", err)
				}
				mux := http.NewServeMux()
				handler.Register(mux)
				return mux
			}
			call := func(mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
				t.Helper()
				request := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
				request.Header.Set("Content-Type", "application/json")
				request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-fund-request-read-integration-session"})
				response := httptest.NewRecorder()
				mux.ServeHTTP(response, request)
				return response
			}
			ownerMux, reviewerMux, deciderMux, verifierMux := newMux(ownerID), newMux(reviewerID), newMux(deciderID), newMux(verifierID)
			base := "/api/v1/operations/periods/" + periodID + "/fund-requests/" + requestID

			if tc.name == "review" || tc.name == "decision" || tc.name == "verify" {
				if response := call(ownerMux, http.MethodPost, base+"/submit", ""); response.Code != http.StatusOK {
					t.Fatalf("prepare submitted Fund Request status=%d body=%s, want 200", response.Code, response.Body.String())
				}
			}
			if tc.name == "decision" || tc.name == "verify" {
				if response := call(reviewerMux, http.MethodPost, base+"/review",
					`{"action":"review","reason":"Prepare review stage for close-wins test"}`); response.Code != http.StatusOK {
					t.Fatalf("prepare reviewed Fund Request status=%d body=%s, want 200", response.Code, response.Body.String())
				}
			}
			if tc.name == "verify" {
				if response := call(deciderMux, http.MethodPost, base+"/decision",
					`{"decision":"approve","reason":"Prepare approval stage for close-wins test"}`); response.Code != http.StatusOK {
					t.Fatalf("prepare approved Fund Request status=%d body=%s, want 200", response.Code, response.Body.String())
				}
			}

			actorMux := ownerMux
			switch tc.name {
			case "review":
				actorMux = reviewerMux
			case "decision":
				actorMux = deciderMux
			case "verify":
				actorMux = verifierMux
			}
			response := waitForPeriodCloseToWinHTTPMutation(t, ctx, db, periodID, func(recorder *httptest.ResponseRecorder) {
				requestPath := base + tc.suffix
				request := httptest.NewRequest(tc.method, requestPath, strings.NewReader(tc.body)).WithContext(ctx)
				request.Header.Set("Content-Type", "application/json")
				request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-fund-request-read-integration-session"})
				actorMux.ServeHTTP(recorder, request)
			})
			if response.Code != http.StatusConflict {
				t.Fatalf("Fund Request %s after close status=%d body=%s, want 409", tc.name, response.Code, response.Body.String())
			}

			var status, purpose string
			var amount int64
			var submittedBy, reviewedBy, decidedBy, verifiedBy sql.NullString
			if err := db.QueryRowContext(ctx, `
				SELECT status,purpose,requested_amount,submitted_by::text,reviewed_by::text,decided_by::text,verified_by::text
				FROM finance.fund_requests WHERE id=$1::uuid AND period_id=$2::uuid
			`, requestID, periodID).Scan(&status, &purpose, &amount, &submittedBy, &reviewedBy, &decidedBy, &verifiedBy); err != nil {
				t.Fatalf("read Fund Request after close race: %v", err)
			}
			if status != tc.expectedStatus {
				t.Fatalf("Fund Request status after %s close race=%q, want %q", tc.name, status, tc.expectedStatus)
			}
			switch tc.name {
			case "update":
				if purpose != "Fund request close-update" || amount != 1000 {
					t.Fatalf("Fund Request update escaped rollback: purpose=%q amount=%d", purpose, amount)
				}
			case "submit":
				if submittedBy.Valid {
					t.Fatalf("Fund Request submit actor persisted after close won: %q", submittedBy.String)
				}
			case "review":
				if !submittedBy.Valid || reviewedBy.Valid {
					t.Fatalf("Fund Request review metadata after close: submitted_by=%v reviewed_by=%v", submittedBy, reviewedBy)
				}
			case "decision":
				if !reviewedBy.Valid || decidedBy.Valid {
					t.Fatalf("Fund Request decision metadata after close: reviewed_by=%v decided_by=%v", reviewedBy, decidedBy)
				}
			case "verify":
				if !decidedBy.Valid || verifiedBy.Valid {
					t.Fatalf("Fund Request verification metadata after close: decided_by=%v verified_by=%v", decidedBy, verifiedBy)
				}
			case "cancel":
				if submittedBy.Valid || reviewedBy.Valid || decidedBy.Valid || verifiedBy.Valid {
					t.Fatalf("Fund Request cancel changed workflow actor metadata: submitted=%v reviewed=%v decided=%v verified=%v", submittedBy, reviewedBy, decidedBy, verifiedBy)
				}
			}
			var eventCount, auditCount int
			if err := db.QueryRowContext(ctx, `
				SELECT COUNT(*) FROM finance.fund_request_events
				WHERE fund_request_id=$1::uuid AND event_type=$2
			`, requestID, tc.eventType).Scan(&eventCount); err != nil {
				t.Fatalf("count Fund Request %s event after close race: %v", tc.name, err)
			}
			var actorID string
			switch tc.name {
			case "review":
				actorID = reviewerID
			case "decision":
				actorID = deciderID
			case "verify":
				actorID = verifierID
			default:
				actorID = ownerID
			}
			if err := db.QueryRowContext(ctx, `
				SELECT COUNT(*) FROM audit.events
				WHERE actor_user_id=$1::uuid AND action=$2 AND entity_id=$3::uuid
			`, actorID, tc.auditAction, requestID).Scan(&auditCount); err != nil {
				t.Fatalf("count Fund Request %s audit after close race: %v", tc.name, err)
			}
			if eventCount != 0 || auditCount != 0 {
				t.Fatalf("Fund Request %s close race left event/audit=%d/%d; want 0/0", tc.name, eventCount, auditCount)
			}
		})
	}
}
