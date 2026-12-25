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

type documentHTTPIntegrationSession struct {
	userID string
}

func (s documentHTTPIntegrationSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "secretariat-document-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestSecretariatDocumentHTTPFlowEnforcesPeriodScopeAndAudit(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	createUser := func(prefix string) string {
		t.Helper()
		var userID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active')
			RETURNING id::text
		`, prefix+"_"+suffix).Scan(&userID); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return userID
	}
	ownerID := createUser("secretariat_document_owner")
	otherPeriodUserID := createUser("secretariat_document_other_period")

	periodID := createPeriodLockFixture(t, db, "draft")
	unrelatedPeriodID := createPeriodLockFixture(t, db, "draft")

	var roleID, readPermissionID, managePermissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Secretariat document HTTP integration role')
		RETURNING id::text
	`, "doc_http_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create test role: %v", err)
	}
	for code, target := range map[string]*string{
		"secretariat.documents.read":   &readPermissionID,
		"secretariat.documents.manage": &managePermissionID,
	} {
		if err := db.QueryRowContext(ctx, `
			SELECT id::text FROM access.permissions WHERE permission_code=$1
		`, code).Scan(target); err != nil {
			t.Fatalf("resolve %s permission: %v", code, err)
		}
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid),($1::uuid,$3::uuid)
	`, roleID, readPermissionID, managePermissionID); err != nil {
		t.Fatalf("grant test-only document permissions: %v", err)
	}
	for _, assignment := range []struct{ userID, periodID string }{
		{ownerID, periodID},
		{otherPeriodUserID, unrelatedPeriodID},
	} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, assignment.userID, roleID, assignment.periodID); err != nil {
			t.Fatalf("assign document permissions: %v", err)
		}
	}

	var unrelatedDocumentID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.document_records(period_id,title,category,description,created_by)
		VALUES($1::uuid,'Unrelated period document','memo','Must not be reachable from another period',$2::uuid)
		RETURNING id::text
	`, unrelatedPeriodID, otherPeriodUserID).Scan(&unrelatedDocumentID); err != nil {
		t.Fatalf("create unrelated-period document fixture: %v", err)
	}

	newMux := func(userID string) *http.ServeMux {
		t.Helper()
		handler, err := NewHandler(
			db,
			documentHTTPIntegrationSession{userID: userID},
			authz.NewService(db),
			func(next http.Handler) http.Handler { return next },
		)
		if err != nil {
			t.Fatalf("create operations handler: %v", err)
		}
		mux := http.NewServeMux()
		handler.Register(mux)
		return mux
	}
	call := func(userID string, authenticated bool, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		if authenticated {
			request.AddCookie(&http.Cookie{
				Name:  session.CookieName,
				Value: "secretariat-document-integration-session",
			})
		}
		response := httptest.NewRecorder()
		newMux(userID).ServeHTTP(response, request)
		return response
	}

	periodPath := "/api/v1/operations/periods/" + periodID
	created := call(ownerID, true, http.MethodPost, periodPath+"/documents",
		`{"title":"Meeting minutes","category":"minutes","description":"Approved meeting record metadata"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create document status=%d body=%s, want 201", created.Code, created.Body.String())
	}
	var createdPayload map[string]string
	if err := json.Unmarshal(created.Body.Bytes(), &createdPayload); err != nil {
		t.Fatalf("decode document creation response: %v", err)
	}
	documentID := createdPayload["id"]
	if !validOperationsUUID(documentID) {
		t.Fatalf("document creation returned invalid ID: %v", createdPayload)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO operations.document_records(period_id,title,category,description,created_by)
		SELECT period_id,'Pagination document ' || n::text,'memo','pagination fixture',created_by
		FROM operations.document_records CROSS JOIN generate_series(1,205) AS n
		WHERE id=$1::uuid
	`, documentID); err != nil {
		t.Fatalf("create document pagination fixtures: %v", err)
	}

	versionBody := `{"file_name":"minutes.pdf","media_type":"application/pdf","byte_size":2048,"checksum_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","metadata_note":"First metadata version"}`
	versionResponse := call(ownerID, true, http.MethodPost, periodPath+"/documents/"+documentID+"/versions", versionBody)
	if versionResponse.Code != http.StatusCreated {
		t.Fatalf("create document version status=%d body=%s, want 201", versionResponse.Code, versionResponse.Body.String())
	}
	var versionPayload struct {
		ID            string `json:"id"`
		VersionNumber int    `json:"version_number"`
	}
	if err := json.Unmarshal(versionResponse.Body.Bytes(), &versionPayload); err != nil {
		t.Fatalf("decode document version response: %v", err)
	}
	if !validOperationsUUID(versionPayload.ID) || versionPayload.VersionNumber != 1 {
		t.Fatalf("unexpected first document version response: %+v", versionPayload)
	}

	if _,err:=db.ExecContext(ctx,`
		INSERT INTO operations.document_versions(document_id,version_number,file_name,media_type,byte_size,checksum_sha256,metadata_note,recorded_by)
		SELECT $1::uuid,n,'metadata-'||n::text||'.pdf','application/pdf',2048,repeat('b',64),'Version pagination fixture',$2::uuid
		FROM generate_series(2,205) AS n
	`,documentID,ownerID);err!=nil{t.Fatalf("create document version pagination fixtures: %v",err)}

	seenDocuments:=make(map[string]bool)
	totalDocuments:=0
	for offset:=0;offset<=200;offset+=100 {
		listed:=call(ownerID,true,http.MethodGet,periodPath+"/documents?limit=100&offset="+fmt.Sprintf("%d",offset),"")
		if listed.Code!=http.StatusOK { t.Fatalf("list documents offset=%d status=%d body=%s",offset,listed.Code,listed.Body.String()) }
		if got:=listed.Header().Get("Cache-Control"); got!="no-store" { t.Fatalf("document list Cache-Control=%q",got) }
		var payload struct { Items []struct{ ID string `json:"id"` } `json:"items"`; Limit int `json:"limit"`; Offset int `json:"offset"`; HasMore bool `json:"has_more"` }
		if err:=json.Unmarshal(listed.Body.Bytes(),&payload);err!=nil { t.Fatalf("decode document page: %v",err) }
		if payload.Limit!=100||payload.Offset!=offset||payload.HasMore!=(offset<200) { t.Fatalf("document pagination metadata=%+v offset=%d",payload,offset) }
		for _,item:=range payload.Items { if seenDocuments[item.ID] { t.Fatalf("duplicate document across pages: %s",item.ID) }; seenDocuments[item.ID]=true; totalDocuments++; if item.ID==unrelatedDocumentID { t.Fatal("document list leaked unrelated period") } }
	}
	if totalDocuments!=206||!seenDocuments[documentID] { t.Fatalf("document pagination total=%d, want 206 including created document",totalDocuments) }
	for _,query:=range []string{"?limit=0","?limit=101","?limit=bad","?offset=-1","?offset=10001","?offset=bad"} {
		invalid:=call(ownerID,true,http.MethodGet,periodPath+"/documents"+query,"")
		if invalid.Code!=http.StatusBadRequest { t.Fatalf("invalid document pagination %q status=%d body=%s",query,invalid.Code,invalid.Body.String()) }
	}

	versions := call(ownerID, true, http.MethodGet, periodPath+"/documents/"+documentID+"/versions", "")
	if versions.Code != http.StatusOK {
		t.Fatalf("list document versions status=%d body=%s, want 200", versions.Code, versions.Body.String())
	}
	if got := versions.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("document version list Cache-Control=%q, want no-store", got)
	}
	seenVersions:=make(map[string]bool)
	versionTotal:=0
	for offset:=0;offset<=200;offset+=100{
		page:=call(ownerID,true,http.MethodGet,periodPath+"/documents/"+documentID+"/versions?limit=100&offset="+fmt.Sprintf("%d",offset),"")
		if page.Code!=http.StatusOK{t.Fatalf("document versions offset=%d status=%d body=%s",offset,page.Code,page.Body.String())}
		if got:=page.Header().Get("Cache-Control");got!="no-store"{t.Fatalf("document version page Cache-Control=%q",got)}
		var payload struct{Items []struct{ID string `json:"id"`;Version int `json:"version_number"`;RecordedBy string `json:"recorded_by"`} `json:"items"`;Limit int `json:"limit"`;Offset int `json:"offset"`;HasMore bool `json:"has_more"`}
		if err:=json.Unmarshal(page.Body.Bytes(),&payload);err!=nil{t.Fatalf("decode document version page: %v",err)}
		wantCount:=100;if offset==200{wantCount=5}
		if len(payload.Items)!=wantCount||payload.Limit!=100||payload.Offset!=offset||payload.HasMore!=(offset<200){t.Fatalf("document version page offset=%d payload=%+v wantCount=%d",offset,payload,wantCount)}
		for _,item:=range payload.Items{if seenVersions[item.ID]{t.Fatalf("duplicate document version across pages: %s",item.ID)};seenVersions[item.ID]=true;versionTotal++;if item.ID==versionPayload.ID&&(item.Version!=1||item.RecordedBy!=ownerID){t.Fatalf("original document version=%+v",item)}}
	}
	if versionTotal!=205||!seenVersions[versionPayload.ID]{t.Fatalf("document version pagination total=%d, want 205 including original version",versionTotal)}
	for _,query:=range []string{"?limit=0","?limit=101","?limit=bad","?offset=-1","?offset=10001","?offset=bad"}{
		invalid:=call(ownerID,true,http.MethodGet,periodPath+"/documents/"+documentID+"/versions"+query,"")
		if invalid.Code!=http.StatusBadRequest{t.Fatalf("invalid document version pagination %q status=%d body=%s",query,invalid.Code,invalid.Body.String())}
	}

	denied := call(otherPeriodUserID, true, http.MethodGet, periodPath+"/documents", "")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("unrelated-period document list status=%d body=%s, want 403", denied.Code, denied.Body.String())
	}
	unauthenticated := call("", false, http.MethodGet, periodPath+"/documents", "")
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated document list status=%d body=%s, want 401", unauthenticated.Code, unauthenticated.Body.String())
	}

	crossPeriodVersion := call(ownerID, true, http.MethodPost,
		periodPath+"/documents/"+unrelatedDocumentID+"/versions", versionBody)
	if crossPeriodVersion.Code != http.StatusNotFound {
		t.Fatalf("cross-period document substitution status=%d body=%s, want 404", crossPeriodVersion.Code, crossPeriodVersion.Body.String())
	}
	var unrelatedVersions int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.document_versions WHERE document_id=$1::uuid
	`, unrelatedDocumentID).Scan(&unrelatedVersions); err != nil {
		t.Fatalf("count unrelated document versions: %v", err)
	}
	if unrelatedVersions != 0 {
		t.Fatalf("cross-period document substitution created %d version(s), want 0", unrelatedVersions)
	}

	var createdAudit, versionAudit int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='secretariat.document.created'
		  AND entity_type='document' AND entity_id=$2::uuid
	`, ownerID, documentID).Scan(&createdAudit); err != nil {
		t.Fatalf("count document creation audit: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='secretariat.document_version.recorded'
		  AND entity_type='document_version' AND entity_id=$2::uuid
	`, ownerID, versionPayload.ID).Scan(&versionAudit); err != nil {
		t.Fatalf("count document version audit: %v", err)
	}
	if createdAudit != 1 || versionAudit != 1 {
		t.Fatalf("document audit counts create=%d version=%d, want 1 each", createdAudit, versionAudit)
	}

	if _, err := db.ExecContext(ctx, `
		UPDATE organization.periods SET status='archived' WHERE id=$1::uuid
	`, periodID); err != nil {
		t.Fatalf("archive document test period: %v", err)
	}
	afterArchive := call(ownerID, true, http.MethodPost, periodPath+"/documents/"+documentID+"/versions", versionBody)
	if afterArchive.Code != http.StatusConflict {
		t.Fatalf("create document version after archival status=%d body=%s, want 409", afterArchive.Code, afterArchive.Body.String())
	}
	var finalVersions int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.document_versions WHERE document_id=$1::uuid
	`, documentID).Scan(&finalVersions); err != nil {
		t.Fatalf("count versions after archived write denial: %v", err)
	}
	if finalVersions != 205 {
		t.Fatalf("document versions after archived write denial=%d, want 205 existing pagination fixtures and no extra archived write", finalVersions)
	}
}
