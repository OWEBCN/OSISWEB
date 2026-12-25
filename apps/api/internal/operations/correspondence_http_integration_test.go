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

type correspondenceHTTPIntegrationSession struct {
	userID string
}

func (s correspondenceHTTPIntegrationSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "secretariat-correspondence-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestSecretariatCorrespondenceHTTPHistoryEnforcesPeriodScopeAndAudit(t *testing.T) {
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
	ownerID := createUser("secretariat_correspondence_owner")
	otherPeriodUserID := createUser("secretariat_correspondence_other_period")
	periodID := createPeriodLockFixture(t, db, "draft")
	unrelatedPeriodID := createPeriodLockFixture(t, db, "draft")

	var roleID, readPermissionID, managePermissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Secretariat correspondence HTTP integration role')
		RETURNING id::text
	`, "corr_http_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create test role: %v", err)
	}
	for code, target := range map[string]*string{
		"secretariat.correspondence.read":   &readPermissionID,
		"secretariat.correspondence.manage": &managePermissionID,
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
		t.Fatalf("grant test-only correspondence permissions: %v", err)
	}
	for _, assignment := range []struct{ userID, periodID string }{
		{ownerID, periodID},
		{otherPeriodUserID, unrelatedPeriodID},
	} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, assignment.userID, roleID, assignment.periodID); err != nil {
			t.Fatalf("assign correspondence permissions: %v", err)
		}
	}

	var unrelatedCorrespondenceID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.correspondence_records(
			period_id,direction,reference_number,subject,counterparty_name,notes,created_by
		) VALUES($1::uuid,'incoming',$2,'Unrelated period correspondence','External sender','Private unrelated record',$3::uuid)
		RETURNING id::text
	`, unrelatedPeriodID, "OTHER-"+suffix, otherPeriodUserID).Scan(&unrelatedCorrespondenceID); err != nil {
		t.Fatalf("create unrelated-period correspondence fixture: %v", err)
	}

	newMux := func(userID string) *http.ServeMux {
		t.Helper()
		handler, err := NewHandler(
			db,
			correspondenceHTTPIntegrationSession{userID: userID},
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
				Value: "secretariat-correspondence-integration-session",
			})
		}
		response := httptest.NewRecorder()
		newMux(userID).ServeHTTP(response, request)
		return response
	}

	periodPath := "/api/v1/operations/periods/" + periodID + "/correspondence"
	body := `{"direction":"incoming","reference_number":"IN-2026-001","subject":"Incoming invitation","counterparty_name":"Partner organization","correspondence_date":"2026-12-24","received_at":"2026-12-24","notes":"Register only; no external delivery"}`
	created := call(ownerID, true, http.MethodPost, periodPath, body)
	if created.Code != http.StatusCreated {
		t.Fatalf("create correspondence status=%d body=%s, want 201", created.Code, created.Body.String())
	}
	var createdPayload struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdPayload); err != nil {
		t.Fatalf("decode correspondence creation response: %v", err)
	}
	if !validOperationsUUID(createdPayload.ID) || createdPayload.Status != "registered" {
		t.Fatalf("unexpected correspondence creation response: %+v", createdPayload)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO operations.correspondence_records(
			period_id,direction,subject,counterparty_name,notes,created_by
		)
		SELECT period_id,'incoming','Pagination correspondence ' || n::text,'Fixture sender','pagination fixture',created_by
		FROM operations.correspondence_records CROSS JOIN generate_series(1,205) AS n
		WHERE id=$1::uuid
	`, createdPayload.ID); err != nil {
		t.Fatalf("create correspondence pagination fixtures: %v", err)
	}

	duplicate := call(ownerID, true, http.MethodPost, periodPath, body)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate correspondence reference status=%d body=%s, want 409", duplicate.Code, duplicate.Body.String())
	}

	seenCorrespondence:=make(map[string]bool)
	totalCorrespondence:=0
	for offset:=0;offset<=200;offset+=100 {
		listed:=call(ownerID,true,http.MethodGet,periodPath+"?limit=100&offset="+fmt.Sprintf("%d",offset),"")
		if listed.Code!=http.StatusOK { t.Fatalf("list correspondence offset=%d status=%d body=%s",offset,listed.Code,listed.Body.String()) }
		if got:=listed.Header().Get("Cache-Control");got!="no-store" { t.Fatalf("correspondence list Cache-Control=%q",got) }
		var payload struct { Items []struct{ ID string `json:"id"`; PeriodID string `json:"period_id"` } `json:"items"`; Limit int `json:"limit"`; Offset int `json:"offset"`; HasMore bool `json:"has_more"` }
		if err:=json.Unmarshal(listed.Body.Bytes(),&payload);err!=nil { t.Fatalf("decode correspondence page: %v",err) }
		if payload.Limit!=100||payload.Offset!=offset||payload.HasMore!=(offset<200) { t.Fatalf("correspondence pagination metadata=%+v offset=%d",payload,offset) }
		for _,item:=range payload.Items { if seenCorrespondence[item.ID] { t.Fatalf("duplicate correspondence across pages: %s",item.ID) }; seenCorrespondence[item.ID]=true; totalCorrespondence++; if item.PeriodID!=periodID||item.ID==unrelatedCorrespondenceID { t.Fatalf("correspondence page leaked wrong period: %+v",item) } }
	}
	if totalCorrespondence!=206||!seenCorrespondence[createdPayload.ID] { t.Fatalf("correspondence pagination total=%d, want 206 including created record",totalCorrespondence) }
	for _,query:=range []string{"?limit=0","?limit=101","?limit=bad","?offset=-1","?offset=10001","?offset=bad"} {
		invalid:=call(ownerID,true,http.MethodGet,periodPath+query,"")
		if invalid.Code!=http.StatusBadRequest { t.Fatalf("invalid correspondence pagination %q status=%d body=%s",query,invalid.Code,invalid.Body.String()) }
	}

	historyPath := periodPath + "/" + createdPayload.ID + "/history"
	history := call(ownerID, true, http.MethodGet, historyPath, "")
	if history.Code != http.StatusOK {
		t.Fatalf("correspondence history status=%d body=%s, want 200", history.Code, history.Body.String())
	}
	if got := history.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("correspondence history Cache-Control=%q, want no-store", got)
	}
	var historyPayload struct {
		Items []struct {
			EventType string         `json:"event_type"`
			ActorID   string         `json:"actor_user_id"`
			After     map[string]any `json:"after_state"`
		} `json:"items"`
	}
	if err := json.Unmarshal(history.Body.Bytes(), &historyPayload); err != nil {
		t.Fatalf("decode correspondence history: %v", err)
	}
	if len(historyPayload.Items) != 1 || historyPayload.Items[0].EventType != "created" ||
		historyPayload.Items[0].ActorID != ownerID ||
		historyPayload.Items[0].After["period_id"] != periodID {
		t.Fatalf("correspondence history=%+v, want one created event for authenticated actor and period", historyPayload.Items)
	}

	if _,err:=db.ExecContext(ctx,`
		INSERT INTO operations.correspondence_events(correspondence_id,actor_user_id,event_type,after_state,reason)
		SELECT $1::uuid,$2::uuid,'updated',jsonb_build_object('fixture',n),'Correspondence history pagination fixture'
		FROM generate_series(1,205) AS n
	`,createdPayload.ID,ownerID);err!=nil{t.Fatalf("create correspondence event pagination fixtures: %v",err)}
	eventIDs:=make(map[string]bool)
	eventTotal:=0
	for offset:=0;offset<=200;offset+=100{
		page:=call(ownerID,true,http.MethodGet,historyPath+"?limit=100&offset="+fmt.Sprintf("%d",offset),"")
		if page.Code!=http.StatusOK{t.Fatalf("correspondence history page offset=%d status=%d body=%s",offset,page.Code,page.Body.String())}
		var payload struct{Items []struct{ID string `json:"id"`} `json:"items"`;Limit int `json:"limit"`;Offset int `json:"offset"`;HasMore bool `json:"has_more"`}
		if err:=json.Unmarshal(page.Body.Bytes(),&payload);err!=nil{t.Fatalf("decode correspondence history page: %v",err)}
		wantCount:=100;if offset==200{wantCount=6}
		if len(payload.Items)!=wantCount||payload.Limit!=100||payload.Offset!=offset||payload.HasMore!=(offset<200){t.Fatalf("correspondence history page offset=%d payload=%+v wantCount=%d",offset,payload,wantCount)}
		for _,item:=range payload.Items{if eventIDs[item.ID]{t.Fatalf("duplicate correspondence event across pages: %s",item.ID)};eventIDs[item.ID]=true;eventTotal++}
	}
	if eventTotal!=206{t.Fatalf("correspondence history total=%d, want 206",eventTotal)}
	for _,query:=range []string{"?limit=0","?limit=101","?limit=bad","?offset=-1","?offset=10001","?offset=bad"}{
		invalid:=call(ownerID,true,http.MethodGet,historyPath+query,"")
		if invalid.Code!=http.StatusBadRequest{t.Fatalf("invalid correspondence history pagination %q status=%d body=%s",query,invalid.Code,invalid.Body.String())}
	}

	denied := call(otherPeriodUserID, true, http.MethodGet, periodPath, "")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("unrelated-period correspondence list status=%d body=%s, want 403", denied.Code, denied.Body.String())
	}
	unauthenticated := call("", false, http.MethodGet, periodPath, "")
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated correspondence list status=%d body=%s, want 401", unauthenticated.Code, unauthenticated.Body.String())
	}

	crossPeriodHistory := call(ownerID, true, http.MethodGet,
		periodPath+"/"+unrelatedCorrespondenceID+"/history", "")
	if crossPeriodHistory.Code != http.StatusOK {
		t.Fatalf("cross-period correspondence history status=%d body=%s, want empty 200", crossPeriodHistory.Code, crossPeriodHistory.Body.String())
	}
	var crossPeriodPayload struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(crossPeriodHistory.Body.Bytes(), &crossPeriodPayload); err != nil {
		t.Fatalf("decode cross-period correspondence history response: %v", err)
	}
	if len(crossPeriodPayload.Items) != 0 {
		t.Fatalf("cross-period correspondence history leaked %d event(s)", len(crossPeriodPayload.Items))
	}

	var eventCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.correspondence_events
		WHERE correspondence_id=$1::uuid AND actor_user_id=$2::uuid AND event_type='created'
	`, createdPayload.ID, ownerID).Scan(&eventCount); err != nil {
		t.Fatalf("count correspondence events: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='secretariat.correspondence.created'
		  AND entity_type='correspondence' AND entity_id=$2::uuid
	`, ownerID, createdPayload.ID).Scan(&auditCount); err != nil {
		t.Fatalf("count correspondence audit: %v", err)
	}
	if eventCount != 1 || auditCount != 1 {
		t.Fatalf("correspondence event/audit counts=%d/%d, want exactly 1/1 after duplicate denial", eventCount, auditCount)
	}

	if _, err := db.ExecContext(ctx, `
		UPDATE organization.periods SET status='archived' WHERE id=$1::uuid
	`, periodID); err != nil {
		t.Fatalf("archive correspondence test period: %v", err)
	}
	afterArchive := call(ownerID, true, http.MethodPost, periodPath,
		`{"direction":"incoming","subject":"Post-close attempt","counterparty_name":"External sender"}`)
	if afterArchive.Code != http.StatusConflict {
		t.Fatalf("create correspondence after archival status=%d body=%s, want 409", afterArchive.Code, afterArchive.Body.String())
	}
	var finalRecords int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.correspondence_records WHERE period_id=$1::uuid
	`, periodID).Scan(&finalRecords); err != nil {
		t.Fatalf("count records after archived write denial: %v", err)
	}
	if finalRecords != 206 {
		t.Fatalf("correspondence records after archived write denial=%d, want 206 existing pagination fixtures with no extra archived write", finalRecords)
	}
}
