package authz

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestRequirePermissionPassesResolvedScopeToHandler(t *testing.T) {
	f := newFixture(t)
	f.assign(t, ScopeGlobal, "", "")
	expected := Scope{Type: ScopePeriod, PeriodID: "00000000-0000-4000-8000-000000000001"}
	protect := RequirePermission(
		fakeSessionAuthenticator{principal: session.Principal{UserID: f.userID}},
		f.service,
		f.permissionCode,
		func(*http.Request) (Scope, error) { return expected, nil },
	)
	handler := protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actual, ok := ScopeFromContext(r.Context())
		if !ok || actual != expected {
			t.Errorf("scope from context=%+v present=%v, want %+v", actual, ok, expected)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "opaque-session-token"})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status=%d, want 204", response.Code)
	}
}
