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

func TestProkerUpdateAndSubmitWaitForPeriodClose(t *testing.T) {
 db:=openPeriodLockIntegrationDB(t);db.SetMaxOpenConns(7)
 ctx,cancel:=context.WithTimeout(context.Background(),25*time.Second);defer cancel()
 suffix:=fmt.Sprintf("%d",time.Now().UnixNano())
 periodID:=createPeriodLockFixture(t,db,"draft");projectID:=createProjectPeriodLockFixture(t,db,periodID)
 var actorID,roleID,updatePermissionID,submitPermissionID string
 if err:=db.QueryRowContext(ctx,`INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text`,"proker_mutation_close_race_"+suffix).Scan(&actorID);err!=nil{t.Fatalf("actor: %v",err)}
 if err:=db.QueryRowContext(ctx,`INSERT INTO access.roles(role_code,name) VALUES($1,'Proker mutation close-race role') RETURNING id::text`,"proker_mutation_close_"+suffix).Scan(&roleID);err!=nil{t.Fatalf("role: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT id::text FROM access.permissions WHERE permission_code='proker.update'`).Scan(&updatePermissionID);err!=nil{t.Fatalf("update permission: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT id::text FROM access.permissions WHERE permission_code='proker.submit'`).Scan(&submitPermissionID);err!=nil{t.Fatalf("submit permission: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid),($1::uuid,$3::uuid)`,roleID,updatePermissionID,submitPermissionID);err!=nil{t.Fatalf("grants: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`,actorID,roleID,periodID);err!=nil{t.Fatalf("assignment: %v",err)}
 var originalTitle,originalPurpose,originalDescription,updatedAt string
 if err:=db.QueryRowContext(ctx,`SELECT title,purpose,description,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM operations.prokers WHERE id=$1::uuid`,projectID).Scan(&originalTitle,&originalPurpose,&originalDescription,&updatedAt);err!=nil{t.Fatalf("read project fixture: %v",err)}
 sessions:=budgetLineBoundarySession{userID:actorID}
 handler,err:=NewHandler(db,sessions,authz.NewService(db),func(next http.Handler)http.Handler{return next});if err!=nil{t.Fatalf("handler: %v",err)}
 updateGuard:=authz.RequirePermission(sessions,handler.authorization,"proker.update",handler.projectScope)
 submitGuard:=authz.RequirePermission(sessions,handler.authorization,"proker.submit",handler.projectScope)
 mux:=http.NewServeMux()
 mux.Handle("PUT /api/v1/operations/prokers/{prokerID}",updateGuard(http.HandlerFunc(handler.updateProker)))
 mux.Handle("POST /api/v1/operations/prokers/{prokerID}/submit",submitGuard(http.HandlerFunc(handler.submitProker)))
 closer,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer func(){_ = closer.Rollback()}()
 var status string;if err:=closer.QueryRowContext(ctx,`SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE`,periodID).Scan(&status);err!=nil{t.Fatalf("lock period: %v",err)}
 if status!="draft"{t.Fatalf("period status=%q, want draft",status)}
 type result struct{name string;w *httptest.ResponseRecorder};results:=make(chan result,2)
 routes:=[]struct{name,method,path,body string}{
  {"Proker update",http.MethodPut,"/api/v1/operations/prokers/"+projectID,fmt.Sprintf(`{"title":"Must not update","purpose":"close race","description":"close race","expected_updated_at":%q}`,updatedAt)},
  {"Proker submit",http.MethodPost,"/api/v1/operations/prokers/"+projectID+"/submit",`{}`},
 }
 for _,route:=range routes{route:=route;go func(){req:=httptest.NewRequest(route.method,route.path,strings.NewReader(route.body)).WithContext(ctx);req.Header.Set("Content-Type","application/json");req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"finance-budget-line-boundary-session"});w:=httptest.NewRecorder();mux.ServeHTTP(w,req);results<-result{route.name,w}}()}
 deadline:=time.Now().Add(6*time.Second);waiting:=false
 for time.Now().Before(deadline){var count int;if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND datname=current_database() AND wait_event_type='Lock' AND query ILIKE '%organization.periods%' AND query ILIKE '%FOR UPDATE%'`).Scan(&count);err!=nil{t.Fatalf("inspect writer locks: %v",err)};if count>=2{waiting=true;break};time.Sleep(10*time.Millisecond)}
 if !waiting{t.Fatal("both Proker mutations did not wait for authoritative period lock")}
 if err:=archivePeriodFixtureTx(ctx,closer,periodID);err!=nil{t.Fatalf("archive period: %v",err)}
 if err:=closer.Commit();err!=nil{t.Fatalf("commit archive: %v",err)}
 seen:=map[string]bool{}
 for range 2{select{case r:=<-results:seen[r.name]=true;if r.w.Code!=http.StatusConflict{t.Errorf("%s status=%d body=%s; want 409",r.name,r.w.Code,r.w.Body.String())};case <-time.After(5*time.Second):t.Fatal("Proker mutation did not resume")}}
 if !seen["Proker update"]||!seen["Proker submit"]{t.Fatalf("missing route responses: %+v",seen)}
 var title,purpose,description,workflowStatus string;var versions,workflowEvents,audits int
 if err:=db.QueryRowContext(ctx,`SELECT title,purpose,description,workflow_status FROM operations.prokers WHERE id=$1::uuid`,projectID).Scan(&title,&purpose,&description,&workflowStatus);err!=nil{t.Fatalf("read Proker: %v",err)}
 if title!=originalTitle||purpose!=originalPurpose||description!=originalDescription||workflowStatus!="draft"{t.Fatalf("archived Proker changed: title=%q purpose=%q description=%q workflow=%q",title,purpose,description,workflowStatus)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.proker_versions WHERE proker_id=$1::uuid`,projectID).Scan(&versions);err!=nil{t.Fatalf("count versions: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.proker_workflow_events WHERE proker_id=$1::uuid`,projectID).Scan(&workflowEvents);err!=nil{t.Fatalf("count workflow events: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND outcome='success'`,actorID).Scan(&audits);err!=nil{t.Fatalf("count audit: %v",err)}
 if versions!=0||workflowEvents!=0||audits!=0{t.Fatalf("archived Proker mutations left side effects: versions=%d workflowEvents=%d audits=%d",versions,workflowEvents,audits)}
}
