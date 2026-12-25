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
	if err := archivePeriodFixtureTx(ctx, tx, periodID); err != nil {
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
