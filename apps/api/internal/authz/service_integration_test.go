package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

const authzTestDatabaseEnv = "OWEB_TEST_DATABASE_URL"

type fixture struct {
	db             *sql.DB
	service        *Service
	userID         string
	roleID         string
	permissionCode string
	periodID       string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	databaseURL := strings.TrimSpace(os.Getenv(authzTestDatabaseEnv))
	if databaseURL == "" {
		t.Skipf("set %s to a dedicated PostgreSQL database ending in _test to run authorization integration tests", authzTestDatabaseEnv)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open authorization test database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	var databaseName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(databaseName, "_test") {
		t.Fatalf("refusing to run authorization integration tests against database %q", databaseName)
	}

	suffix := time.Now().UnixNano()
	username := fmt.Sprintf("authz_test_%d", suffix)
	var userID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, 'integration-test-placeholder', 'active')
		RETURNING id::text
	`, username).Scan(&userID); err != nil {
		t.Fatalf("create authorization test user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(),
			"UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", userID)
	})

	roleCode := fmt.Sprintf("authz_test_role_%d", suffix)
	var roleID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles (role_code, name)
		VALUES ($1, 'Authorization integration test role')
		RETURNING id::text
	`, roleCode).Scan(&roleID); err != nil {
		t.Fatalf("create authorization test role: %v", err)
	}
	permissionCode := fmt.Sprintf("authz.test.%d.read", suffix)
	var permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.permissions (permission_code, resource, action, description)
		VALUES ($1, $2, 'read', 'Authorization integration test permission')
		RETURNING id::text
	`, permissionCode, fmt.Sprintf("authz_test_%d", suffix)).Scan(&permissionID); err != nil {
		t.Fatalf("create authorization test permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions (role_id, permission_id)
		VALUES ($1::uuid, $2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("link test role and permission: %v", err)
	}
	var periodID string
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM organization.periods
		WHERE status='active'
		ORDER BY starts_on DESC, period_code DESC
		LIMIT 1
	`).Scan(&periodID); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("find active test period: %v", err)
		}
		periodCode := fmt.Sprintf("authz_active_%d", suffix)
		if err := db.QueryRowContext(ctx, `
			INSERT INTO organization.periods (period_code, name, starts_on, status)
			VALUES ($1, 'Authorization active test period', CURRENT_DATE, 'active')
			RETURNING id::text
		`, periodCode).Scan(&periodID); err != nil {
			t.Fatalf("create active test period: %v", err)
		}
	}
	return &fixture{db: db, service: NewService(db), userID: userID, roleID: roleID, permissionCode: permissionCode, periodID: periodID}
}

func (f *fixture) assign(t *testing.T, scopeType ScopeType, periodID, divisionID string) {
	t.Helper()
	_, err := f.db.ExecContext(context.Background(), `
		INSERT INTO access.user_role_assignments (
			user_id, role_id, scope_type, period_id, division_id
		)
		VALUES ($1::uuid, $2::uuid, $3, NULLIF($4, '')::uuid, NULLIF($5, '')::uuid)
	`, f.userID, f.roleID, string(scopeType), periodID, divisionID)
	if err != nil {
		t.Fatalf("create %s role assignment: %v", scopeType, err)
	}
}

func (f *fixture) periodAndDivision(t *testing.T, label string) (string, string) {
	t.Helper()
	ctx := context.Background()
	var periodID string
	periodCode := fmt.Sprintf("az_%d", time.Now().UnixNano())
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.periods (period_code, name, starts_on, status)
		VALUES ($1, $1, CURRENT_DATE, 'draft')
		RETURNING id::text
	`, periodCode).Scan(&periodID); err != nil {
		t.Fatalf("create test period: %v", err)
	}
	var divisionID string
	divisionCode := fmt.Sprintf("d_%d", time.Now().UnixNano())
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.divisions (period_id, division_code, name, status)
		VALUES ($1::uuid, $2, $2, 'active')
		RETURNING id::text
	`, periodID, divisionCode).Scan(&divisionID); err != nil {
		t.Fatalf("create test division: %v", err)
	}
	return periodID, divisionID
}

func (f *fixture) divisionInPeriod(t *testing.T, periodID string) string {
	t.Helper()
	var divisionID string
	divisionCode := fmt.Sprintf("d_%d", time.Now().UnixNano())
	if err := f.db.QueryRowContext(context.Background(), `
		INSERT INTO organization.divisions (period_id, division_code, name, status)
		VALUES ($1::uuid, $2, $2, 'active')
		RETURNING id::text
	`, periodID, divisionCode).Scan(&divisionID); err != nil {
		t.Fatalf("create second test division: %v", err)
	}
	return divisionID
}

func (f *fixture) authorize(t *testing.T, scope Scope) Decision {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ctx = auditlog.WithActor(ctx, auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	decision, err := f.service.Authorize(ctx, f.userID, f.permissionCode, scope)
	if err != nil {
		t.Fatalf("Authorize(%s): %v", scope, err)
	}
	return decision
}

func TestGlobalAssignmentCoversAllSupportedScopes(t *testing.T) {
	f := newFixture(t)
	f.assign(t, ScopeGlobal, "", "")
	periodID, divisionID := f.periodAndDivision(t, "global")
	otherPeriodID, otherDivisionID := f.periodAndDivision(t, "global_other")

	for _, scope := range []Scope{
		{Type: ScopeGlobal},
		{Type: ScopePeriod, PeriodID: periodID},
		{Type: ScopeDivision, PeriodID: periodID, DivisionID: divisionID},
		{Type: ScopePeriod, PeriodID: otherPeriodID},
		{Type: ScopeDivision, PeriodID: otherPeriodID, DivisionID: otherDivisionID},
	} {
		if decision := f.authorize(t, scope); !decision.Allowed {
			t.Errorf("global assignment denied %s: %s", scope, decision.ReasonCode)
		}
	}
}

func TestPeriodAssignmentCoversOnlyThatPeriodAndItsDivisions(t *testing.T) {
	f := newFixture(t)
	periodID, divisionID := f.periodAndDivision(t, "period")
	otherPeriodID, otherDivisionID := f.periodAndDivision(t, "period_other")
	f.assign(t, ScopePeriod, periodID, "")

	allowedScopes := []Scope{
		{Type: ScopePeriod, PeriodID: periodID},
		{Type: ScopeDivision, PeriodID: periodID, DivisionID: divisionID},
	}
	for _, scope := range allowedScopes {
		if decision := f.authorize(t, scope); !decision.Allowed {
			t.Errorf("period assignment denied %s: %s", scope, decision.ReasonCode)
		}
	}
	deniedScopes := []Scope{
		{Type: ScopeGlobal},
		{Type: ScopePeriod, PeriodID: otherPeriodID},
		{Type: ScopeDivision, PeriodID: otherPeriodID, DivisionID: otherDivisionID},
	}
	for _, scope := range deniedScopes {
		if decision := f.authorize(t, scope); decision.Allowed {
			t.Errorf("period assignment incorrectly granted %s", scope)
		}
	}
}

func TestDivisionAssignmentIsExactAndDoesNotExpandToPeriod(t *testing.T) {
	f := newFixture(t)
	periodID, divisionID := f.periodAndDivision(t, "division")
	otherDivisionID := f.divisionInPeriod(t, periodID)
	f.assign(t, ScopeDivision, periodID, divisionID)

	if decision := f.authorize(t, Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: divisionID}); !decision.Allowed {
		t.Fatalf("exact division assignment denied: %s", decision.ReasonCode)
	}
	for _, scope := range []Scope{
		{Type: ScopeGlobal},
		{Type: ScopePeriod, PeriodID: periodID},
		{Type: ScopeDivision, PeriodID: periodID, DivisionID: otherDivisionID},
	} {
		if decision := f.authorize(t, scope); decision.Allowed {
			t.Errorf("division assignment incorrectly granted %s", scope)
		}
	}
}

func TestExpiredFutureRevokedAndInactiveAssignmentsAreDenied(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "time")
	scope := Scope{Type: ScopePeriod, PeriodID: periodID}

	f.assign(t, ScopePeriod, periodID, "")
	if _, err := f.db.ExecContext(context.Background(), `
		UPDATE access.user_role_assignments
		SET starts_at = clock_timestamp() + INTERVAL '1 hour'
		WHERE user_id = $1::uuid
	`, f.userID); err != nil {
		t.Fatal(err)
	}
	if decision := f.authorize(t, scope); decision.Allowed {
		t.Fatal("future assignment must be denied")
	}
	if _, err := f.db.ExecContext(context.Background(), "DELETE FROM access.user_role_assignments WHERE user_id=$1::uuid", f.userID); err != nil {
		t.Fatal(err)
	}

	f.assign(t, ScopePeriod, periodID, "")
	if _, err := f.db.ExecContext(context.Background(), `
		UPDATE access.user_role_assignments
		SET starts_at = clock_timestamp() - INTERVAL '2 hours',
		    ends_at = clock_timestamp() - INTERVAL '1 hour'
		WHERE user_id = $1::uuid
	`, f.userID); err != nil {
		t.Fatal(err)
	}
	if decision := f.authorize(t, scope); decision.Allowed {
		t.Fatal("expired assignment must be denied")
	}
	if _, err := f.db.ExecContext(context.Background(), "DELETE FROM access.user_role_assignments WHERE user_id=$1::uuid", f.userID); err != nil {
		t.Fatal(err)
	}

	f.assign(t, ScopePeriod, periodID, "")
	if _, err := f.db.ExecContext(context.Background(), "UPDATE access.user_role_assignments SET revoked_at=clock_timestamp() WHERE user_id=$1::uuid", f.userID); err != nil {
		t.Fatal(err)
	}
	if decision := f.authorize(t, scope); decision.Allowed {
		t.Fatal("revoked assignment must be denied")
	}
	if _, err := f.db.ExecContext(context.Background(), "UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", f.userID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(context.Background(), "UPDATE access.user_role_assignments SET revoked_at=NULL WHERE user_id=$1::uuid", f.userID); err != nil {
		t.Fatal(err)
	}
	if decision := f.authorize(t, scope); decision.Allowed {
		t.Fatal("inactive account must be denied even with active role assignment")
	}
}

func TestUnknownPermissionInvalidScopeAndProjectScopeAreDenied(t *testing.T) {
	f := newFixture(t)
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})

	decision, err := f.service.Authorize(ctx, f.userID, "permission.that.does.not.exist", Scope{Type: ScopeGlobal})
	if err != nil {
		t.Fatalf("unknown permission should produce denial, not internal error: %v", err)
	}
	if decision.Allowed || decision.ReasonCode != "unknown_permission" {
		t.Fatalf("unexpected unknown permission decision: %+v", decision)
	}

	decision, err = f.service.Authorize(ctx, f.userID, f.permissionCode, Scope{Type: ScopeDivision, PeriodID: "not-a-uuid", DivisionID: "also-invalid"})
	if err != nil || decision.Allowed || decision.ReasonCode != "invalid_scope" {
		t.Fatalf("invalid scope decision=%+v err=%v", decision, err)
	}

	decision, err = f.service.Authorize(ctx, f.userID, f.permissionCode, Scope{Type: ScopeProject, ProjectID: "00000000-0000-4000-8000-000000000001"})
	if err != nil || decision.Allowed || decision.ReasonCode != "project_not_found" {
		t.Fatalf("project scope decision=%+v err=%v", decision, err)
	}
}

func TestProjectScopeUsesPersistedPeriodAndDivisionForAuthorization(t *testing.T) {
	f := newFixture(t)
	periodID, divisionID := f.periodAndDivision(t, "project_scope")
	otherDivisionID := f.divisionInPeriod(t, periodID)
	insertProject := func(code, division string) string {
		t.Helper()
		var projectID string
		err := f.db.QueryRowContext(context.Background(), "INSERT INTO operations.prokers (period_id, division_id, code, title, created_by) VALUES ($1::uuid, NULLIF($2, '')::uuid, $3, $3, $4::uuid) RETURNING id::text", periodID, division, code, f.userID).Scan(&projectID)
		if err != nil { t.Fatalf("create test Proker: %v", err) }
		return projectID
	}
	projectID := insertProject("project_scope_exact", divisionID)
	otherProjectID := insertProject("project_scope_other", otherDivisionID)
	f.assign(t, ScopeDivision, periodID, divisionID)
	decision := f.authorize(t, Scope{Type: ScopeProject, ProjectID: projectID})
	if !decision.Allowed { t.Fatalf("matching division assignment denied project: %+v", decision) }
	decision = f.authorize(t, Scope{Type: ScopeProject, ProjectID: otherProjectID})
	if decision.Allowed { t.Fatal("division assignment must not grant access to a project in another division") }
}

func TestProjectWithoutDivisionRequiresPeriodAssignment(t *testing.T) {
	periodFixture := newFixture(t)
	periodID, _ := periodFixture.periodAndDivision(t, "project_without_division_period")
	var periodProjectID string
	if err := periodFixture.db.QueryRowContext(context.Background(), `
		INSERT INTO operations.prokers (period_id, division_id, code, title, created_by)
		VALUES ($1::uuid, NULL, $2, $2, $3::uuid)
		RETURNING id::text
	`, periodID, fmt.Sprintf("pps_%d", time.Now().UnixNano()), periodFixture.userID).Scan(&periodProjectID); err != nil {
		t.Fatalf("create period-scoped project without division: %v", err)
	}
	periodFixture.assign(t, ScopePeriod, periodID, "")
	if decision := periodFixture.authorize(t, Scope{Type: ScopeProject, ProjectID: periodProjectID}); !decision.Allowed {
		t.Fatalf("period assignment should authorize project without division: %+v", decision)
	}

	divisionFixture := newFixture(t)
	divisionPeriodID, divisionID := divisionFixture.periodAndDivision(t, "project_without_division_restricted")
	var divisionProjectID string
	if err := divisionFixture.db.QueryRowContext(context.Background(), `
		INSERT INTO operations.prokers (period_id, division_id, code, title, created_by)
		VALUES ($1::uuid, NULL, $2, $2, $3::uuid)
		RETURNING id::text
	`, divisionPeriodID, fmt.Sprintf("pds_%d", time.Now().UnixNano()), divisionFixture.userID).Scan(&divisionProjectID); err != nil {
		t.Fatalf("create unassigned project for division-scope test: %v", err)
	}
	divisionFixture.assign(t, ScopeDivision, divisionPeriodID, divisionID)
	if decision := divisionFixture.authorize(t, Scope{Type: ScopeProject, ProjectID: divisionProjectID}); decision.Allowed {
		t.Fatalf("division assignment must not authorize a project without a division: %+v", decision)
	}
}

func TestProjectScopeRejectsProjectsFromAnotherPeriod(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "project_scope_source_period")
	otherPeriodID, _ := f.periodAndDivision(t, "project_scope_other_period")
	insertProject := func(projectPeriodID, code string) string {
		t.Helper()
		var projectID string
		if err := f.db.QueryRowContext(context.Background(), `
			INSERT INTO operations.prokers (period_id, division_id, code, title, created_by)
			VALUES ($1::uuid, NULL, $2, $2, $3::uuid)
			RETURNING id::text
		`, projectPeriodID, fmt.Sprintf("%s_%d", code, time.Now().UnixNano()), f.userID).Scan(&projectID); err != nil {
			t.Fatalf("create project in period %s: %v", projectPeriodID, err)
		}
		return projectID
	}
	matchingProjectID := insertProject(periodID, "pm")
	otherPeriodProjectID := insertProject(otherPeriodID, "po")
	f.assign(t, ScopePeriod, periodID, "")

	if decision := f.authorize(t, Scope{Type: ScopeProject, ProjectID: matchingProjectID}); !decision.Allowed {
		t.Fatalf("period assignment should authorize project in its period: %+v", decision)
	}
	if decision := f.authorize(t, Scope{Type: ScopeProject, ProjectID: otherPeriodProjectID}); decision.Allowed {
		t.Fatalf("period assignment must not authorize project in another period: %+v", decision)
	}
}

func TestDeniedAuthorizationIsAudited(t *testing.T) {
	f := newFixture(t)
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	decision, err := f.service.Authorize(ctx, f.userID, f.permissionCode, Scope{Type: ScopeGlobal})
	if err != nil {
		t.Fatalf("Authorize denial: %v", err)
	}
	if decision.Allowed {
		t.Fatal("user without assignment must be denied")
	}
	var count int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*)
		FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.access.denied'
		  AND reason_code=$2
	`, f.userID, f.permissionCode).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("denial audit events = %d, want 1", count)
	}
}

type fakeSessionAuthenticator struct {
	principal session.Principal
	err       error
}

func (f fakeSessionAuthenticator) Authenticate(_ context.Context, _ string) (session.Principal, error) {
	return f.principal, f.err
}

func TestRequirePermissionAllowsAuthorizedSessionAndRejectsMissingCookie(t *testing.T) {
	f := newFixture(t)
	f.assign(t, ScopeGlobal, "", "")
	authenticator := fakeSessionAuthenticator{principal: session.Principal{UserID: f.userID}}
	protect := RequirePermission(authenticator, f.service, f.permissionCode, func(*http.Request) (Scope, error) {
		return Scope{Type: ScopeGlobal}, nil
	})
	called := false
	handler := protect(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || called {
		t.Fatalf("missing cookie status=%d called=%v, want 401 and no handler call", response.Code, called)
	}

	request = httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "opaque-session-token"})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || !called {
		t.Fatalf("authorized request status=%d called=%v, want 204 and handler call", response.Code, called)
	}
}

func TestRequirePermissionFailsClosedOnSessionAndScopeErrors(t *testing.T) {
	f := newFixture(t)
	nextCalled := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { nextCalled = true })
	cookieRequest := func() *http.Request {
		request := httptest.NewRequest(http.MethodGet, "/protected", nil)
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "opaque-session-token"})
		return request
	}

	sessionFailure := RequirePermission(
		fakeSessionAuthenticator{err: session.ErrUnauthenticated},
		f.service,
		f.permissionCode,
		func(*http.Request) (Scope, error) { return Scope{Type: ScopeGlobal}, nil },
	)(next)
	response := httptest.NewRecorder()
	sessionFailure.ServeHTTP(response, cookieRequest())
	if response.Code != http.StatusUnauthorized || nextCalled {
		t.Fatalf("invalid session status=%d called=%v, want 401 and no handler call", response.Code, nextCalled)
	}

	scopeFailure := RequirePermission(
		fakeSessionAuthenticator{principal: session.Principal{UserID: f.userID}},
		f.service,
		f.permissionCode,
		func(*http.Request) (Scope, error) { return Scope{}, errors.New("resource lookup failed") },
	)(next)
	response = httptest.NewRecorder()
	scopeFailure.ServeHTTP(response, cookieRequest())
	if response.Code != http.StatusForbidden || nextCalled {
		t.Fatalf("scope resolution failure status=%d called=%v, want 403 and no handler call", response.Code, nextCalled)
	}
}
