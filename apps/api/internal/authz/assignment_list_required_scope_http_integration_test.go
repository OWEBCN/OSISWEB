package authz

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestAssignmentHTTPListRequiresPeriodAndValidOptionalDivision(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_list_required_scope")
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

	cases := []struct { name, query string }{
		{name: "missing period with division", query: "?division_id=00000000-0000-4000-8000-000000000001"},
		{name: "malformed optional division", query: "?period_id="+periodID+"&division_id=not-a-uuid"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/v1/admin/role-assignments"+testCase.query, nil)
			request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("query %q status=%d body=%s, want %d",
					testCase.query, response.Code, response.Body.String(), http.StatusBadRequest)
			}
		})
	}
}
