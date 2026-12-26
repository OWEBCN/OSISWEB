package operations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type financeReportPrepareInput struct {
	ReportKey string `json:"report_key"`
	Title string `json:"title"`
	ChangeReason string `json:"change_reason"`
}
type financeReportReviewInput struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}
type financeReportDecisionInput struct {
	Decision string `json:"decision"`
	Reason string `json:"reason"`
}

func (h *Handler) listFinanceReports(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	limit,offset,valid:=financeReportListPagination(r)
	if !valid { writeOperationsError(w,http.StatusBadRequest); return }
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT r.id::text,r.report_key,r.title,r.created_at::text,
		       v.id::text,v.version_number,v.status,v.created_at::text
		FROM finance.reports r
		LEFT JOIN LATERAL (
		  SELECT id,version_number,status,created_at
		  FROM finance.report_versions
		  WHERE report_id=r.id AND period_id=r.period_id
		  ORDER BY version_number DESC LIMIT 1
		) v ON TRUE
		WHERE r.period_id=$1::uuid
		ORDER BY r.created_at DESC,r.id
		LIMIT $2 OFFSET $3
	`, scope.PeriodID,limit+1,offset)
	if err != nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer rows.Close()
	items:=make([]map[string]any,0,limit+1)
	for rows.Next() {
		var id,key,title,created string
		var versionID,status,versionCreated sql.NullString
		var versionNumber sql.NullInt64
		if err:=rows.Scan(&id,&key,&title,&created,&versionID,&versionNumber,&status,&versionCreated);err!=nil { writeOperationsError(w,503);return }
		item:=map[string]any{"id":id,"report_key":key,"title":title,"created_at":created}
		if versionID.Valid { item["latest_version_id"]=versionID.String;item["latest_version_number"]=versionNumber.Int64;item["latest_status"]=status.String;item["latest_version_created_at"]=versionCreated.String }
		items=append(items,item)
	}
	if rows.Err()!=nil { writeOperationsError(w,503);return }
	hasMore:=len(items)>limit
	if hasMore { items=items[:limit] }
	writeOperationsJSON(w,200,map[string]any{"period_id":scope.PeriodID,"items":items,"limit":limit,"offset":offset,"has_more":hasMore})
}

func financeReportListPagination(r *http.Request) (limit,offset int,ok bool) {
	limit,offset=100,0
	query:=r.URL.Query()
	if len(query["limit"])>1||len(query["offset"])>1{return 0,0,false}
	if raw:=query.Get("limit");raw!="" { parsed,err:=strconv.Atoi(raw);if err!=nil||parsed<1||parsed>100{return 0,0,false};limit=parsed }
	if raw:=query.Get("offset");raw!="" { parsed,err:=strconv.Atoi(raw);if err!=nil||parsed<0||parsed>10000{return 0,0,false};offset=parsed }
	return limit,offset,true
}

func (h *Handler) listFinanceReportVersions(w http.ResponseWriter,r *http.Request) {
	w.Header().Set("Cache-Control","no-store")
	scope,ok:=authz.ScopeFromContext(r.Context());reportID:=strings.TrimSpace(r.PathValue("reportID"))
	if !ok||scope.Type!=authz.ScopePeriod||!validOperationsUUID(scope.PeriodID)||!validOperationsUUID(reportID){writeOperationsError(w,400);return}
	limit,offset,valid:=financeReportListPagination(r);if !valid{writeOperationsError(w,400);return}
	rows,err:=h.db.QueryContext(r.Context(),`
		SELECT id::text,version_number,status,change_reason,created_by::text,created_at::text,
		       submitted_by::text,submitted_at::text,reviewed_by::text,reviewed_at::text,
		       decided_by::text,decided_at::text,report_data
		FROM finance.report_versions
		WHERE report_id=$1::uuid AND period_id=$2::uuid
		ORDER BY version_number DESC LIMIT $3 OFFSET $4
	`,reportID,scope.PeriodID,limit+1,offset)
	if err!=nil{writeOperationsError(w,503);return};defer rows.Close()
	items:=make([]map[string]any,0,limit+1)
	for rows.Next(){
		var id,status,reason,creator,created string
		var number int
		var submittedBy,submittedAt,reviewedBy,reviewedAt,decidedBy,decidedAt sql.NullString
		var data []byte
		if err:=rows.Scan(&id,&number,&status,&reason,&creator,&created,&submittedBy,&submittedAt,&reviewedBy,&reviewedAt,&decidedBy,&decidedAt,&data);err!=nil{writeOperationsError(w,503);return}
		var snapshot any;if err:=json.Unmarshal(data,&snapshot);err!=nil{writeOperationsError(w,503);return}
		item:=map[string]any{"id":id,"version_number":number,"status":status,"change_reason":reason,"created_by":creator,"created_at":created,"report_data":snapshot}
		if submittedBy.Valid{item["submitted_by"]=submittedBy.String};if submittedAt.Valid{item["submitted_at"]=submittedAt.String}
		if reviewedBy.Valid{item["reviewed_by"]=reviewedBy.String};if reviewedAt.Valid{item["reviewed_at"]=reviewedAt.String}
		if decidedBy.Valid{item["decided_by"]=decidedBy.String};if decidedAt.Valid{item["decided_at"]=decidedAt.String}
		items=append(items,item)
	}
	if rows.Err()!=nil{writeOperationsError(w,503);return}
	hasMore:=len(items)>limit;if hasMore{items=items[:limit]}
	if len(items)==0{writeOperationsError(w,404);return}
	writeOperationsJSON(w,200,map[string]any{"report_id":reportID,"period_id":scope.PeriodID,"items":items,"limit":limit,"offset":offset,"has_more":hasMore})
}

func (h *Handler) listFinanceReportEvents(w http.ResponseWriter,r *http.Request) {
	w.Header().Set("Cache-Control","no-store")
	scope,ok:=authz.ScopeFromContext(r.Context());reportID:=strings.TrimSpace(r.PathValue("reportID"))
	if !ok||scope.Type!=authz.ScopePeriod||!validOperationsUUID(scope.PeriodID)||!validOperationsUUID(reportID){writeOperationsError(w,400);return}
	limit,offset,valid:=financeReportListPagination(r);if !valid{writeOperationsError(w,400);return}
	rows,err:=h.db.QueryContext(r.Context(),`
		SELECT id::text,report_version_id::text,event_type,actor_user_id::text,
		       before_state,after_state,reason,created_at::text
		FROM finance.report_events
		WHERE report_id=$1::uuid AND period_id=$2::uuid
		ORDER BY created_at,id LIMIT $3 OFFSET $4
	`,reportID,scope.PeriodID,limit+1,offset)
	if err!=nil{writeOperationsError(w,503);return};defer rows.Close()
	items:=make([]map[string]any,0,limit+1)
	for rows.Next(){
		var id,versionID,eventType,actor,reason,created string
		var before,after []byte
		if err:=rows.Scan(&id,&versionID,&eventType,&actor,&before,&after,&reason,&created);err!=nil{writeOperationsError(w,503);return}
		var beforeValue,afterValue any
		if len(before)>0{if err:=json.Unmarshal(before,&beforeValue);err!=nil{writeOperationsError(w,503);return}}
		if err:=json.Unmarshal(after,&afterValue);err!=nil{writeOperationsError(w,503);return}
		items=append(items,map[string]any{"id":id,"report_version_id":versionID,"event_type":eventType,"actor_user_id":actor,"before_state":beforeValue,"after_state":afterValue,"reason":reason,"created_at":created})
	}
	if rows.Err()!=nil{writeOperationsError(w,503);return}
	hasMore:=len(items)>limit;if hasMore{items=items[:limit]}
	if len(items)==0{writeOperationsError(w,404);return}
	writeOperationsJSON(w,200,map[string]any{"report_id":reportID,"period_id":scope.PeriodID,"items":items,"limit":limit,"offset":offset,"has_more":hasMore})
}

// financeReportSnapshot builds a server-owned point-in-time snapshot of
// Cashbook, budget variance, Fund Request, and latest evidence scan pipelines.
// Dues/payment status remains omitted until its policy and canonical workflow exist.
func financeReportSnapshot(ctx context.Context,tx *sql.Tx,periodID string)([]byte,error){
	var data []byte
	err:=tx.QueryRowContext(ctx,`
		WITH totals AS (
		  SELECT currency_code,direction,COUNT(*)::bigint AS transaction_count,SUM(amount)::text AS amount
		  FROM finance.cashbook_transactions WHERE period_id=$1::uuid
		  GROUP BY currency_code,direction
		), fund_request_pipeline AS (
		  SELECT br.currency_code,fr.status,COUNT(*)::bigint AS request_count,
		         SUM(fr.requested_amount)::text AS requested_amount
		  FROM finance.fund_requests fr
		  INNER JOIN finance.budget_revisions br
		    ON br.id=fr.budget_revision_id AND br.budget_plan_id=fr.budget_plan_id
		   AND br.period_id=fr.period_id
		  WHERE fr.period_id=$1::uuid
		  GROUP BY br.currency_code,fr.status
		), evidence_pipeline AS (
		  SELECT br.currency_code,COALESCE(latest.scan_status,'missing') AS scan_status,
		         COUNT(*)::bigint AS evidence_item_count
		  FROM finance.fund_request_evidence e
		  INNER JOIN finance.fund_requests fr
		    ON fr.id=e.fund_request_id AND fr.period_id=e.period_id
		  INNER JOIN finance.budget_revisions br
		    ON br.id=fr.budget_revision_id AND br.budget_plan_id=fr.budget_plan_id
		   AND br.period_id=fr.period_id
		  LEFT JOIN LATERAL (
		    SELECT v.scan_status
		    FROM finance.fund_request_evidence_versions v
		    WHERE v.evidence_id=e.id AND v.fund_request_id=e.fund_request_id
		      AND v.period_id=e.period_id
		    ORDER BY v.version_number DESC LIMIT 1
		  ) latest ON TRUE
		  WHERE e.period_id=$1::uuid
		  GROUP BY br.currency_code,COALESCE(latest.scan_status,'missing')
		), breakdown AS (
		  SELECT currency_code,direction,account_code,category_code,COUNT(*)::bigint AS transaction_count,SUM(amount)::text AS amount
		  FROM finance.cashbook_transactions WHERE period_id=$1::uuid
		  GROUP BY currency_code,direction,account_code,category_code
		), balances AS (
		  SELECT currency_code,
		    SUM(CASE WHEN direction='in' THEN amount ELSE -amount END)::text AS balance
		  FROM finance.cashbook_transactions WHERE period_id=$1::uuid
		  GROUP BY currency_code
		), account_balances AS (
		  SELECT currency_code,account_code,
		    SUM(CASE WHEN direction='in' THEN amount ELSE -amount END)::text AS balance,
		    COUNT(*)::bigint AS transaction_count
		  FROM finance.cashbook_transactions WHERE period_id=$1::uuid
		  GROUP BY currency_code,account_code
		)
		SELECT jsonb_build_object(
		  'schema_version',1,
		  'period_id',$1::text,
		  'generated_at',CURRENT_TIMESTAMP,
		  'report_scope','finance_period',
		  'cashbook',jsonb_build_object(
		    'totals',COALESCE((SELECT jsonb_agg(to_jsonb(t) ORDER BY currency_code,direction) FROM totals t),'[]'::jsonb),
		    'by_account_category',COALESCE((SELECT jsonb_agg(to_jsonb(b) ORDER BY currency_code,direction,account_code,category_code) FROM breakdown b),'[]'::jsonb),
		    'balance_by_currency',COALESCE((SELECT jsonb_agg(to_jsonb(x) ORDER BY currency_code) FROM balances x),'[]'::jsonb),
		    'balance_by_account_currency',COALESCE((SELECT jsonb_agg(to_jsonb(x) ORDER BY currency_code,account_code) FROM account_balances x),'[]'::jsonb)
		  ),
		  'fund_request_pipeline',jsonb_build_object(
		    'basis','all_fund_requests_grouped_by_status_and_budget_currency',
		    'items',COALESCE((SELECT jsonb_agg(to_jsonb(f) ORDER BY currency_code,status)
		                      FROM fund_request_pipeline f),'[]'::jsonb)
		  ),
		  'evidence_pipeline',jsonb_build_object(
		    'basis','latest_version_per_evidence_item;missing_means_no_version_uploaded;items_without_evidence_metadata_are_not_counted',
		    'items',COALESCE((SELECT jsonb_agg(to_jsonb(e) ORDER BY currency_code,scan_status)
		                      FROM evidence_pipeline e),'[]'::jsonb)
		  ),
		  'budget_vs_actual',jsonb_build_object(
		    'matching','exact_currency_and_category_code',
		    'budget_basis','latest_approved_revision_per_plan',
		    'actual_basis','all_cashbook_outflows_in_period',
		    'items',COALESCE((
		      WITH latest_approved AS (
		        SELECT DISTINCT ON (br.budget_plan_id) br.id,br.budget_plan_id,br.period_id,br.currency_code
		        FROM finance.budget_revisions br
		        WHERE br.period_id=$1::uuid AND br.status='approved'
		        ORDER BY br.budget_plan_id,br.revision_number DESC
		      ), budget AS (
		        SELECT la.currency_code,bl.category_code,SUM(bl.planned_amount)::text AS planned_amount,
		               COUNT(*)::bigint AS budget_line_count
		        FROM latest_approved la
		        INNER JOIN finance.budget_lines bl ON bl.budget_revision_id=la.id
		          AND bl.budget_plan_id=la.budget_plan_id AND bl.period_id=la.period_id
		        GROUP BY la.currency_code,bl.category_code
		      ), actual AS (
		        SELECT cb.currency_code,cb.category_code,
		               SUM(CASE
		                 WHEN cb.direction='out' AND cb.transaction_type<>'reversal' THEN cb.amount
		                 WHEN cb.transaction_type='reversal' AND original.direction='out' THEN -cb.amount
		                 ELSE 0 END)::text AS actual_amount,
		               COUNT(*) FILTER (WHERE
		                 (cb.direction='out' AND cb.transaction_type<>'reversal')
		                 OR (cb.transaction_type='reversal' AND original.direction='out'))::bigint AS transaction_count
		        FROM finance.cashbook_transactions cb
		        LEFT JOIN finance.cashbook_transactions original
		          ON original.id=cb.reverses_transaction_id AND original.period_id=cb.period_id
		        WHERE cb.period_id=$1::uuid
		        GROUP BY cb.currency_code,cb.category_code
		        HAVING COUNT(*) FILTER (WHERE
		          (cb.direction='out' AND cb.transaction_type<>'reversal')
		          OR (cb.transaction_type='reversal' AND original.direction='out'))>0
		      )
		      SELECT jsonb_agg(jsonb_build_object(
		        'currency_code',COALESCE(b.currency_code,a.currency_code),
		        'category_code',COALESCE(b.category_code,a.category_code),
		        'planned_amount',COALESCE(b.planned_amount,'0'),
		        'actual_amount',COALESCE(a.actual_amount,'0'),
		        'variance_amount',(COALESCE(b.planned_amount,'0')::numeric-COALESCE(a.actual_amount,'0')::numeric)::text,
		        'budget_line_count',COALESCE(b.budget_line_count,0),
		        'transaction_count',COALESCE(a.transaction_count,0),
		        'has_budget',(b.category_code IS NOT NULL),
		        'has_actual',(a.category_code IS NOT NULL)
		      ) ORDER BY COALESCE(b.currency_code,a.currency_code),COALESCE(b.category_code,a.category_code))
		      FROM budget b FULL OUTER JOIN actual a
		        ON a.currency_code=b.currency_code AND a.category_code=b.category_code
		    ),'[]'::jsonb)
		  ),
		  'ledger_manifest',jsonb_build_object(
		    'cutoff_at',CURRENT_TIMESTAMP,
		    'entry_count',(SELECT COUNT(*)::bigint FROM finance.cashbook_transactions WHERE period_id=$1::uuid),
		    'entry_ids',COALESCE((
		      SELECT jsonb_agg(t.id::text ORDER BY t.occurred_at,t.transaction_number,t.id)
		      FROM finance.cashbook_transactions t WHERE t.period_id=$1::uuid
		    ),'[]'::jsonb)
		  ),
		  'omissions',jsonb_build_array('dues_and_member_payment_status_not_implemented','bank_reconciliation_not_implemented')
		)::text
	`,periodID).Scan(&data)
	return data,err
}

func (h *Handler) prepareFinanceReport(w http.ResponseWriter,r *http.Request) {
	w.Header().Set("Cache-Control","no-store")
	scope,ok:=authz.ScopeFromContext(r.Context());if !ok||scope.Type!=authz.ScopePeriod||!validOperationsUUID(scope.PeriodID){writeOperationsError(w,400);return}
	var input financeReportPrepareInput;if !decodeBudgetJSON(w,r,&input){return}
	input.ReportKey=strings.TrimSpace(input.ReportKey);input.Title=strings.TrimSpace(input.Title);input.ChangeReason=strings.TrimSpace(input.ChangeReason)
	if len(input.ReportKey)<1||len(input.ReportKey)>64||len(input.Title)<1||len(input.Title)>180||len(input.ChangeReason)>1900{writeOperationsError(w,400);return}
	actor,ok:=budgetActor(r,"finance.report.prepared");if !ok{writeOperationsError(w,401);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,503);return};defer tx.Rollback()
	if err:=lockWritablePeriod(r.Context(),tx,scope.PeriodID);err!=nil{writeWritablePeriodLockError(w,err);return}
	data,err:=financeReportSnapshot(r.Context(),tx,scope.PeriodID);if err!=nil{writeOperationsError(w,503);return}
	var reportID,versionID string
	err=tx.QueryRowContext(r.Context(),`INSERT INTO finance.reports(period_id,report_key,title,created_by) VALUES($1::uuid,$2,$3,$4::uuid) RETURNING id::text`,scope.PeriodID,input.ReportKey,input.Title,actor.ActorUserID).Scan(&reportID)
	if err!=nil{writeOperationsError(w,409);return}
	err=tx.QueryRowContext(r.Context(),`INSERT INTO finance.report_versions(report_id,period_id,version_number,status,report_data,change_reason,created_by,last_actor_user_id) VALUES($1::uuid,$2::uuid,1,'draft',$3::jsonb,$4,$5::uuid,$5::uuid) RETURNING id::text`,reportID,scope.PeriodID,string(data),input.ChangeReason,actor.ActorUserID).Scan(&versionID)
	if err!=nil{writeOperationsError(w,503);return}
	actor.EntityType="finance_report";actor.EntityID=reportID
	if err:=auditlog.NewWriter(tx).Write(r.Context(),actor);err!=nil{writeOperationsError(w,503);return}
	if err:=tx.Commit();err!=nil{writeOperationsError(w,503);return}
	writeOperationsJSON(w,201,map[string]any{"report_id":reportID,"version_id":versionID,"version_number":1,"status":"draft"})
}

func (h *Handler) createFinanceReportVersion(w http.ResponseWriter,r *http.Request) {
	w.Header().Set("Cache-Control","no-store")
	scope,ok:=authz.ScopeFromContext(r.Context());reportID:=strings.TrimSpace(r.PathValue("reportID"))
	if !ok||scope.Type!=authz.ScopePeriod||!validOperationsUUID(scope.PeriodID)||!validOperationsUUID(reportID){writeOperationsError(w,400);return}
	var input struct{ChangeReason string `json:"change_reason"`}
	if !decodeBudgetJSON(w,r,&input){return};input.ChangeReason=strings.TrimSpace(input.ChangeReason)
	if input.ChangeReason==""||len(input.ChangeReason)>1900{writeOperationsError(w,400);return}
	actor,ok:=budgetActor(r,"finance.report.version_created");if !ok{writeOperationsError(w,401);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,503);return};defer tx.Rollback()
	if err:=lockWritablePeriod(r.Context(),tx,scope.PeriodID);err!=nil{writeWritablePeriodLockError(w,err);return}
	var latestStatus string;var next int
	err=tx.QueryRowContext(r.Context(),`SELECT status,version_number+1 FROM finance.report_versions WHERE report_id=$1::uuid AND period_id=$2::uuid ORDER BY version_number DESC LIMIT 1 FOR UPDATE`,reportID,scope.PeriodID).Scan(&latestStatus,&next)
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,404);return};if err!=nil{writeOperationsError(w,503);return}
	if latestStatus!="revision_required"&&latestStatus!="approved"&&latestStatus!="rejected"{writeOperationsError(w,409);return}
	data,err:=financeReportSnapshot(r.Context(),tx,scope.PeriodID);if err!=nil{writeOperationsError(w,503);return}
	var versionID string
	err=tx.QueryRowContext(r.Context(),`INSERT INTO finance.report_versions(report_id,period_id,version_number,status,report_data,change_reason,created_by,last_actor_user_id) VALUES($1::uuid,$2::uuid,$3,'draft',$4::jsonb,$5,$6::uuid,$6::uuid) RETURNING id::text`,reportID,scope.PeriodID,next,string(data),input.ChangeReason,actor.ActorUserID).Scan(&versionID)
	if err!=nil{writeOperationsError(w,503);return}
	actor.EntityType="finance_report";actor.EntityID=reportID
	if err:=auditlog.NewWriter(tx).Write(r.Context(),actor);err!=nil{writeOperationsError(w,503);return}
	if err:=tx.Commit();err!=nil{writeOperationsError(w,503);return}
	writeOperationsJSON(w,201,map[string]any{"report_id":reportID,"version_id":versionID,"version_number":next,"status":"draft"})
}

func (h *Handler) transitionFinanceReport(w http.ResponseWriter,r *http.Request, action string) {
	w.Header().Set("Cache-Control","no-store")
	scope,ok:=authz.ScopeFromContext(r.Context());versionID:=strings.TrimSpace(r.PathValue("versionID"))
	if !ok||scope.Type!=authz.ScopePeriod||!validOperationsUUID(scope.PeriodID)||!validOperationsUUID(versionID){writeOperationsError(w,400);return}
	var actor auditlog.Event
	var next,reason string
	switch action {
	case "submit":
		actor,ok=budgetActor(r,"finance.report.submitted");next="submitted"
		var input struct{Reason string `json:"reason"`};if !decodeBudgetJSON(w,r,&input){return};reason=strings.TrimSpace(input.Reason)
	case "review":
		var input financeReportReviewInput;if !decodeBudgetJSON(w,r,&input){return};input.Action=strings.TrimSpace(input.Action);reason=strings.TrimSpace(input.Reason)
		actor,ok=budgetActor(r,"finance.report.reviewed")
		if input.Action=="reviewed"{next="reviewed"}else if input.Action=="revision_required"{next="revision_required"}else{writeOperationsError(w,400);return}
	case "decision":
		var input financeReportDecisionInput;if !decodeBudgetJSON(w,r,&input){return};input.Decision=strings.TrimSpace(input.Decision);reason=strings.TrimSpace(input.Reason)
		actor,ok=budgetActor(r,"finance.report.decided")
		switch input.Decision{case "approve":next="approved";case "reject":next="rejected";case "revision_required":next="revision_required";default:writeOperationsError(w,400);return}
	default:writeOperationsError(w,400);return
	}
	if !ok{writeOperationsError(w,401);return}
	if len(reason)>1900{writeOperationsError(w,400);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,503);return};defer tx.Rollback()
	if err:=lockWritablePeriod(r.Context(),tx,scope.PeriodID);err!=nil{writeWritablePeriodLockError(w,err);return}
	var reportID,oldStatus string
	err=tx.QueryRowContext(r.Context(),`SELECT report_id::text,status FROM finance.report_versions WHERE id=$1::uuid AND period_id=$2::uuid FOR UPDATE`,versionID,scope.PeriodID).Scan(&reportID,&oldStatus)
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,404);return};if err!=nil{writeOperationsError(w,503);return}
	var result sql.Result
	switch next {
	case "submitted":
		result,err=tx.ExecContext(r.Context(),`UPDATE finance.report_versions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP,last_actor_user_id=$2::uuid,transition_reason=$3 WHERE id=$1::uuid AND status='draft'`,versionID,actor.ActorUserID,reason)
	case "reviewed":
		result,err=tx.ExecContext(r.Context(),`UPDATE finance.report_versions SET status='reviewed',reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP,last_actor_user_id=$2::uuid,transition_reason=$3 WHERE id=$1::uuid AND status='submitted'`,versionID,actor.ActorUserID,reason)
	case "revision_required":
		if oldStatus=="submitted" {
			result,err=tx.ExecContext(r.Context(),`UPDATE finance.report_versions SET status='revision_required',reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP,last_actor_user_id=$2::uuid,transition_reason=$3 WHERE id=$1::uuid AND status='submitted'`,versionID,actor.ActorUserID,reason)
		} else {
			result,err=tx.ExecContext(r.Context(),`UPDATE finance.report_versions SET status='revision_required',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP,last_actor_user_id=$2::uuid,transition_reason=$3 WHERE id=$1::uuid AND status='reviewed'`,versionID,actor.ActorUserID,reason)
		}
	case "approved","rejected":
		result,err=tx.ExecContext(r.Context(),`UPDATE finance.report_versions SET status=$2,decided_by=$3::uuid,decided_at=CURRENT_TIMESTAMP,last_actor_user_id=$3::uuid,transition_reason=$4 WHERE id=$1::uuid AND status='reviewed'`,versionID,next,actor.ActorUserID,reason)
	}
	if err!=nil{writeOperationsError(w,409);return}
	affected,err:=result.RowsAffected();if err!=nil||affected!=1{writeOperationsError(w,409);return}
	actor.EntityType="finance_report";actor.EntityID=reportID
	actor.ReasonCode="report_workflow_transition"
	if err:=auditlog.NewWriter(tx).Write(r.Context(),actor);err!=nil{writeOperationsError(w,503);return}
	if err:=tx.Commit();err!=nil{writeOperationsError(w,503);return}
	writeOperationsJSON(w,200,map[string]any{"report_id":reportID,"version_id":versionID,"status":next})
}

func (h *Handler) submitFinanceReport(w http.ResponseWriter,r *http.Request){h.transitionFinanceReport(w,r,"submit")}
func (h *Handler) reviewFinanceReport(w http.ResponseWriter,r *http.Request){h.transitionFinanceReport(w,r,"review")}
func (h *Handler) decideFinanceReport(w http.ResponseWriter,r *http.Request){h.transitionFinanceReport(w,r,"decision")}

