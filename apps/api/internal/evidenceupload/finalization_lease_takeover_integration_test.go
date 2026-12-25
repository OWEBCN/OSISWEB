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
	if _,err:=db.ExecContext(ctx,`UPDATE finance.fund_request_evidence_upload_sessions SET state='uploaded',uploaded_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,sessionID);err!=nil{t.Fatal(err)}

	const staleToken="11111111-1111-4111-8111-111111111111"
	const activeToken="22222222-2222-4222-8222-222222222222"
	if _,err:=db.ExecContext(ctx,`
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state='finalizing',finalization_token=$2::uuid,
		    finalization_lease_until=clock_timestamp()-INTERVAL '1 second',
		    finalization_started_at=clock_timestamp()-INTERVAL '3 minutes'
		WHERE id=$1::uuid
	`,sessionID,staleToken);err!=nil{t.Fatal(err)}
	res,err:=db.ExecContext(ctx,`
		UPDATE finance.fund_request_evidence_upload_sessions
		SET finalization_token=$2::uuid,finalization_lease_until=clock_timestamp()+INTERVAL '3 minutes',
		    finalization_started_at=clock_timestamp()
		WHERE id=$1::uuid AND state='finalizing' AND finalization_token=$3::uuid
		  AND finalization_lease_until<=clock_timestamp()
	`,sessionID,activeToken,staleToken)
	if err!=nil{t.Fatal(err)}
	if n,err:=res.RowsAffected();err!=nil||n!=1{t.Fatalf("takeover affected=%d err=%v",n,err)}

	h:=&Handler{db:db}
	staleSuccess:=auditlog.Event{ActorUserID:actor,ActorType:auditlog.ActorUser,Action:"finance.evidence.finalization.completed",Outcome:auditlog.OutcomeSuccess}
	mutated:=false
	err=h.finishFinalization(ctx,sessionID,staleToken,staleSuccess,func(tx *sql.Tx)error{
		mutated=true
		_,e:=tx.ExecContext(ctx,`UPDATE finance.fund_request_evidence_upload_sessions SET state='completed' WHERE id=$1::uuid`,sessionID)
		return e
	})
	if err==nil||mutated{t.Fatalf("stale finish err=%v mutated=%v, expected fenced lease rejection",err,mutated)}
	failure:=auditlog.Event{ActorUserID:actor,ActorType:auditlog.ActorUser,Action:"finance.evidence.finalization.failed",Outcome:auditlog.OutcomeFailure,ReasonCode:"verification_unavailable"}
	if err:=h.releaseFinalizationLease(ctx,sessionID,staleToken,failure);err==nil{t.Fatal("stale worker released replacement lease")}

	var state,token string
	if err:=db.QueryRowContext(ctx,`SELECT state,finalization_token::text FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid`,sessionID).Scan(&state,&token);err!=nil{t.Fatal(err)}
	if state!="finalizing"||token!=activeToken{t.Fatalf("stale worker changed lease: state=%q token=%q",state,token)}
	if err:=h.releaseFinalizationLease(ctx,sessionID,activeToken,failure);err!=nil{t.Fatalf("active lease release failed: %v",err)}
	if err:=h.releaseFinalizationLease(ctx,sessionID,activeToken,failure);err==nil{t.Fatal("same lease released twice")}

	var finalState string
	var finalToken,finalLease,finalStarted sql.NullString
	if err:=db.QueryRowContext(ctx,`
		SELECT state,finalization_token::text,finalization_lease_until::text,finalization_started_at::text
		FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid
	`,sessionID).Scan(&finalState,&finalToken,&finalLease,&finalStarted);err!=nil{t.Fatal(err)}
	if finalState!="uploaded"||finalToken.Valid||finalLease.Valid||finalStarted.Valid{t.Fatalf("released session retained lease fields: %q %v %v %v",finalState,finalToken,finalLease,finalStarted)}
	var failures,successes int
	if err:=db.QueryRowContext(ctx,`
		SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='finance.evidence.finalization.failed'
		  AND entity_type='finance_evidence_upload_session' AND entity_id=$2::uuid
		  AND reason_code='verification_unavailable' AND outcome='failure'
	`,actor,sessionID).Scan(&failures);err!=nil{t.Fatal(err)}
	if err:=db.QueryRowContext(ctx,`
		SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='finance.evidence.finalization.completed'
		  AND entity_type='finance_evidence_upload_session' AND entity_id=$2::uuid
	`,actor,sessionID).Scan(&successes);err!=nil{t.Fatal(err)}
	if failures!=1||successes!=0{t.Fatalf("audit counts failure=%d success=%d, want 1 and 0",failures,successes)}

	// A scanner rejection from the exact lease started before archival is a
	// terminal security result, not a new business write. It must be recorded
	// after closure, while lease release/retry must remain forbidden.
	const postArchiveToken="33333333-3333-4333-8333-333333333333"
	if _,err:=db.ExecContext(ctx,`
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state='finalizing',finalization_token=$2::uuid,
		    finalization_lease_until=clock_timestamp()+INTERVAL '3 minutes',
		    finalization_started_at=clock_timestamp()
		WHERE id=$1::uuid AND state='uploaded'
	`,sessionID,postArchiveToken);err!=nil{t.Fatal(err)}
	if _,err:=db.ExecContext(ctx,`UPDATE organization.periods SET status='archived' WHERE id=$1::uuid`,period);err!=nil{t.Fatalf("archive period after finalization lease started: %v",err)}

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
