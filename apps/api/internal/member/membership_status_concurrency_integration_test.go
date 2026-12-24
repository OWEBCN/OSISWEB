package member

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestConcurrentMembershipStatusRequestsCreateOnlyOnePendingRequest(t *testing.T) {
	f := newMemberHTTPFixture(t)
	f.db.SetMaxOpenConns(4)
	f.db.SetMaxIdleConns(4)
	secretaryID := f.createRoleUser(t, "sekretaris_bph", "")

	buildMux := func(userID string) *http.ServeMux {
		t.Helper()
		authorization, err := authz.NewServiceWithConfig(f.db, authz.Config{
			KetuaPositionCode: f.ketuaPositionCode,
			WakilPositionCode: "wakil_ketua_osis",
		})
		if err != nil {
			t.Fatalf("create authorization service: %v", err)
		}
		handler, err := NewHandler(
			f.db,
			memberSessionStub{principal: session.Principal{UserID: userID}},
			authorization,
			testOriginWrap,
		)
		if err != nil {
			t.Fatalf("create member handler: %v", err)
		}
		mux := http.NewServeMux()
		handler.Register(mux)
		return mux
	}
	muxes := []*http.ServeMux{buildMux(f.ketuaID), buildMux(secretaryID)}
	path := "/api/v1/organization/members/" + f.targetID + "/change-requests/membership"
	body := `{"status":"inactive","reason":"Concurrent membership status request collision"}`

	start := make(chan struct{})
	results := make(chan int, len(muxes))
	var wait sync.WaitGroup
	for _, mux := range muxes {
		wait.Add(1)
		go func(mux *http.ServeMux) {
			defer wait.Done()
			<-start
			request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
			request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "member-mutation-test-session"})
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			results <- response.Code
		}(mux)
	}
	close(start)
	wait.Wait()
	close(results)

	accepted, conflicts := 0, 0
	for status := range results {
		switch status {
		case http.StatusAccepted:
			accepted++
		case http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("unexpected concurrent membership request status=%d, want one 202 and one 409", status)
		}
	}
	if accepted != 1 || conflicts != 1 {
		t.Fatalf("concurrent membership request outcomes accepted=%d conflicts=%d, want 1 each", accepted, conflicts)
	}

	var pendingRequests, allMembershipRequests int
	if err := f.db.QueryRow(`
		SELECT COUNT(*)
		FROM organization.member_change_requests AS request
		JOIN organization.memberships AS membership
		  ON membership.id=request.membership_id AND membership.period_id=request.period_id
		WHERE membership.member_id=$1::uuid
		  AND membership.period_id=$2::uuid
		  AND request.requested_changes ? 'membership_status'
		  AND request.status IN ('awaiting_approval','needs_revision')
	`, f.targetID, f.periodID).Scan(&pendingRequests); err != nil {
		t.Fatalf("count pending membership status requests: %v", err)
	}
	if err := f.db.QueryRow(`
		SELECT COUNT(*)
		FROM organization.member_change_requests AS request
		JOIN organization.memberships AS membership
		  ON membership.id=request.membership_id AND membership.period_id=request.period_id
		WHERE membership.member_id=$1::uuid
		  AND membership.period_id=$2::uuid
		  AND request.requested_changes ? 'membership_status'
	`, f.targetID, f.periodID).Scan(&allMembershipRequests); err != nil {
		t.Fatalf("count membership status requests: %v", err)
	}
	if pendingRequests != 1 || allMembershipRequests != 1 {
		t.Fatalf("concurrent request rows pending=%d total=%d, want exactly one", pendingRequests, allMembershipRequests)
	}

	var membershipStatus string
	if err := f.db.QueryRow("SELECT status FROM organization.memberships WHERE member_id=$1::uuid AND period_id=$2::uuid", f.targetID, f.periodID).Scan(&membershipStatus); err != nil {
		t.Fatalf("read membership status after competing requests: %v", err)
	}
	if membershipStatus != "active" {
		t.Fatalf("competing requests changed membership status to %q, want active pending independent review", membershipStatus)
	}
}
