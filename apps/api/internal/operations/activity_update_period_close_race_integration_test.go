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

func TestActivityUpdateWaitsForPeriodCloseAndIsRejected(t *testing.T){
 db:=openPeriodLockIntegrationDB(t);db.SetMaxOpenConns(5)
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 suffix:=fmt.Sprintf("%d",time.Now().UnixNano())
 periodID:=createPeriodLockFixture(t,db,"draft");projectID:=createProjectPeriodLockFixture(t,db,periodID)
 if _,err:=db.ExecContext(ctx,`UPDATE operations.prokers SET workflow_status='approved',status='planned',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,projectID);err!=nil{t.Fatalf("approve Proker: %v",err)}
 var actorID,roleID,permissionID string
 if err:=db.QueryRowContext(ctx,`INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text`,"activity_update_close_race_"+suffix).Scan(&actorID);err!=nil{t.Fatalf("actor: %v",err)}
 if err:=db.QueryRowContext(ctx,`INSERT INTO access.roles(role_code,name) VALUES($1,'Activity update close-race role') RETURNING id::text`,"activity_update_close_"+suffix).Scan(&roleID);err!=nil{t.Fatalf("role: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT id::text FROM access.permissions WHERE permission_code='activity.manage'`).Scan(&permissionID);err!=nil{t.Fatalf("permission: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`,roleID,permissionID);err!=nil{t.Fatalf("grant: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`,actorID,roleID,periodID);err!=nil{t.Fatalf("assignment: %v",err)}
 var activityID,updatedAt string
 if err:=db.QueryRowContext(ctx,`INSERT INTO operations.activities(proker_id,period_id,title,concept,venue,created_by) VALUES($1::uuid,$2::uuid,'Original activity','Original concept','Original venue',$3::uuid) RETURNING id::text,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`,projectID,periodID,actorID).Scan(&activityID,&updatedAt);err!=nil{t.Fatalf("activity fixture: %v",err)}
 sessions:=budgetLineBoundarySession{userID:actorID}
 handler,err:=NewHandler(db,sessions,authz.NewService(db),func(next http.Handler)http.Handler{return next});if err!=nil{t.Fatalf("handler: %v",err)}
 guard:=authz.RequirePermission(sessions,handler.authorization,"activity.manage",handler.projectScope)
 mux:=http.NewServeMux();mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/activities/{activityID}",guard(http.HandlerFunc(handler.updateProkerActivity)))
 closer,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer func(){_ = closer.Rollback()}()
 var status string
 if err:=closer.QueryRowContext(ctx,`SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE`,periodID).Scan(&status);err!=nil{t.Fatalf("lock period: %v",err)}
 if status!="draft"{t.Fatalf("period status=%q, want draft",status)}
 path:="/api/v1/operations/prokers/"+projectID+"/activities/"+activityID
 body:=fmt.Sprintf(`{"title":"Changed activity","concept":"Must not persist","venue":"Changed venue","status":"planned","expected_updated_at":%q}`,updatedAt)
 result:=make(chan *httptest.ResponseRecorder,1)
 go func(){req:=httptest.NewRequest(http.MethodPut,path,strings.NewReader(body)).WithContext(ctx);req.Header.Set("Content-Type","application/json");req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"finance-budget-line-boundary-session"});w:=httptest.NewRecorder();mux.ServeHTTP(w,req);result<-w}()
 deadline:=time.Now().Add(5*time.Second);waiting:=false
 for time.Now().Before(deadline){var exists bool;if err:=db.QueryRowContext(ctx,`SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND datname=current_database() AND wait_event_type='Lock' AND query ILIKE '%organization.periods%' AND query ILIKE '%FOR UPDATE%')`).Scan(&exists);err!=nil{t.Fatalf("inspect writer lock: %v",err)};if exists{waiting=true;break};time.Sleep(10*time.Millisecond)}
 if !waiting{t.Fatal("activity update did not wait for authoritative period lock")}
 if err:=archivePeriodFixtureTx(ctx,closer,periodID);err!=nil{t.Fatalf("archive period: %v",err)}
 if err:=closer.Commit();err!=nil{t.Fatalf("commit archive: %v",err)}
 select{case w:=<-result:if w.Code!=http.StatusConflict{t.Fatalf("activity update status=%d body=%s; want 409",w.Code,w.Body.String())};case <-time.After(5*time.Second):t.Fatal("activity update did not resume")}
 var title,concept,venue string
 if err:=db.QueryRowContext(ctx,`SELECT title,concept,venue FROM operations.activities WHERE id=$1::uuid`,activityID).Scan(&title,&concept,&venue);err!=nil{t.Fatalf("read activity: %v",err)}
 if title!="Original activity"||concept!="Original concept"||venue!="Original venue"{t.Fatalf("activity changed after archive: title=%q concept=%q venue=%q",title,concept,venue)}
 var events,audits int
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.activity_events WHERE activity_id=$1::uuid AND event_type='activity_updated'`,activityID).Scan(&events);err!=nil{t.Fatalf("count history: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='operations.activity.updated' AND entity_id=$2::uuid AND outcome='success'`,actorID,activityID).Scan(&audits);err!=nil{t.Fatalf("count audit: %v",err)}
 if events!=0||audits!=0{t.Fatalf("archived activity update left side effects: events=%d audits=%d",events,audits)}
}
