package authz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestAssignmentHTTPListUsesSessionActorAndIgnoresSpoofedActorInputs(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_list_session_actor")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	unauthorizedActorID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	assignmentID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID, RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Existing assignment for session actor provenance test.",
	})
	if err != nil { t.Fatalf("create fixture assignment: %v", err) }

	handler, err := NewAssignmentHTTPHandler(
		service,
		assignmentSessionStub{principal: session.Principal{UserID: unauthorizedActorID}},
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil { t.Fatal(err) }
	mux := http.NewServeMux()
	handler.Register(mux)

	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/admin/role-assignments?period_id="+periodID+"&status=all&actor_user_id="+f.userID, nil)
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
	request.Header.Set("X-Actor-User-ID", f.userID)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("spoofed actor request status=%d body=%s, want %d",
			response.Code, response.Body.String(), http.StatusForbidden)
	}
	if strings.Contains(response.Body.String(), assignmentID) || strings.Contains(response.Body.String(), targetID) {
		t.Fatalf("denied response disclosed assignment or target identity: %s", response.Body.String())
	}

	var deniedCount int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.access.denied'
		  AND reason_code='access.role_assignment.manage'
	`, unauthorizedActorID).Scan(&deniedCount); err != nil { t.Fatal(err) }
	if deniedCount != 1 {
		t.Fatalf("denial was attributed to session actor %s: count=%d, want 1", unauthorizedActorID, deniedCount)
	}
}
