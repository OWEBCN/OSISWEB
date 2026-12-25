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

	var actor, period, plan, revision, line, request, evidence, sessionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "finalization_lease_actor_"+suffix).Scan(&actor); err != nil { t.Fatal(err) }
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.periods(period_code,name,starts_on,status) VALUES($1,'Lease takeover test',CURRENT_DATE,'draft') RETURNING id::text
	`, "flt_"+suffix).Scan(&period); err != nil { t.Fatal(err) }
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,created_by)
		VALUES($1::uuid,'organization',$2,'Lease budget',$3::uuid) RETURNING id::text
	`, period, "lease_"+suffix, actor).Scan(&plan); err != nil { t.Fatal(err) }
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by)
		VALUES($1::uuid,$2::uuid,1,'IDR',$3::uuid) RETURNING id::text
	`, plan, period, actor).Scan(&revision); err != nil { t.Fatal(err) }
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_lines(budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount)
		VALUES($1::uuid,$2::uuid,$3::uuid,'receipt','facility','Lease receipt',1000) RETURNING id::text
	`, revision, plan, period).Scan(&line); err != nil { t.Fatal(err) }
	for _, q := range []struct{sql string; args []any}{
		{`UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, []any{revision,actor}},
		{`UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, []any{revision,actor}},
		{`UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, []any{revision,actor}},
	} { if _,err:=db.ExecContext(ctx,q.sql,q.args...);err!=nil{t.Fatalf("advance budget revision: %v",err)} }
	if err:=db.QueryRowContext(ctx,`
		INSERT INTO finance.fund_requests(period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Lease request','facility',500,$5::uuid) RETURNING id::text
	`,period,plan,revision,line,actor).Scan(&request);err!=nil{t.Fatal(err)}
	if err:=db.QueryRowContext(ctx,`
		INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by)
		VALUES($1::uuid,$2::uuid,'Lease receipt',$3::uuid) RETURNING id::text
	`,request,period,actor).Scan(&evidence);err!=nil{t.Fatal(err)}
	if err:=db.QueryRowContext(ctx,`
		INSERT INTO finance.fund_request_evidence_upload_sessions(evidence_id,fund_request_id,period_id,storage_object_id,original_file_name,created_by,expires_at)
		VALUES($1::uuid,$2::uuid,$3::uuid,gen_random_uuid(),'lease.pdf',$4::uuid,CURRENT_TIMESTAMP+INTERVAL '10 minutes') RETURNING id::text
	`,evidence,request,period,actor).Scan(&sessionID);err!=nil{t.Fatal(err)}
	if err := archivePeriodFixture(ctx, db, period); err != nil { t.Fatalf("archive period after finalization lease started: %v", err) }

	rejected:=auditlog.Event{ActorUserID:actor,ActorType:auditlog.ActorUser,Action:"finance.evidence.finalization.rejected",Outcome:auditlog.OutcomeFailure,ReasonCode:"content_rejected"}
	if err:=h.releaseFinalizationLease(ctx,sessionID,postArchiveToken,rejected);err==nil{t.Fatal("archived period allowed scanner lease release/retry")}
	if err:=h.finishFinalization(ctx,sessionID,postArchiveToken,rejected,func(tx *sql.Tx)error{
		res,err:=tx.ExecContext(ctx,`
			UPDATE finance.fund_request_evidence_upload_sessions
			SET state='rejected',failure_code='content_rejected',
			    finalization_token=NULL,finalization_lease_until=NULL,finalization_started_at=NULL
			WHERE id=$1::uuid AND state='finalizing' AND finalization_token=$2::uuid
		`,sessionID,postArchiveToken)
		if err!=nil{return err}
		n,err:=res.RowsAffected()
		if err==nil&&n!=1{return fmt.Errorf("terminal rejection updated %d sessions",n)}
		return err
	});err!=nil{t.Fatalf("in-flight scanner rejection could not finish after archive: %v",err)}
	var archivedState string
	if err:=db.QueryRowContext(ctx,`SELECT state FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid`,sessionID).Scan(&archivedState);err!=nil{t.Fatal(err)}
	if archivedState!="rejected"{t.Fatalf("archived in-flight scan state=%q, want rejected",archivedState)}
	var rejectedAudits int
	if err:=db.QueryRowContext(ctx,`
		SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid
		  AND action='finance.evidence.finalization.rejected'
		  AND entity_type='finance_evidence_upload_session' AND entity_id=$2::uuid
		  AND reason_code='content_rejected' AND outcome='failure'
	`,actor,sessionID).Scan(&rejectedAudits);err!=nil{t.Fatal(err)}
	if rejectedAudits!=1{t.Fatalf("rejection audit count=%d, want 1",rejectedAudits)}
}
