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

func TestBudgetActualReportUsesLatestApprovedRevisionAndExactCurrencyCategory(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var ownerID, otherID string
	for _, target := range []*string{&ownerID,&otherID} {
		if err:=db.QueryRowContext(ctx,`INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text`, "budget_actual_"+suffix+fmt.Sprint(target==&otherID)).Scan(target);err!=nil { t.Fatal(err) }
	}
	periodID:=createPeriodLockFixture(t,db,"draft")
	otherPeriodID:=createPeriodLockFixture(t,db,"draft")
	_,idrRevision,_:=createBudgetReadFixture(t,db,periodID,ownerID,suffix,"actual-idr")
	_,usdRevision,_:=createBudgetReadFixture(t,db,periodID,ownerID,suffix,"actual-usd")
	for _,revision:=range []struct{id,currency string}{{idrRevision,"IDR"},{usdRevision,"USD"}} {
		if _,err:=db.ExecContext(ctx,`UPDATE finance.budget_revisions SET currency_code=$2 WHERE id=$1::uuid`,revision.id,revision.currency);err!=nil { t.Fatalf("set %s budget currency: %v",revision.currency,err) }
		if _,err:=db.ExecContext(ctx,`UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,revision.id,ownerID);err!=nil { t.Fatalf("submit %s budget: %v",revision.currency,err) }
		if _,err:=db.ExecContext(ctx,`UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,revision.id,ownerID);err!=nil { t.Fatalf("review %s budget: %v",revision.currency,err) }
		if _,err:=db.ExecContext(ctx,`UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,revision.id,ownerID);err!=nil { t.Fatalf("approve %s budget: %v",revision.currency,err) }
	}
	for _,entry:=range []struct{amount int64;currency,category,key string}{{100000,"IDR","facility","budget_actual_idr_"+suffix},{10000,"USD","facility","budget_actual_usd_"+suffix},{30000,"IDR","transport","budget_actual_unplanned_"+suffix}} {
		if _,err:=db.ExecContext(ctx,`
			INSERT INTO finance.cashbook_transactions(period_id,transaction_type,direction,amount,currency_code,account_code,category_code,description,occurred_at,idempotency_key,created_by)
			VALUES($1::uuid,'adjustment','out',$2,$3,'bank',$4,'Budget actual integration fixture',CURRENT_TIMESTAMP,$5,$6::uuid)
		`,periodID,entry.amount,entry.currency,entry.category,entry.key,ownerID);err!=nil { t.Fatalf("insert %s/%s actual: %v",entry.currency,entry.category,err) }
	}

	var reversedID string
	if err:=db.QueryRowContext(ctx,`
		INSERT INTO finance.cashbook_transactions(period_id,transaction_type,direction,amount,currency_code,account_code,category_code,description,occurred_at,idempotency_key,created_by)
		VALUES($1::uuid,'adjustment','out',7000,'IDR','bank','reversed_expense','Original expense later reversed',CURRENT_TIMESTAMP,$2,$3::uuid)
		RETURNING id::text
	`,periodID,"budget_actual_reversed_original_"+suffix,ownerID).Scan(&reversedID);err!=nil { t.Fatal(err) }
	if _,err:=db.ExecContext(ctx,`
		INSERT INTO finance.cashbook_transactions(period_id,transaction_type,direction,amount,currency_code,account_code,category_code,description,occurred_at,idempotency_key,reverses_transaction_id,created_by)
		VALUES($1::uuid,'reversal','in',7000,'IDR','bank','reversed_expense','Reversal of original expense',CURRENT_TIMESTAMP,$2,$3::uuid,$4::uuid)
	`,periodID,"budget_actual_reversal_"+suffix,reversedID,ownerID);err!=nil { t.Fatal(err) }

	var roleID,budgetPermission,cashbookPermission string
	if err:=db.QueryRowContext(ctx,`INSERT INTO access.roles(role_code,name) VALUES($1,'Budget actual integration role') RETURNING id::text`,"budget_actual_"+suffix).Scan(&roleID);err!=nil { t.Fatal(err) }
	for code,target:=range map[string]*string{"finance.budget.read":&budgetPermission,"finance.cashbook.read":&cashbookPermission} {
		if err:=db.QueryRowContext(ctx,`SELECT id::text FROM access.permissions WHERE permission_code=$1`,code).Scan(target);err!=nil { t.Fatal(err) }
		if _,err:=db.ExecContext(ctx,`INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`,roleID,*target);err!=nil { t.Fatal(err) }
	}
	for _,assignment:=range []struct{user,period string}{{ownerID,periodID},{otherID,otherPeriodID}} {
		if _,err:=db.ExecContext(ctx,`INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`,assignment.user,roleID,assignment.period);err!=nil { t.Fatal(err) }
	}
	handler,err:=NewHandler(db,budgetReadIntegrationSession{userID:ownerID},authz.NewService(db),func(next http.Handler)http.Handler{return next});if err!=nil {t.Fatal(err)}
	mux:=http.NewServeMux();handler.Register(mux)
	call:=func(user,period string)*httptest.ResponseRecorder {
		t.Helper()
		h,err:=NewHandler(db,budgetReadIntegrationSession{userID:user},authz.NewService(db),func(next http.Handler)http.Handler{return next});if err!=nil{t.Fatal(err)}
		m:=http.NewServeMux();h.Register(m)
		req:=httptest.NewRequest(http.MethodGet,"/api/v1/operations/periods/"+period+"/budgets/actuals",nil)
		req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"finance-budget-read-integration-session"})
		rec:=httptest.NewRecorder();m.ServeHTTP(rec,req);return rec
	}
	response:=call(ownerID,periodID)
	if response.Code!=http.StatusOK {t.Fatalf("budget actual status=%d body=%s",response.Code,response.Body.String())}
	if response.Header().Get("Cache-Control")!="no-store" {t.Fatalf("cache control=%q",response.Header().Get("Cache-Control"))}
	var payload struct{PeriodID string `json:"period_id"`; Matching string `json:"matching"`; Items []struct{Currency string `json:"currency_code"`; Category string `json:"category_code"`; Planned string `json:"planned_amount"`; Actual string `json:"actual_amount"`; Variance string `json:"variance_amount"`; HasBudget bool `json:"has_budget"`; HasActual bool `json:"has_actual"`} `json:"items"`}
	if err:=json.Unmarshal(response.Body.Bytes(),&payload);err!=nil{t.Fatal(err)}
	if payload.PeriodID!=periodID||payload.Matching!="exact_currency_and_category_code"||len(payload.Items)!=4 {t.Fatalf("unexpected report: %+v",payload)}
	got:=map[string]struct{planned,actual,variance string;budget,hasActual bool}{}
	for _,row:=range payload.Items {got[row.Currency+":"+row.Category]=struct{planned,actual,variance string;budget,hasActual bool}{row.Planned,row.Actual,row.Variance,row.HasBudget,row.HasActual}}
	if got["IDR:facility"].planned!="250000"||got["IDR:facility"].actual!="100000"||got["IDR:facility"].variance!="150000" {t.Fatalf("IDR facility mismatch: %+v",got["IDR:facility"])}
	if got["USD:facility"].planned!="250000"||got["USD:facility"].actual!="10000"||got["USD:facility"].variance!="240000" {t.Fatalf("USD facility mixed currency: %+v",got["USD:facility"])}
	if got["IDR:transport"].planned!="0"||got["IDR:transport"].actual!="30000"||got["IDR:transport"].variance!="-30000"||got["IDR:transport"].budget||!got["IDR:transport"].hasActual {t.Fatalf("unbudgeted actual missing: %+v",got["IDR:transport"])}
	if got["IDR:reversed_expense"].actual!="0"||!got["IDR:reversed_expense"].hasActual {t.Fatalf("reversed expense was not netted: %+v",got["IDR:reversed_expense"])}
	callExport:=func(user,period,query string)*httptest.ResponseRecorder{
		t.Helper()
		h,err:=NewHandler(db,budgetReadIntegrationSession{userID:user},authz.NewService(db),func(next http.Handler)http.Handler{return next});if err!=nil{t.Fatal(err)}
		m:=http.NewServeMux();h.Register(m)
		req:=httptest.NewRequest(http.MethodGet,"/api/v1/operations/periods/"+period+"/budgets/actuals/export.xlsx"+query,nil)
		req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"finance-budget-read-integration-session"})
		rec:=httptest.NewRecorder();m.ServeHTTP(rec,req);return rec
	}
	exported:=callExport(ownerID,periodID,"?currency=IDR&coverage=budget")
	if exported.Code!=http.StatusOK{t.Fatalf("Budget vs Actual XLSX export status=%d body=%s",exported.Code,exported.Body.String())}
	if exported.Header().Get("Cache-Control")!="no-store"||!strings.Contains(exported.Header().Get("Content-Type"),"spreadsheetml.sheet")||exported.Body.Len()<2||string(exported.Body.Bytes()[:2])!="PK"{t.Fatalf("invalid XLSX export headers/body: headers=%v length=%d",exported.Header(),exported.Body.Len())}
	if invalid:=callExport(ownerID,periodID,"?coverage=unknown");invalid.Code!=http.StatusBadRequest{t.Fatalf("invalid export filter status=%d want 400",invalid.Code)}
	if denied:=callExport(otherID,periodID,"");denied.Code!=http.StatusForbidden{t.Fatalf("cross-period XLSX export status=%d want 403",denied.Code)}
	if cross:=call(otherID,periodID);cross.Code!=http.StatusForbidden {t.Fatalf("cross-period status=%d want 403",cross.Code)}
	if leaked:=call(ownerID,otherPeriodID);leaked.Code!=http.StatusForbidden {t.Fatalf("unassigned period status=%d want 403",leaked.Code)}
}
