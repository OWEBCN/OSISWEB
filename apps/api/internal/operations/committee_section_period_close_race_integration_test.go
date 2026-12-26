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

func TestCommitteeSectionCreationWaitsForPeriodCloseAndIsRejected(t *testing.T){
 db:=openPeriodLockIntegrationDB(t);db.SetMaxOpenConns(5)
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 suffix:=fmt.Sprintf("%d",time.Now().UnixNano())
 periodID:=createPeriodLockFixture(t,db,"draft");projectID:=createProjectPeriodLockFixture(t,db,periodID)
 if _,err:=db.ExecContext(ctx,`UPDATE operations.prokers SET workflow_status='approved',status='planned',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,projectID);err!=nil{t.Fatalf("approve Proker: %v",err)}
 var actorID,roleID,permissionID string
 if err:=db.QueryRowContext(ctx,`INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text`,"committee_section_close_race_"+suffix).Scan(&actorID);err!=nil{t.Fatalf("actor: %v",err)}
 if err:=db.QueryRowContext(ctx,`INSERT INTO access.roles(role_code,name) VALUES($1,'Committee section close-race role') RETURNING id::text`,"committee_section_close_"+suffix).Scan(&roleID);err!=nil{t.Fatalf("role: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT id::text FROM access.permissions WHERE permission_code='committee.manage'`).Scan(&permissionID);err!=nil{t.Fatalf("permission: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`,roleID,permissionID);err!=nil{t.Fatalf("grant: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`,actorID,roleID,periodID);err!=nil{t.Fatalf("assignment: %v",err)}
 sessions:=budgetLineBoundarySession{userID:actorID}
 handler,err:=NewHandler(db,sessions,authz.NewService(db),func(next http.Handler)http.Handler{return next});if err!=nil{t.Fatalf("handler: %v",err)}
 guard:=authz.RequirePermission(sessions,handler.authorization,"committee.manage",handler.projectScope)
 mux:=http.NewServeMux();mux.Handle("POST /api/v1/operations/prokers/{prokerID}/committee/sections",guard(http.HandlerFunc(handler.createProkerCommitteeSection)))
 closer,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer func(){_ = closer.Rollback()}()
 var status string
 if err:=closer.QueryRowContext(ctx,`SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE`,periodID).Scan(&status);err!=nil{t.Fatalf("lock period: %v",err)}
 if status!="draft"{t.Fatalf("period status=%q, want draft",status)}
 path:="/api/v1/operations/prokers/"+projectID+"/committee/sections"
 body:=`{"name":"Created after close","description":"Must not persist","sort_order":1}`
 result:=make(chan *httptest.ResponseRecorder,1)
 go func(){req:=httptest.NewRequest(http.MethodPost,path,strings.NewReader(body)).WithContext(ctx);req.Header.Set("Content-Type","application/json");req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"finance-budget-line-boundary-session"});w:=httptest.NewRecorder();mux.ServeHTTP(w,req);result<-w}()
 deadline:=time.Now().Add(5*time.Second);waiting:=false
 for time.Now().Before(deadline){var exists bool;if err:=db.QueryRowContext(ctx,`SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND datname=current_database() AND wait_event_type='Lock' AND query ILIKE '%organization.periods%' AND query ILIKE '%FOR UPDATE%')`).Scan(&exists);err!=nil{t.Fatalf("inspect writer lock: %v",err)};if exists{waiting=true;break};time.Sleep(10*time.Millisecond)}
 if !waiting{t.Fatal("committee section creation did not wait for authoritative period lock")}
 if err:=archivePeriodFixtureTx(ctx,closer,periodID);err!=nil{t.Fatalf("archive period: %v",err)}
 if err:=closer.Commit();err!=nil{t.Fatalf("commit archive: %v",err)}
 select{case w:=<-result:if w.Code!=http.StatusConflict{t.Fatalf("committee section create status=%d body=%s; want 409",w.Code,w.Body.String())};case <-time.After(5*time.Second):t.Fatal("committee section creation did not resume")}
 var sections,events,audits int
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.committee_sections WHERE proker_id=$1::uuid`,projectID).Scan(&sections);err!=nil{t.Fatalf("count sections: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.committee_events WHERE proker_id=$1::uuid AND event_type='section_created'`,projectID).Scan(&events);err!=nil{t.Fatalf("count committee events: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='operations.committee.section_created' AND outcome='success'`,actorID).Scan(&audits);err!=nil{t.Fatalf("count audit: %v",err)}
 if sections!=0||events!=0||audits!=0{t.Fatalf("archived-period committee section creation left side effects: sections=%d events=%d audits=%d",sections,events,audits)}
}
