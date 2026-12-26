package operations

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type secretariatCloseRaceSession struct{ userID string }

func (s secretariatCloseRaceSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "secretariat-close-race-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func newSecretariatCloseRaceHandler(t *testing.T, db *sql.DB, ctx context.Context, periodID, actorID, permissionCode, roleCode string) *http.ServeMux {
	t.Helper()
	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name) VALUES($1,'Secretariat close-race integration role')
		RETURNING id::text
	`, roleCode).Scan(&roleID); err != nil {
		t.Fatalf("create secretariat role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code=$1
	`, permissionCode).Scan(&permissionID); err != nil {
		t.Fatalf("resolve %s permission: %v", permissionCode, err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant %s permission: %v", permissionCode, err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign %s permission: %v", permissionCode, err)
	}
	sessions := secretariatCloseRaceSession{userID: actorID}
	handler, err := NewHandler(db, sessions, authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil { t.Fatalf("create operations handler: %v", err) }
	mux := http.NewServeMux()
	handler.Register(mux)
	return mux
}

func createSecretariatCloseRaceActor(t *testing.T, db *sql.DB, ctx context.Context, prefix string) string {
	t.Helper()
	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, prefix+"_"+fmt.Sprintf("%d",time.Now().UnixNano())).Scan(&actorID); err != nil {
		t.Fatalf("create secretariat actor: %v", err)
	}
	return actorID
}

func waitForSecretariatPeriodLock(t *testing.T, db *sql.DB) {
	t.Helper()
	deadline := time.Now().Add(5*time.Second)
	for time.Now().Before(deadline) {
		var waiting bool
		if err := db.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE pid <> pg_backend_pid() AND datname=current_database()
				  AND wait_event_type='Lock'
				  AND query ILIKE '%organization.periods%'
				  AND query ILIKE '%FOR UPDATE%'
			)
		`).Scan(&waiting); err != nil { t.Fatalf("inspect secretariat writer lock wait: %v",err) }
		if waiting { return }
		time.Sleep(10*time.Millisecond)
	}
	t.Fatal("secretariat writer did not wait for authoritative parent-period lock")
}

func TestSecretariatDocumentCreationWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db:=openPeriodLockIntegrationDB(t); db.SetMaxOpenConns(5)
	ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second); defer cancel()
	periodID:=createPeriodLockFixture(t,db,"draft")
	actorID:=createSecretariatCloseRaceActor(t,db,ctx,"secretariat_document_close_race")
	mux:=newSecretariatCloseRaceHandler(t,db,ctx,periodID,actorID,"secretariat.documents.manage","secretariat_document_close_race")
	closer,err:=db.BeginTx(ctx,nil); if err!=nil { t.Fatal(err) }; defer func(){ _=closer.Rollback() }()
	var status string
	if err:=closer.QueryRowContext(ctx,`SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE`,periodID).Scan(&status); err!=nil { t.Fatalf("lock period: %v",err) }
	if status!="draft" { t.Fatalf("period status=%q, want draft",status) }
	path:="/api/v1/operations/periods/"+periodID+"/documents"
	result:=make(chan *httptest.ResponseRecorder,1)
	go func(){
		req:=httptest.NewRequest(http.MethodPost,path,strings.NewReader(`{"title":"Close race document","category":"minutes","description":"Must not persist after archival"}`)).WithContext(ctx)
		req.Header.Set("Content-Type","application/json"); req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"secretariat-close-race-session"})
		w:=httptest.NewRecorder(); mux.ServeHTTP(w,req); result<-w
	}()
	waitForSecretariatPeriodLock(t,db)
	if err:=archivePeriodFixtureTx(ctx,closer,periodID); err!=nil { t.Fatalf("archive period: %v",err) }
	if err:=closer.Commit(); err!=nil { t.Fatalf("commit archive: %v",err) }
	select { case w:=<-result: if w.Code!=http.StatusConflict { t.Fatalf("document create status=%d body=%s; want 409",w.Code,w.Body.String()) }; case <-time.After(5*time.Second): t.Fatal("document create did not resume") }
	var records,audits int
	if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.document_records WHERE period_id=$1::uuid AND title='Close race document'`,periodID).Scan(&records); err!=nil { t.Fatal(err) }
	if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='secretariat.document.created'`,actorID).Scan(&audits); err!=nil { t.Fatal(err) }
	if records!=0||audits!=0 { t.Fatalf("document close race left side effects: records=%d audits=%d",records,audits) }
}

func TestSecretariatCorrespondenceCreationWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db:=openPeriodLockIntegrationDB(t); db.SetMaxOpenConns(5)
	ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second); defer cancel()
	periodID:=createPeriodLockFixture(t,db,"draft")
	actorID:=createSecretariatCloseRaceActor(t,db,ctx,"secretariat_correspondence_close_race")
	mux:=newSecretariatCloseRaceHandler(t,db,ctx,periodID,actorID,"secretariat.correspondence.manage","secretariat_corr_close_race")
	closer,err:=db.BeginTx(ctx,nil); if err!=nil { t.Fatal(err) }; defer func(){ _=closer.Rollback() }()
	var status string
	if err:=closer.QueryRowContext(ctx,`SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE`,periodID).Scan(&status); err!=nil { t.Fatalf("lock period: %v",err) }
	if status!="draft" { t.Fatalf("period status=%q, want draft",status) }
	path:="/api/v1/operations/periods/"+periodID+"/correspondence"
	result:=make(chan *httptest.ResponseRecorder,1)
	go func(){
		req:=httptest.NewRequest(http.MethodPost,path,strings.NewReader(`{"direction":"incoming","reference_number":"CLOSE-RACE-001","subject":"Close race correspondence","counterparty_name":"External organization","correspondence_date":"2026-12-26","received_at":"2026-12-26","notes":"Must not persist after archival"}`)).WithContext(ctx)
		req.Header.Set("Content-Type","application/json"); req.AddCookie(&http.Cookie{Name:session.CookieName,Value:"secretariat-close-race-session"})
		w:=httptest.NewRecorder(); mux.ServeHTTP(w,req); result<-w
	}()
	waitForSecretariatPeriodLock(t,db)
	if err:=archivePeriodFixtureTx(ctx,closer,periodID); err!=nil { t.Fatalf("archive period: %v",err) }
	if err:=closer.Commit(); err!=nil { t.Fatalf("commit archive: %v",err) }
	select { case w:=<-result: if w.Code!=http.StatusConflict { t.Fatalf("correspondence create status=%d body=%s; want 409",w.Code,w.Body.String()) }; case <-time.After(5*time.Second): t.Fatal("correspondence create did not resume") }
	var records,events,audits int
	if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.correspondence_records WHERE period_id=$1::uuid AND subject='Close race correspondence'`,periodID).Scan(&records); err!=nil { t.Fatal(err) }
	if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM operations.correspondence_events e JOIN operations.correspondence_records r ON r.id=e.correspondence_id WHERE r.period_id=$1::uuid AND r.subject='Close race correspondence'`,periodID).Scan(&events); err!=nil { t.Fatal(err) }
	if err:=db.QueryRowContext(ctx,`SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='secretariat.correspondence.created'`,actorID).Scan(&audits); err!=nil { t.Fatal(err) }
	if records!=0||events!=0||audits!=0 { t.Fatalf("correspondence close race left side effects: records=%d events=%d audits=%d",records,events,audits) }
}
