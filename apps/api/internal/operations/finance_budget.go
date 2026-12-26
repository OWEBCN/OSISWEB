package operations

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type budgetPlanRequest struct {
	ScopeType string `json:"scope_type"`
	DivisionID *string `json:"division_id"`
	ProkerID *string `json:"proker_id"`
	PlanKey string `json:"plan_key"`
	Title string `json:"title"`
	Description string `json:"description"`
	CurrencyCode string `json:"currency_code"`
}
type budgetRevisionRequest struct { ChangeReason string `json:"change_reason"` }
type budgetLineRequest struct {
	LineKey string `json:"line_key"`
	CategoryCode string `json:"category_code"`
	Description string `json:"description"`
	PlannedAmount int64JSON `json:"planned_amount"`
	SortOrder int `json:"sort_order"`
}
type budgetReviewRequest struct { Action string `json:"action"`; Reason string `json:"reason"` }
type budgetDecisionRequest struct { Decision string `json:"decision"`; Reason string `json:"reason"` }

func decodeBudgetJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 24*1024)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return false
	}
	if err := rejectDuplicateBudgetJSONKeys(body); err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return false
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeOperationsError(w, http.StatusBadRequest)
		return false
	}
	return true
}
func (h *Handler) budgetPeriodScope(r *http.Request)(authz.Scope,error) {
	id:=strings.TrimSpace(r.PathValue("periodID"))
	if !validOperationsUUID(id) { return authz.Scope{},errors.New("invalid period id") }
	return authz.Scope{Type:authz.ScopePeriod,PeriodID:id},nil
}
func budgetActor(r *http.Request, action string)(auditlog.Event,bool) {
	e:=auditlog.EventFromContext(r.Context(),action,auditlog.OutcomeSuccess)
	return e,e.ActorType==auditlog.ActorUser && validOperationsUUID(e.ActorUserID)
}
func writeBudgetEvent(ctx context.Context, tx *sql.Tx, planID,revisionID,periodID,actorID,eventType string,before,after any,reason string) error {
	b,err:=json.Marshal(after); if err!=nil{return err}
	var beforeJSON any
	if before!=nil { raw,e:=json.Marshal(before); if e!=nil{return e}; beforeJSON=string(raw) }
	_,err=tx.ExecContext(ctx, `INSERT INTO finance.budget_events
		(budget_plan_id,budget_revision_id,period_id,actor_user_id,event_type,before_state,after_state,reason)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6::jsonb,$7::jsonb,$8)`,
		planID,revisionID,periodID,actorID,eventType,beforeJSON,string(b),reason)
	return err
}

func (h *Handler) listBudgetPlans(w http.ResponseWriter,r *http.Request) {
	s,ok:=authz.ScopeFromContext(r.Context()); if !ok || s.Type!=authz.ScopePeriod || !validOperationsUUID(s.PeriodID) { writeOperationsError(w,503); return }
	limit,offset,valid:=budgetPlanListPagination(r)
	if !valid { writeOperationsError(w,http.StatusBadRequest); return }
	rows,err:=h.db.QueryContext(r.Context(),`SELECT p.id::text,p.period_id::text,p.scope_type,p.division_id::text,p.proker_id::text,p.plan_key,p.title,p.description,p.created_at::text,
		COALESCE((SELECT max(br.revision_number) FROM finance.budget_revisions br WHERE br.budget_plan_id=p.id),0),
		COALESCE((SELECT br.status FROM finance.budget_revisions br WHERE br.budget_plan_id=p.id ORDER BY br.revision_number DESC LIMIT 1),'')
		FROM finance.budget_plans p WHERE p.period_id=$1::uuid ORDER BY p.created_at DESC,p.id DESC LIMIT $2 OFFSET $3`,s.PeriodID,limit+1,offset)
	if err!=nil {writeOperationsError(w,503);return}; defer rows.Close()
	items:=make([]map[string]any,0,limit+1)
	for rows.Next(){ var id,period,scope,key,title,desc,created,status string; var division,proker sql.NullString; var revision int
		if err:=rows.Scan(&id,&period,&scope,&division,&proker,&key,&title,&desc,&created,&revision,&status);err!=nil{writeOperationsError(w,503);return}
		x:=map[string]any{"id":id,"period_id":period,"scope_type":scope,"plan_key":key,"title":title,"description":desc,"created_at":created,"latest_revision":revision,"latest_status":status}
		if division.Valid{x["division_id"]=division.String};if proker.Valid{x["proker_id"]=proker.String};items=append(items,x)
	}
	if rows.Err()!=nil{writeOperationsError(w,503);return}
	hasMore:=len(items)>limit
	if hasMore { items=items[:limit] }
	writeOperationsJSON(w,200,map[string]any{"items":items,"limit":limit,"offset":offset,"has_more":hasMore})
}

func budgetPlanListPagination(r *http.Request)(limit,offset int,ok bool){
	limit,offset=100,0
	query:=r.URL.Query()
	if len(query["limit"])>1||len(query["offset"])>1{return 0,0,false}
	if raw:=query.Get("limit");raw!=""{parsed,err:=strconv.Atoi(raw);if err!=nil||parsed<1||parsed>100{return 0,0,false};limit=parsed}
	if raw:=query.Get("offset");raw!=""{parsed,err:=strconv.Atoi(raw);if err!=nil||parsed<0||parsed>10000{return 0,0,false};offset=parsed}
	return limit,offset,true
}
func (h *Handler) listBudgetScopes(w http.ResponseWriter, r *http.Request) {
	s, ok := authz.ScopeFromContext(r.Context())
	if !ok || s.Type != authz.ScopePeriod || !validOperationsUUID(s.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	divisionRows, err := h.db.QueryContext(r.Context(), `
		SELECT id::text, division_code, name, status
		FROM organization.divisions
		WHERE period_id=$1::uuid
		ORDER BY sort_order, division_code
	`, s.PeriodID)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	divisions := make([]map[string]any, 0)
	for divisionRows.Next() {
		var id, code, name, status string
		if err := divisionRows.Scan(&id, &code, &name, &status); err != nil {
			divisionRows.Close()
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		divisions = append(divisions, map[string]any{"id": id, "code": code, "name": name, "status": status})
	}
	if err := divisionRows.Err(); err != nil {
		divisionRows.Close()
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	divisionRows.Close()

	prokerRows, err := h.db.QueryContext(r.Context(), `
		SELECT id::text, division_id::text, code, title, status
		FROM operations.prokers
		WHERE period_id=$1::uuid
		ORDER BY code, title
	`, s.PeriodID)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	prokers := make([]map[string]any, 0)
	for prokerRows.Next() {
		var id, code, title, status string
		var divisionID sql.NullString
		if err := prokerRows.Scan(&id, &divisionID, &code, &title, &status); err != nil {
			prokerRows.Close()
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		item := map[string]any{"id": id, "code": code, "title": title, "status": status}
		if divisionID.Valid {
			item["division_id"] = divisionID.String
		}
		prokers = append(prokers, item)
	}
	if err := prokerRows.Err(); err != nil {
		prokerRows.Close()
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	prokerRows.Close()
	writeOperationsJSON(w, http.StatusOK, map[string]any{
		"period_id": s.PeriodID, "divisions": divisions, "prokers": prokers,
	})
}

func (h *Handler) createBudgetPlan(w http.ResponseWriter,r *http.Request) {
	s,ok:=authz.ScopeFromContext(r.Context());if !ok||s.Type!=authz.ScopePeriod||!validOperationsUUID(s.PeriodID){writeOperationsError(w,503);return}
	var q budgetPlanRequest;if !decodeBudgetJSON(w,r,&q){return}
	q.ScopeType=strings.TrimSpace(q.ScopeType);q.PlanKey=strings.TrimSpace(q.PlanKey);q.Title=strings.TrimSpace(q.Title);q.Description=strings.TrimSpace(q.Description);q.CurrencyCode=strings.ToUpper(strings.TrimSpace(q.CurrencyCode))
	if q.CurrencyCode==""{q.CurrencyCode="IDR"}
	if len(q.PlanKey)==0||len(q.PlanKey)>64||len(q.Title)==0||len(q.Title)>180||len(q.Description)>8000||len(q.CurrencyCode)!=3{writeOperationsError(w,400);return}
	if q.DivisionID!=nil{v:=strings.TrimSpace(*q.DivisionID);if v==""{q.DivisionID=nil}else if !validOperationsUUID(v){writeOperationsError(w,400);return}else{q.DivisionID=&v}}
	if q.ProkerID!=nil{v:=strings.TrimSpace(*q.ProkerID);if v==""{q.ProkerID=nil}else if !validOperationsUUID(v){writeOperationsError(w,400);return}else{q.ProkerID=&v}}
	if (q.ScopeType=="division" && (q.DivisionID==nil||q.ProkerID!=nil)) || (q.ScopeType=="proker"&&(q.ProkerID==nil||q.DivisionID!=nil)) || ((q.ScopeType=="organization"||q.ScopeType=="psdm")&&(q.DivisionID!=nil||q.ProkerID!=nil)) || (q.ScopeType!="organization"&&q.ScopeType!="division"&&q.ScopeType!="psdm"&&q.ScopeType!="proker"){writeOperationsError(w,400);return}
	ev,ok:=budgetActor(r,"finance.budget.created");if !ok{writeOperationsError(w,401);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,503);return};defer tx.Rollback()
	if err := lockWritablePeriod(r.Context(), tx, s.PeriodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var planID,revisionID string
	err=tx.QueryRowContext(r.Context(),`INSERT INTO finance.budget_plans(period_id,scope_type,division_id,proker_id,plan_key,title,description,created_by)
		VALUES($1::uuid,$2,$3::uuid,$4::uuid,$5,$6,$7,$8::uuid) RETURNING id::text`,s.PeriodID,q.ScopeType,nullableString(q.DivisionID),nullableString(q.ProkerID),q.PlanKey,q.Title,q.Description,ev.ActorUserID).Scan(&planID)
	if err!=nil{var pe interface{SQLState()string};if errors.As(err,&pe)&&pe.SQLState()=="23505"{writeOperationsError(w,409)}else{writeOperationsError(w,400)};return}
	if err=tx.QueryRowContext(r.Context(),`INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by)
		VALUES($1::uuid,$2::uuid,1,$3,$4::uuid) RETURNING id::text`,planID,s.PeriodID,q.CurrencyCode,ev.ActorUserID).Scan(&revisionID);err!=nil{writeOperationsError(w,400);return}
	if err=writeBudgetEvent(r.Context(),tx,planID,revisionID,s.PeriodID,ev.ActorUserID,"created",nil,map[string]any{"scope_type":q.ScopeType,"plan_key":q.PlanKey,"title":q.Title,"revision_number":1,"status":"draft"},"");err!=nil{writeOperationsError(w,503);return}
	ev.EntityType="budget_plan";ev.EntityID=planID;if err=auditlog.NewWriter(tx).Write(r.Context(),ev);err!=nil{writeOperationsError(w,503);return}
	if err=tx.Commit();err!=nil{writeOperationsError(w,503);return}
	writeOperationsJSON(w,201,map[string]string{"id":planID,"revision_id":revisionID,"status":"draft"})
}
func (h *Handler) listBudgetRevisions(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());plan:=strings.TrimSpace(r.PathValue("planID"));if !ok||s.Type!=authz.ScopePeriod||!validOperationsUUID(s.PeriodID)||!validOperationsUUID(plan){writeOperationsError(w,400);return}
	limit,offset,valid:=budgetPlanListPagination(r);if !valid{writeOperationsError(w,400);return}
	rows,err:=h.db.QueryContext(r.Context(),`SELECT id::text,revision_number,currency_code,status,change_reason,created_by::text,created_at::text,submitted_by::text,submitted_at::text,reviewed_by::text,reviewed_at::text,decided_by::text,decided_at::text FROM finance.budget_revisions WHERE budget_plan_id=$1::uuid AND period_id=$2::uuid ORDER BY revision_number DESC LIMIT $3 OFFSET $4`,plan,s.PeriodID,limit+1,offset)
	if err!=nil{writeOperationsError(w,503);return};defer rows.Close();items:=make([]map[string]any,0,limit+1)
	for rows.Next(){var id,currency,status,reason,creator,created string;var n int;var submittedBy,submittedAt,reviewedBy,reviewedAt,decidedBy,decidedAt sql.NullString
		if err:=rows.Scan(&id,&n,&currency,&status,&reason,&creator,&created,&submittedBy,&submittedAt,&reviewedBy,&reviewedAt,&decidedBy,&decidedAt);err!=nil{writeOperationsError(w,503);return}
		x:=map[string]any{"id":id,"revision_number":n,"currency_code":currency,"status":status,"change_reason":reason,"created_by":creator,"created_at":created}
		for k,v:=range map[string]sql.NullString{"submitted_by":submittedBy,"submitted_at":submittedAt,"reviewed_by":reviewedBy,"reviewed_at":reviewedAt,"decided_by":decidedBy,"decided_at":decidedAt}{if v.Valid{x[k]=v.String}}
		items=append(items,x)
	};if rows.Err()!=nil{writeOperationsError(w,503);return};hasMore:=len(items)>limit;if hasMore{items=items[:limit]};writeOperationsJSON(w,200,map[string]any{"items":items,"limit":limit,"offset":offset,"has_more":hasMore})
}
func (h *Handler) createBudgetRevision(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());plan:=strings.TrimSpace(r.PathValue("planID"));if !ok||s.Type!=authz.ScopePeriod||!validOperationsUUID(s.PeriodID)||!validOperationsUUID(plan){writeOperationsError(w,400);return}
	var q budgetRevisionRequest;if !decodeBudgetJSON(w,r,&q){return};q.ChangeReason=strings.TrimSpace(q.ChangeReason);if q.ChangeReason==""||len(q.ChangeReason)>4000{writeOperationsError(w,400);return}
	ev,ok:=budgetActor(r,"finance.budget.revision_created");if !ok{writeOperationsError(w,401);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,503);return};defer tx.Rollback()
	if err := lockWritablePeriod(r.Context(), tx, s.PeriodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var latestID,currency,status string;var latest int
	err=tx.QueryRowContext(r.Context(),`SELECT id::text,revision_number,currency_code,status FROM finance.budget_revisions WHERE budget_plan_id=$1::uuid AND period_id=$2::uuid ORDER BY revision_number DESC LIMIT 1 FOR UPDATE`,plan,s.PeriodID).Scan(&latestID,&latest,&currency,&status)
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,404);return};if err!=nil{writeOperationsError(w,503);return}
	if status!="approved"&&status!="rejected"{writeOperationsError(w,409);return}
	var revisionID string
	if err=tx.QueryRowContext(r.Context(),`INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,change_reason,created_by)
		VALUES($1::uuid,$2::uuid,$3,$4,$5,$6::uuid) RETURNING id::text`,plan,s.PeriodID,latest+1,currency,q.ChangeReason,ev.ActorUserID).Scan(&revisionID);err!=nil{writeOperationsError(w,409);return}
	if _,err=tx.ExecContext(r.Context(),`INSERT INTO finance.budget_lines(budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount,sort_order)
		SELECT $1::uuid,budget_plan_id,period_id,line_key,category_code,description,planned_amount,sort_order FROM finance.budget_lines WHERE budget_revision_id=$2::uuid`,revisionID,latestID);err!=nil{writeOperationsError(w,400);return}
	if err=writeBudgetEvent(r.Context(),tx,plan,revisionID,s.PeriodID,ev.ActorUserID,"revision_created",map[string]any{"revision_number":latest,"status":status},map[string]any{"revision_number":latest+1,"status":"draft"} ,q.ChangeReason);err!=nil{writeOperationsError(w,503);return}
	ev.EntityType="budget_revision";ev.EntityID=revisionID;if err=auditlog.NewWriter(tx).Write(r.Context(),ev);err!=nil{writeOperationsError(w,503);return};if err=tx.Commit();err!=nil{writeOperationsError(w,503);return}
	writeOperationsJSON(w,201,map[string]any{"id":revisionID,"revision_number":latest+1,"status":"draft"})
}
func (h *Handler) listBudgetLines(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());revision:=strings.TrimSpace(r.PathValue("revisionID"));if !ok||s.Type!=authz.ScopePeriod||!validOperationsUUID(s.PeriodID)||!validOperationsUUID(revision){writeOperationsError(w,400);return}
	limit,offset,valid:=budgetPlanListPagination(r);if !valid{writeOperationsError(w,400);return}
	rows,err:=h.db.QueryContext(r.Context(),`SELECT l.id::text,l.line_key,l.category_code,l.description,l.planned_amount,l.sort_order FROM finance.budget_lines l INNER JOIN finance.budget_revisions r ON r.id=l.budget_revision_id WHERE r.id=$1::uuid AND r.period_id=$2::uuid ORDER BY l.sort_order,l.line_key LIMIT $3 OFFSET $4`,revision,s.PeriodID,limit+1,offset)
	if err!=nil{writeOperationsError(w,503);return};defer rows.Close();items:=make([]map[string]any,0,limit+1)
	for rows.Next(){var id,key,category,desc string;var amount int64;var order int;if err:=rows.Scan(&id,&key,&category,&desc,&amount,&order);err!=nil{writeOperationsError(w,503);return};items=append(items,map[string]any{"id":id,"line_key":key,"category_code":category,"description":desc,"planned_amount":strconv.FormatInt(amount,10),"sort_order":order})}
	if rows.Err()!=nil{writeOperationsError(w,503);return};hasMore:=len(items)>limit;if hasMore{items=items[:limit]};writeOperationsJSON(w,200,map[string]any{"items":items,"limit":limit,"offset":offset,"has_more":hasMore})
}
func (h *Handler) createBudgetLine(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());revision:=strings.TrimSpace(r.PathValue("revisionID"));if !ok||s.Type!=authz.ScopePeriod||!validOperationsUUID(s.PeriodID)||!validOperationsUUID(revision){writeOperationsError(w,400);return}
	var q budgetLineRequest;if !decodeBudgetJSON(w,r,&q){return};q.LineKey=strings.TrimSpace(q.LineKey);q.CategoryCode=strings.TrimSpace(q.CategoryCode);q.Description=strings.TrimSpace(q.Description)
	if q.LineKey==""||len(q.LineKey)>64||q.CategoryCode==""||len(q.CategoryCode)>48||q.Description==""||len(q.Description)>2000||int64(q.PlannedAmount)<=0||q.SortOrder<0||q.SortOrder>1000000{writeOperationsError(w,400);return}
	ev,ok:=budgetActor(r,"finance.budget.line_created");if !ok{writeOperationsError(w,401);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,503);return};defer tx.Rollback()
	if err := lockWritablePeriod(r.Context(), tx, s.PeriodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var planID string
	err=tx.QueryRowContext(r.Context(),`SELECT budget_plan_id::text FROM finance.budget_revisions WHERE id=$1::uuid AND period_id=$2::uuid AND status IN ('draft','revision_required') FOR UPDATE`,revision,s.PeriodID).Scan(&planID)
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,409);return};if err!=nil{writeOperationsError(w,503);return}
	var id string
	err=tx.QueryRowContext(r.Context(),`INSERT INTO finance.budget_lines(budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount,sort_order)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,$6,$7,$8) RETURNING id::text`,revision,planID,s.PeriodID,q.LineKey,q.CategoryCode,q.Description,int64(q.PlannedAmount),q.SortOrder).Scan(&id)
	if err!=nil{writeOperationsError(w,409);return}
	if err=writeBudgetEvent(r.Context(),tx,planID,revision,s.PeriodID,ev.ActorUserID,"line_added",nil,map[string]any{"line_key":q.LineKey,"category_code":q.CategoryCode,"description":q.Description,"planned_amount":strconv.FormatInt(int64(q.PlannedAmount),10),"sort_order":q.SortOrder},"");err!=nil{writeOperationsError(w,503);return}
	ev.EntityType="budget_line";ev.EntityID=id;if err=auditlog.NewWriter(tx).Write(r.Context(),ev);err!=nil{writeOperationsError(w,503);return};if err=tx.Commit();err!=nil{writeOperationsError(w,503);return}
	writeOperationsJSON(w,201,map[string]string{"id":id})
}
func (h *Handler) submitBudgetRevision(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());revision:=strings.TrimSpace(r.PathValue("revisionID"));if !ok||s.Type!=authz.ScopePeriod||!validOperationsUUID(s.PeriodID)||!validOperationsUUID(revision){writeOperationsError(w,400);return}
	ev,ok:=budgetActor(r,"finance.budget.submitted");if !ok{writeOperationsError(w,401);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,503);return};defer tx.Rollback()
	if err := lockWritablePeriod(r.Context(), tx, s.PeriodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var planID,status string;var revisionNumber int;var count int
	err=tx.QueryRowContext(r.Context(),`SELECT budget_plan_id::text,status,revision_number FROM finance.budget_revisions WHERE id=$1::uuid AND period_id=$2::uuid FOR UPDATE`,revision,s.PeriodID).Scan(&planID,&status,&revisionNumber)
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,404);return};if err!=nil{writeOperationsError(w,503);return};if status!="draft"&&status!="revision_required"{writeOperationsError(w,409);return}
	if err=tx.QueryRowContext(r.Context(),`SELECT count(*) FROM finance.budget_lines WHERE budget_revision_id=$1::uuid`,revision).Scan(&count);err!=nil||count==0{writeOperationsError(w,409);return}
	if _,err=tx.ExecContext(r.Context(),`UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP,reviewed_by=NULL,reviewed_at=NULL,decided_by=NULL,decided_at=NULL WHERE id=$1::uuid`,revision,ev.ActorUserID);err!=nil{writeOperationsError(w,409);return}
	if err=writeBudgetEvent(r.Context(),tx,planID,revision,s.PeriodID,ev.ActorUserID,"submitted",map[string]any{"status":status},map[string]any{"status":"submitted","revision_number":revisionNumber},"");err!=nil{writeOperationsError(w,503);return}
	ev.EntityType="budget_revision";ev.EntityID=revision;if err=auditlog.NewWriter(tx).Write(r.Context(),ev);err!=nil{writeOperationsError(w,503);return};if err=tx.Commit();err!=nil{writeOperationsError(w,503);return}
	writeOperationsJSON(w,200,map[string]string{"id":revision,"status":"submitted"})
}
func (h *Handler) reviewBudgetRevision(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());revision:=strings.TrimSpace(r.PathValue("revisionID"));if !ok||s.Type!=authz.ScopePeriod||!validOperationsUUID(s.PeriodID)||!validOperationsUUID(revision){writeOperationsError(w,400);return}
	var q budgetReviewRequest;if !decodeBudgetJSON(w,r,&q){return};q.Action=strings.TrimSpace(q.Action);q.Reason=strings.TrimSpace(q.Reason);if (q.Action!="review"&&q.Action!="request_changes")||len(q.Reason)>4000||(q.Action=="request_changes"&&q.Reason==""){writeOperationsError(w,400);return}
	ev,ok:=budgetActor(r,"finance.budget.reviewed");if !ok{writeOperationsError(w,401);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,503);return};defer tx.Rollback()
	if err := lockWritablePeriod(r.Context(), tx, s.PeriodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var planID,status,submitter string;err=tx.QueryRowContext(r.Context(),`SELECT budget_plan_id::text,status,submitted_by::text FROM finance.budget_revisions WHERE id=$1::uuid AND period_id=$2::uuid FOR UPDATE`,revision,s.PeriodID).Scan(&planID,&status,&submitter)
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,404);return};if err!=nil{writeOperationsError(w,503);return};if status!="submitted"||submitter==ev.ActorUserID{writeOperationsError(w,409);return}
	if q.Action=="request_changes"{if _,err=tx.ExecContext(r.Context(),`UPDATE finance.budget_revisions SET status='revision_required',reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,revision,ev.ActorUserID);err!=nil{writeOperationsError(w,409);return}}else{if _,err=tx.ExecContext(r.Context(),`UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,revision,ev.ActorUserID);err!=nil{writeOperationsError(w,409);return}}
	next:= "submitted";eventType:="reviewed";if q.Action=="request_changes"{next="revision_required";eventType="revision_requested"}
	if err=writeBudgetEvent(r.Context(),tx,planID,revision,s.PeriodID,ev.ActorUserID,eventType,map[string]any{"status":"submitted"},map[string]any{"status":next,"reviewed_by":ev.ActorUserID},q.Reason);err!=nil{writeOperationsError(w,503);return}
	ev.EntityType="budget_revision";ev.EntityID=revision;if err=auditlog.NewWriter(tx).Write(r.Context(),ev);err!=nil{writeOperationsError(w,503);return};if err=tx.Commit();err!=nil{writeOperationsError(w,503);return}
	writeOperationsJSON(w,200,map[string]string{"id":revision,"status":next})
}
func (h *Handler) decideBudgetRevision(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());revision:=strings.TrimSpace(r.PathValue("revisionID"));if !ok||s.Type!=authz.ScopePeriod||!validOperationsUUID(s.PeriodID)||!validOperationsUUID(revision){writeOperationsError(w,400);return}
	var q budgetDecisionRequest;if !decodeBudgetJSON(w,r,&q){return};q.Decision=strings.TrimSpace(q.Decision);q.Reason=strings.TrimSpace(q.Reason);if (q.Decision!="approve"&&q.Decision!="reject")||len(q.Reason)>4000||(q.Decision=="reject"&&q.Reason==""){writeOperationsError(w,400);return}
	ev,ok:=budgetActor(r,"finance.budget.decided");if !ok{writeOperationsError(w,401);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,503);return};defer tx.Rollback()
	if err := lockWritablePeriod(r.Context(), tx, s.PeriodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var planID,status,submitter string;var reviewer sql.NullString
	err=tx.QueryRowContext(r.Context(),`SELECT budget_plan_id::text,status,submitted_by::text,reviewed_by::text FROM finance.budget_revisions WHERE id=$1::uuid AND period_id=$2::uuid FOR UPDATE`,revision,s.PeriodID).Scan(&planID,&status,&submitter,&reviewer)
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,404);return};if err!=nil{writeOperationsError(w,503);return};if status!="submitted"||!reviewer.Valid||submitter==ev.ActorUserID||reviewer.String==ev.ActorUserID{writeOperationsError(w,409);return}
	next:="approved";eventType:="approved";if q.Decision=="reject"{next="rejected";eventType="rejected"}
	if _,err=tx.ExecContext(r.Context(),`UPDATE finance.budget_revisions SET status=$2,decided_by=$3::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,revision,next,ev.ActorUserID);err!=nil{writeOperationsError(w,409);return}
	if err=writeBudgetEvent(r.Context(),tx,planID,revision,s.PeriodID,ev.ActorUserID,eventType,map[string]any{"status":"submitted"},map[string]any{"status":next,"decided_by":ev.ActorUserID},q.Reason);err!=nil{writeOperationsError(w,503);return}
	ev.EntityType="budget_revision";ev.EntityID=revision;if err=auditlog.NewWriter(tx).Write(r.Context(),ev);err!=nil{writeOperationsError(w,503);return};if err=tx.Commit();err!=nil{writeOperationsError(w,503);return}
	writeOperationsJSON(w,200,map[string]string{"id":revision,"status":next})
}


func (h *Handler) updateBudgetLine(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());revision:=strings.TrimSpace(r.PathValue("revisionID"));line:=strings.TrimSpace(r.PathValue("lineID"))
	if !ok||s.Type!=authz.ScopePeriod||!validOperationsUUID(s.PeriodID)||!validOperationsUUID(revision)||!validOperationsUUID(line){writeOperationsError(w,400);return}
	var q budgetLineRequest;if !decodeBudgetJSON(w,r,&q){return};q.LineKey=strings.TrimSpace(q.LineKey);q.CategoryCode=strings.TrimSpace(q.CategoryCode);q.Description=strings.TrimSpace(q.Description)
	if q.LineKey==""||len(q.LineKey)>64||q.CategoryCode==""||len(q.CategoryCode)>48||q.Description==""||len(q.Description)>2000||int64(q.PlannedAmount)<=0||q.SortOrder<0||q.SortOrder>1000000{writeOperationsError(w,400);return}
	ev,ok:=budgetActor(r,"finance.budget.line_updated");if !ok{writeOperationsError(w,401);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,503);return};defer tx.Rollback()
	if err := lockWritablePeriod(r.Context(), tx, s.PeriodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var planID,oldKey,oldCategory,oldDesc string;var oldAmount int64;var oldOrder int
	err=tx.QueryRowContext(r.Context(),`SELECT l.budget_plan_id::text,l.line_key,l.category_code,l.description,l.planned_amount,l.sort_order
		FROM finance.budget_lines l INNER JOIN finance.budget_revisions br ON br.id=l.budget_revision_id
		WHERE l.id=$1::uuid AND l.budget_revision_id=$2::uuid AND br.period_id=$3::uuid AND br.status IN ('draft','revision_required') FOR UPDATE OF br,l`,line,revision,s.PeriodID).Scan(&planID,&oldKey,&oldCategory,&oldDesc,&oldAmount,&oldOrder)
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,409);return};if err!=nil{writeOperationsError(w,503);return}
	if _,err=tx.ExecContext(r.Context(),`UPDATE finance.budget_lines SET line_key=$2,category_code=$3,description=$4,planned_amount=$5,sort_order=$6 WHERE id=$1::uuid`,line,q.LineKey,q.CategoryCode,q.Description,int64(q.PlannedAmount),q.SortOrder);err!=nil{writeOperationsError(w,409);return}
	before:=map[string]any{"line_key":oldKey,"category_code":oldCategory,"description":oldDesc,"planned_amount":strconv.FormatInt(oldAmount,10),"sort_order":oldOrder}
	after:=map[string]any{"line_key":q.LineKey,"category_code":q.CategoryCode,"description":q.Description,"planned_amount":strconv.FormatInt(int64(q.PlannedAmount),10),"sort_order":q.SortOrder}
	if err=writeBudgetEvent(r.Context(),tx,planID,revision,s.PeriodID,ev.ActorUserID,"line_updated",before,after,"");err!=nil{writeOperationsError(w,503);return}
	ev.EntityType="budget_line";ev.EntityID=line;if err=auditlog.NewWriter(tx).Write(r.Context(),ev);err!=nil{writeOperationsError(w,503);return};if err=tx.Commit();err!=nil{writeOperationsError(w,503);return}
	writeOperationsJSON(w,200,map[string]string{"id":line,"status":"updated"})
}

func (h *Handler) deleteBudgetLine(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());revision:=strings.TrimSpace(r.PathValue("revisionID"));line:=strings.TrimSpace(r.PathValue("lineID"))
	if !ok||s.Type!=authz.ScopePeriod||!validOperationsUUID(s.PeriodID)||!validOperationsUUID(revision)||!validOperationsUUID(line){writeOperationsError(w,400);return}
	ev,ok:=budgetActor(r,"finance.budget.line_removed");if !ok{writeOperationsError(w,401);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,503);return};defer tx.Rollback()
	if err := lockWritablePeriod(r.Context(), tx, s.PeriodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var planID,key,category,desc string;var amount int64;var order int
	err=tx.QueryRowContext(r.Context(),`SELECT l.budget_plan_id::text,l.line_key,l.category_code,l.description,l.planned_amount,l.sort_order
		FROM finance.budget_lines l INNER JOIN finance.budget_revisions br ON br.id=l.budget_revision_id
		WHERE l.id=$1::uuid AND l.budget_revision_id=$2::uuid AND br.period_id=$3::uuid AND br.status IN ('draft','revision_required') FOR UPDATE OF br,l`,line,revision,s.PeriodID).Scan(&planID,&key,&category,&desc,&amount,&order)
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,409);return};if err!=nil{writeOperationsError(w,503);return}
	if _,err=tx.ExecContext(r.Context(),`DELETE FROM finance.budget_lines WHERE id=$1::uuid`,line);err!=nil{writeOperationsError(w,409);return}
	before:=map[string]any{"line_key":key,"category_code":category,"description":desc,"planned_amount":strconv.FormatInt(amount,10),"sort_order":order}
	if err=writeBudgetEvent(r.Context(),tx,planID,revision,s.PeriodID,ev.ActorUserID,"line_removed",before,map[string]any{"removed":true},"");err!=nil{writeOperationsError(w,503);return}
	ev.EntityType="budget_line";ev.EntityID=line;if err=auditlog.NewWriter(tx).Write(r.Context(),ev);err!=nil{writeOperationsError(w,503);return};if err=tx.Commit();err!=nil{writeOperationsError(w,503);return}
	writeOperationsJSON(w,200,map[string]string{"id":line,"status":"removed"})
}

func (h *Handler) listBudgetEvents(w http.ResponseWriter,r *http.Request){
	w.Header().Set("Cache-Control","no-store")
	s,ok:=authz.ScopeFromContext(r.Context());revision:=strings.TrimSpace(r.PathValue("revisionID"))
	if !ok||s.Type!=authz.ScopePeriod||!validOperationsUUID(s.PeriodID)||!validOperationsUUID(revision){writeOperationsError(w,400);return}
	limit,offset,valid:=budgetPlanListPagination(r);if !valid{writeOperationsError(w,400);return}
	rows,err:=h.db.QueryContext(r.Context(),`SELECT e.id::text,e.event_type,e.before_state,e.after_state,e.reason,e.actor_user_id::text,e.created_at::text
		FROM finance.budget_events e INNER JOIN finance.budget_revisions br ON br.id=e.budget_revision_id
		WHERE e.budget_revision_id=$1::uuid AND e.period_id=$2::uuid ORDER BY e.created_at DESC,e.id DESC LIMIT $3 OFFSET $4`,revision,s.PeriodID,limit+1,offset)
	if err!=nil{writeOperationsError(w,503);return};defer rows.Close()
	items:=make([]map[string]any,0,limit+1)
	for rows.Next(){var id,kind,reason,actor,created string;var before,after []byte
		if err:=rows.Scan(&id,&kind,&before,&after,&reason,&actor,&created);err!=nil{writeOperationsError(w,503);return}
		item:=map[string]any{"id":id,"event_type":kind,"reason":reason,"actor_user_id":actor,"created_at":created}
		if len(before)>0{var value any;if err:=json.Unmarshal(before,&value);err!=nil{writeOperationsError(w,503);return};item["before_state"]=value}
		var value any;if err:=json.Unmarshal(after,&value);err!=nil{writeOperationsError(w,503);return};item["after_state"]=value
		items=append(items,item)
	}
	if rows.Err()!=nil{writeOperationsError(w,503);return}
	hasMore:=len(items)>limit;if hasMore{items=items[:limit]}
	writeOperationsJSON(w,200,map[string]any{"items":items,"limit":limit,"offset":offset,"has_more":hasMore})
}
