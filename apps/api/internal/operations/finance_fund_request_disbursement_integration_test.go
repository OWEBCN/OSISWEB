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
	"github.com/OWEBCN/OSISWEB/apps/api/internal/evidencescan"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestFundRequestDisbursementPostsExactlyOneCashbookOutflow(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(8)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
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

	creatorID := createUser("fund_disbursement_creator")
	submitterID := createUser("fund_disbursement_submitter")
	reviewerID := createUser("fund_disbursement_reviewer")
	pembinaID := createUser("fund_disbursement_pembina")
	verifierID := createUser("fund_disbursement_verifier")
	disburserID := createUser("fund_disbursement_treasurer")
	periodID := createPeriodLockFixture(t, db, "draft")
	requestID := createFundRequestReadFixture(t, db, periodID, creatorID, suffix, "atomic-disbursement", "USD", 9223372036854775807)

	// Prepare a genuinely clean evidence version and complete the required
	// submit -> review -> Pembina decision -> Treasurer verification workflow.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin fund-request workflow fixture: %v", err)
	}
	var evidenceID, evidenceVersionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by)
		VALUES($1::uuid,$2::uuid,'Payment receipt',$3::uuid)
		RETURNING id::text
	`, requestID, periodID, creatorID).Scan(&evidenceID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("create evidence metadata: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence_versions(
			evidence_id,fund_request_id,period_id,version_number,storage_object_id,
			original_file_name,media_type,byte_size,checksum_sha256,uploaded_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,1,gen_random_uuid(),'receipt.pdf',
			'application/pdf',1234,repeat('a',64),$4::uuid)
		RETURNING id::text
	`, evidenceID, requestID, periodID, creatorID).Scan(&evidenceVersionID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("create evidence version: %v", err)
	}
	if err := evidencescan.RecordTerminalResult(ctx, tx, evidenceVersionID, evidencescan.VerdictClean); err != nil {
		_ = tx.Rollback()
		t.Fatalf("record clean evidence scan: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_requests
		SET evidence_status='provided',
		    status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, requestID, submitterID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("submit evidenced request: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_requests
		SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, requestID, reviewerID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("record independent review: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_requests
		SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, requestID, pembinaID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("record Pembina approval: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_requests
		SET status='verified',verified_by=$2::uuid,verified_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, requestID, verifierID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("record independent Treasurer verification: %v", err)
	}
	// The database trigger must independently bind a disbursement's currency
	// to the approved budget revision, not only match its amount and request state.
	var requestedAmount int64
	if err := tx.QueryRowContext(ctx, `
		SELECT requested_amount FROM finance.fund_requests WHERE id=$1::uuid
	`, requestID).Scan(&requestedAmount); err != nil {
		_ = tx.Rollback()
		t.Fatalf("read requested amount for currency guard: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "SAVEPOINT cashbook_disbursement_currency_guard"); err != nil {
		_ = tx.Rollback()
		t.Fatalf("create disbursement currency guard savepoint: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_requests
		SET status='disbursed',disbursed_by=$2::uuid,disbursed_at=CURRENT_TIMESTAMP,
		    disbursement_reference='currency-guard-test'
		WHERE id=$1::uuid
	`, requestID, disburserID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("prepare disbursed request for currency guard: %v", err)
	}
	_, currencyMismatchErr := tx.ExecContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,source_fund_request_id,created_by
		) VALUES($1::uuid,'fund_disbursement','out',$2,'IDR','cash','facility',
			'Mismatched budget currency must be rejected',CURRENT_TIMESTAMP,$3,$4::uuid,$5::uuid)
	`, periodID, requestedAmount, "cashbook-currency-mismatch-"+suffix, requestID, disburserID)
	if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT cashbook_disbursement_currency_guard"); err != nil {
		_ = tx.Rollback()
		t.Fatalf("rollback currency guard probe: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT cashbook_disbursement_currency_guard"); err != nil {
		_ = tx.Rollback()
		t.Fatalf("release currency guard savepoint: %v", err)
	}
	var restoredStatus string
	if err := tx.QueryRowContext(ctx, `
		SELECT status FROM finance.fund_requests WHERE id=$1::uuid
	`, requestID).Scan(&restoredStatus); err != nil {
		_ = tx.Rollback()
		t.Fatalf("read request state after currency mismatch rollback: %v", err)
	}
	var mismatchedLedgerRows int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions WHERE source_fund_request_id=$1::uuid
	`, requestID).Scan(&mismatchedLedgerRows); err != nil {
		_ = tx.Rollback()
		t.Fatalf("count ledger rows after currency mismatch rollback: %v", err)
	}
	if restoredStatus != "verified" || mismatchedLedgerRows != 0 {
		_ = tx.Rollback()
		t.Fatalf("currency mismatch rollback left request status=%q and ledger rows=%d; want verified and zero", restoredStatus, mismatchedLedgerRows)
	}
	if currencyMismatchErr == nil {
		_ = tx.Rollback()
		t.Fatal("cashbook disbursement with currency different from its USD budget revision was accepted")
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit fund-request workflow fixture: %v", err)
	}

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Fund request disbursement integration role')
		RETURNING id::text
	`, "fund_disburse_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create disbursement test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions
		WHERE permission_code='finance.fund_request.disburse'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve disbursement permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only disbursement permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		SELECT $1::uuid,id FROM access.permissions WHERE permission_code='finance.cashbook.read'
	`, roleID); err != nil {
		t.Fatalf("grant test-only Cashbook read permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, disburserID, roleID, periodID); err != nil {
		t.Fatalf("assign test-only disbursement permission: %v", err)
	}

	handler, err := NewHandler(
		db,
		fundRequestReadIntegrationSession{userID: disburserID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	callDisbursement := func() *httptest.ResponseRecorder {
		t.Helper()
		path := "/api/v1/operations/periods/" + periodID + "/fund-requests/" + requestID + "/disburse"
		body := `{"reference":"PAY-TEST-001","account_code":"cash-main"}`
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{
			Name: session.CookieName, Value: "finance-fund-request-read-integration-session",
		})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	// A failed database-generated Cashbook event must roll back the ledger insert
	// and the parent Fund Request transition before the audit stage is reached.
	_, err = db.ExecContext(ctx, `
		CREATE OR REPLACE FUNCTION public.reject_cashbook_event_for_test()
		RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
			RAISE EXCEPTION ''forced Cashbook event failure'';
		END;';
		CREATE TRIGGER reject_cashbook_event_for_test
		BEFORE INSERT ON finance.cashbook_events
		FOR EACH ROW EXECUTE FUNCTION public.reject_cashbook_event_for_test();
	`)
	if err != nil {
		t.Fatalf("install Cashbook event failure trigger: %v", err)
	}
	removeCashbookEventFailureTrigger := func() {
		_, _ = db.ExecContext(ctx, "DROP TRIGGER IF EXISTS reject_cashbook_event_for_test ON finance.cashbook_events")
		_, _ = db.ExecContext(ctx, "DROP FUNCTION IF EXISTS public.reject_cashbook_event_for_test()")
	}
	defer removeCashbookEventFailureTrigger()

	failedCashbookEvent := callDisbursement()
	if failedCashbookEvent.Code != http.StatusConflict {
		t.Fatalf("disbursement with unavailable Cashbook event storage status=%d body=%s, want 409",
			failedCashbookEvent.Code, failedCashbookEvent.Body.String())
	}
	var eventFailureStatus string
	if err := db.QueryRowContext(ctx, `
		SELECT status FROM finance.fund_requests
		WHERE id=$1::uuid AND period_id=$2::uuid
	`, requestID, periodID).Scan(&eventFailureStatus); err != nil {
		t.Fatalf("read request after failed Cashbook event write: %v", err)
	}
	var eventFailureLedger, eventFailureCashbookEvents, eventFailureFundEvents, eventFailureAudit int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE source_fund_request_id=$1::uuid AND period_id=$2::uuid
	`, requestID, periodID).Scan(&eventFailureLedger); err != nil {
		t.Fatalf("count ledger after failed Cashbook event write: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events e
		JOIN finance.cashbook_transactions c ON c.id=e.transaction_id
		WHERE c.source_fund_request_id=$1::uuid AND c.period_id=$2::uuid
	`, requestID, periodID).Scan(&eventFailureCashbookEvents); err != nil {
		t.Fatalf("count Cashbook events after failed Cashbook event write: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_events
		WHERE fund_request_id=$1::uuid AND period_id=$2::uuid AND event_type='disbursed'
	`, requestID, periodID).Scan(&eventFailureFundEvents); err != nil {
		t.Fatalf("count Fund Request events after failed Cashbook event write: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.fund_request.disbursed'
		  AND entity_type='fund_request' AND entity_id=$2::uuid
	`, disburserID, requestID).Scan(&eventFailureAudit); err != nil {
		t.Fatalf("count audit after failed Cashbook event write: %v", err)
	}
	if eventFailureStatus != "verified" || eventFailureLedger != 0 || eventFailureCashbookEvents != 0 ||
		eventFailureFundEvents != 0 || eventFailureAudit != 0 {
		t.Fatalf("failed Cashbook event write escaped transaction: status=%q ledger/cashbook-event/fund-event/audit=%d/%d/%d/%d; want verified and all zero",
			eventFailureStatus, eventFailureLedger, eventFailureCashbookEvents, eventFailureFundEvents, eventFailureAudit)
	}
	removeCashbookEventFailureTrigger()

	// A failed mandatory audit write must roll back the request transition,
	// Cashbook outflow, and both immutable event streams as one transaction.
	_, err = db.ExecContext(ctx, `
		CREATE OR REPLACE FUNCTION public.reject_fund_request_disbursement_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS 'BEGIN
			RAISE EXCEPTION ''forced Fund Request disbursement audit failure'';
		END;';
		CREATE TRIGGER reject_fund_request_disbursement_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (NEW.action = 'finance.fund_request.disbursed')
		EXECUTE FUNCTION public.reject_fund_request_disbursement_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install disbursement audit failure trigger: %v", err)
	}
	removeAuditFailureTrigger := func() {
		_, _ = db.ExecContext(ctx, "DROP TRIGGER IF EXISTS reject_fund_request_disbursement_audit_for_test ON audit.events")
		_, _ = db.ExecContext(ctx, "DROP FUNCTION IF EXISTS public.reject_fund_request_disbursement_audit_for_test()")
	}
	defer removeAuditFailureTrigger()

	failedAudit := callDisbursement()
	if failedAudit.Code != http.StatusServiceUnavailable {
		t.Fatalf("disbursement with unavailable audit storage status=%d body=%s, want 503",
			failedAudit.Code, failedAudit.Body.String())
	}
	var rollbackStatus string
	if err := db.QueryRowContext(ctx, `
		SELECT status FROM finance.fund_requests
		WHERE id=$1::uuid AND period_id=$2::uuid
	`, requestID, periodID).Scan(&rollbackStatus); err != nil {
		t.Fatalf("read request after failed audit write: %v", err)
	}
	var rollbackLedger, rollbackCashbookEvents, rollbackFundEvents, rollbackAudit int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE source_fund_request_id=$1::uuid AND period_id=$2::uuid
	`, requestID, periodID).Scan(&rollbackLedger); err != nil {
		t.Fatalf("count ledger after failed audit write: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events e
		JOIN finance.cashbook_transactions c ON c.id=e.transaction_id
		WHERE c.source_fund_request_id=$1::uuid AND c.period_id=$2::uuid
	`, requestID, periodID).Scan(&rollbackCashbookEvents); err != nil {
		t.Fatalf("count cashbook events after failed audit write: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_events
		WHERE fund_request_id=$1::uuid AND period_id=$2::uuid AND event_type='disbursed'
	`, requestID, periodID).Scan(&rollbackFundEvents); err != nil {
		t.Fatalf("count fund-request events after failed audit write: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.fund_request.disbursed'
		  AND entity_type='fund_request' AND entity_id=$2::uuid
	`, disburserID, requestID).Scan(&rollbackAudit); err != nil {
		t.Fatalf("count audit after failed audit write: %v", err)
	}
	if rollbackStatus != "verified" || rollbackLedger != 0 || rollbackCashbookEvents != 0 ||
		rollbackFundEvents != 0 || rollbackAudit != 0 {
		t.Fatalf("failed audit write escaped transaction: status=%q ledger/cashbook-event/fund-event/audit=%d/%d/%d/%d; want verified and all zero",
			rollbackStatus, rollbackLedger, rollbackCashbookEvents, rollbackFundEvents, rollbackAudit)
	}
	removeAuditFailureTrigger()

	// Two concurrent requests must serialize at the authoritative period/request
	// boundary. Exactly one may post the linked ledger outflow.
	responses := make(chan *httptest.ResponseRecorder, 2)
	start := make(chan struct{})
	for attempt := 0; attempt < 2; attempt++ {
		go func() {
			<-start
			responses <- callDisbursement()
		}()
	}
	close(start)
	concurrentResponses := []*httptest.ResponseRecorder{<-responses, <-responses}
	successes, rejected := 0, 0
	for _, response := range concurrentResponses {
		switch response.Code {
		case http.StatusOK:
			successes++
		case http.StatusConflict, http.StatusServiceUnavailable:
			// A serialization loser may surface as a retryable service error;
			// it must never create a second financial side effect.
			rejected++
		default:
			t.Fatalf("concurrent disbursement status=%d body=%s, want one success and one rejection",
				response.Code, response.Body.String())
		}
	}
	if successes != 1 || rejected != 1 {
		t.Fatalf("concurrent disbursement outcomes success/rejected=%d/%d; want 1/1",
			successes, rejected)
	}

	var status, reference string
	if err := db.QueryRowContext(ctx, `
		SELECT status,disbursement_reference
		FROM finance.fund_requests WHERE id=$1::uuid AND period_id=$2::uuid
	`, requestID, periodID).Scan(&status, &reference); err != nil {
		t.Fatalf("read disbursed fund request: %v", err)
	}
	if status != "disbursed" || reference != "PAY-TEST-001" {
		t.Fatalf("fund request=(%q,%q), want (disbursed,PAY-TEST-001)", status, reference)
	}

	var ledgerCount, cashbookEventCount, fundRequestEventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE source_fund_request_id=$1::uuid AND period_id=$2::uuid
		  AND transaction_type='fund_disbursement' AND direction='out'
		  AND amount=$4 AND currency_code='USD'
		  AND account_code='cash-main' AND created_by=$3::uuid
	`, requestID, periodID, disburserID, requestedAmount).Scan(&ledgerCount); err != nil {
		t.Fatalf("count linked cashbook outflow: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events e
		JOIN finance.cashbook_transactions c ON c.id=e.transaction_id
		WHERE c.source_fund_request_id=$1::uuid AND c.period_id=$2::uuid
	`, requestID, periodID).Scan(&cashbookEventCount); err != nil {
		t.Fatalf("count generated cashbook event: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_events
		WHERE fund_request_id=$1::uuid AND period_id=$2::uuid AND event_type='disbursed'
	`, requestID, periodID).Scan(&fundRequestEventCount); err != nil {
		t.Fatalf("count disbursement workflow event: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.fund_request.disbursed'
		  AND entity_type='fund_request' AND entity_id=$2::uuid
	`, disburserID, requestID).Scan(&auditCount); err != nil {
		t.Fatalf("count disbursement audit event: %v", err)
	}
	if ledgerCount != 1 || cashbookEventCount != 1 || fundRequestEventCount != 1 || auditCount != 1 {
		t.Fatalf("disbursement side effects ledger/cashbook-event/fund-event/audit=%d/%d/%d/%d; want 1/1/1/1",
			ledgerCount, cashbookEventCount, fundRequestEventCount, auditCount)
	}

	// The real Cashbook read API must serialize the full BIGINT as an exact
	// decimal string, not a JSON number that a browser would round.
	readRequest := httptest.NewRequest(http.MethodGet,
		"/api/v1/operations/periods/"+periodID+"/cashbook", nil).WithContext(ctx)
	readRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-fund-request-read-integration-session"})
	readResponse := httptest.NewRecorder()
	mux.ServeHTTP(readResponse, readRequest)
	if readResponse.Code != http.StatusOK {
		t.Fatalf("read disbursed Cashbook ledger status=%d body=%s, want 200", readResponse.Code, readResponse.Body.String())
	}
	var cashbookPayload struct {
		Items []struct {
			Amount       string `json:"amount"`
			CurrencyCode   string `json:"currency_code"`
			RunningBalance string `json:"running_balance"`
		} `json:"items"`
	}
	if err := json.NewDecoder(readResponse.Body).Decode(&cashbookPayload); err != nil {
		t.Fatalf("decode Cashbook ledger response: %v", err)
	}
	if len(cashbookPayload.Items) != 1 ||
		cashbookPayload.Items[0].Amount != "9223372036854775807" ||
		cashbookPayload.Items[0].CurrencyCode != "USD" ||
		cashbookPayload.Items[0].RunningBalance != "-9223372036854775807" {
		t.Fatalf("Cashbook read amount/currency=%+v; want exact BIGINT decimal string and USD", cashbookPayload.Items)
	}

	// A repeated API request must fail closed and must not duplicate any
	// immutable financial or audit history.
	second := callDisbursement()
	if second.Code != http.StatusConflict {
		t.Fatalf("duplicate disbursement status=%d body=%s, want 409", second.Code, second.Body.String())
	}
	var duplicateLedgerCount, duplicateCashbookEventCount, duplicateFundRequestEventCount, duplicateAuditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_transactions
		WHERE source_fund_request_id=$1::uuid AND period_id=$2::uuid
	`, requestID, periodID).Scan(&duplicateLedgerCount); err != nil {
		t.Fatalf("count ledger after duplicate disbursement: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.cashbook_events e
		JOIN finance.cashbook_transactions c ON c.id=e.transaction_id
		WHERE c.source_fund_request_id=$1::uuid AND c.period_id=$2::uuid
	`, requestID, periodID).Scan(&duplicateCashbookEventCount); err != nil {
		t.Fatalf("count cashbook events after duplicate disbursement: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_events
		WHERE fund_request_id=$1::uuid AND period_id=$2::uuid AND event_type='disbursed'
	`, requestID, periodID).Scan(&duplicateFundRequestEventCount); err != nil {
		t.Fatalf("count fund-request events after duplicate disbursement: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.fund_request.disbursed'
		  AND entity_type='fund_request' AND entity_id=$2::uuid
	`, disburserID, requestID).Scan(&duplicateAuditCount); err != nil {
		t.Fatalf("count audit after duplicate disbursement: %v", err)
	}
	if duplicateLedgerCount != 1 || duplicateCashbookEventCount != 1 ||
		duplicateFundRequestEventCount != 1 || duplicateAuditCount != 1 {
		t.Fatalf("duplicate disbursement changed immutable history ledger/cashbook-event/fund-event/audit=%d/%d/%d/%d; want 1/1/1/1",
			duplicateLedgerCount, duplicateCashbookEventCount, duplicateFundRequestEventCount, duplicateAuditCount)
	}
}
