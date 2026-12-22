package authz

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestCanonicalRoleAndPermissionCatalogSeed(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("OWEB_TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("set OWEB_TEST_DATABASE_URL to a dedicated PostgreSQL database ending in _test to run catalog tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open authorization catalog test database: %v", err)
	}
	defer db.Close()

	var databaseName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(databaseName, "_test") {
		t.Fatalf("refusing to run authorization catalog tests against database %q", databaseName)
	}

	roleNames := map[string]string{
		"admin": "Admin",
		"pembina": "Pembina",
		"ketua_osis": "Ketua OSIS",
		"wakil_ketua_osis": "Wakil Ketua OSIS",
		"sekretaris": "Sekretaris",
		"bendahara": "Bendahara",
		"anggota": "Anggota",
		"calon_anggota": "Calon Anggota",
	}
	for roleCode, expectedName := range roleNames {
		var name string
		var system bool
		if err := db.QueryRowContext(ctx, `
			SELECT name, is_system
			FROM access.roles
			WHERE role_code = $1
		`, roleCode).Scan(&name, &system); err != nil {
			t.Errorf("role %q missing: %v", roleCode, err)
			continue
		}
		if name != expectedName || !system {
			t.Errorf("role %q name=%q is_system=%v, want name=%q and system=true",
				roleCode, name, system, expectedName)
		}
	}

	delegable := map[string]bool{
		"proposal.approve.stage": true,
		"proposal.approve.final": false,
		"finance.approve.final": false,
		"finance.disburse": false,
		"account.recover": false,
		"access.role_assignment.manage": false,
	}
	for permissionCode, expectedDelegable := range delegable {
		var isDelegable bool
		if err := db.QueryRowContext(ctx, `
			SELECT is_delegable
			FROM access.permissions
			WHERE permission_code = $1
		`, permissionCode).Scan(&isDelegable); err != nil {
			t.Errorf("permission %q missing: %v", permissionCode, err)
			continue
		}
		if isDelegable != expectedDelegable {
			t.Errorf("permission %q is_delegable=%v, want %v", permissionCode, isDelegable, expectedDelegable)
		}
	}

	// Role-permission links are asserted separately by the M1.6.4 baseline test.

	var invalidDelegableCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM access.permissions
		WHERE permission_code IN ('proposal.approve.final', 'finance.approve.final')
		  AND is_delegable = TRUE
	`).Scan(&invalidDelegableCount); err != nil {
		t.Fatal(err)
	}
	if invalidDelegableCount != 0 {
		t.Fatalf("found %d final approval permissions incorrectly marked delegable", invalidDelegableCount)
	}

	var permissionCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM access.permissions
		WHERE permission_code IN (
			'proposal.read', 'finance.read', 'member.read',
			'recruitment.apply', 'audit.read'
		)
	`).Scan(&permissionCount); err != nil {
		t.Fatal(err)
	}
	if permissionCount != 5 {
		t.Fatalf("core permission catalog entries = %d, want 5", permissionCount)
	}
}


func TestOrganizationCatalogIsScopedAndCandidateSearchIsEligible(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var periodID string
	err := f.db.QueryRowContext(ctx, "SELECT id::text FROM organization.periods WHERE status='active' LIMIT 1").Scan(&periodID)
	if errors.Is(err, sql.ErrNoRows) {
		code := "catalog_active_" + time.Now().Format("150405.000000000")
		_, err = f.db.ExecContext(ctx, "INSERT INTO organization.periods (period_code,name,starts_on,status) VALUES ($1,$1,CURRENT_DATE,'active') ON CONFLICT (status) WHERE status='active' DO NOTHING", code)
		if err != nil { t.Fatalf("ensure active test period: %v",err) }
		err = f.db.QueryRowContext(ctx, "SELECT id::text FROM organization.periods WHERE status='active' LIMIT 1").Scan(&periodID)
	}
	if err != nil { t.Fatalf("resolve active test period: %v",err) }
	divisionID := f.divisionInPeriod(t, periodID)
	otherPeriodID, _ := f.periodAndDivision(t, "organization_catalog_other")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)

	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }

	periods, err := service.ListManageablePeriods(ctx, f.userID)
	if err != nil { t.Fatalf("ListManageablePeriods: %v", err) }
	if len(periods) != 1 || periods[0].ID != periodID {
		t.Fatalf("period catalog leaked or omitted periods: %+v", periods)
	}
	divisions, err := service.ListManageableDivisions(ctx, f.userID, periodID)
	if err != nil { t.Fatalf("ListManageableDivisions: %v", err) }
	foundDivision := false
	for _, division := range divisions {
		if division.PeriodID != periodID {
			t.Fatalf("division catalog leaked another period: %+v", division)
		}
		if division.ID == divisionID { foundDivision = true }
	}
	if !foundDivision {
		t.Fatalf("manageable division %s missing from catalog: %+v", divisionID, divisions)
	}
	candidates, err := service.SearchAssignmentCandidates(ctx, f.userID,
		Scope{Type: ScopePeriod, PeriodID: periodID}, "Assignment Target", 100, 0)
	if err != nil { t.Fatalf("SearchAssignmentCandidates: %v", err) }
	foundCandidate := false
	for _, candidate := range candidates.Items {
		if candidate.UserID == targetID { foundCandidate = true }
	}
	if !foundCandidate {
		t.Fatalf("target candidate %s missing from search: %+v", targetID, candidates.Items)
	}
	if _, err := service.ListManageableDivisions(ctx, f.userID, otherPeriodID); !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("out-of-scope division catalog error=%v, want ErrAssignmentDenied", err)
	}
	if _, err := service.SearchAssignmentCandidates(ctx, f.userID,
		Scope{Type: ScopePeriod, PeriodID: otherPeriodID}, "Assignment", 10, 0); !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("out-of-scope candidate search error=%v, want ErrAssignmentDenied", err)
	}
	if _, err := service.SearchAssignmentCandidates(ctx, f.userID,
		Scope{Type: ScopePeriod, PeriodID: periodID}, "x", 10, 0); !errors.Is(err, ErrInvalidAssignment) {
		t.Fatalf("short candidate search query error=%v, want ErrInvalidAssignment", err)
	}
}

func TestOrganizationCatalogHTTPRequiresSessionAndUsesNoStore(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "organization_catalog_http")
	enableRoleAssignmentManagement(t, f, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	handler, err := NewAssignmentHTTPHandler(service,
		assignmentSessionStub{principal: session.Principal{UserID: f.userID}},
		func(next http.Handler) http.Handler { return next })
	if err != nil { t.Fatal(err) }
	mux := http.NewServeMux()
	handler.Register(mux)

	missing := httptest.NewRequest(http.MethodGet, "/api/v1/admin/catalog/periods", nil)
	missingResponse := httptest.NewRecorder()
	mux.ServeHTTP(missingResponse, missing)
	if missingResponse.Code != http.StatusUnauthorized {
		t.Fatalf("missing session status=%d, want %d", missingResponse.Code, http.StatusUnauthorized)
	}
	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/admin/catalog/assignment-candidates?period_id="+periodID+"&q=Assignment", nil)
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("candidate catalog status=%d body=%s, want %d", response.Code, response.Body.String(), http.StatusOK)
	}
	if !strings.Contains(response.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("catalog cache policy=%q, want no-store", response.Header().Get("Cache-Control"))
	}
}

func TestSearchAssignmentCandidatesRejectsInvalidPaginationAndQuery(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "catalog_search_boundaries")
	enableRoleAssignmentManagement(t, f, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		query string
		limit int
		offset int
	}{
		{name: "short query", query: "x", limit: defaultCatalogLimit},
		{name: "query too long", query: strings.Repeat("a", 81), limit: defaultCatalogLimit},
		{name: "negative limit", query: "member", limit: -1},
		{name: "limit above maximum", query: "member", limit: maxCatalogLimit + 1},
		{name: "negative offset", query: "member", limit: defaultCatalogLimit, offset: -1},
		{name: "offset above maximum", query: "member", limit: defaultCatalogLimit, offset: 10001},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := service.SearchAssignmentCandidates(context.Background(), f.userID,
				Scope{Type: ScopePeriod, PeriodID: periodID}, testCase.query, testCase.limit, testCase.offset)
			if !errors.Is(err, ErrInvalidAssignment) {
				t.Fatalf("SearchAssignmentCandidates error=%v, want ErrInvalidAssignment", err)
			}
		})
	}
}

func TestOrganizationCatalogHTTPRejectsMalformedPagination(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "organization_catalog_http_pagination")
	enableRoleAssignmentManagement(t, f, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewAssignmentHTTPHandler(service,
		assignmentSessionStub{principal: session.Principal{UserID: f.userID}},
		func(next http.Handler) http.Handler { return next })
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	for _, raw := range []string{"abc", "1.5", "--1"} {
		t.Run(raw, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet,
				"/api/v1/admin/catalog/assignment-candidates?period_id="+periodID+"&q=member&limit="+raw, nil)
			request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("pagination status=%d body=%s, want %d", response.Code, response.Body.String(), http.StatusBadRequest)
			}
		})
	}
}
