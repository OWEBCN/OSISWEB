package authz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestPeriodClosureHTTPListsOnlyAuthorizedPeriodsAndClosesWithSessionActor(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	periodID, _ := f.periodAndDivision(t, "close_http")
	if _, err := f.db.ExecContext(ctx, "UPDATE organization.periods SET status='active' WHERE id=$1::uuid", periodID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id, permission_id)
		SELECT $1::uuid, id FROM access.permissions WHERE permission_code=$2
		ON CONFLICT DO NOTHING
	`, f.roleID, PermissionOrganizationPeriodClose); err != nil {
		t.Fatal(err)
	}
	f.assign(t, ScopePeriod, periodID, "")
	assignments, err := NewAssignmentService(f.db, f.service)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewAssignmentHTTPHandler(assignments,
		assignmentSessionStub{principal: session.Principal{UserID: f.userID}},
		func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	list := httptest.NewRequest(http.MethodGet, "/api/v1/organization/periods/closable", nil)
	list.AddCookie(&http.Cookie{Name: session.CookieName, Value: "session"})
	listResponse := httptest.NewRecorder()
	mux.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK || listResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("closable list status=%d cache=%q body=%s", listResponse.Code, listResponse.Header().Get("Cache-Control"), listResponse.Body.String())
	}
	if !strings.Contains(listResponse.Body.String(), periodID) {
		t.Fatalf("authorized active period missing from list: %s", listResponse.Body.String())
	}

	closeRequest := httptest.NewRequest(http.MethodPost, "/api/v1/organization/periods/"+periodID+"/close", nil)
	closeRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "session"})
	closeResponse := httptest.NewRecorder()
	mux.ServeHTTP(closeResponse, closeRequest)
	if closeResponse.Code != http.StatusOK || closeResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("close status=%d cache=%q body=%s", closeResponse.Code, closeResponse.Header().Get("Cache-Control"), closeResponse.Body.String())
	}
	if !strings.Contains(closeResponse.Body.String(), `"status":"archived"`) ||
		!strings.Contains(closeResponse.Body.String(), f.userID) {
		t.Fatalf("close response omitted final status or authenticated actor: %s", closeResponse.Body.String())
	}
}

func TestPeriodClosureHTTPRejectsAnonymousAndUnprivilegedActors(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	periodID, _ := f.periodAndDivision(t, "close_http_denied")
	if _, err := f.db.ExecContext(ctx, "UPDATE organization.periods SET status='active' WHERE id=$1::uuid", periodID); err != nil {
		t.Fatal(err)
	}
	assignments, err := NewAssignmentService(f.db, f.service)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewAssignmentHTTPHandler(assignments,
		assignmentSessionStub{principal: session.Principal{UserID: f.userID}},
		func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	anonymous := httptest.NewRequest(http.MethodPost, "/api/v1/organization/periods/"+periodID+"/close", nil)
	anonymousResponse := httptest.NewRecorder()
	mux.ServeHTTP(anonymousResponse, anonymous)
	if anonymousResponse.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous close status=%d, want 401", anonymousResponse.Code)
	}

	denied := httptest.NewRequest(http.MethodPost, "/api/v1/organization/periods/"+periodID+"/close", nil)
	denied.AddCookie(&http.Cookie{Name: session.CookieName, Value: "session"})
	deniedResponse := httptest.NewRecorder()
	mux.ServeHTTP(deniedResponse, denied)
	if deniedResponse.Code != http.StatusForbidden {
		t.Fatalf("unprivileged close status=%d body=%s, want 403", deniedResponse.Code, deniedResponse.Body.String())
	}
}
