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
	"github.com/OWEBCN/OSISWEB/apps/api/internal/evidencescan"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type evidenceDownloadSessionStub struct {
	userID string
}

func (s evidenceDownloadSessionStub) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "evidence-download-integration-session" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestPrivateEvidenceDownloadRequiresFreshAuthorizationAndAudits(t *testing.T) {
	db := openEvidencePeriodLockTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin evidence download fixture: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var userID string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO identity.users(username, password_hash, status)
			VALUES ($1, 'integration-test-only-placeholder', 'active')
			RETURNING id::text
		`, prefix+"_"+suffix).Scan(&userID); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return userID
	}
	requesterID := createUser("evidence_download_requester")
	reviewerID := createUser("evidence_download_reviewer")
	approverID := createUser("evidence_download_approver")
	downloadActorID := createUser("evidence_download_actor")

	var periodID, planID, revisionID, lineID, requestID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.periods(period_code, name, starts_on, status)
		VALUES ($1, 'Evidence download integration test', CURRENT_DATE, 'draft')
		RETURNING id::text
	`, "evd_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create evidence download period: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.budget_plans(period_id, scope_type, plan_key, title, created_by)
		VALUES ($1::uuid, 'organization', $2, 'Evidence download budget', $3::uuid)
		RETURNING id::text
	`, periodID, "evidence_download_"+suffix, requesterID).Scan(&planID); err != nil {
		t.Fatalf("create budget plan: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.budget_revisions(budget_plan_id, period_id, revision_number, currency_code, created_by)
		VALUES ($1::uuid, $2::uuid, 1, 'IDR', $3::uuid)
		RETURNING id::text
	`, planID, periodID, requesterID).Scan(&revisionID); err != nil {
		t.Fatalf("create budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.budget_lines(
			budget_revision_id, budget_plan_id, period_id, line_key, category_code, description, planned_amount
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'evidence', 'facility', 'Evidence download test', 1000)
		RETURNING id::text
	`, revisionID, planID, periodID).Scan(&lineID); err != nil {
		t.Fatalf("create budget line: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET status='submitted', submitted_by=$2::uuid, submitted_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, requesterID); err != nil {
		t.Fatalf("submit budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET reviewed_by=$2::uuid, reviewed_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, reviewerID); err != nil {
		t.Fatalf("review budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET status='approved', decided_by=$2::uuid, decided_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, approverID); err != nil {
		t.Fatalf("approve budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_requests(
			period_id, budget_plan_id, budget_revision_id, budget_line_id,
			purpose, category_code, requested_amount, created_by
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid,
		        'Evidence download test request', 'facility', 500, $5::uuid)
		RETURNING id::text
	`, periodID, planID, revisionID, lineID, requesterID).Scan(&requestID); err != nil {
		t.Fatalf("create fund request: %v", err)
	}

	var evidenceID, cleanVersionID, objectID, pendingVersionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence(fund_request_id, period_id, label, created_by)
		VALUES ($1::uuid, $2::uuid, 'Clean receipt', $3::uuid)
		RETURNING id::text
	`, requestID, periodID, requesterID).Scan(&evidenceID); err != nil {
		t.Fatalf("create evidence item: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence_versions(
			evidence_id, fund_request_id, period_id, version_number, storage_object_id,
			original_file_name, media_type, byte_size, checksum_sha256, uploaded_by
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 1, gen_random_uuid(),
		        'receipt.pdf', 'application/pdf', 1234, repeat('a', 64), $4::uuid)
		RETURNING id::text, storage_object_id::text
	`, evidenceID, requestID, periodID, requesterID).Scan(&cleanVersionID, &objectID); err != nil {
		t.Fatalf("create pending evidence version: %v", err)
	}
	if err := evidencescan.RecordTerminalResult(ctx, tx, cleanVersionID, evidencescan.VerdictClean); err != nil {
		t.Fatalf("record clean evidence scan: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_evidence_versions(
			evidence_id, fund_request_id, period_id, version_number, storage_object_id,
			original_file_name, media_type, byte_size, checksum_sha256, uploaded_by
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 2, gen_random_uuid(),
		        'pending-receipt.pdf', 'application/pdf', 4321, repeat('b', 64), $4::uuid)
		RETURNING id::text
	`, evidenceID, requestID, periodID, requesterID).Scan(&pendingVersionID); err != nil {
		t.Fatalf("create pending evidence version: %v", err)
	}

	var roleID, permissionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code, name)
		VALUES ($1, 'Evidence download integration role')
		RETURNING id::text
	`, "evidence_download_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create download test role: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.fund_request.read'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve existing fund-request read permission: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id, permission_id)
		VALUES ($1::uuid, $2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant read permission to test role: %v", err)
	}
	var assignmentID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id, role_id, scope_type, period_id)
		VALUES ($1::uuid, $2::uuid, 'period', $3::uuid)
		RETURNING id::text
	`, downloadActorID, roleID, periodID).Scan(&assignmentID); err != nil {
		t.Fatalf("assign read permission in exact period: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit evidence download fixture: %v", err)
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
		evidenceDownloadSessionStub{userID: downloadActorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
		presigner,
		nil,
	)
	if err != nil {
		t.Fatalf("create evidence download handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	path := "/api/v1/operations/periods/" + periodID +
		"/fund-requests/" + requestID +
		"/evidence/" + evidenceID +
		"/versions/" + cleanVersionID + "/download"
	call := func(target string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, target, nil)
		request.AddCookie(&http.Cookie{
			Name:  session.CookieName,
			Value: "evidence-download-integration-session",
		})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	success := call(path)
	if success.Code != http.StatusOK {
		t.Fatalf("clean evidence download status=%d body=%s, want 200", success.Code, success.Body.String())
	}
	if got := success.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("successful download Cache-Control=%q, want no-store", got)
	}
	if got := success.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("successful download Referrer-Policy=%q, want no-referrer", got)
	}
	if got := success.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("successful download X-Content-Type-Options=%q, want nosniff", got)
	}
	var payload map[string]any
	if err := json.Unmarshal(success.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode download response: %v", err)
	}
	downloadURL, ok := payload["download_url"].(string)
	if !ok || downloadURL == "" {
		t.Fatalf("successful response has no private download URL: %v", payload)
	}
	if payload["method"] != http.MethodGet || payload["file_name"] != "receipt.pdf" ||
		payload["media_type"] != "application/pdf" || payload["byte_size"] != float64(1234) {
		t.Fatalf("unexpected download response metadata: %v", payload)
	}
	if _, exists := payload["storage_object_id"]; exists {
		t.Fatalf("response exposed storage object identity: %v", payload)
	}
	var issued int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='finance.evidence.download_url.issued'
		  AND entity_type='finance_evidence_version'
		  AND entity_id=$2::uuid
	`, downloadActorID, cleanVersionID).Scan(&issued); err != nil {
		t.Fatalf("read download issuance audit: %v", err)
	}
	if issued != 1 {
		t.Fatalf("download issuance audit count=%d, want 1", issued)
	}

	pending := call("/api/v1/operations/periods/" + periodID +
		"/fund-requests/" + requestID +
		"/evidence/" + evidenceID +
		"/versions/"+pendingVersionID+"/download")
	if pending.Code != http.StatusNotFound {
		t.Fatalf("unknown/non-clean version status=%d body=%s, want 404", pending.Code, pending.Body.String())
	}
	if strings.Contains(pending.Body.String(), "download_url") {
		t.Fatalf("non-clean/missing version response exposed a download capability: %s", pending.Body.String())
	}

	if _, err := db.ExecContext(ctx, `
		UPDATE access.user_role_assignments SET revoked_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, assignmentID); err != nil {
		t.Fatalf("revoke test read assignment: %v", err)
	}
	revoked := call(path)
	if revoked.Code != http.StatusForbidden {
		t.Fatalf("download after permission revocation status=%d body=%s, want 403", revoked.Code, revoked.Body.String())
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='finance.evidence.download_url.issued'
		  AND entity_type='finance_evidence_version'
		  AND entity_id=$2::uuid
	`, downloadActorID, cleanVersionID).Scan(&issued); err != nil {
		t.Fatalf("recount download issuance audit: %v", err)
	}
	if issued != 1 {
		t.Fatalf("revoked actor created another download issuance audit: count=%d, want 1", issued)
	}
	if objectID == "" {
		t.Fatal("test fixture did not persist an opaque storage object ID")
	}
}
