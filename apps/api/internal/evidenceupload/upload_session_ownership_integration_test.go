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
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type uploadSessionOwnershipStub struct {
	userID string
}

func (s uploadSessionOwnershipStub) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "upload-session-ownership-test-session" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestUploadSessionStatusReadIsCreatorBoundAndPeriodScoped(t *testing.T) {
	db := openEvidencePeriodLockTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin upload-session ownership fixture: %v", err)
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
	creatorID := createUser("upload_session_creator")
	samePeriodOtherID := createUser("upload_session_same_period_other")
	otherPeriodActorID := createUser("upload_session_other_period")

	var periodID, otherPeriodID, planID, revisionID, lineID, requestID, evidenceID, uploadSessionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.periods(period_code,name,starts_on,status)
		VALUES($1,'Upload session ownership test',CURRENT_DATE,'draft')
		RETURNING id::text
	`, "uso_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create upload-session period: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.periods(period_code,name,starts_on,status)
		VALUES($1,'Upload session unrelated period test',CURRENT_DATE,'draft')
		RETURNING id::text
	`, "usx_"+suffix).Scan(&otherPeriodID); err != nil {
		t.Fatalf("create unrelated period: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,created_by)
		VALUES($1::uuid,'organization',$2,'Upload session ownership budget',$3::uuid)
		RETURNING id::text
	`, periodID, "upload_session_owner_"+suffix, creatorID).Scan(&planID); err != nil {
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
		) VALUES($1::uuid,$2::uuid,$3::uuid,'receipt','facility','Upload session ownership test',1000)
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
		) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Upload session ownership test','facility',500,$5::uuid)
		RETURNING id::text
	`, periodID, planID, revisionID, lineID, creatorID).Scan(&requestID); err != nil {
		t.Fatalf("create fund request: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by)
		VALUES($1::uuid,$2::uuid,'Ownership test evidence',$3::uuid)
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
		VALUES($1,'Upload session ownership test role')
		RETURNING id::text
	`, "uso_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create read role: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.fund_request.read'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve read permission: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test read permission: %v", err)
	}
	for _, assignment := range []struct{ userID, periodID string }{
		{creatorID, periodID},
		{samePeriodOtherID, periodID},
		{otherPeriodActorID, otherPeriodID},
	} {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, assignment.userID, roleID, assignment.periodID); err != nil {
			t.Fatalf("assign read permission for period: %v", err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit upload-session ownership fixture: %v", err)
	}

	callAs := func(userID string) *httptest.ResponseRecorder {
		t.Helper()
		handler, err := NewHandler(
			db,
			uploadSessionOwnershipStub{userID: userID},
			authz.NewService(db),
			func(next http.Handler) http.Handler { return next },
			nil,
			nil,
		)
		if err != nil {
			t.Fatalf("create upload-session handler: %v", err)
		}
		mux := http.NewServeMux()
		handler.Register(mux)
		request := httptest.NewRequest(http.MethodGet, "/api/v1/operations/evidence-upload-sessions/"+uploadSessionID, nil)
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "upload-session-ownership-test-session"})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	creatorResponse := callAs(creatorID)
	if creatorResponse.Code != http.StatusOK {
		t.Fatalf("creator session read status=%d body=%s, want 200", creatorResponse.Code, creatorResponse.Body.String())
	}
	if got := creatorResponse.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("creator session status Cache-Control=%q, want no-store", got)
	}
	var payload map[string]any
	if err := json.Unmarshal(creatorResponse.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode creator session response: %v", err)
	}
	if payload["id"] != uploadSessionID || payload["state"] != "created" {
		t.Fatalf("unexpected creator session response: %v", payload)
	}
	if _, exists := payload["storage_object_id"]; exists {
		t.Fatalf("session status exposed private storage object identity: %v", payload)
	}

	samePeriodResponse := callAs(samePeriodOtherID)
	if samePeriodResponse.Code != http.StatusNotFound {
		t.Fatalf("same-period non-creator read status=%d body=%s, want 404", samePeriodResponse.Code, samePeriodResponse.Body.String())
	}
	if strings.Contains(samePeriodResponse.Body.String(), uploadSessionID) {
		t.Fatalf("same-period non-creator response disclosed session identity: %s", samePeriodResponse.Body.String())
	}

	otherPeriodResponse := callAs(otherPeriodActorID)
	if otherPeriodResponse.Code != http.StatusForbidden {
		t.Fatalf("unrelated-period actor read status=%d body=%s, want 403", otherPeriodResponse.Code, otherPeriodResponse.Body.String())
	}
	if strings.Contains(otherPeriodResponse.Body.String(), uploadSessionID) {
		t.Fatalf("unrelated-period response disclosed session identity: %s", otherPeriodResponse.Body.String())
	}
}
