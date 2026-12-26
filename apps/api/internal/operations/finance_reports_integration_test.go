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
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestFinanceReportVersionWorkflowRequiresDistinctActorsAndPreservesHistory(t *testing.T) {
	db:=openPeriodLockIntegrationDB(t)
	ctx:=context.Background()
	suffix:=fmt.Sprintf("%d",time.Now().UnixNano())
	createUser:=func(prefix string)string{
		t.Helper();var id string
		if err:=db.QueryRowContext(ctx,`INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text`,prefix+"_"+suffix).Scan(&id);err!=nil{t.Fatalf("create user: %v",err)}
		return id
	}
	preparer:=createUser("finance_report_preparer")
	reviewer:=createUser("finance_report_reviewer")
	pembina:=createUser("finance_report_pembina")
	otherReader:=createUser("finance_report_other_reader")
	periodID:=createPeriodLockFixture(t,db,"draft")
	otherPeriodID:=createPeriodLockFixture(t,db,"draft")

	// Seed real, non-empty Cashbook and approved Budget data so the immutable
	// report snapshot is checked for its actual values, not only its shape.
	_,snapshotRevisionID,snapshotLineID:=createBudgetReadFixture(t,db,periodID,preparer,suffix,"report-snapshot")
	if _,err:=db.ExecContext(ctx,`UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,snapshotRevisionID,preparer);err!=nil{t.Fatalf("submit snapshot budget fixture: %v",err)}
	if _,err:=db.ExecContext(ctx,`UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,snapshotRevisionID,preparer);err!=nil{t.Fatalf("review snapshot budget fixture: %v",err)}
	if _,err:=db.ExecContext(ctx,`UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,snapshotRevisionID,preparer);err!=nil{t.Fatalf("approve snapshot budget fixture: %v",err)}
	for _,request:=range []struct{amount int64;purpose,key string}{{75000,"Facility request A","report_request_a_"+suffix},{15000,"Facility request B","report_request_b_"+suffix}} {
		if _,err:=db.ExecContext(ctx,`
			INSERT INTO finance.fund_requests(period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by)
			VALUES($1::uuid,(SELECT budget_plan_id FROM finance.budget_revisions WHERE id=$2::uuid),$2::uuid,$3::uuid,$4,'facility',$5,$6::uuid)
		`,periodID,snapshotRevisionID,snapshotLineID,request.purpose,request.amount,preparer);err!=nil{t.Fatalf("create %s Fund Request snapshot fixture: %v",request.key,err)}
	}
	for _,entry:=range []struct{kind,direction,account,category,description,key string;amount int64}{
		{"income","in","cash","donation","Snapshot income", "report_snapshot_income_"+suffix,500000},
		{"adjustment","out","bank","facility","Snapshot facility expense","report_snapshot_expense_"+suffix,100000},
	}{
		if _,err:=db.ExecContext(ctx,`INSERT INTO finance.cashbook_transactions(period_id,transaction_type,direction,amount,currency_code,account_code,category_code,description,occurred_at,idempotency_key,created_by) VALUES($1::uuid,$2,$3,$4,'IDR',$5,$6,$7,CURRENT_TIMESTAMP,$8,$9::uuid)`,periodID,entry.kind,entry.direction,entry.amount,entry.account,entry.category,entry.description,entry.key,preparer);err!=nil{t.Fatalf("insert snapshot %s fixture: %v",entry.kind,err)}
	}

	permissionCodes:=[]string{"finance.report.read","finance.report.prepare","finance.report.review","finance.report.approve","finance.budget.read","finance.cashbook.read"}
	permissionIDs:=map[string]string{}
	for _,code:=range permissionCodes{
		var id string
		if err:=db.QueryRowContext(ctx,`SELECT id::text FROM access.permissions WHERE permission_code=$1`,code).Scan(&id);err!=nil{t.Fatalf("resolve %s: %v",code,err)}
		permissionIDs[code]=id
	}
	grant:=func(userID,roleCode string,codes ...string){
		t.Helper();var roleID string
		if err:=db.QueryRowContext(ctx,`INSERT INTO access.roles(role_code,name) VALUES($1,'Finance report workflow integration role') RETURNING id::text`,roleCode+"_"+suffix).Scan(&roleID);err!=nil{t.Fatalf("create %s role: %v",roleCode,err)}
		for _,code:=range codes{
			if _,err:=db.ExecContext(ctx,`INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`,roleID,permissionIDs[code]);err!=nil{t.Fatalf("grant test-only %s: %v",code,err)}
		}
		if _,err:=db.ExecContext(ctx,`INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`,userID,roleID,periodID);err!=nil{t.Fatalf("assign %s: %v",roleCode,err)}
	}
	grant(preparer,"finance_report_prepare","finance.report.read","finance.report.prepare","finance.report.review","finance.budget.read","finance.cashbook.read")
	grant(reviewer,"finance_report_review","finance.report.read","finance.report.review","finance.report.approve")
	grant(pembina,"finance_report_approve","finance.report.read","finance.report.approve")
	var otherRoleID string
	if err:=db.QueryRowContext(ctx,`INSERT INTO access.roles(role_code,name) VALUES($1,'Finance report other-period read role') RETURNING id::text`,"finance_report_other_read_"+suffix).Scan(&otherRoleID);err!=nil{t.Fatalf("create other-period role: %v",err)}
	if _,err:=db.ExecContext(ctx,`INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`,otherRoleID,permissionIDs["finance.report.read"]);err!=nil{t.Fatalf("grant other-period read permission: %v",err)}
	if _,err:=db.ExecContext(ctx,`INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`,otherReader,otherRoleID,otherPeriodID);err!=nil{t.Fatalf("assign other-period read permission: %v",err)}

	call:=func(userID,method,path,payload string)*httptest.ResponseRecorder{
		t.Helper()
		h,err:=NewHandler(db,cashbookReadIntegrationSession{userID:userID},authz.NewService(db),func(next http.Handler)http.Handler{return next})
		if err!=nil{t.Fatalf("create handler: %v",err)}
		mux:=http.NewServeMux();h.Register(mux)
		req:=httptest.NewRequest(method,path,strings.NewReader(payload));req.Header.Set("Content-Type","application/json")
		req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"finance-cashbook-read-integration-session"})
		res:=httptest.NewRecorder();mux.ServeHTTP(res,req);return res
	}
	base:="/api/v1/operations/periods/"+periodID+"/finance-reports"
	periodCatalog:=call(preparer,http.MethodGet,"/api/v1/operations/finance/periods?permission=finance.report.read","")
	if periodCatalog.Code!=http.StatusOK||!strings.Contains(periodCatalog.Body.String(),periodID){t.Fatalf("report period catalog status=%d body=%s, want authorized period",periodCatalog.Code,periodCatalog.Body.String())}
	deniedPrepare:=call(otherReader,http.MethodPost,base,`{"report_key":"unauthorized","title":"Unauthorized","change_reason":"No prepare grant"}`)
	if deniedPrepare.Code!=http.StatusForbidden{t.Fatalf("read-only actor prepare status=%d body=%s, want 403",deniedPrepare.Code,deniedPrepare.Body.String())}
	created:=call(preparer,http.MethodPost,base,`{"report_key":"period-cashbook","title":"Laporan Keuangan Periode","change_reason":"Penyusunan awal"}`)
	if created.Code!=http.StatusCreated{t.Fatalf("prepare status=%d body=%s",created.Code,created.Body.String())}
	if created.Header().Get("Cache-Control")!="no-store"{t.Fatalf("prepare Cache-Control=%q",created.Header().Get("Cache-Control"))}
	var prepared struct{ReportID string `json:"report_id"`;VersionID string `json:"version_id"`;Status string `json:"status"`}
	if err:=json.Unmarshal(created.Body.Bytes(),&prepared);err!=nil{t.Fatalf("decode prepare response: %v",err)}
	if prepared.ReportID==""||prepared.VersionID==""||prepared.Status!="draft"{t.Fatalf("unexpected prepared report: %+v",prepared)}

	// Exercise the bounded report catalog without creating hundreds of full
	// workflow versions; each identity remains period-scoped and immutable.
	if _,err:=db.ExecContext(ctx,`
		INSERT INTO finance.reports(period_id,report_key,title,created_by)
		SELECT $1::uuid,'pagination-' || $2 || '-' || n::text,'Pagination report ' || n::text,$3::uuid
		FROM generate_series(1,205) AS n
	`,periodID,suffix,preparer);err!=nil{t.Fatalf("create report pagination fixtures: %v",err)}
	if _,err:=db.ExecContext(ctx,`
		INSERT INTO finance.reports(period_id,report_key,title,created_by)
		VALUES($1::uuid,$2,'Other period report',$3::uuid)
	`,otherPeriodID,"other-pagination-"+suffix,otherReader);err!=nil{t.Fatalf("create unrelated-period report fixture: %v",err)}
	seenReports:=make(map[string]bool)
	totalReports:=0
	for offset:=0;offset<=200;offset+=100{
		listed:=call(preparer,http.MethodGet,base+"?limit=100&offset="+fmt.Sprintf("%d",offset),"")
		if listed.Code!=http.StatusOK{t.Fatalf("report list offset=%d status=%d body=%s",offset,listed.Code,listed.Body.String())}
		if listed.Header().Get("Cache-Control")!="no-store"{t.Fatalf("report list Cache-Control=%q",listed.Header().Get("Cache-Control"))}
		var payload struct{Items []struct{ID string `json:"id"`;Key string `json:"report_key"`} `json:"items"`;Limit int `json:"limit"`;Offset int `json:"offset"`;HasMore bool `json:"has_more"`}
		if err:=json.Unmarshal(listed.Body.Bytes(),&payload);err!=nil{t.Fatalf("decode report list page: %v",err)}
		if payload.Limit!=100||payload.Offset!=offset||payload.HasMore!=(offset<200){t.Fatalf("report pagination metadata=%+v offset=%d",payload,offset)}
		for _,item:=range payload.Items{if seenReports[item.ID]{t.Fatalf("duplicate report across pages: %s",item.ID)};seenReports[item.ID]=true;totalReports++;if item.Key=="other-pagination-"+suffix{t.Fatal("report list leaked unrelated period")}}
	}
	if totalReports!=206{t.Fatalf("report list returned %d unique items, want 206",totalReports)}
	for _,query:=range []string{"?limit=0","?limit=101","?limit=bad","?offset=-1","?offset=10001","?offset=bad"}{
		invalid:=call(preparer,http.MethodGet,base+query,"")
		if invalid.Code!=http.StatusBadRequest{t.Fatalf("invalid report pagination %q status=%d body=%s",query,invalid.Code,invalid.Body.String())}
	}

	if _,err:=db.ExecContext(ctx,"DROP TRIGGER IF EXISTS finance_report_audit_failure_test ON audit.events");err!=nil{t.Fatalf("clear audit failure trigger: %v",err)}
	if _,err:=db.ExecContext(ctx,"DROP FUNCTION IF EXISTS public.finance_report_audit_failure_test()");err!=nil{t.Fatalf("clear audit failure function: %v",err)}
	if _,err:=db.ExecContext(ctx,"CREATE FUNCTION public.finance_report_audit_failure_test() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN IF NEW.action = ''finance.report.submitted'' THEN RAISE EXCEPTION ''injected report audit failure''; END IF; RETURN NEW; END;'");err!=nil{t.Fatalf("create audit failure function: %v",err)}
	if _,err:=db.ExecContext(ctx,"CREATE TRIGGER finance_report_audit_failure_test BEFORE INSERT ON audit.events FOR EACH ROW WHEN (NEW.action = 'finance.report.submitted') EXECUTE FUNCTION public.finance_report_audit_failure_test()");err!=nil{t.Fatalf("create audit failure trigger: %v",err)}
	t.Cleanup(func(){_,_=db.ExecContext(context.Background(),"DROP TRIGGER IF EXISTS finance_report_audit_failure_test ON audit.events");_,_=db.ExecContext(context.Background(),"DROP FUNCTION IF EXISTS public.finance_report_audit_failure_test()")})
	failedSubmit:=call(preparer,http.MethodPost,base+"/versions/"+prepared.VersionID+"/submit","{\"reason\":\"Audit must fail atomically\"}")
	if failedSubmit.Code!=http.StatusServiceUnavailable{t.Fatalf("audit-failed submit status=%d body=%s, want 503",failedSubmit.Code,failedSubmit.Body.String())}
	var unchangedStatus string;var eventCountAfterFailure int
	if err:=db.QueryRowContext(ctx,"SELECT status FROM finance.report_versions WHERE id=$1::uuid",prepared.VersionID).Scan(&unchangedStatus);err!=nil{t.Fatalf("read status after audit failure: %v",err)}
	if err:=db.QueryRowContext(ctx,"SELECT COUNT(*) FROM finance.report_events WHERE report_version_id=$1::uuid",prepared.VersionID).Scan(&eventCountAfterFailure);err!=nil{t.Fatalf("count events after audit failure: %v",err)}
	if unchangedStatus!="draft"||eventCountAfterFailure!=1{t.Fatalf("audit failure left status=%s event_count=%d, want draft/1",unchangedStatus,eventCountAfterFailure)}
	if _,err:=db.ExecContext(ctx,"DROP TRIGGER finance_report_audit_failure_test ON audit.events");err!=nil{t.Fatalf("remove audit failure trigger: %v",err)}
	if _,err:=db.ExecContext(ctx,"DROP FUNCTION public.finance_report_audit_failure_test()");err!=nil{t.Fatalf("remove audit failure function: %v",err)}
	submitted:=call(preparer,http.MethodPost,base+"/versions/"+prepared.VersionID+"/submit",`{"reason":"Diajukan untuk ditinjau"}`)
	if submitted.Code!=http.StatusOK{t.Fatalf("submit status=%d body=%s",submitted.Code,submitted.Body.String())}
	selfReview:=call(preparer,http.MethodPost,base+"/versions/"+prepared.VersionID+"/review",`{"action":"reviewed","reason":"Self review must fail"}`)
	if selfReview.Code!=http.StatusConflict{t.Fatalf("self-review status=%d body=%s, want 409 from database separation guard",selfReview.Code,selfReview.Body.String())}
	revision:=call(reviewer,http.MethodPost,base+"/versions/"+prepared.VersionID+"/review",`{"action":"revision_required","reason":"Lengkapi rincian sebelum persetujuan"}`)
	if revision.Code!=http.StatusOK{t.Fatalf("Chair revision request status=%d body=%s",revision.Code,revision.Body.String())}
	newVersion:=call(preparer,http.MethodPost,base+"/"+prepared.ReportID+"/versions",`{"change_reason":"Koreksi setelah review Ketua"}`)
	if newVersion.Code!=http.StatusCreated{t.Fatalf("new report version status=%d body=%s",newVersion.Code,newVersion.Body.String())}
	var corrected struct{VersionID string `json:"version_id"`;VersionNumber int `json:"version_number"`}
	if err:=json.Unmarshal(newVersion.Body.Bytes(),&corrected);err!=nil{t.Fatalf("decode corrected version: %v",err)}
	if corrected.VersionID==""||corrected.VersionNumber!=2{t.Fatalf("unexpected corrected version: %+v",corrected)}
	submittedAgain:=call(preparer,http.MethodPost,base+"/versions/"+corrected.VersionID+"/submit",`{"reason":"Versi koreksi diajukan"}`)
	if submittedAgain.Code!=http.StatusOK{t.Fatalf("corrected report submit status=%d body=%s",submittedAgain.Code,submittedAgain.Body.String())}
	reviewed:=call(reviewer,http.MethodPost,base+"/versions/"+corrected.VersionID+"/review",`{"action":"reviewed","reason":"Koreksi ditinjau Ketua"}`)
	if reviewed.Code!=http.StatusOK{t.Fatalf("Chair review status=%d body=%s",reviewed.Code,reviewed.Body.String())}
	selfApprove:=call(reviewer,http.MethodPost,base+"/versions/"+corrected.VersionID+"/decision",`{"decision":"approve","reason":"Reviewer cannot approve"}`)
	if selfApprove.Code!=http.StatusConflict{t.Fatalf("reviewer self-approval status=%d body=%s, want 409 from database separation guard",selfApprove.Code,selfApprove.Body.String())}
	approved:=call(pembina,http.MethodPost,base+"/versions/"+corrected.VersionID+"/decision",`{"decision":"approve","reason":"Disetujui Pembina"}`)
	if approved.Code!=http.StatusOK{t.Fatalf("Pembina decision status=%d body=%s",approved.Code,approved.Body.String())}

	versions:=call(preparer,http.MethodGet,base+"/"+prepared.ReportID+"/versions","")
	if versions.Code!=http.StatusOK{t.Fatalf("versions status=%d body=%s",versions.Code,versions.Body.String())}
	exported:=call(preparer,http.MethodGet,base+"/"+prepared.ReportID+"/versions/"+corrected.VersionID+"/export.xlsx","")
	if exported.Code!=http.StatusOK{t.Fatalf("version XLSX export status=%d body=%s",exported.Code,exported.Body.String())}
	if exported.Header().Get("Cache-Control")!="no-store"||!strings.Contains(exported.Header().Get("Content-Type"),"spreadsheetml.sheet")||!strings.HasPrefix(exported.Body.String(),"PK"){t.Fatalf("version XLSX export headers/body invalid: headers=%v body_prefix=%q",exported.Header(),exported.Body.String()[:min(2,exported.Body.Len())])}
	crossPeriodExport:=call(otherReader,http.MethodGet,base+"/"+prepared.ReportID+"/versions/"+corrected.VersionID+"/export.xlsx","")
	if crossPeriodExport.Code!=http.StatusForbidden{t.Fatalf("cross-period XLSX export status=%d body=%s, want 403",crossPeriodExport.Code,crossPeriodExport.Body.String())}
	csvExport:=call(preparer,http.MethodGet,base+"/"+prepared.ReportID+"/versions/"+corrected.VersionID+"/export.csv","")
	if csvExport.Code!=http.StatusOK{t.Fatalf("version CSV export status=%d body=%s",csvExport.Code,csvExport.Body.String())}
	if csvExport.Header().Get("Cache-Control")!="no-store"||!strings.Contains(csvExport.Header().Get("Content-Type"),"text/csv")||!strings.Contains(csvExport.Header().Get("Content-Disposition"),".csv"){t.Fatalf("version CSV export headers invalid: %v",csvExport.Header())}
	if !strings.Contains(csvExport.Body.String(),"cashbook.totals[0].amount,500000")||!strings.Contains(csvExport.Body.String(),"budget_vs_actual.items[0].planned_amount,250000"){t.Fatalf("CSV export lost exact snapshot values: %s",csvExport.Body.String())}
	crossPeriodCSV:=call(otherReader,http.MethodGet,base+"/"+prepared.ReportID+"/versions/"+corrected.VersionID+"/export.csv","")
	if crossPeriodCSV.Code!=http.StatusForbidden{t.Fatalf("cross-period CSV export status=%d body=%s, want 403",crossPeriodCSV.Code,crossPeriodCSV.Body.String())}
	if got:=financeReportCSVCell("=HYPERLINK(\"https://example.invalid\")");got!="'=HYPERLINK(\"https://example.invalid\")"{t.Fatalf("formula-like CSV cell not neutralized: %q",got)}
	if got:=financeReportCSVCell("  +SUM(1,2)");got!="'  +SUM(1,2)"{t.Fatalf("whitespace-prefixed formula not neutralized: %q",got)}
	if got:=financeReportCSVCell("18446744073709551614");got!="18446744073709551614"{t.Fatalf("exact numeric cell changed: %q",got)}
	if got:=financeReportCSVCell("-250000");got!="-250000"{t.Fatalf("negative exact numeric cell changed: %q",got)}
	if got:=financeReportCSVCell("-cmd|' /C calc'!A0");got!="'-cmd|' /C calc'!A0"{t.Fatalf("minus-prefixed formula not neutralized: %q",got)}


	if versions.Header().Get("Cache-Control")!="no-store"{t.Fatalf("versions Cache-Control=%q, want no-store",versions.Header().Get("Cache-Control"))}
	crossPeriod:=call(otherReader,http.MethodGet,"/api/v1/operations/periods/"+periodID+"/finance-reports/"+prepared.ReportID+"/versions","")
	if crossPeriod.Code!=http.StatusForbidden{t.Fatalf("cross-period report read status=%d body=%s, want 403",crossPeriod.Code,crossPeriod.Body.String())}
	var versionPayload struct{Items []struct{ID string `json:"id"`;Status string `json:"status"`;Data map[string]any `json:"report_data"`} `json:"items"`}
	if err:=json.Unmarshal(versions.Body.Bytes(),&versionPayload);err!=nil{t.Fatalf("decode versions: %v",err)}
	if len(versionPayload.Items)!=2||versionPayload.Items[0].ID!=corrected.VersionID||versionPayload.Items[0].Status!="approved"||versionPayload.Items[1].ID!=prepared.VersionID||versionPayload.Items[1].Status!="revision_required"{t.Fatalf("version history=%+v",versionPayload.Items)}
	if versionPayload.Items[0].Data["report_scope"]!="finance_period"{t.Fatalf("server-generated report snapshot scope=%v",versionPayload.Items[0].Data["report_scope"])}
	if _,ok:=versionPayload.Items[0].Data["budget_vs_actual"];!ok{t.Fatalf("report snapshot must include approved budget versus actual data")}
	if _,ok:=versionPayload.Items[0].Data["fund_request_pipeline"];!ok{t.Fatalf("report snapshot must include Fund Request pipeline by status")}
	if _,ok:=versionPayload.Items[0].Data["omissions"];!ok{t.Fatalf("report snapshot must disclose unimplemented dues/payment section")}
	var snapshot struct {
		Cashbook struct {
			Totals []struct{Currency string `json:"currency_code"`;Direction string `json:"direction"`;Count int64 `json:"transaction_count"`;Amount string `json:"amount"`} `json:"totals"`
			Balances []struct{Currency string `json:"currency_code"`;Balance string `json:"balance"`} `json:"balance_by_currency"`
		} `json:"cashbook"`
		BudgetVsActual struct{Items []struct{Currency string `json:"currency_code"`;Category string `json:"category_code"`;Planned string `json:"planned_amount"`;Actual string `json:"actual_amount"`;Variance string `json:"variance_amount"`} `json:"items"`} `json:"budget_vs_actual"`
		FundRequestPipeline struct{Basis string `json:"basis"`;Items []struct{Currency string `json:"currency_code"`;Status string `json:"status"`;Count int64 `json:"request_count"`;Amount string `json:"requested_amount"`} `json:"items"`} `json:"fund_request_pipeline"`
	}
	snapshotJSON,err:=json.Marshal(versionPayload.Items[0].Data);if err!=nil{t.Fatalf("marshal report snapshot: %v",err)}
	if err:=json.Unmarshal(snapshotJSON,&snapshot);err!=nil{t.Fatalf("decode report snapshot content: %v",err)}
	if len(snapshot.Cashbook.Totals)!=2||snapshot.Cashbook.Totals[0].Direction!="in"||snapshot.Cashbook.Totals[0].Amount!="500000"||snapshot.Cashbook.Totals[0].Count!=1||snapshot.Cashbook.Totals[1].Direction!="out"||snapshot.Cashbook.Totals[1].Amount!="100000"||snapshot.Cashbook.Totals[1].Count!=1{
		t.Fatalf("snapshot Cashbook totals=%+v, want exact non-empty income/outflow totals",snapshot.Cashbook.Totals)
	}
	if len(snapshot.Cashbook.Balances)!=1||snapshot.Cashbook.Balances[0].Currency!="IDR"||snapshot.Cashbook.Balances[0].Balance!="400000"{
		t.Fatalf("snapshot Cashbook balances=%+v, want IDR 400000",snapshot.Cashbook.Balances)
	}
	if len(snapshot.BudgetVsActual.Items)!=1||snapshot.BudgetVsActual.Items[0].Currency!="IDR"||snapshot.BudgetVsActual.Items[0].Category!="facility"||snapshot.BudgetVsActual.Items[0].Planned!="250000"||snapshot.BudgetVsActual.Items[0].Actual!="100000"||snapshot.BudgetVsActual.Items[0].Variance!="150000"{
		t.Fatalf("snapshot Budget vs Actual=%+v, want IDR facility planned 250000 actual 100000 variance 150000",snapshot.BudgetVsActual.Items)
	}
	if snapshot.FundRequestPipeline.Basis!="all_fund_requests_grouped_by_status_and_budget_currency"||len(snapshot.FundRequestPipeline.Items)!=1 {
		t.Fatalf("snapshot Fund Request pipeline=%+v, want one IDR draft group",snapshot.FundRequestPipeline)
	}
	requestGroup:=snapshot.FundRequestPipeline.Items[0]
	if requestGroup.Currency!="IDR"||requestGroup.Status!="draft"||requestGroup.Count!=2||requestGroup.Amount!="90000" {
		t.Fatalf("snapshot Fund Request pipeline group=%+v, want IDR draft count 2 amount 90000",requestGroup)
	}

	history:=call(preparer,http.MethodGet,base+"/"+prepared.ReportID+"/history","")
	if history.Code!=http.StatusOK{t.Fatalf("report history status=%d body=%s",history.Code,history.Body.String())}
	var events struct{Items []struct{Type string `json:"event_type"`;Actor string `json:"actor_user_id"`} `json:"items"`}
	if err:=json.Unmarshal(history.Body.Bytes(),&events);err!=nil{t.Fatalf("decode report history: %v",err)}
	if len(events.Items)!=7{t.Fatalf("report event count=%d events=%+v, want two versions with revision, review, and approval history",len(events.Items),events.Items)}
	wantTypes:=[]string{"version_created","submitted","revision_requested","version_created","submitted","reviewed","approved"}
	wantActors:=[]string{preparer,preparer,reviewer,preparer,preparer,reviewer,pembina}
	for i,want:=range wantTypes{if events.Items[i].Type!=want||events.Items[i].Actor!=wantActors[i]{t.Fatalf("event[%d]=%+v, want type=%s actor=%s",i,events.Items[i],want,wantActors[i])}}

	if _,err:=db.ExecContext(ctx,`
		INSERT INTO finance.report_versions(report_id,period_id,version_number,status,report_data,change_reason,created_by,last_actor_user_id)
		SELECT $1::uuid,$2::uuid,n,'draft','{}'::jsonb,'Pagination integration fixture',$3::uuid,$3::uuid
		FROM generate_series(3,205) AS n
	`,prepared.ReportID,periodID,preparer);err!=nil{t.Fatalf("create report version pagination fixtures: %v",err)}
	versionIDs:=make(map[string]bool)
	versionTotal:=0
	for offset:=0;offset<=200;offset+=100{
		page:=call(preparer,http.MethodGet,base+"/"+prepared.ReportID+"/versions?limit=100&offset="+fmt.Sprintf("%d",offset),"")
		if page.Code!=http.StatusOK{t.Fatalf("report version page offset=%d status=%d body=%s",offset,page.Code,page.Body.String())}
		var payload struct{Items []struct{ID string `json:"id"`;Number int `json:"version_number"`} `json:"items"`;Limit int `json:"limit"`;Offset int `json:"offset"`;HasMore bool `json:"has_more"`}
		if err:=json.Unmarshal(page.Body.Bytes(),&payload);err!=nil{t.Fatalf("decode report version page: %v",err)}
		wantCount:=100;if offset==200{wantCount=5}
		if len(payload.Items)!=wantCount||payload.Limit!=100||payload.Offset!=offset||payload.HasMore!=(offset<200){t.Fatalf("report version page metadata offset=%d payload=%+v wantCount=%d",offset,payload,wantCount)}
		for _,item:=range payload.Items{if versionIDs[item.ID]{t.Fatalf("duplicate report version across pages: %s",item.ID)};versionIDs[item.ID]=true;versionTotal++}
	}
	if versionTotal!=205{t.Fatalf("report version pagination total=%d, want 205",versionTotal)}
	for _,query:=range []string{"?limit=0","?limit=101","?limit=bad","?offset=-1","?offset=10001","?offset=bad"}{
		invalid:=call(preparer,http.MethodGet,base+"/"+prepared.ReportID+"/versions"+query,"")
		if invalid.Code!=http.StatusBadRequest{t.Fatalf("invalid report version pagination %q status=%d body=%s",query,invalid.Code,invalid.Body.String())}
	}
	eventIDs:=make(map[string]bool)
	eventTotal:=0
	for offset:=0;offset<=200;offset+=100{
		page:=call(preparer,http.MethodGet,base+"/"+prepared.ReportID+"/history?limit=100&offset="+fmt.Sprintf("%d",offset),"")
		if page.Code!=http.StatusOK{t.Fatalf("report event page offset=%d status=%d body=%s",offset,page.Code,page.Body.String())}
		var payload struct{Items []struct{ID string `json:"id"`} `json:"items"`;Limit int `json:"limit"`;Offset int `json:"offset"`;HasMore bool `json:"has_more"`}
		if err:=json.Unmarshal(page.Body.Bytes(),&payload);err!=nil{t.Fatalf("decode report event page: %v",err)}
		wantCount:=100;if offset==200{wantCount=10}
		if len(payload.Items)!=wantCount||payload.Limit!=100||payload.Offset!=offset||payload.HasMore!=(offset<200){t.Fatalf("report event page metadata offset=%d payload=%+v wantCount=%d",offset,payload,wantCount)}
		for _,item:=range payload.Items{if eventIDs[item.ID]{t.Fatalf("duplicate report event across pages: %s",item.ID)};eventIDs[item.ID]=true;eventTotal++}
	}
	if eventTotal!=210{t.Fatalf("report event pagination total=%d, want 210",eventTotal)}
	for _,endpoint:=range []string{"/versions","/history"}{
		for _,query:=range []string{"?limit=0","?limit=101","?limit=bad","?offset=-1","?offset=10001","?offset=bad"}{
			invalid:=call(preparer,http.MethodGet,base+"/"+prepared.ReportID+endpoint+query,"")
			if invalid.Code!=http.StatusBadRequest{t.Fatalf("invalid report pagination %s%s status=%d body=%s",endpoint,query,invalid.Code,invalid.Body.String())}
		}
	}

	for _, duplicateQuery := range []string{
		"?limit=10&limit=20",
		"?offset=1&offset=2",
	} {
		invalid := call(preparer, http.MethodGet, base+duplicateQuery, "")
		if invalid.Code != http.StatusBadRequest {
			t.Fatalf("duplicate report pagination %q status=%d body=%s, want 400", duplicateQuery, invalid.Code, invalid.Body.String())
		}
		for _, endpoint := range []string{"/versions", "/history"} {
			invalid := call(preparer, http.MethodGet, base+"/"+prepared.ReportID+endpoint+duplicateQuery, "")
			if invalid.Code != http.StatusBadRequest {
				t.Fatalf("duplicate report pagination %s%s status=%d body=%s, want 400", endpoint, duplicateQuery, invalid.Code, invalid.Body.String())
			}
		}
	}

	var auditCount int
	if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM audit.events WHERE entity_type='finance_report' AND entity_id=$1::uuid AND action IN ('finance.report.prepared','finance.report.submitted','finance.report.reviewed','finance.report.version_created','finance.report.decided')`,prepared.ReportID).Scan(&auditCount);err!=nil{t.Fatalf("count audit events: %v",err)}
	if auditCount!=7{t.Fatalf("audit event count=%d, want 7",auditCount)}
	if _,err:=db.ExecContext(ctx,`UPDATE finance.report_versions SET report_data='{}'::jsonb WHERE id=$1::uuid`,prepared.VersionID);err==nil{t.Fatal("database allowed rewriting immutable report snapshot")}
	if _,err:=db.ExecContext(ctx,`DELETE FROM finance.report_versions WHERE id=$1::uuid`,prepared.VersionID);err==nil{t.Fatal("database allowed deleting financial report version")}
	if _,err:=db.ExecContext(ctx,"UPDATE finance.report_events SET reason = 'tampered' WHERE report_id=$1::uuid",prepared.ReportID);err==nil{t.Fatal("database allowed rewriting immutable report event")}
	if _,err:=db.ExecContext(ctx,"DELETE FROM finance.report_events WHERE report_id=$1::uuid",prepared.ReportID);err==nil{t.Fatal("database allowed deleting immutable report event")}
	if _,err:=db.ExecContext(ctx,"TRUNCATE finance.report_events");err==nil{t.Fatal("database allowed truncating report events")}
	if _,err:=db.ExecContext(ctx,"TRUNCATE finance.report_versions");err==nil{t.Fatal("database allowed truncating report versions")}
	if _,err:=db.ExecContext(ctx,"TRUNCATE finance.reports");err==nil{t.Fatal("database allowed truncating report identities")}
	if err:=archivePeriodFixture(ctx,db,periodID);err!=nil{t.Fatalf("archive fixture period: %v",err)}
	archivedWrite:=call(preparer,http.MethodPost,base+"/"+prepared.ReportID+"/versions",`{"change_reason":"Attempt after archive"}`)
	if archivedWrite.Code!=http.StatusConflict{t.Fatalf("archived-period report write status=%d body=%s, want 409",archivedWrite.Code,archivedWrite.Body.String())}
}
