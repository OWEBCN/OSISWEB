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

func TestProkerRoleAssignmentAndEndWaitForPeriodClose(t *testing.T) {
 db:=openPeriodLockIntegrationDB(t);db.SetMaxOpenConns(7)
 ctx,cancel:=context.WithTimeout(context.Background(),25*time.Second);defer cancel()
 suffix:=fmt.Sprintf("%d",time.Now().UnixNano())
 periodID:=createPeriodLockFixture(t,db,"draft");projectID:=createProjectPeriodLockFixture(t,db,periodID)
 if _,err:=db.ExecContext(ctx,`UPDATE operations.prokers SET workflow_status='approved',status='planned',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,projectID);err!=nil{t.Fatalf("approve Proker: %v",err)}
 var actorID,roleID,permissionID string
 if err:=db.QueryRowContext(ctx,`INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text`,"proker_role_close_race_"+suffix).Scan(&actorID);err!=nil{t.Fatalf("actor: %v",err)}
 if err:=db.QueryRowContext(ctx,`INSERT INTO access.roles(role_code,name) VALUES($1,'Proker role close-race role') RETURNING id::text`,"proker_role_close_"+suffix).Scan(&roleID);err!=nil{t.Fatalf("role: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT id::text FROM access.permissions WHERE permission_code='proker.manage_roles'`).Scan(&permissionID);err!=nil{t.Fatalf("permission: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`,roleID,permissionID);err!=nil{t.Fatalf("grant: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`,actorID,roleID,periodID);err!=nil{t.Fatalf("assignment: %v",err)}
 createMembership:=func(label,number string)string{t.Helper();var memberID,membershipID string;if err:=db.QueryRowContext(ctx,`INSERT INTO organization.members(full_name,status,member_number) VALUES($1,'active',$2) RETURNING id::text`,label,number).Scan(&memberID);err!=nil{t.Fatalf("member %s: %v",label,err)};if err:=db.QueryRowContext(ctx,`INSERT INTO organization.memberships(member_id,period_id,status,starts_on) VALUES($1::uuid,$2::uuid,'active',CURRENT_DATE) RETURNING id::text`,memberID,periodID).Scan(&membershipID);err!=nil{t.Fatalf("membership %s: %v",label,err)};return membershipID}
 newMembership:=createMembership("New Proker role candidate","newrole_"+suffix)
 existingMembership:=createMembership("Existing Proker role holder","oldrole_"+suffix)
 var existingRoleID string
 if err:=db.QueryRowContext(ctx,`INSERT INTO operations.proker_roles(proker_id,period_id,membership_id,role_code,assigned_by) VALUES($1::uuid,$2::uuid,$3::uuid,'wakil_pelaksana',$4::uuid) RETURNING id::text`,projectID,periodID,existingMembership,actorID).Scan(&existingRoleID);err!=nil{t.Fatalf("existing role: %v",err)}
 sessions:=budgetLineBoundarySession{userID:actorID}
 handler,err:=NewHandler(db,sessions,authz.NewService(db),func(next http.Handler)http.Handler{return next});if err!=nil{t.Fatalf("handler: %v",err)}
 guard:=authz.RequirePermission(sessions,handler.authorization,"proker.manage_roles",handler.projectScope)
 mux:=http.NewServeMux()
 mux.Handle("POST /api/v1/operations/prokers/{prokerID}/roles",guard(http.HandlerFunc(handler.assignProkerRole)))
 mux.Handle("POST /api/v1/operations/prokers/{prokerID}/roles/{roleID}/end",guard(http.HandlerFunc(handler.endProkerRole)))
 closer,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer func(){_ = closer.Rollback()}()
 var status string;if err:=closer.QueryRowContext(ctx,`SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE`,periodID).Scan(&status);err!=nil{t.Fatalf("lock period: %v",err)}
 if status!="draft"{t.Fatalf("period status=%q, want draft",status)}
 type result struct{name string;w *httptest.ResponseRecorder};results:=make(chan result,2)
 routes:=[]struct{name,path,body string}{
  {"role assignment","/api/v1/operations/prokers/"+projectID+"/roles",fmt.Sprintf(`{"membership_id":%q,"role_code":"sekretaris_proker"}`,newMembership)},
  {"role end","/api/v1/operations/prokers/"+projectID+"/roles/"+existingRoleID+"/end",`{"reason":"Period close race test termination"}`},
 }
 for _,route:=range routes{route:=route;go func(){req:=httptest.NewRequest(http.MethodPost,route.path,strings.NewReader(route.body)).WithContext(ctx);req.Header.Set("Content-Type","application/json");req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"finance-budget-line-boundary-session"});w:=httptest.NewRecorder();mux.ServeHTTP(w,req);results<-result{route.name,w}}()}
 deadline:=time.Now().Add(6*time.Second);waiting:=false
 for time.Now().Before(deadline){var count int;if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND datname=current_database() AND wait_event_type='Lock' AND query ILIKE '%organization.periods%' AND query ILIKE '%FOR UPDATE%'`).Scan(&count);err!=nil{t.Fatalf("inspect writer locks: %v",err)};if count>=2{waiting=true;break};time.Sleep(10*time.Millisecond)}
 if !waiting{t.Fatal("both Proker role mutations did not wait for authoritative period lock")}
 if err:=archivePeriodFixtureTx(ctx,closer,periodID);err!=nil{t.Fatalf("archive period: %v",err)}
 if err:=closer.Commit();err!=nil{t.Fatalf("commit archive: %v",err)}
 seen:=map[string]bool{}
 for range 2{select{case r:=<-results:seen[r.name]=true;if r.w.Code!=http.StatusConflict{t.Errorf("%s status=%d body=%s; want 409",r.name,r.w.Code,r.w.Body.String())};case <-time.After(5*time.Second):t.Fatal("Proker role mutation did not resume")}}
 if !seen["role assignment"]||!seen["role end"]{t.Fatalf("missing route responses: %+v",seen)}
 var assigned,ended,events,audits int
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.proker_roles WHERE proker_id=$1::uuid AND membership_id=$2::uuid AND role_code='sekretaris_proker'`,projectID,newMembership).Scan(&assigned);err!=nil{t.Fatalf("count assigned role: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.proker_roles WHERE id=$1::uuid AND ends_at IS NOT NULL`,existingRoleID).Scan(&ended);err!=nil{t.Fatalf("count ended role: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.proker_role_events WHERE proker_id=$1::uuid AND event_type IN ('assigned','ended')`,projectID).Scan(&events);err!=nil{t.Fatalf("count role events: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action IN ('operations.proker_role.assigned','operations.proker_role.ended') AND outcome='success'`,actorID).Scan(&audits);err!=nil{t.Fatalf("count audit: %v",err)}
 if assigned!=0||ended!=0||events!=0||audits!=0{t.Fatalf("archived-period Proker role mutations left side effects: assigned=%d ended=%d events=%d audits=%d",assigned,ended,events,audits)}
}
