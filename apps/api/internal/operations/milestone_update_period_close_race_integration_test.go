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

type milestoneUpdateCloseRaceSession struct{ userID string }

func (s milestoneUpdateCloseRaceSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "milestone-update-close-race-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID:s.userID},nil
}

func TestMilestoneUpdateWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db:=openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(5)
	ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second)
	defer cancel()
	suffix:=fmt.Sprintf("%d",time.Now().UnixNano())
	periodID:=createPeriodLockFixture(t,db,"draft")
	projectID:=createProjectPeriodLockFixture(t,db,periodID)
	if _,err:=db.ExecContext(ctx,`UPDATE operations.prokers SET workflow_status='approved',status='planned',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,projectID);err!=nil{t.Fatalf("approve Proker fixture: %v",err)}
	var actorID string
	if err:=db.QueryRowContext(ctx,`INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text`,"milestone_update_close_race_"+suffix).Scan(&actorID);err!=nil{t.Fatalf("create actor: %v",err)}
	var roleID,permissionID string
	if err:=db.QueryRowContext(ctx,`INSERT INTO access.roles(role_code,name) VALUES($1,'Milestone update close-race role') RETURNING id::text`,"milestone_update_close_race_"+suffix).Scan(&roleID);err!=nil{t.Fatalf("create role: %v",err)}
	if err:=db.QueryRowContext(ctx,`SELECT id::text FROM access.permissions WHERE permission_code='milestone.manage'`).Scan(&permissionID);err!=nil{t.Fatalf("resolve milestone.manage: %v",err)}
	if _,err:=db.ExecContext(ctx,`INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`,roleID,permissionID);err!=nil{t.Fatalf("grant permission: %v",err)}
	if _,err:=db.ExecContext(ctx,`INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)`,actorID,roleID,periodID);err!=nil{t.Fatalf("assign permission: %v",err)}
	var milestoneID,expectedUpdatedAt string
	if err:=db.QueryRowContext(ctx,`
		INSERT INTO operations.proker_milestones(proker_id,title,description,created_by)
		VALUES($1::uuid,'Before close race','Initial milestone',$2::uuid)
		RETURNING id::text,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`,projectID,actorID).Scan(&milestoneID,&expectedUpdatedAt);err!=nil{t.Fatalf("create milestone fixture: %v",err)}

	sessions:=milestoneUpdateCloseRaceSession{userID:actorID}
	handler,err:=NewHandler(db,sessions,authz.NewService(db),func(next http.Handler)http.Handler{return next})
	if err!=nil{t.Fatalf("create handler: %v",err)}
	guard:=authz.RequirePermission(sessions,handler.authorization,"milestone.manage",handler.projectScope)
	mux:=http.NewServeMux()
	mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/milestones/{milestoneID}",guard(http.HandlerFunc(handler.updateProkerMilestone)))

	closer,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)}
	defer func(){_ = closer.Rollback()}()
	var status string
	if err:=closer.QueryRowContext(ctx,`SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE`,periodID).Scan(&status);err!=nil{t.Fatalf("lock period: %v",err)}
	if status!="draft"{t.Fatalf("period status=%q, want draft",status)}

	path:="/api/v1/operations/prokers/"+projectID+"/milestones/"+milestoneID
	body:=fmt.Sprintf(`{"title":"After close race","description":"Must not persist","status":"in_progress","expected_updated_at":%q}`,expectedUpdatedAt)
	result:=make(chan *httptest.ResponseRecorder,1)
	go func(){
		req:=httptest.NewRequest(http.MethodPut,path,strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type","application/json")
		req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"milestone-update-close-race-session"})
		w:=httptest.NewRecorder();mux.ServeHTTP(w,req);result<-w
	}()
	deadline:=time.Now().Add(5*time.Second);waiting:=false
	for time.Now().Before(deadline){
		var exists bool
		if err:=db.QueryRowContext(ctx,`SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND datname=current_database() AND wait_event_type='Lock' AND query ILIKE '%organization.periods%' AND query ILIKE '%FOR UPDATE%')`).Scan(&exists);err!=nil{t.Fatalf("inspect lock wait: %v",err)}
		if exists{waiting=true;break};time.Sleep(10*time.Millisecond)
	}
	if !waiting{t.Fatal("milestone update did not wait for authoritative parent-period lock")}
	if err:=archivePeriodFixtureTx(ctx,closer,periodID);err!=nil{t.Fatalf("archive period: %v",err)}
	if err:=closer.Commit();err!=nil{t.Fatalf("commit archival: %v",err)}
	select{
	case w:=<-result:
		if w.Code!=http.StatusConflict{t.Fatalf("milestone update status=%d body=%s; want HTTP 409",w.Code,w.Body.String())}
	case <-time.After(5*time.Second):t.Fatal("milestone update did not resume after archival")
	}
	var title,description string
	if err:=db.QueryRowContext(ctx,`SELECT title,description FROM operations.proker_milestones WHERE id=$1::uuid`,milestoneID).Scan(&title,&description);err!=nil{t.Fatalf("read milestone: %v",err)}
	if title!="Before close race"||description!="Initial milestone"{t.Fatalf("milestone mutated after close: title=%q description=%q",title,description)}
	var events,audits int
	if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.milestone_events WHERE milestone_id=$1::uuid`,milestoneID).Scan(&events);err!=nil{t.Fatalf("count milestone events: %v",err)}
	if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='operations.milestone.updated'`,actorID).Scan(&audits);err!=nil{t.Fatalf("count audit: %v",err)}
	if events!=0||audits!=0{t.Fatalf("close race left side effects: events=%d audits=%d; want zero",events,audits)}
}
