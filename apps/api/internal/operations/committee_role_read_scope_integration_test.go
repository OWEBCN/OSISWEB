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

type committeeRoleReadScopeSession struct{ userID string }

func (s committeeRoleReadScopeSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "committee-role-read-scope-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func createCommitteeRoleReadActor(t *testing.T, db *sql.DB, label, suffix string) string {
	t.Helper()
	var id string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, label+"_"+suffix).Scan(&id); err != nil {
		t.Fatalf("create actor %s: %v", label, err)
	}
	return id
}

func assignCommitteeRoleRead(t *testing.T, db *sql.DB, suffix string, assignments ...struct{ userID, periodID string }) {
	t.Helper()
	var roleID, permissionID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Committee and Proker-role read integration role')
		RETURNING id::text
	`, "prokerread_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create Proker read role: %v", err)
	}
	if err := db.QueryRowContext(context.Background(), `
		SELECT id::text FROM access.permissions WHERE permission_code='proker.read'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve proker.read permission: %v", err)
	}
	if _, err := db.ExecContext(context.Background(), `
		INSERT INTO access.role_permissions(role_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test-only proker.read: %v", err)
	}
	for _, assignment := range assignments {
		if _, err := db.ExecContext(context.Background(), `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, assignment.userID, roleID, assignment.periodID); err != nil {
			t.Fatalf("assign proker.read to exact period: %v", err)
		}
	}
}

func createCommitteeRoleReadFixture(t *testing.T, db *sql.DB, projectID, periodID, suffix, label string) (membershipID, sectionID, committeeMemberID, roleID string) {
	t.Helper()
	ctx := context.Background()
	var memberID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.members(full_name,status,member_number)
		VALUES($1,'active',$2)
		RETURNING id::text
	`, label+" confidential member", "committee_"+suffix).Scan(&memberID); err != nil {
		t.Fatalf("create committee member record: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.memberships(member_id,period_id,status,starts_on)
		VALUES($1::uuid,$2::uuid,'active',CURRENT_DATE)
		RETURNING id::text
	`, memberID, periodID).Scan(&membershipID); err != nil {
		t.Fatalf("create committee membership: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.committee_sections(proker_id,name,description,sort_order)
		VALUES($1::uuid,$2,'Private section fixture',1)
		RETURNING id::text
	`, projectID, label+" private committee").Scan(&sectionID); err != nil {
		t.Fatalf("create committee section: %v", err)
	}
	actorID := createCommitteeRoleReadActor(t, db, "committee_assignment_actor", suffix)
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.committee_members(
			proker_id,period_id,membership_id,section_id,role_label,is_person_in_charge,assigned_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Confidential project role',TRUE,$5::uuid)
		RETURNING id::text
	`, projectID, periodID, membershipID, sectionID, actorID).Scan(&committeeMemberID); err != nil {
		t.Fatalf("create committee assignment: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.proker_roles(proker_id,period_id,membership_id,role_code,assigned_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,'ketua_pelaksana',$4::uuid)
		RETURNING id::text
	`, projectID, periodID, membershipID, actorID).Scan(&roleID); err != nil {
		t.Fatalf("create Proker role assignment: %v", err)
	}
	_ = ctx
	return membershipID, sectionID, committeeMemberID, roleID
}

func callCommitteeRoleRead(t *testing.T, db *sql.DB, userID string, authenticated bool, path string) *httptest.ResponseRecorder {
	t.Helper()
	handler, err := NewHandler(
		db,
		committeeRoleReadScopeSession{userID: userID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if authenticated {
		request.AddCookie(&http.Cookie{
			Name: session.CookieName, Value: "committee-role-read-scope-integration-session",
		})
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	return response
}

func TestProkerCommitteeAndRoleReadsEnforceExactProjectScope(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	actorA := createCommitteeRoleReadActor(t, db, "committee_read_actor_a", suffix)
	actorB := createCommitteeRoleReadActor(t, db, "committee_read_actor_b", suffix)
	periodA := createPeriodLockFixture(t, db, "draft")
	periodB := createPeriodLockFixture(t, db, "draft")
	projectA := createProjectPeriodLockFixture(t, db, periodA)
	projectB := createProjectPeriodLockFixture(t, db, periodB)

	_, sectionA, committeeA, roleA := createCommitteeRoleReadFixture(t, db, projectA, periodA, suffix+"_a", "Project A")
	_, sectionB, committeeB, roleB := createCommitteeRoleReadFixture(t, db, projectB, periodB, suffix+"_b", "Project B")
	assignCommitteeRoleRead(t, db, suffix,
		struct{ userID, periodID string }{actorA, periodA},
		struct{ userID, periodID string }{actorB, periodB},
	)
	decision, err := authz.NewService(db).Authorize(ctx, actorA, "proker.read", authz.Scope{Type: authz.ScopeProject, ProjectID: projectA})
	if err != nil || !decision.Allowed {
		t.Fatalf("committee project-scope authorization preflight denied: decision=%+v err=%v", decision, err)
	}

	committeePathA := "/api/v1/operations/prokers/" + projectA + "/committee"
	committee := callCommitteeRoleRead(t, db, actorA, true, committeePathA)
	if committee.Code != http.StatusOK {
		t.Fatalf("authorized committee read status=%d body=%s, want 200", committee.Code, committee.Body.String())
	}
	if got := committee.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("committee Cache-Control=%q, want no-store", got)
	}
	var committeePayload struct {
		Sections []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"sections"`
		Members []struct {
			ID         string `json:"id"`
			MemberName string `json:"member_name"`
			SectionID  string `json:"section_id"`
		} `json:"members"`
	}
	if err := json.Unmarshal(committee.Body.Bytes(), &committeePayload); err != nil {
		t.Fatalf("decode committee response: %v", err)
	}
	if len(committeePayload.Sections) != 1 || committeePayload.Sections[0].ID != sectionA ||
		len(committeePayload.Members) != 1 || committeePayload.Members[0].ID != committeeA ||
		committeePayload.Members[0].SectionID != sectionA ||
		!strings.Contains(committeePayload.Members[0].MemberName, "Project A confidential member") {
		t.Fatalf("committee response crossed project boundary or lost fixture: %+v", committeePayload)
	}
	if strings.Contains(committee.Body.String(), "Project B confidential") || strings.Contains(committee.Body.String(), sectionB) {
		t.Fatalf("committee response disclosed another project's data: %s", committee.Body.String())
	}

	rolesPathA := "/api/v1/operations/prokers/" + projectA + "/roles"
	roles := callCommitteeRoleRead(t, db, actorA, true, rolesPathA)
	if roles.Code != http.StatusOK {
		t.Fatalf("authorized Proker role read status=%d body=%s, want 200", roles.Code, roles.Body.String())
	}
	if got := roles.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Proker roles Cache-Control=%q, want no-store", got)
	}
	var rolePayload struct {
		Items []struct {
			ID       string `json:"id"`
			Membership string `json:"membership_id"`
			RoleCode string `json:"role_code"`
		} `json:"items"`
	}
	if err := json.Unmarshal(roles.Body.Bytes(), &rolePayload); err != nil {
		t.Fatalf("decode Proker roles: %v", err)
	}
	if len(rolePayload.Items) != 1 || rolePayload.Items[0].ID != roleA || rolePayload.Items[0].RoleCode != "ketua_pelaksana" {
		t.Fatalf("Proker role response crossed project boundary or lost fixture: %+v", rolePayload.Items)
	}
	if strings.Contains(roles.Body.String(), roleB) {
		t.Fatalf("Proker role response disclosed another project role: %s", roles.Body.String())
	}

	for _, route := range []string{"committee", "roles"} {
		denied := callCommitteeRoleRead(t, db, actorA, true, "/api/v1/operations/prokers/"+projectB+"/"+route)
		if denied.Code != http.StatusForbidden {
			t.Fatalf("unrelated-period %s read status=%d body=%s, want 403", route, denied.Code, denied.Body.String())
		}
		if strings.Contains(denied.Body.String(), "Project B confidential") ||
			strings.Contains(denied.Body.String(), committeeB) ||
			strings.Contains(denied.Body.String(), sectionB) ||
			strings.Contains(denied.Body.String(), roleB) {
			t.Fatalf("unrelated-period %s response disclosed private data: %s", route, denied.Body.String())
		}
	}
	otherOwner := callCommitteeRoleRead(t, db, actorB, true, "/api/v1/operations/prokers/"+projectB+"/committee")
	if otherOwner.Code != http.StatusOK {
		t.Fatalf("exact-period committee read status=%d body=%s, want 200", otherOwner.Code, otherOwner.Body.String())
	}
	anonymous := callCommitteeRoleRead(t, db, "", false, committeePathA)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous committee read status=%d body=%s, want 401", anonymous.Code, anonymous.Body.String())
	}
}
