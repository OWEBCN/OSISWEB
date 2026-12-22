package database

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/evidencescan"
)

func TestFinanceEvidenceInsertLifecycleFollowsFundRequestState(t *testing.T) {
	db := openAuditIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin finance evidence lifecycle transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var id string
		if err := tx.QueryRowContext(ctx,
			"INSERT INTO identity.users (username,password_hash,status) VALUES ($1,'integration-test-only-placeholder','active') RETURNING id::text",
			prefix+"_"+suffix,
		).Scan(&id); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return id
	}
	requesterID := createUser("evidence_lifecycle_requester")
	reviewerID := createUser("evidence_lifecycle_reviewer")
	approverID := createUser("evidence_lifecycle_approver")

	var periodID, planID, revisionID, lineID, requestID string
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO organization.periods (period_code,name,starts_on,status) VALUES ($1,'Evidence lifecycle integration test',CURRENT_DATE,'draft') RETURNING id::text",
		"evl_"+suffix,
	).Scan(&periodID); err != nil {
		t.Fatalf("create test period: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO finance.budget_plans (period_id,scope_type,plan_key,title,created_by) VALUES ($1::uuid,'organization','evidence-lifecycle','Evidence lifecycle budget',$2::uuid) RETURNING id::text",
		periodID, requesterID,
	).Scan(&planID); err != nil {
		t.Fatalf("create budget plan: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO finance.budget_revisions (budget_plan_id,period_id,revision_number,currency_code,created_by) VALUES ($1::uuid,$2::uuid,1,'IDR',$3::uuid) RETURNING id::text",
		planID, periodID, requesterID,
	).Scan(&revisionID); err != nil {
		t.Fatalf("create budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO finance.budget_lines (budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount) VALUES ($1::uuid,$2::uuid,$3::uuid,'evidence','facility','Evidence lifecycle',1000) RETURNING id::text",
		revisionID, planID, periodID,
	).Scan(&lineID); err != nil {
		t.Fatalf("create budget line: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		revisionID, requesterID,
	); err != nil {
		t.Fatalf("submit budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		revisionID, reviewerID,
	); err != nil {
		t.Fatalf("review budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		revisionID, approverID,
	); err != nil {
		t.Fatalf("approve budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO finance.fund_requests(period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Evidence lifecycle request','facility',500,$5::uuid) RETURNING id::text",
		periodID, planID, revisionID, lineID, requesterID,
	).Scan(&requestID); err != nil {
		t.Fatalf("create fund request: %v", err)
	}

	assertRejected := func(name, query string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, "SAVEPOINT evidence_lifecycle_guard"); err != nil {
			t.Fatalf("%s: create savepoint: %v", name, err)
		}
		_, operationErr := tx.ExecContext(ctx, query, args...)
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT evidence_lifecycle_guard"); err != nil {
			t.Fatalf("%s: rollback savepoint: %v", name, err)
		}
		if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT evidence_lifecycle_guard"); err != nil {
			t.Fatalf("%s: release savepoint: %v", name, err)
		}
		if operationErr == nil {
			t.Fatalf("%s: expected database lifecycle guard to reject the operation", name)
		}
	}

	var evidenceID, versionID string
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by) VALUES($1::uuid,$2::uuid,'Receipt',$3::uuid) RETURNING id::text",
		requestID, periodID, requesterID,
	).Scan(&evidenceID); err != nil {
		t.Fatalf("create evidence item while draft and waiting: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence_versions(
		 evidence_id,fund_request_id,period_id,version_number,storage_object_id,
		 original_file_name,media_type,byte_size,checksum_sha256,uploaded_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,1,gen_random_uuid(),'receipt.pdf',
		 'application/pdf',1234,repeat('a',64),$4::uuid) RETURNING id::text
	`, evidenceID, requestID, periodID, requesterID).Scan(&versionID); err != nil {
		t.Fatalf("create evidence version while draft and waiting: %v", err)
	}
	if err := evidencescan.RecordTerminalResult(ctx, tx, versionID, evidencescan.VerdictClean); err != nil {
		t.Fatalf("record clean scan result: %v", err)
	}
	var auditActorType, auditActorLabel, auditAction string
	if err := tx.QueryRowContext(ctx, `
		SELECT actor_type,actor_label,action
		FROM audit.events
		WHERE entity_type='finance_evidence_version' AND entity_id=$1::uuid
	`, versionID).Scan(&auditActorType, &auditActorLabel, &auditAction); err != nil {
		t.Fatalf("read terminal scan audit event: %v", err)
	}
	if auditActorType != "system" || auditActorLabel != evidencescan.ScannerActorLabel || auditAction != "finance.evidence.scan.clean" {
		t.Fatalf("unexpected terminal scan audit provenance: type=%q label=%q action=%q", auditActorType, auditActorLabel, auditAction)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.fund_requests SET evidence_status='provided' WHERE id=$1::uuid", requestID,
	); err != nil {
		t.Fatalf("mark clean evidence provided: %v", err)
	}

	assertRejected("new evidence item after evidence is provided",
		"INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by) VALUES($1::uuid,$2::uuid,'Late receipt',$3::uuid)",
		requestID, periodID, requesterID)
	assertRejected("new evidence version after evidence is provided",
		"INSERT INTO finance.fund_request_evidence_versions(evidence_id,fund_request_id,period_id,version_number,storage_object_id,original_file_name,media_type,byte_size,checksum_sha256,uploaded_by) VALUES($1::uuid,$2::uuid,$3::uuid,2,gen_random_uuid(),'receipt-v2.pdf','application/pdf',1234,repeat('b',64),$4::uuid)",
		evidenceID, requestID, periodID, requesterID)

	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.fund_requests SET evidence_status='waiting_for_evidence' WHERE id=$1::uuid", requestID,
	); err != nil {
		t.Fatalf("reopen evidence requirement while draft: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.fund_requests SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		requestID, requesterID,
	); err != nil {
		t.Fatalf("submit fund request: %v", err)
	}
	assertRejected("new evidence item after submission",
		"INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by) VALUES($1::uuid,$2::uuid,'Submitted receipt',$3::uuid)",
		requestID, periodID, requesterID)
	assertRejected("new evidence version after submission",
		"INSERT INTO finance.fund_request_evidence_versions(evidence_id,fund_request_id,period_id,version_number,storage_object_id,original_file_name,media_type,byte_size,checksum_sha256,uploaded_by) VALUES($1::uuid,$2::uuid,$3::uuid,2,gen_random_uuid(),'submitted-v2.pdf','application/pdf',1234,repeat('c',64),$4::uuid)",
		evidenceID, requestID, periodID, requesterID)

	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.fund_requests SET status='revision_required',reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		requestID, reviewerID,
	); err != nil {
		t.Fatalf("request changes: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence_versions(
		 evidence_id,fund_request_id,period_id,version_number,storage_object_id,
		 original_file_name,media_type,byte_size,checksum_sha256,uploaded_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,2,gen_random_uuid(),'corrected-receipt.pdf',
		 'application/pdf',1234,repeat('d',64),$4::uuid) RETURNING id::text
	`, evidenceID, requestID, periodID, requesterID).Scan(&versionID); err != nil {
		t.Fatalf("allow new evidence version after request is returned for revision: %v", err)
	}

	// A direct SQL terminal transition must receive the same immutable audit
	// event; the trigger, not only the Go helper, owns this invariant.
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_request_evidence_versions
		SET scan_status='rejected',
		    scanned_by=NULL,
		    scanned_actor_type='system',
		    scanned_actor_label=$2,
		    scanned_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, versionID, evidencescan.ScannerActorLabel); err != nil {
		t.Fatalf("direct SQL terminal scan transition: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT actor_type,actor_label,action
		FROM audit.events
		WHERE entity_type='finance_evidence_version' AND entity_id=$1::uuid
	`, versionID).Scan(&auditActorType, &auditActorLabel, &auditAction); err != nil {
		t.Fatalf("read direct SQL terminal scan audit event: %v", err)
	}
	if auditActorType != "system" || auditActorLabel != evidencescan.ScannerActorLabel || auditAction != "finance.evidence.scan.rejected" {
		t.Fatalf("unexpected direct SQL audit provenance: type=%q label=%q action=%q", auditActorType, auditActorLabel, auditAction)
	}
}
