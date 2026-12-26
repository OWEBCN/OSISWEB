package operations

import (
 "context"
 "fmt"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"

 "github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
 "github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestChecklistTemplateMutationsWaitForPeriodClose(t *testing.T) {
 db:=openPeriodLockIntegrationDB(t);db.SetMaxOpenConns(10)
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 suffix:=fmt.Sprintf("%d",time.Now().UnixNano())
 periodID:=createPeriodLockFixture(t,db,"draft")
 var actorID,roleID,permissionID string
 if err:=db.QueryRowContext(ctx,`INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text`,"checklist_template_close_"+suffix).Scan(&actorID);err!=nil{t.Fatalf("actor: %v",err)}
 if err:=db.QueryRowContext(ctx,`INSERT INTO access.roles(role_code,name) VALUES($1,'Checklist template close-race role') RETURNING id::text`,"checklist_template_close_"+suffix).Scan(&roleID);err!=nil{t.Fatalf("role: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT id::text FROM access.permissions WHERE permission_code='proker.checklist.manage'`).Scan(&permissionID);err!=nil{t.Fatalf("permission: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`,roleID,permissionID);err!=nil{t.Fatalf("grant: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`,actorID,roleID,periodID);err!=nil{t.Fatalf("assignment: %v",err)}
 var draftID,draftItemID,publishedID string
 if err:=db.QueryRowContext(ctx,`
 INSERT INTO operations.proker_checklist_templates(period_id,template_key,version_number,name,description,status,created_by)
 VALUES($1::uuid,$2,1,'Draft template','Draft description','draft',$3::uuid) RETURNING id::text
 `,periodID,"draft_template_"+suffix,actorID).Scan(&draftID);err!=nil{t.Fatalf("draft template: %v",err)}
 if err:=db.QueryRowContext(ctx,`
 INSERT INTO operations.proker_checklist_template_items(template_id,period_id,item_key,title,description,is_required,sort_order)
 VALUES($1::uuid,$2::uuid,'existing_item','Original item','Original description',true,1) RETURNING id::text
 `,draftID,periodID).Scan(&draftItemID);err!=nil{t.Fatalf("draft template item: %v",err)}
 if err:=db.QueryRowContext(ctx,`
 INSERT INTO operations.proker_checklist_templates(period_id,template_key,version_number,name,description,status,created_by,published_at)
 VALUES($1::uuid,$2,1,'Published template','Published description','draft',$3::uuid,NULL) RETURNING id::text
 `,periodID,"published_template_"+suffix,actorID).Scan(&publishedID);err!=nil{t.Fatalf("published template: %v",err)}
 if _,err:=db.ExecContext(ctx,`
 INSERT INTO operations.proker_checklist_template_items(template_id,period_id,item_key,title,description,is_required,sort_order)
 VALUES($1::uuid,$2::uuid,'published_item','Published item','Immutable source item',true,1)
 `,publishedID,periodID);err!=nil{t.Fatalf("published template item: %v",err)}
 if _,err:=db.ExecContext(ctx,`UPDATE operations.proker_checklist_templates SET status='published',published_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,publishedID);err!=nil{t.Fatalf("publish source template fixture: %v",err)}
 sessions:=budgetLineBoundarySession{userID:actorID}
 handler,err:=NewHandler(db,sessions,authz.NewService(db),func(next http.Handler)http.Handler{return next});if err!=nil{t.Fatalf("handler: %v",err)}
 guard:=authz.RequirePermission(sessions,handler.authorization,"proker.checklist.manage",handler.checklistTemplatePeriodScope)
 mux:=http.NewServeMux()
 mux.Handle("POST /api/v1/operations/periods/{periodID}/checklist-templates",guard(http.HandlerFunc(handler.createChecklistTemplate)))
 mux.Handle("POST /api/v1/operations/periods/{periodID}/checklist-templates/{templateID}/items",guard(http.HandlerFunc(handler.addChecklistTemplateItem)))
 mux.Handle("PUT /api/v1/operations/periods/{periodID}/checklist-templates/{templateID}/items/{itemID}",guard(http.HandlerFunc(handler.updateChecklistTemplateItem)))
 mux.Handle("POST /api/v1/operations/periods/{periodID}/checklist-templates/{templateID}/publish",guard(http.HandlerFunc(handler.publishChecklistTemplate)))
 mux.Handle("POST /api/v1/operations/periods/{periodID}/checklist-templates/{templateID}/versions",guard(http.HandlerFunc(handler.createChecklistTemplateVersion)))
 closer,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer func(){_ = closer.Rollback()}()
 var status string;if err:=closer.QueryRowContext(ctx,`SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE`,periodID).Scan(&status);err!=nil{t.Fatalf("lock period: %v",err)}
 if status!="draft"{t.Fatalf("period status=%q, want draft",status)}
 type result struct{name string;w *httptest.ResponseRecorder};results:=make(chan result,5)
 routes:=[]struct{name,method,path,body string}{
  {"template create",http.MethodPost,"/api/v1/operations/periods/"+periodID+"/checklist-templates",fmt.Sprintf(`{"template_key":"new_template_%s","name":"Must not create","description":"close race"}`,suffix)},
  {"template item create",http.MethodPost,"/api/v1/operations/periods/"+periodID+"/checklist-templates/"+draftID+"/items",`{"item_key":"new_item","title":"Must not create","description":"close race","is_required":true,"sort_order":2}`},
  {"template item update",http.MethodPut,"/api/v1/operations/periods/"+periodID+"/checklist-templates/"+draftID+"/items/"+draftItemID,`{"item_key":"existing_item","title":"Must not update","description":"close race","is_required":true,"sort_order":3}`},
  {"template publish",http.MethodPost,"/api/v1/operations/periods/"+periodID+"/checklist-templates/"+draftID+"/publish",""},
  {"template version create",http.MethodPost,"/api/v1/operations/periods/"+periodID+"/checklist-templates/"+publishedID+"/versions",""},
 }
 for _,route:=range routes{route:=route;go func(){req:=httptest.NewRequest(route.method,route.path,strings.NewReader(route.body)).WithContext(ctx);req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"finance-budget-line-boundary-session"});if route.body!=""{req.Header.Set("Content-Type","application/json")};w:=httptest.NewRecorder();mux.ServeHTTP(w,req);results<-result{route.name,w}}()}
 deadline:=time.Now().Add(8*time.Second);waiting:=false
 for time.Now().Before(deadline){var count int;if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND datname=current_database() AND wait_event_type='Lock' AND query ILIKE '%organization.periods%' AND query ILIKE '%FOR UPDATE%'`).Scan(&count);err!=nil{t.Fatalf("inspect writer locks: %v",err)};if count>=5{waiting=true;break};time.Sleep(10*time.Millisecond)}
 if !waiting{t.Fatal("all checklist template mutations did not wait for authoritative period lock")}
 if err:=archivePeriodFixtureTx(ctx,closer,periodID);err!=nil{t.Fatalf("archive period: %v",err)}
 if err:=closer.Commit();err!=nil{t.Fatalf("commit archive: %v",err)}
 seen:=map[string]bool{}
 for range 5{select{case r:=<-results:seen[r.name]=true;if r.w.Code!=http.StatusConflict{t.Errorf("%s status=%d body=%s; want 409",r.name,r.w.Code,r.w.Body.String())};case <-time.After(6*time.Second):t.Fatal("checklist template mutation did not resume")}}
 if len(seen)!=5{t.Fatalf("missing route responses: %+v",seen)}
 var createdTemplates,draftItems,newVersions,successAudits int
 var draftStatus,draftItemTitle,publishedStatus string
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.proker_checklist_templates WHERE period_id=$1::uuid AND template_key=$2`,periodID,"new_template_"+suffix).Scan(&createdTemplates);err!=nil{t.Fatalf("count new template: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT status FROM operations.proker_checklist_templates WHERE id=$1::uuid`,draftID).Scan(&draftStatus);err!=nil{t.Fatalf("read draft status: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT title FROM operations.proker_checklist_template_items WHERE id=$1::uuid`,draftItemID).Scan(&draftItemTitle);err!=nil{t.Fatalf("read draft item: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.proker_checklist_template_items WHERE template_id=$1::uuid`,draftID).Scan(&draftItems);err!=nil{t.Fatalf("count draft items: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT status FROM operations.proker_checklist_templates WHERE id=$1::uuid`,publishedID).Scan(&publishedStatus);err!=nil{t.Fatalf("read published status: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.proker_checklist_templates WHERE period_id=$1::uuid AND template_key=$2 AND version_number>1`,periodID,"published_template_"+suffix).Scan(&newVersions);err!=nil{t.Fatalf("count new versions: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND outcome='success'`,actorID).Scan(&successAudits);err!=nil{t.Fatalf("count success audit: %v",err)}
 if createdTemplates!=0||draftStatus!="draft"||draftItemTitle!="Original item"||draftItems!=1||publishedStatus!="published"||newVersions!=0||successAudits!=0{t.Fatalf("archived template mutations left side effects: created=%d draftStatus=%s itemTitle=%s draftItems=%d publishedStatus=%s newVersions=%d audits=%d",createdTemplates,draftStatus,draftItemTitle,draftItems,publishedStatus,newVersions,successAudits)}
}
