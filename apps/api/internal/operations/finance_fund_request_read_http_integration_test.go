package operations

import (
	"context"
	"database/sql"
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

type fundRequestReadIntegrationSession struct {
	userID string
}

func (s fundRequestReadIntegrationSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "finance-fund-request-read-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func createFundRequestReadFixture(t *testing.T, db *sql.DB, periodID, actorID, suffix, marker, currency string, requestedAmount int64) string {
	t.Helper()
	ctx := context.Background()
	var planID, revisionID, lineID, requestID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,created_by)
		VALUES($1::uuid,'organization',$2,$3,$4::uuid)
		RETURNING id::text
	`, periodID, "fund_request_read_"+marker+"_"+suffix, "Fund request read "+marker, actorID).Scan(&planID); err != nil {
		t.Fatalf("create %s budget plan: %v", marker, err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by)
		VALUES($1::uuid,$2::uuid,1,$3,$4::uuid)
		RETURNING id::text
	`, planID, periodID, currency, actorID).Scan(&revisionID); err != nil {
		t.Fatalf("create %s budget revision: %v", marker, err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_lines(
			budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount
		) VALUES($1::uuid,$2::uuid,$3::uuid,'read-fixture','facility','Fund request read fixture',
			GREATEST(9007199254740994::bigint,$4::bigint))
		RETURNING id::text
	`, revisionID, planID, periodID, requestedAmount).Scan(&lineID); err != nil {
		t.Fatalf("create %s budget line: %v", marker, err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, actorID); err != nil {
		t.Fatalf("submit %s budget revision: %v", marker, err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, actorID); err != nil {
		t.Fatalf("review %s budget revision: %v", marker, err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, actorID); err != nil {
		t.Fatalf("approve %s budget revision: %v", marker, err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.fund_requests(
			period_id,budget_plan_id,budget_revision_id,budget_line_id,
			purpose,category_code,requested_amount,created_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,'facility',$6,$7::uuid)
		RETURNING id::text
	`, periodID, planID, revisionID, lineID, "Fund request "+marker, requestedAmount, actorID).Scan(&requestID); err != nil {
		t.Fatalf("create %s fund request: %v", marker, err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO finance.fund_request_events(
			fund_request_id,period_id,actor_user_id,event_type,after_state,reason
		) VALUES($1::uuid,$2::uuid,$3::uuid,'created',$4::jsonb,'read fixture')
	`, requestID, periodID, actorID, `{"status":"draft","purpose":"Fund request `+marker+`"}`); err != nil {
		t.Fatalf("create %s fund request history event: %v", marker, err)
	}
	return requestID
}

func TestFundRequestListAndHistoryReadsStayWithinAuthorizedPeriod(t *testing.T) {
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
	ownerID := createUser("fund_request_read_owner")
	otherPeriodUserID := createUser("fund_request_read_other_period")
	periodID := createPeriodLockFixture(t, db, "draft")
	unrelatedPeriodID := createPeriodLockFixture(t, db, "draft")
	periodRequestID := createFundRequestReadFixture(t, db, periodID, ownerID, suffix, "period-a", "IDR", 9007199254740993)

	if _,err:=db.ExecContext(ctx,`
		INSERT INTO finance.fund_request_events(fund_request_id,period_id,actor_user_id,event_type,after_state,reason)
		SELECT $1::uuid,$2::uuid,$3::uuid,'updated',jsonb_build_object('index',n),'history pagination fixture'
		FROM generate_series(1,205) AS n
	`,periodRequestID,periodID,ownerID);err!=nil{t.Fatalf("create fund-request history pagination fixtures: %v",err)}
	unrelatedRequestID := createFundRequestReadFixture(t, db, unrelatedPeriodID, otherPeriodUserID, suffix, "period-b", "IDR", 9007199254740993)
	// Add enough same-period requests to exercise three bounded pages without
	// multiplying the expensive budget-plan/revision fixture setup.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO finance.fund_requests(
			period_id,budget_plan_id,budget_revision_id,budget_line_id,
			purpose,category_code,requested_amount,created_by
		)
		SELECT period_id,budget_plan_id,budget_revision_id,budget_line_id,
		       'Fund request pagination ' || n::text,'facility',1,created_by
		FROM finance.fund_requests
		CROSS JOIN generate_series(1,205) AS n
		WHERE id=$1::uuid
	`, periodRequestID); err != nil {
		t.Fatalf("create fund-request pagination fixtures: %v", err)
	}

	var roleID, readPermissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Finance fund request read integration role')
		RETURNING id::text
	`, "fr_read_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.fund_request.read'
	`).Scan(&readPermissionID); err != nil {
		t.Fatalf("resolve fund-request read permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, readPermissionID); err != nil {
		t.Fatalf("grant test-only fund-request read permission: %v", err)
	}
	for _, assignment := range []struct{ userID, periodID string }{
		{ownerID, periodID},
		{otherPeriodUserID, unrelatedPeriodID},
	} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, assignment.userID, roleID, assignment.periodID); err != nil {
			t.Fatalf("assign fund-request read permission: %v", err)
		}
	}

	call := func(userID string, authenticated bool, method, path string) *httptest.ResponseRecorder {
		t.Helper()
		handler, err := NewHandler(
			db,
			fundRequestReadIntegrationSession{userID: userID},
			authz.NewService(db),
			func(next http.Handler) http.Handler { return next },
		)
		if err != nil {
			t.Fatalf("create operations handler: %v", err)
		}
		mux := http.NewServeMux()
		handler.Register(mux)
		request := httptest.NewRequest(method, path, strings.NewReader(""))
		if authenticated {
			request.AddCookie(&http.Cookie{
				Name:  session.CookieName,
				Value: "finance-fund-request-read-integration-session",
			})
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	periodPath := "/api/v1/operations/periods/" + periodID
	listAll := make([]string, 0, 206)
	seen := make(map[string]bool)
	for offset := 0; offset <= 200; offset += 100 {
		listed := call(ownerID, true, http.MethodGet,
			periodPath+"/fund-requests?limit=100&offset="+fmt.Sprintf("%d", offset))
		if listed.Code != http.StatusOK {
			t.Fatalf("fund-request list offset=%d status=%d body=%s, want 200", offset, listed.Code, listed.Body.String())
		}
		if got := listed.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("fund-request list Cache-Control=%q, want no-store", got)
		}
		if got := listed.Header().Get("Pragma"); got != "no-cache" {
			t.Fatalf("fund-request list Pragma=%q, want no-cache", got)
		}
		var payload struct {
			Items []struct {
				ID string `json:"id"`
				Purpose string `json:"purpose"`
				RequestedAmount string `json:"requested_amount"`
			} `json:"items"`
			Limit int `json:"limit"`
			Offset int `json:"offset"`
			HasMore bool `json:"has_more"`
		}
		if err := json.Unmarshal(listed.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode fund-request list offset=%d: %v", offset, err)
		}
		if payload.Limit != 100 || payload.Offset != offset {
			t.Fatalf("fund-request pagination metadata=%+v, want limit 100 offset %d", payload, offset)
		}
		if offset < 200 && !payload.HasMore {
			t.Fatalf("fund-request page offset=%d has_more=false before final page", offset)
		}
		if offset == 200 && payload.HasMore {
			t.Fatalf("fund-request final page unexpectedly has_more=true")
		}
		for _, item := range payload.Items {
			if seen[item.ID] {
				t.Fatalf("duplicate fund-request ID across pages: %s", item.ID)
			}
			seen[item.ID] = true
			listAll = append(listAll, item.ID)
			if item.ID == periodRequestID && (item.Purpose != "Fund request period-a" || item.RequestedAmount != "9007199254740993") {
				t.Fatalf("fund-request exact payload=%+v", item)
			}
			if item.ID == unrelatedRequestID {
				t.Fatalf("fund-request list leaked unrelated-period ID: %s", listed.Body.String())
			}
		}
	}
	if len(listAll) != 206 || !seen[periodRequestID] {
		t.Fatalf("fund-request pagination returned %d unique IDs, want 206 including fixture", len(listAll))
	}
	for _, query := range []string{"?limit=0", "?limit=101", "?limit=abc", "?offset=-1", "?offset=10001", "?offset=bad"} {
		invalid := call(ownerID, true, http.MethodGet, periodPath+"/fund-requests"+query)
		if invalid.Code != http.StatusBadRequest {
			t.Fatalf("invalid fund-request pagination %q status=%d body=%s, want 400", query, invalid.Code, invalid.Body.String())
		}
	}

	for _, query := range []string{"?limit=10&limit=20", "?offset=1&offset=2"} {
		invalid := call(ownerID, true, http.MethodGet, periodPath+"/fund-requests"+query)
		if invalid.Code != http.StatusBadRequest {
			t.Fatalf("duplicate fund-request pagination %q status=%d body=%s, want 400", query, invalid.Code, invalid.Body.String())
		}
	}



	for _, query := range []string{"?limit=10&limit=20", "?offset=1&offset=2"} {
		invalid := call(ownerID, true, http.MethodGet, historyPath+query)
		if invalid.Code != http.StatusBadRequest {
			t.Fatalf("duplicate fund-request history pagination %q status=%d body=%s, want 400", query, invalid.Code, invalid.Body.String())
		}
	}

	historyPath := periodPath + "/fund-requests/" + periodRequestID + "/history"
	seenEvents:=make(map[string]bool)
	totalEvents:=0
	for offset:=0;offset<=200;offset+=100{
		history:=call(ownerID,true,http.MethodGet,historyPath+"?limit=100&offset="+fmt.Sprintf("%d",offset))
		if history.Code!=http.StatusOK{t.Fatalf("fund-request history offset=%d status=%d body=%s",offset,history.Code,history.Body.String())}
		if got:=history.Header().Get("Cache-Control");got!="no-store"{t.Fatalf("fund-request history Cache-Control=%q",got)}
		var payload struct{Items []struct{ID string `json:"id"`;EventType string `json:"event_type"`;ActorID string `json:"actor_user_id"`;After map[string]any `json:"after_state"`} `json:"items"`;Limit int `json:"limit"`;Offset int `json:"offset"`;HasMore bool `json:"has_more"`}
		if err:=json.Unmarshal(history.Body.Bytes(),&payload);err!=nil{t.Fatalf("decode fund-request history page: %v",err)}
		if payload.Limit!=100||payload.Offset!=offset||payload.HasMore!=(offset<200){t.Fatalf("fund-request history metadata=%+v offset=%d",payload,offset)}
		for _,event:=range payload.Items{if seenEvents[event.ID]{t.Fatalf("duplicate fund-request event across pages: %s",event.ID)};seenEvents[event.ID]=true;totalEvents++;if event.EventType=="created"&&(event.ActorID!=ownerID||event.After["purpose"]!="Fund request period-a"){t.Fatalf("created fund-request event=%+v",event)}}
	}
	if totalEvents!=206{t.Fatalf("fund-request history returned %d unique events, want 206",totalEvents)}
	for _,query:=range []string{"?limit=0","?limit=101","?limit=bad","?offset=-1","?offset=10001","?offset=bad"}{
		invalid:=call(ownerID,true,http.MethodGet,historyPath+query)
		if invalid.Code!=http.StatusBadRequest{t.Fatalf("invalid fund-request history pagination %q status=%d body=%s",query,invalid.Code,invalid.Body.String())}
	}

	unrelatedHistory := call(ownerID, true, http.MethodGet,
		periodPath+"/fund-requests/"+unrelatedRequestID+"/history")
	if unrelatedHistory.Code != http.StatusOK {
		t.Fatalf("cross-period request history status=%d body=%s, want empty 200", unrelatedHistory.Code, unrelatedHistory.Body.String())
	}
	var unrelatedPayload struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(unrelatedHistory.Body.Bytes(), &unrelatedPayload); err != nil {
		t.Fatalf("decode cross-period history: %v", err)
	}
	if len(unrelatedPayload.Items) != 0 {
		t.Fatalf("cross-period fund-request history leaked %d event(s)", len(unrelatedPayload.Items))
	}

	denied := call(otherPeriodUserID, true, http.MethodGet, periodPath+"/fund-requests")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("unrelated-period fund-request list status=%d body=%s, want 403", denied.Code, denied.Body.String())
	}
	unauthenticated := call("", false, http.MethodGet, periodPath+"/fund-requests")
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated fund-request list status=%d body=%s, want 401", unauthenticated.Code, unauthenticated.Body.String())
	}
}
