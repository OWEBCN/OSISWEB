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

func TestProkerChecklistCreateAndUpdateWaitForPeriodClose(t *testing.T) {
 db:=openPeriodLockIntegrationDB(t);db.SetMaxOpenConns(7)
 ctx,cancel:=context.WithTimeout(context.Background(),25*time.Second);defer cancel()
 suffix:=fmt.Sprintf("%d",time.Now().UnixNano())
 periodID:=createPeriodLockFixture(t,db,"draft");projectID:=createProjectPeriodLockFixture(t,db,periodID)
 if _,err:=db.ExecContext(ctx,`UPDATE operations.prokers SET workflow_status='approved',status='planned',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,projectID);err!=nil{t.Fatalf("approve Proker: %v",err)}
 var actorID,roleID,permissionID string
 if err:=db.QueryRowContext(ctx,`INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text`,"checklist_close_race_"+suffix).Scan(&actorID);err!=nil{t.Fatalf("actor: %v",err)}
 if err:=db.QueryRowContext(ctx,`INSERT INTO access.roles(role_code,name) VALUES($1,'Checklist close-race role') RETURNING id::text`,"checklist_close_"+suffix).Scan(&roleID);err!=nil{t.Fatalf("role: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT id::text FROM access.permissions WHERE permission_code='proker.checklist.manage'`).Scan(&permissionID);err!=nil{t.Fatalf("permission: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`,roleID,permissionID);err!=nil{t.Fatalf("grant: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`,actorID,roleID,periodID);err!=nil{t.Fatalf("assignment: %v",err)}
 var itemID,updatedAt string
 if err:=db.QueryRowContext(ctx,`
 INSERT INTO operations.proker_checklist_items(proker_id,period_id,item_key,title,description,is_required,status,created_by)
 VALUES($1::uuid,$2::uuid,'existing_item','Original checklist title','Original checklist description',true,'not_started',$3::uuid)
 RETURNING id::text,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
 `,projectID,periodID,actorID).Scan(&itemID,&updatedAt);err!=nil{t.Fatalf("checklist fixture: %v",err)}
 sessions:=budgetLineBoundarySession{userID:actorID}
 handler,err:=NewHandler(db,sessions,authz.NewService(db),func(next http.Handler)http.Handler{return next});if err!=nil{t.Fatalf("handler: %v",err)}
 guard:=authz.RequirePermission(sessions,handler.authorization,"proker.checklist.manage",handler.projectScope)
 mux:=http.NewServeMux()
 mux.Handle("POST /api/v1/operations/prokers/{prokerID}/checklist",guard(http.HandlerFunc(handler.createProkerChecklistItem)))
 mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/checklist/{itemID}",guard(http.HandlerFunc(handler.updateProkerChecklistItem)))
 closer,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer func(){_ = closer.Rollback()}()
 var status string;if err:=closer.QueryRowContext(ctx,`SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE`,periodID).Scan(&status);err!=nil{t.Fatalf("lock period: %v",err)}
 if status!="draft"{t.Fatalf("period status=%q, want draft",status)}
 type result struct{name string;w *httptest.ResponseRecorder};results:=make(chan result,2)
 routes:=[]struct{name,path,body string}{
  {"checklist create","/api/v1/operations/prokers/"+projectID+"/checklist",fmt.Sprintf(`{"item_key":"new_item_%s","title":"Must not be created","description":"close race","is_required":true,"status":"not_started"}`,suffix)},
  {"checklist update","/api/v1/operations/prokers/"+projectID+"/checklist/"+itemID,fmt.Sprintf(`{"title":"Must not update","description":"close race","status":"in_progress","expected_updated_at":%q}`,updatedAt)},
 }
 for _,route:=range routes{route:=route;go func(){req:=httptest.NewRequest(http.MethodPost,route.path,strings.NewReader(route.body)).WithContext(ctx);if route.name=="checklist update"{req=httptest.NewRequest(http.MethodPut,route.path,strings.NewReader(route.body)).WithContext(ctx)};req.Header.Set("Content-Type","application/json");req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"finance-budget-line-boundary-session"});w:=httptest.NewRecorder();mux.ServeHTTP(w,req);results<-result{route.name,w}}()}
 deadline:=time.Now().Add(6*time.Second);waiting:=false
 for time.Now().Before(deadline){var count int;if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND datname=current_database() AND wait_event_type='Lock' AND query ILIKE '%organization.periods%' AND query ILIKE '%FOR UPDATE%'`).Scan(&count);err!=nil{t.Fatalf("inspect writer locks: %v",err)};if count>=2{waiting=true;break};time.Sleep(10*time.Millisecond)}
 if !waiting{t.Fatal("both checklist mutations did not wait for authoritative period lock")}
 if err:=archivePeriodFixtureTx(ctx,closer,periodID);err!=nil{t.Fatalf("archive period: %v",err)}
 if err:=closer.Commit();err!=nil{t.Fatalf("commit archive: %v",err)}
 seen:=map[string]bool{}
 for range 2{select{case r:=<-results:seen[r.name]=true;if r.w.Code!=http.StatusConflict{t.Errorf("%s status=%d body=%s; want 409",r.name,r.w.Code,r.w.Body.String())};case <-time.After(5*time.Second):t.Fatal("checklist mutation did not resume")}}
 if !seen["checklist create"]||!seen["checklist update"]{t.Fatalf("missing route responses: %+v",seen)}
 var created,events,audits int;var title,statusAfter string
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.proker_checklist_items WHERE proker_id=$1::uuid AND item_key=$2`,projectID,"new_item_"+suffix).Scan(&created);err!=nil{t.Fatalf("count created checklist: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT title,status FROM operations.proker_checklist_items WHERE id=$1::uuid`,itemID).Scan(&title,&statusAfter);err!=nil{t.Fatalf("read checklist: %v",err)}
 if title!="Original checklist title"||statusAfter!="not_started"{t.Fatalf("archived checklist changed: title=%q status=%q",title,statusAfter)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.proker_checklist_events WHERE checklist_item_id=$1::uuid AND event_type='updated'`,itemID).Scan(&events);err!=nil{t.Fatalf("count checklist events: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action IN ('operations.proker_checklist.created','operations.proker_checklist.updated') AND outcome='success'`,actorID).Scan(&audits);err!=nil{t.Fatalf("count audit: %v",err)}
 if created!=0||events!=0||audits!=0{t.Fatalf("archived checklist mutations left side effects: created=%d updateEvents=%d audits=%d",created,events,audits)}
}
