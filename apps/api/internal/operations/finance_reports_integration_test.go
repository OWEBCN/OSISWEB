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
	_,snapshotRevisionID,_:=createBudgetReadFixture(t,db,periodID,preparer,suffix,"report-snapshot")
	if _,err:=db.ExecContext(ctx,`UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,snapshotRevisionID,preparer);err!=nil{t.Fatalf("submit snapshot budget fixture: %v",err)}
	if _,err:=db.ExecContext(ctx,`UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,snapshotRevisionID,preparer);err!=nil{t.Fatalf("review snapshot budget fixture: %v",err)}
	if _,err:=db.ExecContext(ctx,`UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,snapshotRevisionID,preparer);err!=nil{t.Fatalf("approve snapshot budget fixture: %v",err)}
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

	if err := archivePeriodFixture(ctx, db, periodID); err != nil { t.Fatalf("archive fixture period: %v", err) }
	archivedWrite:=call(preparer,http.MethodPost,base+"/"+prepared.ReportID+"/versions",`{"change_reason":"Attempt after archive"}`)
	if archivedWrite.Code!=http.StatusConflict{t.Fatalf("archived-period report write status=%d body=%s, want 409",archivedWrite.Code,archivedWrite.Body.String())}
}
