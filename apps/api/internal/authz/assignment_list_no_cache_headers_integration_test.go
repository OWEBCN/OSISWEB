package authz

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestAssignmentHTTPListSetsPragmaNoCache(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_list_pragma_cache")
	enableRoleAssignmentManagement(t, f, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	handler, err := NewAssignmentHTTPHandler(
		service,
		assignmentSessionStub{principal: session.Principal{UserID: f.userID}},
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil { t.Fatal(err) }
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/admin/role-assignments?period_id="+periodID, nil)
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s, want %d", response.Code, response.Body.String(), http.StatusOK)
	}
	if !strings.Contains(strings.ToLower(response.Header().Get("Pragma")), "no-cache") {
		t.Fatalf("Pragma header=%q, want no-cache", response.Header().Get("Pragma"))
	}
	if !strings.Contains(strings.ToLower(response.Header().Get("Cache-Control")), "no-store") {
		t.Fatalf("Cache-Control header=%q, want no-store", response.Header().Get("Cache-Control"))
	}
}
