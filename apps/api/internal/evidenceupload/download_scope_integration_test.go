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

func TestPrivateEvidenceDownloadRejectsCrossPeriodResourceSubstitution(t *testing.T) {
	db := openEvidencePeriodLockTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin cross-period evidence download fixture: %v", err)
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
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return id
	}
	requesterID := createUser("evidence_scope_requester")
	reviewerID := createUser("evidence_scope_reviewer")
	approverID := createUser("evidence_scope_approver")
	downloadActorID := createUser("evidence_scope_downloader")

	createCleanEvidence := func(marker string) (string,string,string,string) {
		t.Helper()
		var periodID, planID, revisionID, lineID, requestID, evidenceID, versionID, objectID string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO organization.periods(period_code,name,starts_on,status)
			VALUES($1,'Evidence download scope fixture',CURRENT_DATE,'draft')
			RETURNING id::text
		`, "eds_"+marker+"_"+suffix).Scan(&periodID); err != nil {
			t.Fatalf("create %s period: %v", marker, err)
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,created_by)
			VALUES($1::uuid,'organization',$2,'Evidence scope budget',$3::uuid)
			RETURNING id::text
		`, periodID, "evidence_scope_"+marker+"_"+suffix, requesterID).Scan(&planID); err != nil {
			t.Fatalf("create %s budget plan: %v", marker, err)
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by)
			VALUES($1::uuid,$2::uuid,1,'IDR',$3::uuid)
			RETURNING id::text
		`, planID, periodID, requesterID).Scan(&revisionID); err != nil {
			t.Fatalf("create %s budget revision: %v", marker, err)
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO finance.budget_lines(
				budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount
			) VALUES($1::uuid,$2::uuid,$3::uuid,'evidence','facility','Cross-period evidence scope test',2000)
			RETURNING id::text
		`, revisionID, planID, periodID).Scan(&lineID); err != nil {
			t.Fatalf("create %s budget line: %v", marker, err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid
		`, revisionID, requesterID); err != nil {
			t.Fatalf("submit %s budget revision: %v", marker, err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid
		`, revisionID, reviewerID); err != nil {
			t.Fatalf("review %s budget revision: %v", marker, err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid
		`, revisionID, approverID); err != nil {
			t.Fatalf("approve %s budget revision: %v", marker, err)
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO finance.fund_requests(
				period_id,budget_plan_id,budget_revision_id,budget_line_id,
				purpose,category_code,requested_amount,created_by
			) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Evidence scope request','facility',1000,$5::uuid)
			RETURNING id::text
		`, periodID, planID, revisionID, lineID, requesterID).Scan(&requestID); err != nil {
			t.Fatalf("create %s fund request: %v", marker, err)
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by)
			VALUES($1::uuid,$2::uuid,'Evidence scope receipt',$3::uuid)
			RETURNING id::text
		`, requestID, periodID, requesterID).Scan(&evidenceID); err != nil {
			t.Fatalf("create %s evidence item: %v", marker, err)
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO finance.fund_request_evidence_versions(
				evidence_id,fund_request_id,period_id,version_number,storage_object_id,
				original_file_name,media_type,byte_size,checksum_sha256,uploaded_by
			) VALUES($1::uuid,$2::uuid,$3::uuid,1,gen_random_uuid(),
				'private-receipt.pdf','application/pdf',512,repeat('c',64),$4::uuid)
			RETURNING id::text,storage_object_id::text
		`, evidenceID, requestID, periodID, requesterID).Scan(&versionID,&objectID); err != nil {
			t.Fatalf("create %s evidence version: %v", marker, err)
		}
		if err := evidencescan.RecordTerminalResult(ctx, tx, versionID, evidencescan.VerdictClean); err != nil {
			t.Fatalf("mark %s evidence clean: %v", marker, err)
		}
		return periodID,requestID,evidenceID,versionID
	}
	periodA,requestA,evidenceA,versionA:=createCleanEvidence("a")
	periodB,requestB,evidenceB,versionB:=createCleanEvidence("b")

	var roleID,permissionID string
	if err:=tx.QueryRowContext(ctx,`
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Evidence scope download role') RETURNING id::text
	`,"evidence_scope_"+suffix).Scan(&roleID);err!=nil{t.Fatalf("create download role: %v",err)}
	if err:=tx.QueryRowContext(ctx,`
		SELECT id::text FROM access.permissions WHERE permission_code='finance.fund_request.read'
	`).Scan(&permissionID);err!=nil{t.Fatalf("resolve fund request read permission: %v",err)}
	if _,err:=tx.ExecContext(ctx,`
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`,roleID,permissionID);err!=nil{t.Fatalf("grant test read permission: %v",err)}
	if _,err:=tx.ExecContext(ctx,`
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`,downloadActorID,roleID,periodA);err!=nil{t.Fatalf("assign exact-period download permission: %v",err)}
	if err:=tx.Commit();err!=nil{t.Fatalf("commit cross-period evidence fixture: %v",err)}

	presigner,err:=objectstorage.NewR2Presigner(objectstorage.R2Config{
		AccountID:"0123456789abcdef0123456789abcdef",
		Bucket:"oweb-private-evidence",
		AccessKeyID:"test-access-key",
		SecretAccessKey:"test-secret-key",
	})
	if err!=nil{t.Fatalf("create test R2 presigner: %v",err)}
	handler,err:=NewHandler(db,evidenceDownloadSessionStub{userID:downloadActorID},authz.NewService(db),
		func(next http.Handler)http.Handler{return next},presigner,nil)
	if err!=nil{t.Fatalf("create evidence download handler: %v",err)}
	mux:=http.NewServeMux();handler.Register(mux)
	call:=func(periodID,requestID,evidenceID,versionID string)*httptest.ResponseRecorder{
		t.Helper()
		path:="/api/v1/operations/periods/"+periodID+"/fund-requests/"+requestID+
			"/evidence/"+evidenceID+"/versions/"+versionID+"/download"
		request:=httptest.NewRequest(http.MethodGet,path,nil)
		request.AddCookie(&http.Cookie{Name:session.CookieName,Value:"evidence-download-integration-session"})
		response:=httptest.NewRecorder();mux.ServeHTTP(response,request);return response
	}

	valid:=call(periodA,requestA,evidenceA,versionA)
	if valid.Code!=http.StatusOK || valid.Header().Get("Cache-Control")!="no-store"{t.Fatalf("valid exact-period download status=%d cache=%q body=%s, want 200/no-store",valid.Code,valid.Header().Get("Cache-Control"),valid.Body.String())}

	crossEvidence:=call(periodA,requestA,evidenceB,versionB)
	if crossEvidence.Code!=http.StatusNotFound{
		t.Fatalf("same-period request with another-period evidence/version status=%d body=%s, want 404",crossEvidence.Code,crossEvidence.Body.String())
	}
	crossRequest:=call(periodA,requestB,evidenceB,versionB)
	if crossRequest.Code==http.StatusOK{
		t.Fatalf("cross-period request substitution unexpectedly issued a download URL: %s",crossRequest.Body.String())
	}
	unauthorizedPeriod:=call(periodB,requestB,evidenceB,versionB)
	if unauthorizedPeriod.Code!=http.StatusForbidden{
		t.Fatalf("actor authorized only for period A accessed period B, status=%d body=%s, want 403",unauthorizedPeriod.Code,unauthorizedPeriod.Body.String())
	}


	listPath := "/api/v1/operations/periods/" + periodA + "/fund-requests/" + requestA + "/evidence"
	listRequest := httptest.NewRequest(http.MethodGet, listPath, nil)
	listRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "evidence-download-integration-session"})
	listResponse := httptest.NewRecorder()
	mux.ServeHTTP(listResponse, listRequest)
	if listResponse.Code != http.StatusOK || listResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("evidence list status=%d cache=%q body=%s, want 200/no-store", listResponse.Code, listResponse.Header().Get("Cache-Control"), listResponse.Body.String())
	}
	var evidenceList struct {
		Items []struct {
			ID string `json:"id"`
			Label string `json:"label"`
			Versions []struct {
				ID string `json:"id"`
				FileName string `json:"original_file_name"`
				ScanStatus string `json:"scan_status"`
			} `json:"versions"`
		} `json:"items"`
	}
	if err := json.Unmarshal(listResponse.Body.Bytes(), &evidenceList); err != nil {
		t.Fatalf("decode evidence list: %v", err)
	}
	if len(evidenceList.Items) != 1 || evidenceList.Items[0].ID != evidenceA ||
		len(evidenceList.Items[0].Versions) != 1 || evidenceList.Items[0].Versions[0].ID != versionA ||
		evidenceList.Items[0].Versions[0].ScanStatus != "clean" {
		t.Fatalf("evidence list=%+v, want only period-A clean version", evidenceList.Items)
	}
	if strings.Contains(listResponse.Body.String(), "storage_object_id") ||
		strings.Contains(listResponse.Body.String(), "checksum_sha256") ||
		strings.Contains(listResponse.Body.String(), "download_url") {
		t.Fatalf("evidence list leaked private storage/download metadata: %s", listResponse.Body.String())
	}
	deniedListRequest := httptest.NewRequest(http.MethodGet,
		"/api/v1/operations/periods/"+periodB+"/fund-requests/"+requestB+"/evidence", nil)
	deniedListRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "evidence-download-integration-session"})
	deniedListResponse := httptest.NewRecorder()
	mux.ServeHTTP(deniedListResponse, deniedListRequest)
	if deniedListResponse.Code != http.StatusForbidden {
		t.Fatalf("unauthorized-period evidence list status=%d body=%s, want 403", deniedListResponse.Code, deniedListResponse.Body.String())
	}

	var issuedA,issuedB int
	if err:=db.QueryRowContext(ctx,`
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.evidence.download_url.issued'
		  AND entity_type='finance_evidence_version' AND entity_id=$2::uuid
	`,downloadActorID,versionA).Scan(&issuedA);err!=nil{t.Fatalf("count period-A download audit: %v",err)}
	if err:=db.QueryRowContext(ctx,`
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.evidence.download_url.issued'
		  AND entity_type='finance_evidence_version' AND entity_id=$2::uuid
	`,downloadActorID,versionB).Scan(&issuedB);err!=nil{t.Fatalf("count period-B download audit: %v",err)}
	if issuedA!=1||issuedB!=0{
		t.Fatalf("cross-period download audit counts: period-A=%d period-B=%d, want 1 and 0",issuedA,issuedB)
	}
}
