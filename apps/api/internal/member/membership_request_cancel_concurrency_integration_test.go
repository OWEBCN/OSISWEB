package member

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestConcurrentMembershipRequestCancellationWritesOneTerminalTransition(t *testing.T) {
	f := newMemberHTTPFixture(t)
	f.db.SetMaxOpenConns(4)
	f.db.SetMaxIdleConns(4)

	submit := mutationRequest(t, f, f.ketuaID, http.MethodPost,
		"/api/v1/organization/members/"+f.targetID+"/change-requests/membership",
		`{"status":"inactive","reason":"Requesting an inactive membership status before duplicate cancellation"}`)
	if submit.Code != http.StatusAccepted {
		t.Fatalf("submit membership request status=%d body=%s, want 202", submit.Code, submit.Body.String())
	}
	var request changeRequestResponse
	if err := json.Unmarshal(submit.Body.Bytes(), &request); err != nil {
		t.Fatalf("decode submitted membership request: %v", err)
	}

	authorization, err := authz.NewServiceWithConfig(f.db, authz.Config{
		KetuaPositionCode: f.ketuaPositionCode,
		WakilPositionCode: "wakil_ketua_osis",
	})
	if err != nil {
		t.Fatalf("create authorization service: %v", err)
	}
	handler, err := NewHandler(
		f.db,
		memberSessionStub{principal: session.Principal{UserID: f.ketuaID}},
		authorization,
		testOriginWrap,
	)
	if err != nil {
		t.Fatalf("create member handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	path := "/api/v1/organization/member-change-requests/" + request.RequestID + "/cancel"
	body := `{"reason":"Cancelling the pending membership status request"}`
	start := make(chan struct{})
	results := make(chan int, 2)
	var wait sync.WaitGroup
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			httpRequest := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
			httpRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "member-mutation-test-session"})
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httpRequest)
			results <- response.Code
		}()
	}
	close(start)
	wait.Wait()
	close(results)

	cancelled, conflicts := 0, 0
	for status := range results {
		switch status {
		case http.StatusOK:
			cancelled++
		case http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("unexpected cancellation status=%d, want one 200 and one 409", status)
		}
	}
	if cancelled != 1 || conflicts != 1 {
		t.Fatalf("concurrent cancellation outcomes success=%d conflict=%d, want 1 each", cancelled, conflicts)
	}

	var status string
	var cancelledAt bool
	if err := f.db.QueryRow("SELECT status,cancelled_at IS NOT NULL FROM organization.member_change_requests WHERE id=$1::uuid", request.RequestID).Scan(&status, &cancelledAt); err != nil {
		t.Fatalf("read cancelled request: %v", err)
	}
	if status != "cancelled" || !cancelledAt {
		t.Fatalf("request terminal state status=%q cancelledAt=%v, want cancelled/true", status, cancelledAt)
	}
	var transitionEvents, auditEvents int
	if err := f.db.QueryRow(`
		SELECT COUNT(*) FROM organization.member_change_request_events
		WHERE request_id=$1::uuid AND event_type='cancelled' AND actor_user_id=$2::uuid
	`, request.RequestID, f.ketuaID).Scan(&transitionEvents); err != nil {
		t.Fatalf("count cancellation transition events: %v", err)
	}
	if err := f.db.QueryRow(`
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='member.change_request.cancelled'
		  AND entity_type='member_change_request'
		  AND entity_id=$2::uuid
	`, f.ketuaID, request.RequestID).Scan(&auditEvents); err != nil {
		t.Fatalf("count cancellation audit events: %v", err)
	}
	if transitionEvents != 1 || auditEvents != 1 {
		t.Fatalf("cancellation event counts domain=%d audit=%d, want exactly one each", transitionEvents, auditEvents)
	}
	var membershipStatus string
	if err := f.db.QueryRow("SELECT status FROM organization.memberships WHERE member_id=$1::uuid AND period_id=$2::uuid", f.targetID, f.periodID).Scan(&membershipStatus); err != nil {
		t.Fatalf("read membership after cancellation: %v", err)
	}
	if membershipStatus != "active" {
		t.Fatalf("cancelling a request changed membership status to %q, want active", membershipStatus)
	}
}
