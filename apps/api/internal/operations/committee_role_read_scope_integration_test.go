package operations

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type committeeReadScopeSession struct {
	userID string
}

func (s committeeReadScopeSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "committee-read-scope-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func createCommitteeReadActor(t *testing.T, db *sql.DB, suffix string) (string, string) {
	t.Helper()
	ctx := context.Background()
	var memberID, userID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.members(full_name,status)
		VALUES($1,'active')
		RETURNING id::text
	`, "Committee scope actor "+suffix).Scan(&memberID); err != nil {
		t.Fatalf("create committee read member: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(member_id,username,password_hash,status)
		VALUES($1::uuid,$2,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, memberID, "committee_"+suffix).Scan(&userID); err != nil {
		t.Fatalf("create committee read user: %v", err)
	}
	return memberID, userID
}

func createCommitteeReadMembership(t *testing.T, db *sql.DB, memberID, periodID string) string {
	t.Helper()
	var membershipID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO organization.memberships(member_id,period_id,status,starts_on)
		VALUES($1::uuid,$2::uuid,'active',CURRENT_DATE)
		RETURNING id::text
	`, memberID, periodID).Scan(&membershipID); err != nil {
		t.Fatalf("create committee read membership: %v", err)
	}
	return membershipID
}

func assignCommitteeProjectRead(t *testing.T, db *sql.DB, suffix string, assignments ...struct{ userID, periodID string }) {
	t.Helper()
	ctx := context.Background()
	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Committee and Proker role read test')
		RETURNING id::text
	`, "cpr_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create committee read role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='proker.read'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve Proker read permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only Proker read permission: %v", err)
	}
	for _, assignment := range assignments {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, assignment.userID, roleID, assignment.periodID); err != nil {
			t.Fatalf("assign Proker read permission in exact period: %v", err)
		}
	}
}

func callCommitteeReadRoute(t *testing.T, db *sql.DB, userID string, authenticated bool, path string) *httptest.ResponseRecorder {
	t.Helper()
	handler, err := NewHandler(
		db,
		committeeReadScopeSession{userID: userID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create committee read operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodGet, path, strings.NewReader(""))
	if authenticated {
		request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "committee-read-scope-integration-session"})
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	return response
}

func TestProkerRolesAndCommitteeReadsEnforceExactProjectPeriodScope(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	periodA := createPeriodLockFixture(t, db, "draft")
	periodB := createPeriodLockFixture(t, db, "draft")
	memberA, actorA := createCommitteeReadActor(t, db, suffix+"_a")
	memberB, actorB := createCommitteeReadActor(t, db, suffix+"_b")
	membershipA := createCommitteeReadMembership(t, db, memberA, periodA)
	membershipB := createCommitteeReadMembership(t, db, memberB, periodB)
	projectA := createProjectPeriodLockFixture(t, db, periodA)
	projectB := createProjectPeriodLockFixture(t, db, periodB)

	var sectionA, sectionB string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.committee_sections(proker_id,name,description,sort_order)
		VALUES($1::uuid,'Project A section','Private section A',1)
		RETURNING id::text
	`, projectA).Scan(&sectionA); err != nil {
		t.Fatalf("create Project A committee section: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.committee_sections(proker_id,name,description,sort_order)
		VALUES($1::uuid,'Project B section','Private section B',1)
		RETURNING id::text
	`, projectB).Scan(&sectionB); err != nil {
		t.Fatalf("create Project B committee section: %v", err)
	}
	var committeeMemberA, committeeMemberB, prokerRoleA, prokerRoleB string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.committee_members(proker_id,period_id,membership_id,section_id,role_label,assigned_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'A committee chair',$5::uuid)
		RETURNING id::text
	`, projectA, periodA, membershipA, sectionA, actorA).Scan(&committeeMemberA); err != nil {
		t.Fatalf("create Project A committee member: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.committee_members(proker_id,period_id,membership_id,section_id,role_label,assigned_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'B committee chair',$5::uuid)
		RETURNING id::text
	`, projectB, periodB, membershipB, sectionB, actorB).Scan(&committeeMemberB); err != nil {
		t.Fatalf("create Project B committee member: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.proker_roles(proker_id,period_id,membership_id,role_code,assigned_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,'ketua_pelaksana',$4::uuid)
		RETURNING id::text
	`, projectA, periodA, membershipA, actorA).Scan(&prokerRoleA); err != nil {
		t.Fatalf("create Project A Proker role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.proker_roles(proker_id,period_id,membership_id,role_code,assigned_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,'ketua_pelaksana',$4::uuid)
		RETURNING id::text
	`, projectB, periodB, membershipB, actorB).Scan(&prokerRoleB); err != nil {
		t.Fatalf("create Project B Proker role: %v", err)
	}
	assignCommitteeProjectRead(t, db, suffix,
		struct{ userID, periodID string }{actorA, periodA},
		struct{ userID, periodID string }{actorB, periodB},
	)
	for _, item := range []struct{ actor, project, period string }{
		{actorA, projectA, periodA},
		{actorB, projectB, periodB},
	} {
		decision, err := authz.NewService(db).Authorize(ctx, item.actor, "proker.read", authz.Scope{Type: authz.ScopeProject, ProjectID: item.project})
		if err != nil || !decision.Allowed {
			t.Fatalf("preflight Proker project read denied: project=%s period=%s actor=%s decision=%+v err=%v", item.project, item.period, item.actor, decision, err)
		}
	}

	rolesPathA := "/api/v1/operations/prokers/" + projectA + "/roles"
	rolesPathB := "/api/v1/operations/prokers/" + projectB + "/roles"
	committeePathA := "/api/v1/operations/prokers/" + projectA + "/committee"
	committeePathB := "/api/v1/operations/prokers/" + projectB + "/committee"

	rolesA := callCommitteeReadRoute(t, db, actorA, true, rolesPathA)
	if rolesA.Code != http.StatusOK {
		t.Fatalf("Project A roles status=%d body=%s, want 200", rolesA.Code, rolesA.Body.String())
	}
	if got := rolesA.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Project A roles Cache-Control=%q, want no-store", got)
	}
	var rolePayload struct {
		Items []struct {
			ID         string `json:"id"`
			Membership string `json:"membership_id"`
			MemberName string `json:"member_name"`
			RoleCode   string `json:"role_code"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rolesA.Body.Bytes(), &rolePayload); err != nil {
		t.Fatalf("decode Project A roles: %v", err)
	}
	if len(rolePayload.Items) != 1 || rolePayload.Items[0].ID != prokerRoleA ||
		rolePayload.Items[0].Membership != membershipA || rolePayload.Items[0].MemberName != "Committee scope actor "+suffix+"_a" ||
		rolePayload.Items[0].RoleCode != "ketua_pelaksana" {
		t.Fatalf("Project A roles contain foreign or unexpected records: %+v", rolePayload.Items)
	}
	if strings.Contains(rolesA.Body.String(), prokerRoleB) || strings.Contains(rolesA.Body.String(), "Committee scope actor "+suffix+"_b") {
		t.Fatalf("Project A roles disclosed Project B data: %s", rolesA.Body.String())
	}

	committeeA := callCommitteeReadRoute(t, db, actorA, true, committeePathA)
	if committeeA.Code != http.StatusOK {
		t.Fatalf("Project A committee status=%d body=%s, want 200", committeeA.Code, committeeA.Body.String())
	}
	if got := committeeA.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Project A committee Cache-Control=%q, want no-store", got)
	}
	var committeePayload struct {
		Sections []struct {
			ID       string `json:"id"`
			ProkerID string `json:"proker_id"`
			Name     string `json:"name"`
		} `json:"sections"`
		Members []struct {
			ID         string `json:"id"`
			ProkerID   string `json:"proker_id"`
			Membership string `json:"membership_id"`
			MemberName string `json:"member_name"`
			SectionID  *string `json:"section_id"`
		} `json:"members"`
	}
	if err := json.Unmarshal(committeeA.Body.Bytes(), &committeePayload); err != nil {
		t.Fatalf("decode Project A committee: %v", err)
	}
	if len(committeePayload.Sections) != 1 || committeePayload.Sections[0].ID != sectionA ||
		committeePayload.Sections[0].ProkerID != projectA || committeePayload.Sections[0].Name != "Project A section" {
		t.Fatalf("Project A section projection mismatch: %+v", committeePayload.Sections)
	}
	if len(committeePayload.Members) != 1 || committeePayload.Members[0].ID != committeeMemberA ||
		committeePayload.Members[0].ProkerID != projectA || committeePayload.Members[0].Membership != membershipA ||
		committeePayload.Members[0].MemberName != "Committee scope actor "+suffix+"_a" ||
		committeePayload.Members[0].SectionID == nil || *committeePayload.Members[0].SectionID != sectionA {
		t.Fatalf("Project A committee member projection mismatch: %+v", committeePayload.Members)
	}
	if strings.Contains(committeeA.Body.String(), committeeMemberB) || strings.Contains(committeeA.Body.String(), sectionB) ||
		strings.Contains(committeeA.Body.String(), "Committee scope actor "+suffix+"_b") {
		t.Fatalf("Project A committee disclosed Project B data: %s", committeeA.Body.String())
	}

	for _, tc := range []struct{ name, path string }{
		{"roles", rolesPathB},
		{"committee", committeePathB},
	} {
		response := callCommitteeReadRoute(t, db, actorA, true, tc.path)
		if response.Code != http.StatusForbidden {
			t.Fatalf("Project A actor reading Project B %s status=%d body=%s, want 403", tc.name, response.Code, response.Body.String())
		}
		if strings.Contains(response.Body.String(), prokerRoleB) || strings.Contains(response.Body.String(), committeeMemberB) ||
			strings.Contains(response.Body.String(), "Committee scope actor "+suffix+"_b") {
			t.Fatalf("unrelated-period %s response disclosed Project B data: %s", tc.name, response.Body.String())
		}
	}
	if response := callCommitteeReadRoute(t, db, actorB, true, rolesPathB); response.Code != http.StatusOK {
		t.Fatalf("Project B exact-period role read status=%d body=%s, want 200", response.Code, response.Body.String())
	}
	if response := callCommitteeReadRoute(t, db, actorB, true, committeePathB); response.Code != http.StatusOK {
		t.Fatalf("Project B exact-period committee read status=%d body=%s, want 200", response.Code, response.Body.String())
	}
	if response := callCommitteeReadRoute(t, db, "", false, rolesPathA); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous project role read status=%d body=%s, want 401", response.Code, response.Body.String())
	}
	if response := callCommitteeReadRoute(t, db, "", false, committeePathA); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous committee read status=%d body=%s, want 401", response.Code, response.Body.String())
	}
}
