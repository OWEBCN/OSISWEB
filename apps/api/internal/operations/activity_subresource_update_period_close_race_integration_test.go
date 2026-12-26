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

func TestActivityNeedAndRundownUpdatesWaitForPeriodClose(t *testing.T) {
 db:=openPeriodLockIntegrationDB(t); db.SetMaxOpenConns(6)
 ctx,cancel:=context.WithTimeout(context.Background(),25*time.Second); defer cancel()
 suffix:=fmt.Sprintf("%d",time.Now().UnixNano())
 periodID:=createPeriodLockFixture(t,db,"draft")
 projectID,activityID:=createActivityPeriodLockFixture(t,db,periodID)
 if _,err:=db.ExecContext(ctx,`UPDATE operations.prokers SET workflow_status='approved',status='planned',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,projectID);err!=nil{t.Fatalf("approve Proker: %v",err)}
 var actorID,roleID,permissionID string
 if err:=db.QueryRowContext(ctx,`INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text`,"activity_subresource_update_close_race_"+suffix).Scan(&actorID);err!=nil{t.Fatalf("actor: %v",err)}
 if err:=db.QueryRowContext(ctx,`INSERT INTO access.roles(role_code,name) VALUES($1,'Activity subresource update close-race role') RETURNING id::text`,"activity_subresource_update_close_"+suffix).Scan(&roleID);err!=nil{t.Fatalf("role: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT id::text FROM access.permissions WHERE permission_code='activity.manage'`).Scan(&permissionID);err!=nil{t.Fatalf("permission: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`,roleID,permissionID);err!=nil{t.Fatalf("grant: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`,actorID,roleID,periodID);err!=nil{t.Fatalf("assignment: %v",err)}

 var needID,rundownID,needUpdatedAt,rundownUpdatedAt string
 if err:=db.QueryRowContext(ctx,`
 INSERT INTO operations.activity_needs(activity_id,period_id,item_name,description,status)
 VALUES($1::uuid,$2::uuid,'Original need','Original need description','needed')
 RETURNING id::text,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
 `,activityID,periodID).Scan(&needID,&needUpdatedAt);err!=nil{t.Fatalf("need fixture: %v",err)}
 if err:=db.QueryRowContext(ctx,`
 INSERT INTO operations.activity_rundown_items(activity_id,title,description,location,sort_order,created_by)
 VALUES($1::uuid,'Original rundown','Original rundown description','Original location',1,$2::uuid)
 RETURNING id::text,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
 `,activityID,actorID).Scan(&rundownID,&rundownUpdatedAt);err!=nil{t.Fatalf("rundown fixture: %v",err)}

 sessions:=budgetLineBoundarySession{userID:actorID}
 handler,err:=NewHandler(db,sessions,authz.NewService(db),func(next http.Handler)http.Handler{return next});if err!=nil{t.Fatalf("handler: %v",err)}
 guard:=authz.RequirePermission(sessions,handler.authorization,"activity.manage",handler.projectScope)
 mux:=http.NewServeMux()
 mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/activities/{activityID}/needs/{needID}",guard(http.HandlerFunc(handler.updateActivityNeed)))
 mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/activities/{activityID}/rundown/{rundownID}",guard(http.HandlerFunc(handler.updateActivityRundown)))

 closer,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer func(){_ = closer.Rollback()}()
 var status string
 if err:=closer.QueryRowContext(ctx,`SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE`,periodID).Scan(&status);err!=nil{t.Fatalf("lock period: %v",err)}
 if status!="draft"{t.Fatalf("period status=%q, want draft",status)}

 type routeResult struct{name string;response *httptest.ResponseRecorder}
 results:=make(chan routeResult,2)
 routes:=[]struct{name,path,body string}{
  {"activity need update","/api/v1/operations/prokers/"+projectID+"/activities/"+activityID+"/needs/"+needID,fmt.Sprintf(`{"item_name":"Changed need","description":"Must not persist","status":"requested","expected_updated_at":%q}`,needUpdatedAt)},
  {"activity rundown update","/api/v1/operations/prokers/"+projectID+"/activities/"+activityID+"/rundown/"+rundownID,fmt.Sprintf(`{"title":"Changed rundown","description":"Must not persist","location":"Changed location","sort_order":2,"expected_updated_at":%q}`,rundownUpdatedAt)},
 }
 for _,route:=range routes{route:=route;go func(){req:=httptest.NewRequest(http.MethodPut,route.path,strings.NewReader(route.body)).WithContext(ctx);req.Header.Set("Content-Type","application/json");req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"finance-budget-line-boundary-session"});w:=httptest.NewRecorder();mux.ServeHTTP(w,req);results<-routeResult{route.name,w}}()}
 deadline:=time.Now().Add(6*time.Second);waiting:=false
 for time.Now().Before(deadline){var count int;if err:=db.QueryRowContext(ctx,`
 SELECT COUNT(*) FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND datname=current_database()
 AND wait_event_type='Lock' AND query ILIKE '%organization.periods%' AND query ILIKE '%FOR UPDATE%'
 `).Scan(&count);err!=nil{t.Fatalf("inspect writer locks: %v",err)};if count>=2{waiting=true;break};time.Sleep(10*time.Millisecond)}
 if !waiting{t.Fatal("both activity subresource updates did not wait for authoritative period lock")}
 if err:=archivePeriodFixtureTx(ctx,closer,periodID);err!=nil{t.Fatalf("archive period: %v",err)}
 if err:=closer.Commit();err!=nil{t.Fatalf("commit archive: %v",err)}
 seen:=map[string]bool{}
 for range 2{select{case result:=<-results:seen[result.name]=true;if result.response.Code!=http.StatusConflict{t.Errorf("%s status=%d body=%s; want 409",result.name,result.response.Code,result.response.Body.String())};case <-time.After(5*time.Second):t.Fatal("activity subresource update did not resume")}}
 if !seen["activity need update"]||!seen["activity rundown update"]{t.Fatalf("missing route responses: %+v",seen)}
 var needName,rundownTitle,rundownLocation string;var needEvents,rundownEvents,audits int
 if err:=db.QueryRowContext(ctx,`SELECT item_name FROM operations.activity_needs WHERE id=$1::uuid`,needID).Scan(&needName);err!=nil{t.Fatalf("read need: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT title,location FROM operations.activity_rundown_items WHERE id=$1::uuid`,rundownID).Scan(&rundownTitle,&rundownLocation);err!=nil{t.Fatalf("read rundown: %v",err)}
 if needName!="Original need"||rundownTitle!="Original rundown"||rundownLocation!="Original location"{t.Fatalf("archived subresource changed: need=%q rundown=%q location=%q",needName,rundownTitle,rundownLocation)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.activity_events WHERE activity_id=$1::uuid AND event_type IN ('need_updated','rundown_updated')`,activityID).Scan(&needEvents);err!=nil{t.Fatalf("count activity events: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action IN ('operations.activity.need_updated','operations.activity.rundown_updated') AND outcome='success'`,actorID).Scan(&audits);err!=nil{t.Fatalf("count audit: %v",err)}
 if needEvents!=0||rundownEvents!=0||audits!=0{t.Fatalf("archived-period updates left side effects: events=%d rundownEvents=%d audits=%d",needEvents,rundownEvents,audits)}
}
