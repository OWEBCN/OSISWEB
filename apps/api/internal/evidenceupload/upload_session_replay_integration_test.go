package evidenceupload

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/evidencescan"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type evidenceUploadReplaySessionStub struct {
	userID string
}

type evidenceUploadCloseRaceScanner struct{}

func (evidenceUploadCloseRaceScanner) Scan(context.Context, io.Reader) (evidencescan.Verdict, error) {
	return "", errors.New("scanner must not run before finalization lease acquisition")
}

func (s evidenceUploadReplaySessionStub) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "evidence-upload-replay-session" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestConfirmUploadedReplayIsIdempotentForOwnedUploadedSession(t *testing.T) {
	db := openEvidencePeriodLockTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin upload replay fixture: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var userID, periodID, planID, revisionID, lineID, requestID, evidenceID, uploadSessionID, expiredSessionID, raceSessionID string
	if err := tx.QueryRowContext(ctx, "INSERT INTO identity.users(username,password_hash,status) VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text", "upload_replay_"+suffix).Scan(&userID); err != nil {
		t.Fatalf("create replay actor: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO organization.periods(period_code,name,starts_on,status) VALUES($1,'Upload replay integration test',CURRENT_DATE,'draft') RETURNING id::text", "upr_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create replay period: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,created_by) VALUES($1::uuid,'organization',$2,'Upload replay budget',$3::uuid) RETURNING id::text", periodID, "upload_replay_"+suffix, userID).Scan(&planID); err != nil {
		t.Fatalf("create replay budget plan: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by) VALUES($1::uuid,$2::uuid,1,'IDR',$3::uuid) RETURNING id::text", planID, periodID, userID).Scan(&revisionID); err != nil {
		t.Fatalf("create replay budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_lines(budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount) VALUES($1::uuid,$2::uuid,$3::uuid,'receipt','facility','Upload replay receipt',1000) RETURNING id::text", revisionID, planID, periodID).Scan(&lineID); err != nil {
		t.Fatalf("create replay budget line: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, userID); err != nil {
		t.Fatalf("submit replay budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, userID); err != nil {
		t.Fatalf("review replay budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, userID); err != nil {
		t.Fatalf("approve replay budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.fund_requests(period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Upload replay request','facility',500,$5::uuid) RETURNING id::text", periodID, planID, revisionID, lineID, userID).Scan(&requestID); err != nil {
		t.Fatalf("create replay fund request: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by) VALUES($1::uuid,$2::uuid,'Replay receipt',$3::uuid) RETURNING id::text", requestID, periodID, userID).Scan(&evidenceID); err != nil {
		t.Fatalf("create replay evidence item: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.fund_request_evidence_upload_sessions(evidence_id,fund_request_id,period_id,storage_object_id,original_file_name,created_by,expires_at) VALUES($1::uuid,$2::uuid,$3::uuid,gen_random_uuid(),'receipt.pdf',$4::uuid,CURRENT_TIMESTAMP+INTERVAL '10 minutes') RETURNING id::text", evidenceID, requestID, periodID, userID).Scan(&uploadSessionID); err != nil {
		t.Fatalf("create upload session: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.fund_request_evidence_upload_sessions SET state='uploaded',uploaded_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", uploadSessionID); err != nil {
		t.Fatalf("mark upload session uploaded: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.fund_request_evidence_upload_sessions(evidence_id,fund_request_id,period_id,storage_object_id,original_file_name,created_by,expires_at) VALUES($1::uuid,$2::uuid,$3::uuid,gen_random_uuid(),'race.pdf',$4::uuid,CURRENT_TIMESTAMP+INTERVAL '10 minutes') RETURNING id::text", evidenceID, requestID, periodID, userID).Scan(&raceSessionID); err != nil {
		t.Fatalf("create close-race upload session: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.fund_request_evidence_upload_sessions(evidence_id,fund_request_id,period_id,storage_object_id,original_file_name,created_by,created_at,expires_at) VALUES($1::uuid,$2::uuid,$3::uuid,gen_random_uuid(),'expired.pdf',$4::uuid,CURRENT_TIMESTAMP-INTERVAL '20 minutes',CURRENT_TIMESTAMP-INTERVAL '10 minutes') RETURNING id::text", evidenceID, requestID, periodID, userID).Scan(&expiredSessionID); err != nil {
		t.Fatalf("create expired upload session fixture: %v", err)
	}

	var roleID, permissionID string
	if err := tx.QueryRowContext(ctx, "INSERT INTO access.roles(role_code,name) VALUES($1,'Upload replay integration role') RETURNING id::text", "upr_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create upload replay role: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT id::text FROM access.permissions WHERE permission_code='finance.fund_request.create'").Scan(&permissionID); err != nil {
		t.Fatalf("resolve existing fund-request create permission: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)", roleID, permissionID); err != nil {
		t.Fatalf("grant create permission to test role: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id) VALUES($1::uuid,$2::uuid,'period',$3::uuid)", userID, roleID, periodID); err != nil {
		t.Fatalf("assign create permission in exact period: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit upload replay fixture: %v", err)
	}

	presigner, err := objectstorage.NewR2Presigner(objectstorage.R2Config{
		AccountID:       "0123456789abcdef0123456789abcdef",
		Bucket:          "oweb-private-evidence",
		AccessKeyID:     "test-access-key",
		SecretAccessKey: "test-secret-key",
	})
	if err != nil {
		t.Fatalf("create test R2 presigner: %v", err)
	}
	handler, err := NewHandler(
		db,
		evidenceUploadReplaySessionStub{userID: userID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
		presigner,
		nil,
	)
	if err != nil {
		t.Fatalf("create evidence upload handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	call := func(sessionID string) *httptest.ResponseRecorder {
		t.Helper()
		target := "/api/v1/operations/evidence-upload-sessions/" + sessionID + "/uploaded"
		request := httptest.NewRequest(http.MethodPost, target, nil)
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "evidence-upload-replay-session"})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	var auditBefore int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit.events WHERE action='finance.evidence.uploaded' AND entity_type='finance_evidence_upload_session' AND entity_id=$1::uuid", uploadSessionID).Scan(&auditBefore); err != nil {
		t.Fatalf("count upload audit before replay: %v", err)
	}
	for attempt := 1; attempt <= 2; attempt++ {
		response := call(uploadSessionID)
		if response.Code != http.StatusOK {
			t.Fatalf("upload confirmation replay %d status=%d body=%s, want 200", attempt, response.Code, response.Body.String())
		}
		if got := response.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("upload confirmation replay %d Cache-Control=%q, want no-store", attempt, got)
		}
		var payload map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode upload confirmation replay %d: %v", attempt, err)
		}
		if payload["id"] != uploadSessionID || payload["state"] != "uploaded" {
			t.Fatalf("unexpected upload confirmation replay %d payload: %v", attempt, payload)
		}
	}

	var finalState string
	if err := db.QueryRowContext(ctx, "SELECT state FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid", uploadSessionID).Scan(&finalState); err != nil {
		t.Fatalf("read upload session state after replay: %v", err)
	}
	if finalState != "uploaded" {
		t.Fatalf("upload session state after replay=%q, want uploaded", finalState)
	}
	var auditAfter int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit.events WHERE action='finance.evidence.uploaded' AND entity_type='finance_evidence_upload_session' AND entity_id=$1::uuid", uploadSessionID).Scan(&auditAfter); err != nil {
		t.Fatalf("count upload audit after replay: %v", err)
	}
	if auditAfter != auditBefore {
		t.Fatalf("replayed confirmation changed upload audit count from %d to %d", auditBefore, auditAfter)
	}

	expiredResponse := call(expiredSessionID)
	if expiredResponse.Code != http.StatusGone {
		t.Fatalf("expired upload confirmation status=%d body=%s, want 410", expiredResponse.Code, expiredResponse.Body.String())
	}
	var expiredState, failureCode string
	if err := db.QueryRowContext(ctx, "SELECT state,failure_code FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid", expiredSessionID).Scan(&expiredState, &failureCode); err != nil {
		t.Fatalf("read expired upload session: %v", err)
	}
	if expiredState != "expired" || failureCode != "upload_session_expired" {
		t.Fatalf("expired upload session state=%q failure=%q, want expired/upload_session_expired", expiredState, failureCode)
	}
	var expiredAudit, incorrectUploadedAudit int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='finance.evidence.upload.expired' AND entity_type='finance_evidence_upload_session' AND entity_id=$2::uuid AND reason_code='upload_session_expired'", userID, expiredSessionID).Scan(&expiredAudit); err != nil {
		t.Fatalf("count expired upload audit: %v", err)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='finance.evidence.uploaded' AND entity_type='finance_evidence_upload_session' AND entity_id=$2::uuid", userID, expiredSessionID).Scan(&incorrectUploadedAudit); err != nil {
		t.Fatalf("count incorrect uploaded audit: %v", err)
	}
	if expiredAudit != 1 || incorrectUploadedAudit != 0 {
		t.Fatalf("expired upload audit counts expired=%d uploaded=%d, want 1 and 0", expiredAudit, incorrectUploadedAudit)
	}

	// Confirmation performs a private-object HEAD before taking the authoritative
	// period lock. If archival wins while that preflight is in flight, the
	// confirmation must not persist the uploaded state or a success audit.
	previousDefaultClient := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: evidenceObjectRoundTripper(func(request *http.Request) (*http.Response, error) {
		response := evidenceObjectResponse(http.StatusOK, "")
		response.ContentLength = 123
		response.Header.Set("Content-Length", "123")
		return response, nil
	})}
	defer func() { http.DefaultClient = previousDefaultClient }()

	closer, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin confirm-upload close-wins transaction: %v", err)
	}
	defer func() { _ = closer.Rollback() }()
	if _, err := closer.ExecContext(ctx, "SET LOCAL application_name = 'oweb-evidence-close-race-test'"); err != nil {
		t.Fatalf("tag evidence close-race blocker connection: %v", err)
	}
	var periodStatus string
	if err := closer.QueryRowContext(ctx, "SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE", periodID).Scan(&periodStatus); err != nil {
		t.Fatalf("lock period before confirmation route: %v", err)
	}
	if periodStatus != "draft" {
		t.Fatalf("confirmation race period status=%q, want draft", periodStatus)
	}

	// Also race finalization lease acquisition against the same close. The
	// scanner is deliberately a fail-if-called stub: archival must win before
	// a new lease is persisted or any scan work begins.
	finalizationHandler, err := NewHandler(
		db,
		evidenceUploadReplaySessionStub{userID: userID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
		presigner,
		evidenceUploadCloseRaceScanner{},
	)
	if err != nil {
		t.Fatalf("create finalization close-race handler: %v", err)
	}
	finalizationMux := http.NewServeMux()
	finalizationHandler.Register(finalizationMux)

	type raceResult struct {
		name string
		response *httptest.ResponseRecorder
	}
	raceResponses := make(chan raceResult, 2)
	go func() {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/operations/evidence-upload-sessions/"+raceSessionID+"/uploaded", nil)
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "evidence-upload-replay-session"})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		raceResponses <- raceResult{name: "confirmation", response: response}
	}()
	go func() {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/operations/evidence-upload-sessions/"+uploadSessionID+"/finalize", nil)
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "evidence-upload-replay-session"})
		response := httptest.NewRecorder()
		finalizationMux.ServeHTTP(response, request)
		raceResponses <- raceResult{name: "finalization lease", response: response}
	}()

	deadline := time.Now().Add(5 * time.Second)
	waitingWriters := 0
	earlyResponses := make([]raceResult, 0, 2)
	for time.Now().Before(deadline) {
		for {
			select {
			case result := <-raceResponses:
				earlyResponses = append(earlyResponses, result)
			default:
				goto drained
			}
		}
	drained:
		if err := db.QueryRowContext(ctx, `
			WITH RECURSIVE blocking_chain(waiter_pid, blocker_pid) AS (
				SELECT waiting.pid, unnest(pg_blocking_pids(waiting.pid))
				FROM pg_stat_activity waiting
				WHERE waiting.state='active' AND waiting.wait_event_type='Lock'
				UNION
				SELECT chain.waiter_pid, unnest(pg_blocking_pids(chain.blocker_pid))
				FROM blocking_chain chain
			)
			SELECT COUNT(DISTINCT chain.waiter_pid)
			FROM blocking_chain chain
			JOIN pg_stat_activity closer_activity ON closer_activity.pid=chain.blocker_pid
			WHERE closer_activity.application_name='oweb-evidence-close-race-test'
		`).Scan(&waitingWriters); err != nil {
			t.Fatalf("inspect evidence close-race lock waits: %v", err)
		}
		if waitingWriters >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if waitingWriters < 2 {
		earlySummary := make([]string, 0, len(earlyResponses))
		for _, result := range earlyResponses {
			earlySummary = append(earlySummary, fmt.Sprintf("%s status=%d body=%s", result.name, result.response.Code, result.response.Body.String()))
		}
		var activityDetails string
		if err := db.QueryRowContext(ctx, `
			SELECT COALESCE(string_agg(
				format('pid=%s state=%s wait=%s/%s blockers=%s app=%s query=%s',
					pid,state,wait_event_type,wait_event,pg_blocking_pids(pid),application_name,left(query,180)),
				E'\\n'), 'none')
			FROM pg_stat_activity
			WHERE datname=current_database() AND pid<>pg_backend_pid() AND state<>'idle'
		`).Scan(&activityDetails); err != nil {
			t.Fatalf("inspect active evidence close-race sessions: %v", err)
		}
		t.Fatalf("only %d evidence HTTP writers waited for period row lock; early responses: %v; active sessions: %s", waitingWriters, earlySummary, activityDetails)
	}
	for _, result := range earlyResponses {
		raceResponses <- result
	}
	if err := archivePeriodFixtureTx(ctx, closer, periodID); err != nil {
		t.Fatalf("archive period while evidence routes wait: %v", err)
	}
	if err := closer.Commit(); err != nil {
		t.Fatalf("commit archival before evidence writes: %v", err)
	}
	for i := 0; i < 2; i++ {
		select {
		case result := <-raceResponses:
			if result.response.Code != http.StatusConflict {
				t.Fatalf("%s route after close won status=%d body=%s, want 409", result.name, result.response.Code, result.response.Body.String())
			}
		case <-time.After(5 * time.Second):
			t.Fatal("evidence route did not resume after archival")
		}
	}

	var raceState string
	var raceUploadedAt sql.NullTime
	if err := db.QueryRowContext(ctx, "SELECT state,uploaded_at FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid", raceSessionID).Scan(&raceState, &raceUploadedAt); err != nil {
		t.Fatalf("read close-race upload session: %v", err)
	}
	if raceState != "created" || raceUploadedAt.Valid {
		t.Fatalf("close-losing confirmation changed session: state=%q uploaded_at=%v", raceState, raceUploadedAt)
	}
	var finalSessionState string
	var finalToken sql.NullString
	var finalLeaseUntil, finalStartedAt sql.NullTime
	if err := db.QueryRowContext(ctx, "SELECT state,finalization_token::text,finalization_lease_until,finalization_started_at FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid", uploadSessionID).Scan(&finalSessionState, &finalToken, &finalLeaseUntil, &finalStartedAt); err != nil {
		t.Fatalf("read close-race finalization session: %v", err)
	}
	if finalSessionState != "uploaded" || finalToken.Valid || finalLeaseUntil.Valid || finalStartedAt.Valid {
		t.Fatalf("close-losing finalization acquired a lease: state=%q token=%v lease_until=%v started_at=%v", finalSessionState, finalToken, finalLeaseUntil, finalStartedAt)
	}
	var raceSuccessAudits, finalizationAudits int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='finance.evidence.uploaded' AND entity_type='finance_evidence_upload_session' AND entity_id=$2::uuid", userID, raceSessionID).Scan(&raceSuccessAudits); err != nil {
		t.Fatalf("count close-race confirmation audit: %v", err)
	}
	if raceSuccessAudits != 0 {
		t.Fatalf("close-losing confirmation wrote %d success audit events, want 0", raceSuccessAudits)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action LIKE 'finance.evidence.finalization.%' AND entity_type='finance_evidence_upload_session' AND entity_id=$2::uuid", userID, uploadSessionID).Scan(&finalizationAudits); err != nil {
		t.Fatalf("count close-race finalization audit: %v", err)
	}
	if finalizationAudits != 0 {
		t.Fatalf("close-losing finalization wrote %d terminal audit events, want 0", finalizationAudits)
	}
}
