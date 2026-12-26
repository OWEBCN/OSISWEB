package operations

import (
	"context"
	"database/sql"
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

type budgetReadIntegrationSession struct {
	userID string
}

func (s budgetReadIntegrationSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "finance-budget-read-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func createBudgetReadFixture(t *testing.T, db *sql.DB, periodID, actorID, suffix, marker string) (string,string,string) {
	t.Helper()
	ctx:=context.Background()
	var planID,revisionID,lineID string
	if err:=db.QueryRowContext(ctx,`
		INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,description,created_by)
		VALUES($1::uuid,'organization',$2,$3,'Read-scope fixture',$4::uuid)
		RETURNING id::text
	`,periodID,"budget_read_"+marker+"_"+suffix,"Budget read "+marker,actorID).Scan(&planID);err!=nil{
		t.Fatalf("create %s budget plan: %v",marker,err)
	}
	if err:=db.QueryRowContext(ctx,`
		INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by)
		VALUES($1::uuid,$2::uuid,1,'IDR',$3::uuid)
		RETURNING id::text
	`,planID,periodID,actorID).Scan(&revisionID);err!=nil{
		t.Fatalf("create %s budget revision: %v",marker,err)
	}
	if err:=db.QueryRowContext(ctx,`
		INSERT INTO finance.budget_lines(budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount,sort_order)
		VALUES($1::uuid,$2::uuid,$3::uuid,'line-a','facility','Budget read fixture line',250000,1)
		RETURNING id::text
	`,revisionID,planID,periodID).Scan(&lineID);err!=nil{
		t.Fatalf("create %s budget line: %v",marker,err)
	}
	if _,err:=db.ExecContext(ctx,`
		INSERT INTO finance.budget_events(budget_plan_id,budget_revision_id,period_id,actor_user_id,event_type,after_state,reason)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'created',$5::jsonb,'Read-scope integration fixture')
	`,planID,revisionID,periodID,actorID,`{"title":"Budget read `+marker+`","status":"draft"}`);err!=nil{
		t.Fatalf("create %s budget event: %v",marker,err)
	}
	return planID,revisionID,lineID
}

func TestBudgetReadEndpointsEnforceExactPeriodAssignment(t *testing.T){
	db:=openPeriodLockIntegrationDB(t)
	ctx:=context.Background()
	suffix:=fmt.Sprintf("%d",time.Now().UnixNano())
	createUser:=func(prefix string)string{
		t.Helper()
		var id string
		if err:=db.QueryRowContext(ctx,`
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
		`,prefix+"_"+suffix).Scan(&id);err!=nil{t.Fatalf("create %s user: %v",prefix,err)}
		return id
	}
	ownerID:=createUser("budget_read_owner")
	otherPeriodUserID:=createUser("budget_read_other_period")
	periodID:=createPeriodLockFixture(t,db,"draft")
	otherPeriodID:=createPeriodLockFixture(t,db,"draft")
	planID,revisionID,lineID:=createBudgetReadFixture(t,db,periodID,ownerID,suffix,"period-a")
	if _,err:=db.ExecContext(ctx,"UPDATE finance.budget_lines SET planned_amount=9007199254740993 WHERE id=$1::uuid",lineID);err!=nil{t.Fatalf("set exact large budget amount: %v",err)}

	if _,err:=db.ExecContext(ctx,`
		INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by)
		SELECT $1::uuid,$2::uuid,n+1,'IDR',$3::uuid FROM generate_series(1,205) AS n
	`,planID,periodID,ownerID);err!=nil{t.Fatalf("create budget revision pagination fixtures: %v",err)}
	if _,err:=db.ExecContext(ctx,`
		INSERT INTO finance.budget_lines(budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount,sort_order)
		SELECT $1::uuid,$2::uuid,$3::uuid,'pagination-line-'||n::text,'facility','Budget line pagination fixture',1,n+1
		FROM generate_series(1,205) AS n
	`,revisionID,planID,periodID);err!=nil{t.Fatalf("create budget line pagination fixtures: %v",err)}
	// Create enough additional period-A plans to exercise multiple pages.
	for i:=0;i<301;i++{
		if _,err:=db.ExecContext(ctx,`INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,description,created_by)
			VALUES($1::uuid,'organization',$2,$3,'Pagination fixture',$4::uuid)`,
			periodID,fmt.Sprintf("budget_page_%s_%03d",suffix,i),fmt.Sprintf("Budget page %03d",i),ownerID);err!=nil{
			t.Fatalf("create budget pagination fixture %d: %v",i,err)
		}
	}
	otherPlanID,otherRevisionID,_:=createBudgetReadFixture(t,db,otherPeriodID,otherPeriodUserID,suffix,"period-b")

	var roleID,permissionID string
	if err:=db.QueryRowContext(ctx,`
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Finance budget read integration role') RETURNING id::text
	`,"budget_read_"+suffix).Scan(&roleID);err!=nil{t.Fatalf("create budget read role: %v",err)}
	if err:=db.QueryRowContext(ctx,`
		SELECT id::text FROM access.permissions WHERE permission_code='finance.budget.read'
	`).Scan(&permissionID);err!=nil{t.Fatalf("resolve finance.budget.read: %v",err)}
	if _,err:=db.ExecContext(ctx,`
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`,roleID,permissionID);err!=nil{t.Fatalf("grant test-only budget read: %v",err)}
	for _,assignment:=range []struct{userID,periodID string}{{ownerID,periodID},{otherPeriodUserID,otherPeriodID}}{
		if _,err:=db.ExecContext(ctx,`
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`,assignment.userID,roleID,assignment.periodID);err!=nil{t.Fatalf("assign budget read permission: %v",err)}
	}

	call:=func(userID string,authenticated bool,method,path string)*httptest.ResponseRecorder{
		t.Helper()
		handler,err:=NewHandler(db,budgetReadIntegrationSession{userID:userID},authz.NewService(db),func(next http.Handler)http.Handler{return next})
		if err!=nil{t.Fatalf("create operations handler: %v",err)}
		mux:=http.NewServeMux();handler.Register(mux)
		request:=httptest.NewRequest(method,path,strings.NewReader(""))
		if authenticated{request.AddCookie(&http.Cookie{Name:session.CookieName,Value:"finance-budget-read-integration-session"})}
		response:=httptest.NewRecorder();mux.ServeHTTP(response,request);return response
	}
	basePath:="/api/v1/operations/periods/"+periodID
	plans:=call(ownerID,true,http.MethodGet,basePath+"/budgets")
	if plans.Code!=http.StatusOK{t.Fatalf("budget plan list status=%d body=%s",plans.Code,plans.Body.String())}
	if got:=plans.Header().Get("Cache-Control");got!="no-store"{t.Fatalf("budget plan list Cache-Control=%q, want no-store",got)}
	if got:=plans.Header().Get("Pragma");got!="no-cache"{t.Fatalf("budget plan list Pragma=%q, want no-cache",got)}
	var planPayload struct{
		Items []struct{ID string `json:"id"`; PeriodID string `json:"period_id"`; Title string `json:"title"`} `json:"items"`
		Limit int `json:"limit"`; Offset int `json:"offset"`; HasMore bool `json:"has_more"`
	}
	if err:=json.Unmarshal(plans.Body.Bytes(),&planPayload);err!=nil{t.Fatalf("decode budget plans: %v",err)}
	if len(planPayload.Items)!=100||planPayload.Limit!=100||planPayload.Offset!=0||!planPayload.HasMore{
		t.Fatalf("budget first page=%+v, want 100 rows and has_more=true",planPayload)
	}
	seenPlans:=map[string]bool{}
	for _,item:=range planPayload.Items{if item.PeriodID!=periodID{t.Fatalf("budget first page contains wrong period: %+v",item)};seenPlans[item.ID]=true}
	for _,offset:=range []int{100,200,300}{
		page:=call(ownerID,true,http.MethodGet,basePath+fmt.Sprintf("/budgets?limit=100&offset=%d",offset))
		if page.Code!=http.StatusOK{t.Fatalf("budget page offset=%d status=%d body=%s",offset,page.Code,page.Body.String())}
		var payload struct{Items []struct{ID string `json:"id"`;PeriodID string `json:"period_id"`} `json:"items"`;Limit int `json:"limit"`;Offset int `json:"offset"`;HasMore bool `json:"has_more"`}
		if err:=json.Unmarshal(page.Body.Bytes(),&payload);err!=nil{t.Fatalf("decode budget page offset=%d: %v",offset,err)}
		wantCount:=100;if offset==300{wantCount=2}
		wantMore:=offset<300
		if len(payload.Items)!=wantCount||payload.Limit!=100||payload.Offset!=offset||payload.HasMore!=wantMore{
			t.Fatalf("budget page offset=%d payload=%+v, want count=%d has_more=%v",offset,payload,wantCount,wantMore)
		}
		for _,item:=range payload.Items{if item.PeriodID!=periodID{t.Fatalf("budget page contains wrong period: %+v",item)};if seenPlans[item.ID]{t.Fatalf("budget pagination duplicated plan %s",item.ID)};seenPlans[item.ID]=true}
	}
	if len(seenPlans)!=302||!seenPlans[planID]{t.Fatalf("budget pagination collected %d unique plans, want 302 including fixture plan",len(seenPlans))}
	if strings.Contains(plans.Body.String(),otherPlanID){t.Fatalf("budget plan list leaked period-B plan: %s",plans.Body.String())}
	for _,invalidPath:=range []string{basePath+"/budgets?limit=101",basePath+"/budgets?limit=0",basePath+"/budgets?offset=10001",basePath+"/budgets?offset=-1"}{
		invalid:=call(ownerID,true,http.MethodGet,invalidPath)
		if invalid.Code!=http.StatusBadRequest{t.Fatalf("invalid budget pagination %q status=%d body=%s, want 400",invalidPath,invalid.Code,invalid.Body.String())}
	}

	for _, duplicatePath := range []string{
		basePath+"/budgets?limit=10&limit=20",
		basePath+"/budgets?offset=1&offset=2",
	} {
		invalid := call(ownerID, true, http.MethodGet, duplicatePath)
		if invalid.Code != http.StatusBadRequest {
			t.Fatalf("duplicate budget pagination %q status=%d body=%s, want 400", duplicatePath, invalid.Code, invalid.Body.String())
		}
	}

	revisionIDs:=make(map[string]bool)
	revisionTotal:=0
	for offset:=0;offset<=200;offset+=100{
		revisions:=call(ownerID,true,http.MethodGet,basePath+"/budgets/"+planID+"/revisions?limit=100&offset="+fmt.Sprintf("%d",offset))
		if revisions.Code!=http.StatusOK{t.Fatalf("budget revision page offset=%d status=%d body=%s",offset,revisions.Code,revisions.Body.String())}
		var payload struct{Items []struct{ID string `json:"id"`;Number int `json:"revision_number"`} `json:"items"`;Limit int `json:"limit"`;Offset int `json:"offset"`;HasMore bool `json:"has_more"`}
		if err:=json.Unmarshal(revisions.Body.Bytes(),&payload);err!=nil{t.Fatalf("decode budget revision page: %v",err)}
		if payload.Limit!=100||payload.Offset!=offset||payload.HasMore!=(offset<200){t.Fatalf("budget revision pagination metadata=%+v offset=%d",payload,offset)}
		for _,item:=range payload.Items{if revisionIDs[item.ID]{t.Fatalf("duplicate budget revision across pages: %s",item.ID)};revisionIDs[item.ID]=true;revisionTotal++;if item.ID==revisionID&&item.Number!=1{t.Fatalf("original budget revision number=%d, want 1",item.Number)}}
	}
	if revisionTotal!=206||!revisionIDs[revisionID]{t.Fatalf("budget revisions total=%d, want 206 including original revision",revisionTotal)}
	for _,query:=range []string{"?limit=0","?limit=101","?limit=bad","?offset=-1","?offset=10001","?offset=bad"}{invalid:=call(ownerID,true,http.MethodGet,basePath+"/budgets/"+planID+"/revisions"+query);if invalid.Code!=http.StatusBadRequest{t.Fatalf("invalid budget revision pagination %q status=%d",query,invalid.Code)}}

	lineIDs:=make(map[string]bool)
	lineTotal:=0
	for offset:=0;offset<=200;offset+=100{
		lines:=call(ownerID,true,http.MethodGet,basePath+"/budget-revisions/"+revisionID+"/lines?limit=100&offset="+fmt.Sprintf("%d",offset))
		if lines.Code!=http.StatusOK{t.Fatalf("budget line page offset=%d status=%d body=%s",offset,lines.Code,lines.Body.String())}
		var payload struct{Items []struct{ID string `json:"id"`;Amount string `json:"planned_amount"`} `json:"items"`;Limit int `json:"limit"`;Offset int `json:"offset"`;HasMore bool `json:"has_more"`}
		if err:=json.Unmarshal(lines.Body.Bytes(),&payload);err!=nil{t.Fatalf("decode budget line page: %v",err)}
		if payload.Limit!=100||payload.Offset!=offset||payload.HasMore!=(offset<200){t.Fatalf("budget line pagination metadata=%+v offset=%d",payload,offset)}
		for _,item:=range payload.Items{if lineIDs[item.ID]{t.Fatalf("duplicate budget line across pages: %s",item.ID)};lineIDs[item.ID]=true;lineTotal++;if item.ID==lineID&&item.Amount!="9007199254740993"{t.Fatalf("exact budget amount=%s",item.Amount)}}
	}
	if lineTotal!=206||!lineIDs[lineID]{t.Fatalf("budget lines total=%d, want 206 including original line",lineTotal)}
	for _,query:=range []string{"?limit=0","?limit=101","?limit=bad","?offset=-1","?offset=10001","?offset=bad"}{invalid:=call(ownerID,true,http.MethodGet,basePath+"/budget-revisions/"+revisionID+"/lines"+query);if invalid.Code!=http.StatusBadRequest{t.Fatalf("invalid budget line pagination %q status=%d",query,invalid.Code)}}

	history:=call(ownerID,true,http.MethodGet,basePath+"/budget-revisions/"+revisionID+"/history")
	if history.Code!=http.StatusOK{t.Fatalf("budget revision history status=%d body=%s",history.Code,history.Body.String())}
	var historyPayload struct{Items []struct{EventType string `json:"event_type"`; ActorID string `json:"actor_user_id"`} `json:"items"`}
	if err:=json.Unmarshal(history.Body.Bytes(),&historyPayload);err!=nil{t.Fatalf("decode budget history: %v",err)}
	if len(historyPayload.Items)!=1||historyPayload.Items[0].EventType!="created"||historyPayload.Items[0].ActorID!=ownerID{
		t.Fatalf("budget history=%+v, want one period-A create event by the fixture actor",historyPayload.Items)
	}

	if _,err:=db.ExecContext(ctx,`
		INSERT INTO finance.budget_events(budget_plan_id,budget_revision_id,period_id,actor_user_id,event_type,after_state,reason)
		SELECT $1::uuid,$2::uuid,$3::uuid,$4::uuid,'created',jsonb_build_object('fixture',n),'Budget history pagination fixture'
		FROM generate_series(1,205) AS n
	`,planID,revisionID,periodID,ownerID);err!=nil{t.Fatalf("create budget history pagination fixtures: %v",err)}
	historyIDs:=make(map[string]bool)
	historyTotal:=0
	for offset:=0;offset<=200;offset+=100{
		page:=call(ownerID,true,http.MethodGet,basePath+fmt.Sprintf("/budget-revisions/%s/history?limit=100&offset=%d",revisionID,offset))
		if page.Code!=http.StatusOK{t.Fatalf("budget history page offset=%d status=%d body=%s",offset,page.Code,page.Body.String())}
		var payload struct{Items []struct{ID string `json:"id"`} `json:"items"`;Limit int `json:"limit"`;Offset int `json:"offset"`;HasMore bool `json:"has_more"`}
		if err:=json.Unmarshal(page.Body.Bytes(),&payload);err!=nil{t.Fatalf("decode budget history page: %v",err)}
		wantCount:=100;if offset==200{wantCount=6}
		if len(payload.Items)!=wantCount||payload.Limit!=100||payload.Offset!=offset||payload.HasMore!=(offset==0||offset==100){t.Fatalf("budget history page metadata offset=%d payload=%+v wantCount=%d",offset,payload,wantCount)}
		for _,item:=range payload.Items{if historyIDs[item.ID]{t.Fatalf("duplicate budget event across pages: %s",item.ID)};historyIDs[item.ID]=true;historyTotal++}
	}
	if historyTotal!=206{t.Fatalf("budget event history total=%d, want 206",historyTotal)}
	for _,query:=range []string{"?limit=0","?limit=101","?limit=bad","?offset=-1","?offset=10001","?offset=bad"}{
		invalid:=call(ownerID,true,http.MethodGet,basePath+"/budget-revisions/"+revisionID+"/history"+query)
		if invalid.Code!=http.StatusBadRequest{t.Fatalf("invalid budget history pagination %q status=%d body=%s",query,invalid.Code,invalid.Body.String())}
	}

	crossRevision:=call(ownerID,true,http.MethodGet,basePath+"/budgets/"+otherPlanID+"/revisions")
	if crossRevision.Code!=http.StatusOK{t.Fatalf("cross-period plan revisions status=%d body=%s",crossRevision.Code,crossRevision.Body.String())}
	var crossRevisionPayload struct{Items []json.RawMessage `json:"items"`}
	if err:=json.Unmarshal(crossRevision.Body.Bytes(),&crossRevisionPayload);err!=nil{t.Fatalf("decode cross-period revisions: %v",err)}
	if len(crossRevisionPayload.Items)!=0{t.Fatalf("cross-period plan ID disclosed %d revisions",len(crossRevisionPayload.Items))}
	crossHistory:=call(ownerID,true,http.MethodGet,basePath+"/budget-revisions/"+otherRevisionID+"/history")
	if crossHistory.Code!=http.StatusOK{t.Fatalf("cross-period revision history status=%d body=%s",crossHistory.Code,crossHistory.Body.String())}
	var crossHistoryPayload struct{Items []json.RawMessage `json:"items"`}
	if err:=json.Unmarshal(crossHistory.Body.Bytes(),&crossHistoryPayload);err!=nil{t.Fatalf("decode cross-period history: %v",err)}
	if len(crossHistoryPayload.Items)!=0{t.Fatalf("cross-period budget history disclosed %d events",len(crossHistoryPayload.Items))}

	denied:=call(otherPeriodUserID,true,http.MethodGet,basePath+"/budgets")
	if denied.Code!=http.StatusForbidden{t.Fatalf("other-period budget reader status=%d body=%s, want 403",denied.Code,denied.Body.String())}
	anonymous:=call("",false,http.MethodGet,basePath+"/budgets")
	if anonymous.Code!=http.StatusUnauthorized{t.Fatalf("anonymous budget reader status=%d body=%s, want 401",anonymous.Code,anonymous.Body.String())}
}


func TestBudgetScopeOptionsEnforceExactPeriodAssignment(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var id string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
		`, prefix+"_"+suffix).Scan(&id); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return id
	}
	ownerID := createUser("budget_scope_owner")
	otherID := createUser("budget_scope_other")
	periodID := createPeriodLockFixture(t, db, "draft")
	otherPeriodID := createPeriodLockFixture(t, db, "draft")
	createScope := func(targetPeriod, marker string, actor string) (string, string) {
		t.Helper()
		var divisionID, prokerID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO organization.divisions(period_id,division_code,name)
			VALUES($1::uuid,$2,$3) RETURNING id::text
		`, targetPeriod, "DIV_"+marker, "Division "+marker).Scan(&divisionID); err != nil {
			t.Fatalf("create %s division: %v", marker, err)
		}
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.prokers(period_id,division_id,code,title,created_by)
			VALUES($1::uuid,$2::uuid,$3,$4,$5::uuid) RETURNING id::text
		`, targetPeriod, divisionID, "PRO_"+marker, "Proker "+marker, actor).Scan(&prokerID); err != nil {
			t.Fatalf("create %s Proker: %v", marker, err)
		}
		return divisionID, prokerID
	}
	divisionID, prokerID := createScope(periodID, "A", ownerID)
	otherDivisionID, otherProkerID := createScope(otherPeriodID, "B", otherID)

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Finance budget scope integration role') RETURNING id::text
	`, "budget_scope_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.budget.read'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve finance.budget.read: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only budget read: %v", err)
	}
	for _, assignment := range []struct{ userID, periodID string }{{ownerID, periodID}, {otherID, otherPeriodID}} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, assignment.userID, roleID, assignment.periodID); err != nil {
			t.Fatalf("assign budget read: %v", err)
		}
	}
	call := func(userID string, authenticated bool, targetPeriod string) *httptest.ResponseRecorder {
		t.Helper()
		handler, err := NewHandler(db, budgetReadIntegrationSession{userID: userID}, authz.NewService(db), func(next http.Handler) http.Handler { return next })
		if err != nil { t.Fatalf("create handler: %v", err) }
		mux := http.NewServeMux()
		handler.Register(mux)
		request := httptest.NewRequest(http.MethodGet, "/api/v1/operations/periods/"+targetPeriod+"/budget-scopes", nil)
		if authenticated { request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-budget-read-integration-session"}) }
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}
	response := call(ownerID, true, periodID)
	if response.Code != http.StatusOK { t.Fatalf("budget scopes status=%d body=%s", response.Code, response.Body.String()) }
	if response.Header().Get("Cache-Control") != "no-store" { t.Fatalf("Cache-Control=%q, want no-store", response.Header().Get("Cache-Control")) }
	var payload struct {
		PeriodID string `json:"period_id"`
		Divisions []struct { ID string `json:"id"`; Code string `json:"code"`; Name string `json:"name"` } `json:"divisions"`
		Prokers []struct { ID string `json:"id"`; DivisionID string `json:"division_id"`; Code string `json:"code"`; Title string `json:"title"` } `json:"prokers"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil { t.Fatalf("decode budget scopes: %v", err) }
	if payload.PeriodID != periodID || len(payload.Divisions) != 1 || payload.Divisions[0].ID != divisionID || payload.Divisions[0].Code != "DIV_A" || len(payload.Prokers) != 1 || payload.Prokers[0].ID != prokerID || payload.Prokers[0].DivisionID != divisionID || payload.Prokers[0].Code != "PRO_A" {
		t.Fatalf("budget scope options=%+v, want only period-A canonical division and Proker", payload)
	}
	if strings.Contains(response.Body.String(), otherDivisionID) || strings.Contains(response.Body.String(), otherProkerID) {
		t.Fatalf("budget scope catalog leaked other-period identifiers: %s", response.Body.String())
	}
	denied := call(otherID, true, periodID)
	if denied.Code != http.StatusForbidden { t.Fatalf("cross-period budget scope status=%d, want 403", denied.Code) }
	anonymous := call("", false, periodID)
	if anonymous.Code != http.StatusUnauthorized { t.Fatalf("anonymous budget scope status=%d, want 401", anonymous.Code) }
}
