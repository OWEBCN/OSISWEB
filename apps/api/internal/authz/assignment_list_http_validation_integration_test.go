package authz

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestAssignmentHTTPListRejectsInvalidStatusAndPagination(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_list_http_validation")
	enableRoleAssignmentManagement(t, f, periodID)

	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewAssignmentHTTPHandler(
		service,
		assignmentSessionStub{principal: session.Principal{UserID: f.userID}},
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	cases := []struct {
		name  string
		query string
	}{
		{name: "unknown status", query: "status=pending"},
		{name: "non-numeric limit", query: "limit=abc"},
		{name: "limit above maximum", query: "limit=101"},
		{name: "non-numeric offset", query: "offset=abc"},
		{name: "negative offset", query: "offset=-1"},
		{name: "offset above maximum", query: "offset=10001"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet,
				"/api/v1/admin/role-assignments?period_id="+periodID+"&"+testCase.query, nil)
			request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("list query %q status=%d body=%s, want %d",
					testCase.query, response.Code, response.Body.String(), http.StatusBadRequest)
			}
		})
	}
}
