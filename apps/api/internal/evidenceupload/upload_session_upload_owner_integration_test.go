package evidenceupload

import (
	"context"
	"database/sql"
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

func TestUploadContentIsCreatorBoundEvenForSamePeriodWriter(t *testing.T) {
	db := openEvidencePeriodLockTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin upload-content creator fixture: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var userID string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active')
			RETURNING id::text
		`, prefix+"_"+suffix).Scan(&userID); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return userID
	}
	creatorID := createUser("upload_content_creator")
	otherWriterID := createUser("upload_content_same_period_other")

	var periodID, planID, revisionID, lineID, requestID, evidenceID, uploadSessionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.periods(period_code,name,starts_on,status)
		VALUES($1,'Upload content creator binding test',CURRENT_DATE,'draft')
		RETURNING id::text
	`, "ucc_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create upload-content period: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,created_by)
		VALUES($1::uuid,'organization',$2,'Upload content creator budget',$3::uuid)
		RETURNING id::text
	`, periodID, "upload_content_creator_"+suffix, creatorID).Scan(&planID); err != nil {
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
		) VALUES($1::uuid,$2::uuid,$3::uuid,'receipt','facility','Upload content creator binding',1000)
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
	`, revisionID, creatorID); err != nil {
		t.Fatalf("review budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, creatorID); err != nil {
		t.Fatalf("approve budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_requests(
			period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Upload content creator binding','facility',500,$5::uuid)
		RETURNING id::text
	`, periodID, planID, revisionID, lineID, creatorID).Scan(&requestID); err != nil {
		t.Fatalf("create fund request: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by)
		VALUES($1::uuid,$2::uuid,'Creator-bound receipt',$3::uuid)
		RETURNING id::text
	`, requestID, periodID, creatorID).Scan(&evidenceID); err != nil {
		t.Fatalf("create evidence item: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence_upload_sessions(
			evidence_id,fund_request_id,period_id,storage_object_id,original_file_name,created_by,expires_at
		) VALUES($1::uuid,$2::uuid,$3::uuid,gen_random_uuid(),'private-receipt.pdf',$4::uuid,CURRENT_TIMESTAMP+INTERVAL '10 minutes')
		RETURNING id::text
	`, evidenceID, requestID, periodID, creatorID).Scan(&uploadSessionID); err != nil {
		t.Fatalf("create upload session: %v", err)
	}

	var roleID, permissionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Upload content creator-bound test role')
		RETURNING id::text
	`, "ucc_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create test role: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.fund_request.create'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve fund-request create permission: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only upload permission: %v", err)
	}
	for _, actorID := range []string{creatorID, otherWriterID} {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, actorID, roleID, periodID); err != nil {
			t.Fatalf("assign same-period upload permission: %v", err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit upload-content creator fixture: %v", err)
	}

	presigner, err := objectstorage.NewR2Presigner(objectstorage.R2Config{
		AccountID: "0123456789abcdef0123456789abcdef",
		Bucket: "oweb-private-evidence",
		AccessKeyID: "test-access-key",
		SecretAccessKey: "test-secret-key",
	})
	if err != nil {
		t.Fatalf("create test presigner: %v", err)
	}
	handler, err := NewHandler(
		db,
		uploadSessionOwnershipStub{userID: otherWriterID},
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

	requestCtx, requestCancel := context.WithTimeout(context.Background(), time.Second)
	defer requestCancel()
	request := httptest.NewRequest(
		http.MethodPut,
		"/api/v1/operations/evidence-upload-sessions/"+uploadSessionID+"/content",
		strings.NewReader("must-not-reach-storage"),
	).WithContext(requestCtx)
	request.AddCookie(&http.Cookie{
		Name: session.CookieName, Value: "upload-session-ownership-test-session",
	})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("same-period non-creator upload status=%d body=%s, want 404", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("non-creator upload Cache-Control=%q, want no-store", got)
	}

	var state string
	var uploadedAt sql.NullTime
	if err := db.QueryRowContext(ctx, `
		SELECT state,uploaded_at
		FROM finance.fund_request_evidence_upload_sessions
		WHERE id=$1::uuid
	`, uploadSessionID).Scan(&state, &uploadedAt); err != nil {
		t.Fatalf("read upload session after denied upload: %v", err)
	}
	if state != "created" || uploadedAt.Valid {
		t.Fatalf("non-creator upload changed session: state=%q uploaded_at=%v", state, uploadedAt)
	}

	var successAuditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='finance.evidence.upload.completed'
		  AND entity_type='finance_evidence_upload_session'
		  AND entity_id=$2::uuid
	`, otherWriterID, uploadSessionID).Scan(&successAuditCount); err != nil {
		t.Fatalf("count non-creator upload success audit: %v", err)
	}
	if successAuditCount != 0 {
		t.Fatalf("non-creator upload wrote %d success audit events, want 0", successAuditCount)
	}


	// A valid creator upload must also stop before the external PUT when
	// archival wins the authoritative period lock.
	creatorHandler, err := NewHandler(
		db,
		uploadSessionOwnershipStub{userID: creatorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
		presigner,
		nil,
	)
	if err != nil { t.Fatalf("create creator upload handler: %v", err) }
	creatorMux := http.NewServeMux()
	creatorHandler.Register(creatorMux)

	previousDefaultClient := http.DefaultClient
	storageCalls := make(chan struct{}, 1)
	http.DefaultClient = &http.Client{Transport: evidenceObjectRoundTripper(func(request *http.Request) (*http.Response, error) {
		storageCalls <- struct{}{}
		return evidenceObjectResponse(http.StatusOK, ""), nil
	})}
	defer func() { http.DefaultClient = previousDefaultClient }()

	closer, err := db.BeginTx(ctx, nil)
	if err != nil { t.Fatalf("begin upload-content close-wins transaction: %v", err) }
	defer func() { _ = closer.Rollback() }()
	var periodStatus string
	if err := closer.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&periodStatus); err != nil {
		t.Fatalf("lock period before upload-content request: %v", err)
	}
	if periodStatus != "draft" { t.Fatalf("upload-content period status=%q, want draft", periodStatus) }

	responseCh := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		request := httptest.NewRequest(http.MethodPut,
			"/api/v1/operations/evidence-upload-sessions/"+uploadSessionID+"/content",
			strings.NewReader("must-not-reach-storage"))
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "upload-session-ownership-test-session"})
		response := httptest.NewRecorder()
		creatorMux.ServeHTTP(response, request)
		responseCh <- response
	}()

	deadline := time.Now().Add(5 * time.Second)
	writerWaiting := false
	for time.Now().Before(deadline) {
		var waiting bool
		if err := db.QueryRowContext(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM pg_stat_activity
				WHERE state='active' AND wait_event_type='Lock'
				  AND query ILIKE '%SELECT status FROM organization.periods%'
			)
		`).Scan(&waiting); err != nil {
			t.Fatalf("inspect upload-content route lock wait: %v", err)
		}
		if waiting { writerWaiting = true; break }
		time.Sleep(10 * time.Millisecond)
	}
	if !writerWaiting { t.Fatal("upload-content HTTP route did not wait for period row lock") }
	if err := archivePeriodFixtureTx(ctx, closer, periodID); err != nil {
		t.Fatalf("archive period while upload-content route waits: %v", err)
	}
	if err := closer.Commit(); err != nil { t.Fatalf("commit archival before external upload: %v", err) }
	select {
	case response := <-responseCh:
		if response.Code != http.StatusConflict {
			t.Fatalf("upload-content route after close won status=%d body=%s, want 409", response.Code, response.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("upload-content route did not resume after archival")
	}
	select {
	case <-storageCalls:
		t.Fatal("upload-content route performed external object PUT after archival won")
	default:
	}
	if err := db.QueryRowContext(ctx, `
		SELECT state,uploaded_at FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid
	`, uploadSessionID).Scan(&state, &uploadedAt); err != nil {
		t.Fatalf("read upload session after close-wins upload-content race: %v", err)
	}
	if state != "created" || uploadedAt.Valid {
		t.Fatalf("close-losing upload-content route changed session: state=%q uploaded_at=%v", state, uploadedAt)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.evidence.upload.completed'
		  AND entity_type='finance_evidence_upload_session' AND entity_id=$2::uuid
	`, creatorID, uploadSessionID).Scan(&successAuditCount); err != nil {
		t.Fatalf("count upload-content success audit after closure: %v", err)
	}
	if successAuditCount != 0 { t.Fatalf("close-losing upload-content route wrote %d success audit events, want 0", successAuditCount) }
}
