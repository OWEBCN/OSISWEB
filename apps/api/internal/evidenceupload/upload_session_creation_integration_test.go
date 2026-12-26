package evidenceupload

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
	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type uploadSessionCreationSession struct{ userID string }

func (s uploadSessionCreationSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "upload-session-creation-integration-session" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestCreateUploadSessionBindsCreatorEvidenceRequestAndPeriod(t *testing.T) {
	db := openEvidencePeriodLockTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin upload-session creation fixture: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var id string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active')
			RETURNING id::text
		`, prefix+"_"+suffix).Scan(&id); err != nil {
			t.Fatalf("create %s actor: %v", prefix, err)
		}
		return id
	}
	creatorID := createUser("upload_session_creator")
	reviewerID := createUser("upload_session_reviewer")
	approverID := createUser("upload_session_approver")

	var periodID, planID, revisionID, lineID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.periods(period_code,name,starts_on,status)
		VALUES($1,'Upload session creation binding test',CURRENT_DATE,'draft')
		RETURNING id::text
	`, "usc_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create upload-session period: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,created_by)
		VALUES($1::uuid,'organization',$2,'Upload session creation budget',$3::uuid)
		RETURNING id::text
	`, periodID, "upload_session_creation_"+suffix, creatorID).Scan(&planID); err != nil {
		t.Fatalf("create budget plan: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by)
		VALUES($1::uuid,$2::uuid,1,'IDR',$3::uuid)
		RETURNING id::text
	`, planID, periodID, creatorID).Scan(&revisionID); err != nil {
		t.Fatalf("create budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.budget_lines(
			budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount
		) VALUES($1::uuid,$2::uuid,$3::uuid,'receipt','facility','Upload session creation binding',10000)
		RETURNING id::text
	`, revisionID, planID, periodID).Scan(&lineID); err != nil {
		t.Fatalf("create budget line: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, creatorID); err != nil {
		t.Fatalf("submit budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, reviewerID); err != nil {
		t.Fatalf("review budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, approverID); err != nil {
		t.Fatalf("approve budget revision: %v", err)
	}

	var requestA, requestB string
	for _, target := range []struct {
		purpose string
		result  *string
	}{
		{"Upload session request A", &requestA},
		{"Upload session request B", &requestB},
	} {
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO finance.fund_requests(
				period_id,budget_plan_id,budget_revision_id,budget_line_id,
				purpose,category_code,requested_amount,created_by
			) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,'facility',1000,$6::uuid)
			RETURNING id::text
		`, periodID, planID, revisionID, lineID, target.purpose, creatorID).Scan(target.result); err != nil {
			t.Fatalf("create %s: %v", target.purpose, err)
		}
	}
	var evidenceA, evidenceB string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by)
		VALUES($1::uuid,$2::uuid,'Receipt A',$3::uuid)
		RETURNING id::text
	`, requestA, periodID, creatorID).Scan(&evidenceA); err != nil {
		t.Fatalf("create evidence A: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by)
		VALUES($1::uuid,$2::uuid,'Receipt B',$3::uuid)
		RETURNING id::text
	`, requestB, periodID, creatorID).Scan(&evidenceB); err != nil {
		t.Fatalf("create evidence B: %v", err)
	}

	var roleID, permissionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Upload session creation integration role')
		RETURNING id::text
	`, "usc_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create upload-session role: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.fund_request.create'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve upload permission: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test upload permission: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, creatorID, roleID, periodID); err != nil {
		t.Fatalf("assign test upload permission: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit upload-session creation fixture: %v", err)
	}

	presigner, err := objectstorage.NewR2Presigner(objectstorage.R2Config{
		AccountID:       "0123456789abcdef0123456789abcdef",
		Bucket:          "oweb-private-evidence",
		AccessKeyID:     "test-access-key",
		SecretAccessKey: "test-secret-key",
	})
	if err != nil {
		t.Fatalf("create test presigner: %v", err)
	}
	handler, err := NewHandler(
		db,
		uploadSessionCreationSession{userID: creatorID},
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

	call := func(requestID, evidenceID string) *httptest.ResponseRecorder {
		t.Helper()
		path := "/api/v1/operations/periods/" + periodID +
			"/fund-requests/" + requestID +
			"/evidence/" + evidenceID + "/upload-sessions"
		request := httptest.NewRequest(http.MethodPost, path,
			strings.NewReader(`{"file_name":"receipt.pdf"}`))
		request.AddCookie(&http.Cookie{
			Name: session.CookieName, Value: "upload-session-creation-integration-session",
		})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	created := call(requestA, evidenceA)
	if created.Code != http.StatusCreated {
		t.Fatalf("create upload session status=%d body=%s, want 201", created.Code, created.Body.String())
	}
	if got := created.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("create upload session Cache-Control=%q, want no-store", got)
	}
	var payload map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode created upload session: %v", err)
	}
	sessionID, ok := payload["id"].(string)
	if !ok || !validUUID(sessionID) {
		t.Fatalf("upload session response has invalid ID: %v", payload)
	}
	if payload["method"] != http.MethodPut ||
		payload["upload_path"] != "/api/v1/operations/evidence-upload-sessions/"+sessionID+"/content" ||
		payload["max_bytes"] != float64(objectstorage.MaxEvidenceFileBytes) {
		t.Fatalf("unexpected upload session response: %v", payload)
	}
	if _, exists := payload["storage_object_id"]; exists {
		t.Fatalf("upload session response exposed private object identity: %v", payload)
	}

	var persistedEvidence, persistedRequest, persistedPeriod, persistedCreator, objectID string
	if err := db.QueryRowContext(ctx, `
		SELECT evidence_id::text,fund_request_id::text,period_id::text,created_by::text,storage_object_id::text
		FROM finance.fund_request_evidence_upload_sessions
		WHERE id=$1::uuid
	`, sessionID).Scan(&persistedEvidence, &persistedRequest, &persistedPeriod, &persistedCreator, &objectID); err != nil {
		t.Fatalf("read persisted upload session: %v", err)
	}
	if persistedEvidence != evidenceA || persistedRequest != requestA ||
		persistedPeriod != periodID || persistedCreator != creatorID || !validUUID(objectID) {
		t.Fatalf("persisted upload binding evidence=%s request=%s period=%s creator=%s object=%s",
			persistedEvidence, persistedRequest, persistedPeriod, persistedCreator, objectID)
	}

	mismatched := call(requestA, evidenceB)
	if mismatched.Code != http.StatusConflict {
		t.Fatalf("mismatched evidence/request binding status=%d body=%s, want 409", mismatched.Code, mismatched.Body.String())
	}
	var sessionCount, createdAuditCount int
	var evidenceRows, metadataAudits int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_evidence_upload_sessions
		WHERE fund_request_id=$1::uuid AND period_id=$2::uuid
	`, requestA, periodID).Scan(&sessionCount); err != nil {
		t.Fatalf("count sessions for request A: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='finance.evidence.upload_session.created'
		  AND entity_type='finance_evidence_upload_session'
		  AND entity_id=$2::uuid
	`, creatorID, sessionID).Scan(&createdAuditCount); err != nil {
		t.Fatalf("count session creation audit: %v", err)
	}
	if sessionCount != 1 || createdAuditCount != 1 {
		t.Fatalf("mismatched binding changed records: sessions=%d successful audit=%d, want 1 each", sessionCount, createdAuditCount)
	}

	// Prove the real HTTP route loses cleanly when archival already owns the
	// authoritative period lock. No upload-session row or success audit may leak.
	db.SetMaxOpenConns(8)
	closer, err := db.BeginTx(ctx, nil)
	if err != nil { t.Fatalf("begin close-wins transaction: %v", err) }
	defer func() { _ = closer.Rollback() }()
	if _, err := closer.ExecContext(ctx, "SET LOCAL application_name = 'oweb-evidence-close-race-test'"); err != nil {
		t.Fatalf("tag evidence metadata/session close-race blocker: %v", err)
	}
	var closeStatus string
	if err := closer.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&closeStatus); err != nil {
		t.Fatalf("lock period before evidence metadata/session requests: %v", err)
	}
	if closeStatus != "draft" { t.Fatalf("period status=%q, want draft", closeStatus) }

	type evidenceRaceResult struct {
		name string
		response *httptest.ResponseRecorder
	}
	raceResponses := make(chan evidenceRaceResult, 2)
	go func() { raceResponses <- evidenceRaceResult{name: "upload-session creation", response: call(requestA, evidenceA)} }()
	go func() {
		request := httptest.NewRequest(http.MethodPost,
			"/api/v1/operations/periods/"+periodID+"/fund-requests/"+requestB+"/evidence",
			strings.NewReader(`{"label":"close-race receipt"}`))
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "upload-session-creation-integration-session"})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		raceResponses <- evidenceRaceResult{name: "evidence metadata creation", response: response}
	}()

	deadline := time.Now().Add(5 * time.Second)
	waitingWriters := 0
	earlyResponses := make([]evidenceRaceResult, 0, 2)
	for time.Now().Before(deadline) {
		for {
			select {
			case result := <-raceResponses:
				earlyResponses = append(earlyResponses, result)
			default:
				goto drainedEvidenceWriters
			}
		}
	drainedEvidenceWriters:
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
			t.Fatalf("inspect evidence metadata/session lock waits: %v", err)
		}
		if waitingWriters >= 2 { break }
		time.Sleep(10 * time.Millisecond)
	}
	if waitingWriters < 2 {
		t.Fatalf("only %d evidence metadata/session writers waited for period lock; early responses=%v", waitingWriters, earlyResponses)
	}
	for _, result := range earlyResponses { raceResponses <- result }
	if err := archivePeriodFixtureTx(ctx, closer, periodID); err != nil {
		t.Fatalf("archive period while evidence metadata/session routes wait: %v", err)
	}
	if err := closer.Commit(); err != nil { t.Fatalf("commit period archival: %v", err) }
	for n := 0; n < 2; n++ {
		select {
		case result := <-raceResponses:
			if result.response.Code != http.StatusConflict {
				t.Fatalf("%s route after close won status=%d body=%s, want 409", result.name, result.response.Code, result.response.Body.String())
			}
		case <-time.After(5 * time.Second):
			t.Fatal("evidence metadata/session route did not resume after archival")
		}
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_evidence_upload_sessions
		WHERE fund_request_id=$1::uuid AND period_id=$2::uuid
	`, requestA, periodID).Scan(&sessionCount); err != nil {
		t.Fatalf("count upload sessions after close-wins race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.evidence.upload_session.created'
		  AND entity_type='finance_evidence_upload_session'
		  AND entity_id IN (
			SELECT id FROM finance.fund_request_evidence_upload_sessions
			WHERE fund_request_id=$2::uuid AND period_id=$3::uuid
		  )
	`, creatorID, requestA, periodID).Scan(&createdAuditCount); err != nil {
		t.Fatalf("count upload-session audits after close-wins race: %v", err)
	}
	if sessionCount != 1 || createdAuditCount != 1 {
		t.Fatalf("close-losing route wrote side effects: sessions=%d audits=%d, want 1 and 1 (pre-existing only)", sessionCount, createdAuditCount)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM finance.fund_request_evidence WHERE fund_request_id=$1::uuid AND period_id=$2::uuid
	`, requestB, periodID).Scan(&evidenceRows); err != nil {
		t.Fatalf("count evidence metadata after close-wins race: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid
		  AND action='finance.evidence.created' AND entity_type='finance_evidence'
	`, creatorID).Scan(&metadataAudits); err != nil {
		t.Fatalf("count metadata creation audits after close-wins race: %v", err)
	}
	if evidenceRows != 1 || metadataAudits != 0 {
		t.Fatalf("close-losing evidence metadata route wrote side effects: rows=%d audits=%d, want 1 pre-existing row and 0 audits", evidenceRows, metadataAudits)
	}


	// The evidence metadata route must also reject a period already archived,
	// without creating a metadata row or an audit event.
	metadataRequest := httptest.NewRequest(http.MethodPost,
		"/api/v1/operations/periods/"+periodID+"/fund-requests/"+requestB+"/evidence",
		strings.NewReader(`{"label":"late receipt after close"}`))
	metadataRequest.AddCookie(&http.Cookie{Name:session.CookieName,Value:"upload-session-creation-integration-session"})
	metadataResponse:=httptest.NewRecorder()
	mux.ServeHTTP(metadataResponse,metadataRequest)
	if metadataResponse.Code!=http.StatusConflict {
		t.Fatalf("create evidence after period close status=%d body=%s, want 409",metadataResponse.Code,metadataResponse.Body.String())
	}
	if err:=db.QueryRowContext(ctx,`
		SELECT COUNT(*) FROM finance.fund_request_evidence WHERE fund_request_id=$1::uuid AND period_id=$2::uuid
	`,requestB,periodID).Scan(&evidenceRows);err!=nil{t.Fatalf("count evidence after close: %v",err)}
	if err:=db.QueryRowContext(ctx,`
		SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid
		 AND action='finance.evidence.created' AND entity_type='finance_evidence'
	`,creatorID).Scan(&metadataAudits);err!=nil{t.Fatalf("count evidence metadata audit after close: %v",err)}
	if evidenceRows!=1||metadataAudits!=0 {
		t.Fatalf("closed-period evidence route side effects: rows=%d audits=%d, want 1 pre-existing row and 0 audits",evidenceRows,metadataAudits)
	}
}
