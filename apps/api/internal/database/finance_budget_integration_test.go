package database

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/evidencescan"
)

func TestFinanceBudgetRevisionGuardsAndHistory(t *testing.T) {
	db := openAuditIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin finance integration transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var id string
		if err := tx.QueryRowContext(ctx, "INSERT INTO identity.users (username,password_hash,status) VALUES ($1,'integration-test-only-placeholder','active') RETURNING id::text", prefix+"_"+suffix).Scan(&id); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return id
	}
	treasurerID := createUser("finance_treasurer")
	chairID := createUser("finance_chair")
	pembinaID := createUser("finance_pembina")

	var periodID, planID, revisionID, lineID, eventID string
	if err := tx.QueryRowContext(ctx, "INSERT INTO organization.periods (period_code,name,starts_on,status) VALUES ($1,'Finance budget integration test',CURRENT_DATE,'draft') RETURNING id::text", "finance_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create finance test period: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_plans (period_id,scope_type,plan_key,title,created_by) VALUES ($1::uuid,'organization','annual','Organization budget',$2::uuid) RETURNING id::text", periodID, treasurerID).Scan(&planID); err != nil {
		t.Fatalf("create budget plan: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_revisions (budget_plan_id,period_id,revision_number,currency_code,created_by) VALUES ($1::uuid,$2::uuid,1,'IDR',$3::uuid) RETURNING id::text", planID, periodID, treasurerID).Scan(&revisionID); err != nil {
		t.Fatalf("create budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_lines (budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount) VALUES ($1::uuid,$2::uuid,$3::uuid,'venue','facility','Venue rental',1500000) RETURNING id::text", revisionID, planID, periodID).Scan(&lineID); err != nil {
		t.Fatalf("create budget line: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_events (budget_plan_id,budget_revision_id,period_id,actor_user_id,event_type,after_state) VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,'created','{\"status\":\"draft\"}'::jsonb) RETURNING id::text", planID, revisionID, periodID, treasurerID).Scan(&eventID); err != nil {
		t.Fatalf("create budget event: %v", err)
	}

	if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_lines SET planned_amount=1750000 WHERE id=$1::uuid", lineID); err != nil {
		t.Fatalf("draft budget line update was rejected: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, treasurerID); err != nil {
		t.Fatalf("submit budget revision: %v", err)
	}

	assertRejected := func(t *testing.T, query string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, "SAVEPOINT finance_budget_guard_test"); err != nil {
			t.Fatalf("create savepoint: %v", err)
		}
		_, operationErr := tx.ExecContext(ctx, query, args...)
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT finance_budget_guard_test"); err != nil {
			t.Fatalf("rollback savepoint: %v", err)
		}
		if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT finance_budget_guard_test"); err != nil {
			t.Fatalf("release savepoint: %v", err)
		}
		if operationErr == nil {
			t.Fatal("expected database trigger/constraint to reject the operation")
		}
	}

	t.Run("submitted_lines_are_immutable", func(t *testing.T) {
		assertRejected(t, "UPDATE finance.budget_lines SET planned_amount=2000000 WHERE id=$1::uuid", lineID)
		assertRejected(t, "DELETE FROM finance.budget_lines WHERE id=$1::uuid", lineID)
	})
	t.Run("revision_request_allows_correction_and_resubmission", func(t *testing.T) {
		if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET status='revision_required',reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, chairID); err != nil {
			t.Fatalf("request changes with chair review metadata: %v", err)
		}
		if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_lines SET planned_amount=1900000 WHERE id=$1::uuid", lineID); err != nil {
			t.Fatalf("edit line after revision request: %v", err)
		}
		if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP,reviewed_by=NULL,reviewed_at=NULL WHERE id=$1::uuid", revisionID, treasurerID); err != nil {
			t.Fatalf("resubmit corrected budget revision: %v", err)
		}
	})
	t.Run("chair_review_is_a_separate_step", func(t *testing.T) {
		if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='submitted'", revisionID, chairID); err != nil {
			t.Fatalf("record chair review while retaining submitted status: %v", err)
		}
		assertRejected(t, "UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, pembinaID)
	})
	t.Run("final_approval_follows_review", func(t *testing.T) {
		if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, pembinaID); err != nil {
			t.Fatalf("approve reviewed budget revision: %v", err)
		}
		assertRejected(t, "UPDATE finance.budget_revisions SET currency_code='USD' WHERE id=$1::uuid", revisionID)
		assertRejected(t, "UPDATE finance.budget_revisions SET status='submitted' WHERE id=$1::uuid", revisionID)
	})
	t.Run("budget_history_is_append_only", func(t *testing.T) {
		assertRejected(t, "UPDATE finance.budget_events SET reason='rewritten' WHERE id=$1::uuid", eventID)
		assertRejected(t, "DELETE FROM finance.budget_events WHERE id=$1::uuid", eventID)
		assertRejected(t, "DELETE FROM finance.budget_plans WHERE id=$1::uuid", planID)
	})
}


func TestFinanceFundRequestWorkflowAndBudgetReservation(t *testing.T) {
	db := openAuditIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin fund request integration transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var id string
		if err := tx.QueryRowContext(ctx, "INSERT INTO identity.users (username,password_hash,status) VALUES ($1,'integration-test-only-placeholder','active') RETURNING id::text", prefix+"_"+suffix).Scan(&id); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return id
	}
	requesterID := createUser("fund_requester")
	chairID := createUser("fund_chair")
	pembinaID := createUser("fund_pembina")
	verifierID := createUser("fund_verifier")
	disburserID := createUser("fund_disburser")
	waitingDisburserID := createUser("fund_waiting_disburser")

	var periodID, planID, revisionID, lineID, requestID, eventID string
	if err := tx.QueryRowContext(ctx, "INSERT INTO organization.periods (period_code,name,starts_on,status) VALUES ($1,'Fund request integration test',CURRENT_DATE,'draft') RETURNING id::text", "fund_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create fund request period: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_plans (period_id,scope_type,plan_key,title,created_by) VALUES ($1::uuid,'organization','fund','Fund request budget',$2::uuid) RETURNING id::text", periodID, requesterID).Scan(&planID); err != nil {
		t.Fatalf("create fund budget plan: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_revisions (budget_plan_id,period_id,revision_number,currency_code,created_by) VALUES ($1::uuid,$2::uuid,1,'IDR',$3::uuid) RETURNING id::text", planID, periodID, requesterID).Scan(&revisionID); err != nil {
		t.Fatalf("create fund budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO finance.budget_lines (budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount) VALUES ($1::uuid,$2::uuid,$3::uuid,'venue','facility','Venue rental',1000)", revisionID, planID, periodID); err != nil {
		t.Fatalf("create approved budget line: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, requesterID); err != nil {
		t.Fatalf("submit budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, chairID); err != nil {
		t.Fatalf("review budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, pembinaID); err != nil {
		t.Fatalf("approve budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT id::text FROM finance.budget_lines WHERE budget_revision_id=$1::uuid", revisionID).Scan(&lineID); err != nil {
		t.Fatalf("read budget line: %v", err)
	}

	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_requests(period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Venue for program','facility',700,$5::uuid)
		RETURNING id::text`, periodID, planID, revisionID, lineID, requesterID).Scan(&requestID); err != nil {
		t.Fatalf("create fund request against approved budget: %v", err)
	}
	// A request cannot be marked as evidenced until its latest private object version
	// has a clean scan result. The storage adapter/API is intentionally not exposed yet.
	if _, err := tx.ExecContext(ctx, "SAVEPOINT finance_evidence_gate_test"); err != nil {
		t.Fatalf("create evidence gate savepoint: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET evidence_status='provided' WHERE id=$1::uuid", requestID); err == nil {
		t.Fatal("fund request was marked provided without evidence metadata")
	}
	if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT finance_evidence_gate_test"); err != nil {
		t.Fatalf("rollback evidence gate savepoint: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT finance_evidence_gate_test"); err != nil {
		t.Fatalf("release evidence gate savepoint: %v", err)
	}
	var evidenceID, evidenceVersionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by)
		VALUES($1::uuid,$2::uuid,'Payment receipt',$3::uuid) RETURNING id::text
	`, requestID, periodID, requesterID).Scan(&evidenceID); err != nil {
		t.Fatalf("create private evidence metadata: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence_versions(
		 evidence_id,fund_request_id,period_id,version_number,storage_object_id,
		 original_file_name,media_type,byte_size,checksum_sha256,uploaded_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,1,gen_random_uuid(),'receipt.pdf',
		 'application/pdf',1234,repeat('a',64),$4::uuid) RETURNING id::text
	`, evidenceID, requestID, periodID, requesterID).Scan(&evidenceVersionID); err != nil {
		t.Fatalf("create pending private evidence version: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "SAVEPOINT finance_pending_scan_gate"); err != nil {
		t.Fatalf("create pending scan savepoint: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET evidence_status='provided' WHERE id=$1::uuid", requestID); err == nil {
		t.Fatal("fund request was marked provided while its latest evidence scan was pending")
	}
	if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT finance_pending_scan_gate"); err != nil {
		t.Fatalf("rollback pending scan savepoint: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT finance_pending_scan_gate"); err != nil {
		t.Fatalf("release pending scan savepoint: %v", err)
	}
	if err := evidencescan.RecordTerminalResult(ctx, tx, evidenceVersionID, evidencescan.VerdictClean); err != nil {
		t.Fatalf("record clean evidence scan result as audited system actor: %v", err)
	}
	var scanStatus, scannedBy, scannedActorType, scannedActorLabel string
	if err := tx.QueryRowContext(ctx, `
		SELECT scan_status,COALESCE(scanned_by::text,''),scanned_actor_type,scanned_actor_label
		FROM finance.fund_request_evidence_versions WHERE id=$1::uuid
	`, evidenceVersionID).Scan(&scanStatus, &scannedBy, &scannedActorType, &scannedActorLabel); err != nil {
		t.Fatalf("read persisted system scan provenance: %v", err)
	}
	if scanStatus != "clean" || scannedBy != "" || scannedActorType != "system" || scannedActorLabel != evidencescan.ScannerActorLabel {
		t.Fatalf("persisted scan provenance = (%q,%q,%q,%q), want clean/system actor without user ID", scanStatus, scannedBy, scannedActorType, scannedActorLabel)
	}
	var auditActorType, auditActorLabel, auditAction, auditOutcome string
	if err := tx.QueryRowContext(ctx, `
		SELECT actor_type,actor_label,action,outcome
		FROM audit.events
		WHERE entity_type='finance_evidence_version' AND entity_id=$1::uuid
		ORDER BY occurred_at DESC,id DESC LIMIT 1
	`, evidenceVersionID).Scan(&auditActorType, &auditActorLabel, &auditAction, &auditOutcome); err != nil {
		t.Fatalf("read evidence scan audit event: %v", err)
	}
	if auditActorType != "system" || auditActorLabel != evidencescan.ScannerActorLabel ||
		auditAction != "finance.evidence.scan.clean" || auditOutcome != "success" {
		t.Fatalf("scan audit event = (%q,%q,%q,%q), want approved system actor and clean success", auditActorType, auditActorLabel, auditAction, auditOutcome)
	}
	if err := evidencescan.RecordTerminalResult(ctx, tx, evidenceVersionID, evidencescan.VerdictClean); !errors.Is(err, evidencescan.ErrScanResultAlreadyRecorded) {
		t.Fatalf("repeated terminal scan should return ErrScanResultAlreadyRecorded, got %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET evidence_status='provided' WHERE id=$1::uuid", requestID); err != nil {
		t.Fatalf("mark fund request evidence as provided after clean scan: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_events(fund_request_id,period_id,actor_user_id,event_type,after_state)
		VALUES($1::uuid,$2::uuid,$3::uuid,'created','{"status":"draft"}'::jsonb)
		RETURNING id::text`, requestID, periodID, requesterID).Scan(&eventID); err != nil {
		t.Fatalf("create fund request event: %v", err)
	}

	assertRejected := func(t *testing.T, query string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, "SAVEPOINT fund_request_guard_test"); err != nil {
			t.Fatalf("create savepoint: %v", err)
		}
		_, operationErr := tx.ExecContext(ctx, query, args...)
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT fund_request_guard_test"); err != nil {
			t.Fatalf("rollback savepoint: %v", err)
		}
		if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT fund_request_guard_test"); err != nil {
			t.Fatalf("release savepoint: %v", err)
		}
		if operationErr == nil {
			t.Fatal("expected fund request guard to reject the operation")
		}
	}

	assertRejected(t, "UPDATE finance.fund_request_evidence SET label='rewritten' WHERE id=$1::uuid", evidenceID)
	assertRejected(t, "UPDATE finance.fund_request_evidence_versions SET checksum_sha256=repeat('b',64) WHERE id=$1::uuid", evidenceVersionID)
	assertRejected(t, "DELETE FROM finance.fund_request_evidence_versions WHERE id=$1::uuid", evidenceVersionID)
	assertRejected(t, "UPDATE finance.fund_request_evidence_versions SET scan_status='rejected',scanned_by=$2::uuid,scanned_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", evidenceVersionID, disburserID)

	var draftRevisionID, draftLineID string
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_revisions (budget_plan_id,period_id,revision_number,currency_code,created_by) VALUES ($1::uuid,$2::uuid,2,'IDR',$3::uuid) RETURNING id::text", planID, periodID, requesterID).Scan(&draftRevisionID); err != nil {
		t.Fatalf("create unapproved draft revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_lines (budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount) VALUES ($1::uuid,$2::uuid,$3::uuid,'draft-line','facility','Unapproved line',500) RETURNING id::text", draftRevisionID, planID, periodID).Scan(&draftLineID); err != nil {
		t.Fatalf("create unapproved budget line: %v", err)
	}
	assertRejected(t, "INSERT INTO finance.fund_requests(period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Unapproved request','facility',100,$5::uuid)", periodID, planID, draftRevisionID, draftLineID, requesterID)

	// Direct inserts cannot bypass the budget approval workflow or start a request in a final state.
	assertRejected(t, "INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,status,created_by,decided_by,decided_at) VALUES($1::uuid,$2::uuid,3,'IDR','approved',$3::uuid,$4::uuid,CURRENT_TIMESTAMP)", planID, periodID, requesterID, pembinaID)
	assertRejected(t, "INSERT INTO finance.fund_requests(period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,status,created_by) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Forged final request','facility',10,'disbursed',$5::uuid)", periodID, planID, revisionID, lineID, requesterID)

	// A request may only reserve an approved line, and concurrent requests cannot overbook it.
		if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", requestID, requesterID); err != nil {
		t.Fatalf("submit fund request: %v", err)
	}
	var secondRequestID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_requests(period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Second request','facility',400,$5::uuid)
		RETURNING id::text`, periodID, planID, revisionID, lineID, chairID).Scan(&secondRequestID); err != nil {
		t.Fatalf("create second draft request: %v", err)
	}
	assertRejected(t, "UPDATE finance.fund_requests SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", secondRequestID, chairID)

	// Requester cannot review; reviewer cannot make the final decision.
	assertRejected(t, "UPDATE finance.fund_requests SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", requestID, requesterID)
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", requestID, chairID); err != nil {
		t.Fatalf("record chair review: %v", err)
	}
	assertRejected(t, "UPDATE finance.fund_requests SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", requestID, chairID)
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", requestID, pembinaID); err != nil {
		t.Fatalf("record Pembina final approval: %v", err)
	}

	// Verification and disbursement are separate from requester, reviewer, and approver.
	assertRejected(t, "UPDATE finance.fund_requests SET status='verified',verified_by=$2::uuid,verified_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", requestID, requesterID)
	assertRejected(t, "UPDATE finance.fund_requests SET status='verified',verified_by=$2::uuid,verified_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", requestID, pembinaID)
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET status='verified',verified_by=$2::uuid,verified_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", requestID, verifierID); err != nil {
		t.Fatalf("verify approved fund request: %v", err)
	}
	assertRejected(t, "UPDATE finance.fund_requests SET status='disbursed',disbursed_by=$2::uuid,disbursed_at=CURRENT_TIMESTAMP,disbursement_reference='PAY-001' WHERE id=$1::uuid", requestID, verifierID)
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET status='disbursed',disbursed_by=$2::uuid,disbursed_at=CURRENT_TIMESTAMP,disbursement_reference='PAY-001' WHERE id=$1::uuid", requestID, disburserID); err != nil {
		t.Fatalf("record disbursement: %v", err)
	}

	// A completed disbursement can be posted once to the append-only cashbook.
	var cashbookID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,source_fund_request_id,created_by
		) VALUES($1::uuid,'fund_disbursement','out',700,'IDR','cash','facility',
			'Venue disbursement',CURRENT_TIMESTAMP,'cashbook-'||$2,$3::uuid,$4::uuid)
		RETURNING id::text`, periodID, suffix, requestID, disburserID).Scan(&cashbookID); err != nil {
		t.Fatalf("post completed fund disbursement to cashbook: %v", err)
	}
	assertRejected(t, `INSERT INTO finance.cashbook_transactions(
		period_id,transaction_type,direction,amount,currency_code,account_code,
		category_code,description,occurred_at,idempotency_key,source_fund_request_id,created_by
	) VALUES($1::uuid,'fund_disbursement','out',700,'IDR','cash','facility',
		'Duplicate disbursement',CURRENT_TIMESTAMP,'cashbook-duplicate-'||$2,$3::uuid,$4::uuid)`,
		periodID, suffix, requestID, disburserID)
	assertRejected(t, `INSERT INTO finance.cashbook_transactions(
		period_id,transaction_type,direction,amount,currency_code,account_code,
		category_code,description,occurred_at,idempotency_key,created_by
	) VALUES($1::uuid,'income','in',100,'IDR','cash','other',
		'Duplicate idempotency key',CURRENT_TIMESTAMP,'cashbook-'||$2,$3::uuid)`,
		periodID, suffix, disburserID)

	// Reversals exactly offset the original entry, in the same period and currency.
	var reversalID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,reverses_transaction_id,created_by
		) VALUES($1::uuid,'reversal','in',700,'IDR','cash','facility',
			'Reversal of venue disbursement',CURRENT_TIMESTAMP,'cashbook-reversal-'||$2,$3::uuid,$4::uuid)
		RETURNING id::text`, periodID, suffix, cashbookID, disburserID).Scan(&reversalID); err != nil {
		t.Fatalf("create exact cashbook reversal: %v", err)
	}

	// Database-generated event history is atomic with each ledger insert.
	var postedEventType, reversalEventType, postedAmount, reversalDirection string
	if err := tx.QueryRowContext(ctx, `
		SELECT event_type,after_state->>'amount'
		FROM finance.cashbook_events WHERE transaction_id=$1::uuid AND period_id=$2::uuid
	`, cashbookID, periodID).Scan(&postedEventType, &postedAmount); err != nil {
		t.Fatalf("read automatically generated posting event: %v", err)
	}
	if postedEventType != "posted" || postedAmount != "700" {
		t.Fatalf("cashbook posting event = (%s, %s), want (posted, 700)", postedEventType, postedAmount)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT event_type,after_state->>'direction'
		FROM finance.cashbook_events WHERE transaction_id=$1::uuid AND period_id=$2::uuid
	`, reversalID, periodID).Scan(&reversalEventType, &reversalDirection); err != nil {
		t.Fatalf("read automatically generated reversal event: %v", err)
	}
	if reversalEventType != "reversed" || reversalDirection != "in" {
		t.Fatalf("cashbook reversal event = (%s, %s), want (reversed, in)", reversalEventType, reversalDirection)
	}
	assertRejected(t, "UPDATE finance.cashbook_events SET event_type='rewritten' WHERE transaction_id=$1::uuid", cashbookID)
	assertRejected(t, "DELETE FROM finance.cashbook_events WHERE transaction_id=$1::uuid", cashbookID)
	assertRejected(t, `INSERT INTO finance.cashbook_transactions(
		period_id,transaction_type,direction,amount,currency_code,account_code,
		category_code,description,occurred_at,idempotency_key,reverses_transaction_id,created_by
	) VALUES($1::uuid,'reversal','in',700,'IDR','cash','facility',
		'Second reversal',CURRENT_TIMESTAMP,'cashbook-reversal-duplicate-'||$2,$3::uuid,$4::uuid)`,
		periodID, suffix, cashbookID, disburserID)
	assertRejected(t, "UPDATE finance.cashbook_transactions SET description='rewritten' WHERE id=$1::uuid", cashbookID)
	assertRejected(t, "DELETE FROM finance.cashbook_transactions WHERE id=$1::uuid", cashbookID)
	assertRejected(t, "UPDATE finance.cashbook_transactions SET description='rewritten' WHERE id=$1::uuid", reversalID)

	// Running balances are chronological and partitioned by account/currency.
	var disbursementBalance, reversalBalance string
	balanceQuery := `
		SELECT running_balance::text FROM (
			SELECT id,SUM(CASE WHEN direction='in' THEN amount ELSE -amount END) OVER (
				PARTITION BY account_code,currency_code
				ORDER BY occurred_at,transaction_number
				ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW
			) AS running_balance
			FROM finance.cashbook_transactions WHERE period_id=$1::uuid
		) ledger WHERE id=$2::uuid
	`
	if err := tx.QueryRowContext(ctx, balanceQuery, periodID, cashbookID).Scan(&disbursementBalance); err != nil {
		t.Fatalf("read disbursement running balance: %v", err)
	}
	if err := tx.QueryRowContext(ctx, balanceQuery, periodID, reversalID).Scan(&reversalBalance); err != nil {
		t.Fatalf("read reversal running balance: %v", err)
	}
	if disbursementBalance != "-700" || reversalBalance != "0" {
		t.Fatalf("cashbook running balances = (%s, %s), want (-700, 0)", disbursementBalance, reversalBalance)
	}

	// A request explicitly waiting for evidence may be reviewed and approved, but cannot be disbursed.
	var waitingRequestID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_requests(period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Evidence pending','facility',100,$5::uuid)
		RETURNING id::text`, periodID, planID, revisionID, lineID, chairID).Scan(&waitingRequestID); err != nil {
		t.Fatalf("create waiting-for-evidence request: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", waitingRequestID, chairID); err != nil {
		t.Fatalf("submit waiting-for-evidence request: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", waitingRequestID, requesterID); err != nil {
		t.Fatalf("review waiting-for-evidence request: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", waitingRequestID, disburserID); err != nil {
		t.Fatalf("approve waiting-for-evidence request: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET status='verified',verified_by=$2::uuid,verified_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", waitingRequestID, verifierID); err != nil {
		t.Fatalf("verify waiting-for-evidence request: %v", err)
	}
	assertRejected(t, "UPDATE finance.fund_requests SET status='disbursed',disbursed_by=$2::uuid,disbursed_at=CURRENT_TIMESTAMP,disbursement_reference='PAY-002' WHERE id=$1::uuid", waitingRequestID, waitingDisburserID)

	assertRejected(t, "UPDATE finance.fund_request_events SET reason='rewritten' WHERE id=$1::uuid", eventID)
	assertRejected(t, "DELETE FROM finance.fund_request_events WHERE id=$1::uuid", eventID)
	assertRejected(t, "DELETE FROM finance.fund_requests WHERE id=$1::uuid", requestID)

	var cancelledRequestID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_requests(period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Cancelled draft','facility',50,$5::uuid)
		RETURNING id::text`, periodID, planID, revisionID, lineID, requesterID).Scan(&cancelledRequestID); err != nil {
		t.Fatalf("create cancellable draft request: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_requests SET status='cancelled' WHERE id=$1::uuid", cancelledRequestID); err != nil {
		t.Fatalf("cancel draft request: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO finance.fund_request_events(fund_request_id,period_id,actor_user_id,event_type,after_state,reason)
		VALUES($1::uuid,$2::uuid,$3::uuid,'cancelled','{"status":"cancelled"}'::jsonb,'No longer needed')`,
		cancelledRequestID, periodID, requesterID); err != nil {
		t.Fatalf("record cancellation event: %v", err)
	}
	assertRejected(t, "UPDATE finance.fund_requests SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", cancelledRequestID, requesterID)
}
