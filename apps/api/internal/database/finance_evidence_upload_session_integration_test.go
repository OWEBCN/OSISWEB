package database

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/evidencescan"
)

func TestFinanceEvidenceUploadSessionDatabaseLifecycle(t *testing.T) {
	db := openAuditIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin upload session lifecycle transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var userID, periodID, planID, revisionID, lineID, requestID, evidenceID string
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text",
		"upload_session_"+suffix,
	).Scan(&userID); err != nil {
		t.Fatalf("create test user: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO organization.periods(period_code,name,starts_on,status) VALUES($1,'Upload session lifecycle test',CURRENT_DATE,'draft') RETURNING id::text",
		"upl_"+suffix,
	).Scan(&periodID); err != nil {
		t.Fatalf("create test period: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,created_by) VALUES($1::uuid,'organization','upload-session','Upload session budget',$2::uuid) RETURNING id::text",
		periodID, userID,
	).Scan(&planID); err != nil {
		t.Fatalf("create budget plan: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by) VALUES($1::uuid,$2::uuid,1,'IDR',$3::uuid) RETURNING id::text",
		planID, periodID, userID,
	).Scan(&revisionID); err != nil {
		t.Fatalf("create budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO finance.budget_lines(budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount) VALUES($1::uuid,$2::uuid,$3::uuid,'receipt','facility','Receipt evidence',1000) RETURNING id::text",
		revisionID, planID, periodID,
	).Scan(&lineID); err != nil {
		t.Fatalf("create budget line: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		revisionID, userID,
	); err != nil {
		t.Fatalf("submit budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		revisionID, userID,
	); err != nil {
		t.Fatalf("review budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		revisionID, userID,
	); err != nil {
		t.Fatalf("approve budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_requests(period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Upload session lifecycle','facility',500,$5::uuid)
		RETURNING id::text
	`, periodID, planID, revisionID, lineID, userID).Scan(&requestID); err != nil {
		t.Fatalf("create fund request: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by) VALUES($1::uuid,$2::uuid,'Receipt',$3::uuid) RETURNING id::text",
		requestID, periodID, userID,
	).Scan(&evidenceID); err != nil {
		t.Fatalf("create evidence item: %v", err)
	}

	assertRejected := func(name, query string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, "SAVEPOINT upload_session_guard"); err != nil {
			t.Fatalf("%s: create savepoint: %v", name, err)
		}
		_, operationErr := tx.ExecContext(ctx, query, args...)
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT upload_session_guard"); err != nil {
			t.Fatalf("%s: rollback savepoint: %v", name, err)
		}
		if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT upload_session_guard"); err != nil {
			t.Fatalf("%s: release savepoint: %v", name, err)
		}
		if operationErr == nil {
			t.Fatalf("%s: expected upload session guard to reject operation", name)
		}
	}

	const objectID = "11111111-1111-4111-8111-111111111111"
	const sessionID = "22222222-2222-4222-8222-222222222222"
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO finance.fund_request_evidence_upload_sessions(
			id,evidence_id,fund_request_id,period_id,storage_object_id,original_file_name,created_by,expires_at
		) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,'receipt.pdf',$6::uuid,CURRENT_TIMESTAMP+INTERVAL '10 minutes')
	`, sessionID, evidenceID, requestID, periodID, objectID, userID); err != nil {
		t.Fatalf("create upload session in created state: %v", err)
	}

	assertRejected("created cannot skip directly to completed",
		"UPDATE finance.fund_request_evidence_upload_sessions SET state='completed',completed_version_id=gen_random_uuid() WHERE id=$1::uuid",
		sessionID)
	assertRejected("finalizing requires a lease",
		"UPDATE finance.fund_request_evidence_upload_sessions SET state='finalizing' WHERE id=$1::uuid",
		sessionID)

	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.fund_request_evidence_upload_sessions SET state='uploaded',uploaded_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		sessionID,
	); err != nil {
		t.Fatalf("transition created to uploaded: %v", err)
	}
	assertRejected("finalizing requires a period-bound start timestamp",
		`UPDATE finance.fund_request_evidence_upload_sessions
		 SET state='finalizing',finalization_token='33333333-3333-4333-8333-333333333333'::uuid,
		     finalization_lease_until=CURRENT_TIMESTAMP+INTERVAL '2 minutes'
		 WHERE id=$1::uuid`,
		sessionID)

	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state='finalizing',finalization_token='33333333-3333-4333-8333-333333333333'::uuid,
		    finalization_lease_until=CURRENT_TIMESTAMP+INTERVAL '2 minutes',
		    finalization_started_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, sessionID); err != nil {
		t.Fatalf("transition uploaded to finalizing with period-bound lease: %v", err)
	}
	assertRejected("finalization start timestamp is immutable for a lease",
		`UPDATE finance.fund_request_evidence_upload_sessions
		 SET finalization_started_at=CURRENT_TIMESTAMP+INTERVAL '1 second'
		 WHERE id=$1::uuid`,
		sessionID)
	const rejectedObjectID = "66666666-6666-4666-8666-666666666666"
	const rejectedSessionID = "77777777-7777-4777-8777-777777777777"
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO finance.fund_request_evidence_upload_sessions(
			id,evidence_id,fund_request_id,period_id,storage_object_id,original_file_name,created_by,expires_at
		) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,'rejected.pdf',$6::uuid,CURRENT_TIMESTAMP+INTERVAL '10 minutes')
	`, rejectedSessionID, evidenceID, requestID, periodID, rejectedObjectID, userID); err != nil {
		t.Fatalf("create second upload session before archival: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state='uploaded',uploaded_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, rejectedSessionID); err != nil {
		t.Fatalf("mark second upload session uploaded: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state='finalizing',finalization_token='88888888-8888-4888-8888-888888888888'::uuid,
		    finalization_lease_until=CURRENT_TIMESTAMP+INTERVAL '2 minutes',
		    finalization_started_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, rejectedSessionID); err != nil {
		t.Fatalf("start second scanner lease before archival: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE organization.periods SET status='archived' WHERE id=$1::uuid", periodID); err != nil {
		t.Fatalf("archive period while scanner lease is in flight: %v", err)
	}

	var versionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence_versions(
			evidence_id,fund_request_id,period_id,version_number,storage_object_id,
			original_file_name,media_type,byte_size,checksum_sha256,uploaded_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,1,$4::uuid,'receipt.pdf','application/pdf',1234,repeat('a',64),$5::uuid)
		RETURNING id::text
	`, evidenceID, requestID, periodID, objectID, userID).Scan(&versionID); err != nil {
		t.Fatalf("create evidence version for completed session: %v", err)
	}
	if err := evidencescan.RecordTerminalResult(ctx, tx, versionID, evidencescan.VerdictClean); err != nil {
		t.Fatalf("record in-flight terminal scan after archival: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.fund_request_evidence_upload_sessions SET state='completed',completed_version_id=$2::uuid,finalization_token=NULL,finalization_lease_until=NULL,finalization_started_at=NULL WHERE id=$1::uuid",
		sessionID, versionID,
	); err != nil {
		t.Fatalf("transition finalizing to completed after archival: %v", err)
	}
	var rejectedVersionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence_versions(
			evidence_id,fund_request_id,period_id,version_number,storage_object_id,
			original_file_name,media_type,byte_size,checksum_sha256,uploaded_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,2,$4::uuid,'rejected.pdf','application/pdf',2345,repeat('b',64),$5::uuid)
		RETURNING id::text
	`, evidenceID, requestID, periodID, rejectedObjectID, userID).Scan(&rejectedVersionID); err != nil {
		t.Fatalf("create second evidence version for rejected scan after archival: %v", err)
	}
	if err := evidencescan.RecordTerminalResult(ctx, tx, rejectedVersionID, evidencescan.VerdictRejected); err != nil {
		t.Fatalf("record in-flight rejected scan after archival: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state='rejected',failure_code='malware_detected',
		    finalization_token=NULL,finalization_lease_until=NULL,finalization_started_at=NULL
		WHERE id=$1::uuid
	`, rejectedSessionID); err != nil {
		t.Fatalf("transition second finalizing session to rejected after archival: %v", err)
	}
	var actorType, actorLabel, action string
	if err := tx.QueryRowContext(ctx, `
		SELECT actor_type,actor_label,action
		FROM audit.events
		WHERE entity_type='finance_evidence_version' AND entity_id=$1::uuid
	`, rejectedVersionID).Scan(&actorType, &actorLabel, &action); err != nil {
		t.Fatalf("read rejected terminal scan audit after archival: %v", err)
	}
	if actorType != "system" || actorLabel != evidencescan.ScannerActorLabel || action != "finance.evidence.scan.rejected" {
		t.Fatalf("unexpected rejected scan audit after archival: type=%q label=%q action=%q", actorType, actorLabel, action)
	}

	assertRejected("completed session is immutable",
		"UPDATE finance.fund_request_evidence_upload_sessions SET original_file_name='changed.pdf' WHERE id=$1::uuid",
		sessionID)
	assertRejected("completed session cannot be deleted",
		"DELETE FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid",
		sessionID)
	assertRejected("upload session history cannot be truncated",
		"TRUNCATE finance.fund_request_evidence_upload_sessions")

	const expiredSessionID = "44444444-4444-4444-8444-444444444444"
	const expiredObjectID = "55555555-5555-4555-8555-555555555555"
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO finance.fund_request_evidence_upload_sessions(
			id,evidence_id,fund_request_id,period_id,storage_object_id,original_file_name,created_by,expires_at
		) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,'unused.pdf',$6::uuid,CURRENT_TIMESTAMP+INTERVAL '10 minutes')
	`, expiredSessionID, evidenceID, requestID, periodID, expiredObjectID, userID); err != nil {
		t.Fatalf("create second upload session: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE finance.fund_request_evidence_upload_sessions SET state='expired',failure_code='session_expired' WHERE id=$1::uuid",
		expiredSessionID,
	); err != nil {
		t.Fatalf("expire unused upload session: %v", err)
	}
	assertRejected("expired session is immutable",
		"UPDATE finance.fund_request_evidence_upload_sessions SET failure_code='rewritten' WHERE id=$1::uuid",
		expiredSessionID)
}
