package evidenceupload

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

func TestFinalizationLeaseTakeoverRejectsStaleWorkerAndAuditsCurrentReleaseOnce(t *testing.T) {
	db := openEvidencePeriodLockTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID, periodID, planID, revisionID, lineID, requestID, evidenceID, uploadSessionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "finalization_lease_actor_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create finalization actor: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.periods(period_code,name,starts_on,status)
		VALUES($1,'Finalization lease takeover integration test',CURRENT_DATE,'draft')
		RETURNING id::text
	`, "flt_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create finalization period: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,created_by)
		VALUES($1::uuid,'organization',$2,'Finalization lease budget',$3::uuid)
		RETURNING id::text
	`, periodID, "finalization_lease_"+suffix, actorID).Scan(&planID); err != nil {
		t.Fatalf("create budget plan: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by)
		VALUES($1::uuid,$2::uuid,1,'IDR',$3::uuid)
		RETURNING id::text
	`, planID, periodID, actorID).Scan(&revisionID); err != nil {
		t.Fatalf("create budget revision: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_lines(
			budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount
		) VALUES($1::uuid,$2::uuid,$3::uuid,'receipt','facility','Finalization lease receipt',1000)
		RETURNING id::text
	`, revisionID, planID, periodID).Scan(&lineID); err != nil {
		t.Fatalf("create budget line: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, actorID); err != nil {
		t.Fatalf("submit budget revision: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, actorID); err != nil {
		t.Fatalf("review budget revision: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, actorID); err != nil {
		t.Fatalf("approve budget revision: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.fund_requests(
			period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Finalization lease request','facility',500,$5::uuid)
		RETURNING id::text
	`, periodID, planID, revisionID, lineID, actorID).Scan(&requestID); err != nil {
		t.Fatalf("create fund request: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by)
		VALUES($1::uuid,$2::uuid,'Finalization lease receipt',$3::uuid)
		RETURNING id::text
	`, requestID, periodID, actorID).Scan(&evidenceID); err != nil {
		t.Fatalf("create evidence: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence_upload_sessions(
			evidence_id,fund_request_id,period_id,storage_object_id,original_file_name,created_by,expires_at
		) VALUES($1::uuid,$2::uuid,$3::uuid,gen_random_uuid(),'lease-receipt.pdf',$4::uuid,CURRENT_TIMESTAMP+INTERVAL '10 minutes')
		RETURNING id::text
	`, evidenceID, requestID, periodID, actorID).Scan(&uploadSessionID); err != nil {
		t.Fatalf("create upload session: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state='uploaded',uploaded_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, uploadSessionID); err != nil {
		t.Fatalf("mark upload session uploaded: %v", err)
	}

	const oldToken = "11111111-1111-4111-8111-111111111111"
	const newToken = "22222222-2222-4222-8222-222222222222"
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state='finalizing',finalization_token=$2::uuid,
		    finalization_lease_until=clock_timestamp()-INTERVAL '1 second',
		    finalization_started_at=clock_timestamp()-INTERVAL '3 minutes'
		WHERE id=$1::uuid
	`, uploadSessionID, oldToken); err != nil {
		t.Fatalf("start first finalization lease: %v", err)
	}

	// Simulate a new worker taking over only after the previous lease expires.
	result, err := db.ExecContext(ctx, `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET finalization_token=$2::uuid,
		    finalization_lease_until=clock_timestamp()+INTERVAL '3 minutes',
		    finalization_started_at=clock_timestamp()
		WHERE id=$1::uuid AND state='finalizing'
		  AND finalization_token=$3::uuid
		  AND finalization_lease_until<=clock_timestamp()
	`, uploadSessionID, newToken, oldToken)
	if err != nil {
		t.Fatalf("take over expired finalization lease: %v", err)
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		t.Fatalf("lease takeover affected=%d err=%v, want exactly one row", affected, err)
	}

	handler := &Handler{db: db}
	staleEvent := auditlog.Event{
		ActorUserID: actorID,
		ActorType: auditlog.ActorUser,
		Action: "finance.evidence.finalization.completed",
		Outcome: auditlog.OutcomeSuccess,
	}
	mutated := false
	staleFinish := handler.finishFinalization(ctx, uploadSessionID, oldToken, staleEvent, func(tx *sql.Tx) error {
		mutated = true
		_, err := tx.ExecContext(ctx, `
			UPDATE finance.fund_request_evidence_upload_sessions
			SET state='completed',finalization_token=NULL,finalization_lease_until=NULL,finalization_started_at=NULL
			WHERE id=$1::uuid
		`, uploadSessionID)
		return err
	})
	if staleFinish == nil || mutated {
		t.Fatalf("stale worker finish error=%v mutated=%v, want lease mismatch without mutation", staleFinish, mutated)
	}
	staleReleaseEvent := auditlog.Event{
		ActorUserID: actorID,
		ActorType: auditlog.ActorUser,
		Action: "finance.evidence.finalization.failed",
		Outcome: auditlog.OutcomeFailure,
		ReasonCode: "verification_unavailable",
	}
	if err := handler.releaseFinalizationLease(ctx, uploadSessionID, oldToken, staleReleaseEvent); err == nil {
		t.Fatal("stale worker released the replacement worker's lease")
	}

	var state, persistedToken string
	if err := db.QueryRowContext(ctx, `
		SELECT state,finalization_token::text
		FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid
	`, uploadSessionID).Scan(&state, &persistedToken); err != nil {
		t.Fatalf("read session after stale worker attempts: %v", err)
	}
	if state != "finalizing" || persistedToken != newToken {
		t.Fatalf("stale worker altered current lease: state=%q token=%q", state, persistedToken)
	}

	currentReleaseEvent := auditlog.Event{
		ActorUserID: actorID,
		ActorType: auditlog.ActorUser,
		Action: "finance.evidence.finalization.failed",
		Outcome: auditlog.OutcomeFailure,
		ReasonCode: "verification_unavailable",
	}
	if err := handler.releaseFinalizationLease(ctx, uploadSessionID, newToken, currentReleaseEvent); err != nil {
		t.Fatalf("current worker failed to release its own lease: %v", err)
	}
	if err := handler.releaseFinalizationLease(ctx, uploadSessionID, newToken, currentReleaseEvent); err == nil {
		t.Fatal("same finalization lease was released more than once")
	}

	var finalState string
	var finalToken, finalLease, finalStarted sql.NullString
	if err := db.QueryRowContext(ctx, `
		SELECT state,finalization_token::text,
		       finalization_lease_until::text,finalization_started_at::text
		FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid
	`, uploadSessionID).Scan(&finalState, &finalToken, &finalLease, &finalStarted); err != nil {
		t.Fatalf("read session after current lease release: %v", err)
	}
	if finalState != "uploaded" || finalToken.Valid || finalLease.Valid || finalStarted.Valid {
		t.Fatalf("released lease state=%q token=%v lease=%v started=%v, want uploaded with cleared lease fields",
			finalState, finalToken, finalLease, finalStarted)
	}
	var failureAuditCount, successAuditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.evidence.finalization.failed'
		  AND entity_type='finance_evidence_upload_session' AND entity_id=$2::uuid
		  AND reason_code='verification_unavailable' AND outcome='failure'
	`, actorID, uploadSessionID).Scan(&failureAuditCount); err != nil {
		t.Fatalf("count current worker failure audit: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.evidence.finalization.completed'
		  AND entity_type='finance_evidence_upload_session' AND entity_id=$2::uuid
	`, actorID, uploadSessionID).Scan(&successAuditCount); err != nil {
		t.Fatalf("count stale success audit: %v", err)
	}
	if failureAuditCount != 1 || successAuditCount != 0 {
		t.Fatalf("lease audit counts failure=%d success=%d, want exactly 1 and 0", failureAuditCount, successAuditCount)
	}
}
