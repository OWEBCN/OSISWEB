package authz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestAssignmentHTTPRejectsMalformedAndUnsupportedScopeShapes(t *testing.T) {
	f := newFixture(t)
	periodID, divisionID := f.periodAndDivision(t, "assignment_scope_shape")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)

	assignments, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewAssignmentHTTPHandler(
		assignments,
		assignmentSessionStub{principal: session.Principal{UserID: f.userID}},
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	cases := []struct {
		name string
		body string
	}{
		{
			name: "period scope missing period identifier",
			body: "{\"target_user_id\":\"" + targetID + "\",\"role_code\":\"anggota\",\"scope_type\":\"period\",\"reason\":\"Malformed scope shape test.\"}",
		},
		{
			name: "period scope malformed period identifier",
			body: "{\"target_user_id\":\"" + targetID + "\",\"role_code\":\"anggota\",\"scope_type\":\"period\",\"period_id\":\"not-a-uuid\",\"reason\":\"Malformed scope shape test.\"}",
		},
		{
			name: "period scope with extra division identifier",
			body: "{\"target_user_id\":\"" + targetID + "\",\"role_code\":\"anggota\",\"scope_type\":\"period\",\"period_id\":\"" + periodID + "\",\"division_id\":\"" + divisionID + "\",\"reason\":\"Malformed scope shape test.\"}",
		},
		{
			name: "division scope missing division identifier",
			body: "{\"target_user_id\":\"" + targetID + "\",\"role_code\":\"anggota\",\"scope_type\":\"division\",\"period_id\":\"" + periodID + "\",\"reason\":\"Malformed scope shape test.\"}",
		},
		{
			name: "unsupported global scope",
			body: "{\"target_user_id\":\"" + targetID + "\",\"role_code\":\"anggota\",\"scope_type\":\"global\",\"reason\":\"Unsupported scope shape test.\"}",
		},
		{
			name: "unsupported project scope",
			body: "{\"target_user_id\":\"" + targetID + "\",\"role_code\":\"anggota\",\"scope_type\":\"project\",\"reason\":\"Unsupported scope shape test.\"}",
		},
		{
			name: "unknown project identifier field",
			body: "{\"target_user_id\":\"" + targetID + "\",\"role_code\":\"anggota\",\"scope_type\":\"period\",\"period_id\":\"" + periodID + "\",\"project_id\":\"550e8400-e29b-41d4-a716-446655440000\",\"reason\":\"Unknown scope field test.\"}",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost,
				"/api/v1/admin/role-assignments", strings.NewReader(testCase.body))
			request.Header.Set("Content-Type", "application/json")
			request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("scope shape status=%d body=%s, want 400", response.Code, response.Body.String())
			}
		})
	}

	var assignmentCount int
	if err := f.db.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM access.user_role_assignments WHERE user_id=$1::uuid AND role_id=(SELECT id FROM access.roles WHERE role_code='anggota') AND period_id=$2::uuid",
		targetID, periodID,
	).Scan(&assignmentCount); err != nil {
		t.Fatal(err)
	}
	if assignmentCount != 0 {
		t.Fatalf("malformed/unsupported scope attempts created %d assignments, want 0", assignmentCount)
	}
}
