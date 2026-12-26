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

type milestoneReorderCloseRaceSession struct{ userID string }
func (s milestoneReorderCloseRaceSession) Authenticate(_ context.Context, token string)(session.Principal,error){
 if token!="milestone-reorder-close-race-session"||s.userID==""{return session.Principal{},session.ErrUnauthenticated}
 return session.Principal{UserID:s.userID},nil
}

func TestMilestoneReorderWaitsForPeriodCloseAndIsRejected(t *testing.T){
 db:=openPeriodLockIntegrationDB(t);db.SetMaxOpenConns(5)
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 suffix:=fmt.Sprintf("%d",time.Now().UnixNano())
 periodID:=createPeriodLockFixture(t,db,"draft");projectID:=createProjectPeriodLockFixture(t,db,periodID)
 if _,err:=db.ExecContext(ctx,`UPDATE operations.prokers SET workflow_status='approved',status='planned',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,projectID);err!=nil{t.Fatalf("approve Proker: %v",err)}
 var actorID,roleID,permissionID string
 if err:=db.QueryRowContext(ctx,`INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text`,"milestone_reorder_close_"+suffix).Scan(&actorID);err!=nil{t.Fatalf("actor: %v",err)}
 if err:=db.QueryRowContext(ctx,`INSERT INTO access.roles(role_code,name) VALUES($1,'Milestone reorder close-race role') RETURNING id::text`,"mreorder_"+suffix).Scan(&roleID);err!=nil{t.Fatalf("role: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT id::text FROM access.permissions WHERE permission_code='milestone.manage'`).Scan(&permissionID);err!=nil{t.Fatalf("permission: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`,roleID,permissionID);err!=nil{t.Fatalf("grant: %v",err)}
 if _,err:=db.ExecContext(ctx,`INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`,actorID,roleID,periodID);err!=nil{t.Fatalf("assignment: %v",err)}
 type fixture struct{id,updated string}
 items:=make([]fixture,0,2)
 for i,title:=range []string{"First milestone","Second milestone"}{
  var item fixture
  if err:=db.QueryRowContext(ctx,`INSERT INTO operations.proker_milestones(proker_id,title,created_by,sort_order) VALUES($1::uuid,$2,$3::uuid,$4) RETURNING id::text,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`,projectID,title,actorID,i).Scan(&item.id,&item.updated);err!=nil{t.Fatalf("create milestone: %v",err)}
  items=append(items,item)
 }
 sessions:=milestoneReorderCloseRaceSession{userID:actorID}
 handler,err:=NewHandler(db,sessions,authz.NewService(db),func(next http.Handler)http.Handler{return next});if err!=nil{t.Fatalf("handler: %v",err)}
 mux:=http.NewServeMux();handler.Register(mux)
 bodyBytes,err:=json.Marshal(map[string]any{"items":[]map[string]string{{"id":items[1].id,"expected_updated_at":items[1].updated},{"id":items[0].id,"expected_updated_at":items[0].updated}}});if err!=nil{t.Fatal(err)}
 closer,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer func(){_ = closer.Rollback()}()
 var status string
 if err:=closer.QueryRowContext(ctx,`SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE`,periodID).Scan(&status);err!=nil{t.Fatalf("lock period: %v",err)}
 if status!="draft"{t.Fatalf("period status=%q",status)}
 result:=make(chan *httptest.ResponseRecorder,1)
 go func(){req:=httptest.NewRequest(http.MethodPut,"/api/v1/operations/prokers/"+projectID+"/milestones/reorder",strings.NewReader(string(bodyBytes))).WithContext(ctx);req.Header.Set("Content-Type","application/json");req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"milestone-reorder-close-race-session"});w:=httptest.NewRecorder();mux.ServeHTTP(w,req);result<-w}()
 deadline:=time.Now().Add(5*time.Second);waiting:=false
 for time.Now().Before(deadline){var exists bool;if err:=db.QueryRowContext(ctx,`SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND datname=current_database() AND wait_event_type='Lock' AND query ILIKE '%organization.periods%' AND query ILIKE '%FOR UPDATE%')`).Scan(&exists);err!=nil{t.Fatalf("inspect lock: %v",err)};if exists{waiting=true;break};time.Sleep(10*time.Millisecond)}
 if !waiting{t.Fatal("milestone reorder did not wait for authoritative period lock")}
 if err:=archivePeriodFixtureTx(ctx,closer,periodID);err!=nil{t.Fatalf("archive: %v",err)}
 if err:=closer.Commit();err!=nil{t.Fatalf("commit archive: %v",err)}
 select{case w:=<-result:if w.Code!=http.StatusConflict{t.Fatalf("reorder status=%d body=%s; want 409",w.Code,w.Body.String())};case <-time.After(5*time.Second):t.Fatal("reorder did not resume")}
 for i,item:=range items{var title string;var sortOrder int;if err:=db.QueryRowContext(ctx,`SELECT title,sort_order FROM operations.proker_milestones WHERE id=$1::uuid`,item.id).Scan(&title,&sortOrder);err!=nil{t.Fatalf("read milestone: %v",err)};if sortOrder!=i{t.Fatalf("milestone %s reordered after close: sort_order=%d want %d",title,sortOrder,i)}}
 var events,audits int
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.milestone_events WHERE milestone_id IN ($1::uuid,$2::uuid)`,items[0].id,items[1].id).Scan(&events);err!=nil{t.Fatalf("count history: %v",err)}
 if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='operations.milestones.reordered'`,actorID).Scan(&audits);err!=nil{t.Fatalf("count audit: %v",err)}
 if events!=0||audits!=0{t.Fatalf("archived reorder left side effects: events=%d audits=%d",events,audits)}
}
