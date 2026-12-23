package authz

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestListRoleAssignmentsIsScopedAndReturnsHistory(t *testing.T) {
	f := newFixture(t)
	periodA, divisionA := f.periodAndDivision(t, "assignment_list_a")
	periodB, _ := f.periodAndDivision(t, "assignment_list_b")
	enableRoleAssignmentManagement(t, f, periodA)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodA)

	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	assignmentID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodA},
		Reason: "Verified membership for role assignment list integration test.",
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
		Scope: Scope{Type: ScopePeriod, PeriodID: periodA},
		Status: "active",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 || result.Items[0].AssignmentID != assignmentID ||
		result.Items[0].UserID != targetID || result.Items[0].RoleCode != "anggota" {
		t.Fatalf("unexpected assignment list: %+v", result)
	}
	if result.Limit != defaultAssignmentListLimit || result.Offset != 0 {
		t.Fatalf("unexpected pagination metadata: %+v", result)
	}

	// A division-scoped manager sees period-wide assignments and assignments
	// for that exact division, never assignments from another division.
	divisionResult, err := service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
		Scope: Scope{Type: ScopeDivision, PeriodID: periodA, DivisionID: divisionA},
		Status: "all",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(divisionResult.Items) != 1 {
		t.Fatalf("division list leaked unrelated assignments or omitted period role: %+v", divisionResult)
	}

	_, err = service.ListRoleAssignments(ctx, f.userID, RoleAssignmentListFilter{
		Scope: Scope{Type: ScopePeriod, PeriodID: periodB},
	})
	if !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("out-of-scope list error=%v, want ErrAssignmentDenied", err)
	}
}

func TestAssignmentHTTPListRequiresSessionAndValidScope(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_list_http")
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

	missing := httptest.NewRequest(http.MethodGet, "/api/v1/admin/role-assignments?period_id="+periodID, nil)
	missingResponse := httptest.NewRecorder()
	mux.ServeHTTP(missingResponse, missing)
	if missingResponse.Code != http.StatusUnauthorized {
		t.Fatalf("missing session status=%d, want %d", missingResponse.Code, http.StatusUnauthorized)
	}

	invalid := httptest.NewRequest(http.MethodGet, "/api/v1/admin/role-assignments?period_id=bad", nil)
	invalid.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid scope status=%d body=%s, want %d", invalidResponse.Code, invalidResponse.Body.String(), http.StatusBadRequest)
	}

	valid := httptest.NewRequest(http.MethodGet, "/api/v1/admin/role-assignments?period_id="+periodID+"&status=all&limit=20", nil)
	valid.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
	validResponse := httptest.NewRecorder()
	mux.ServeHTTP(validResponse, valid)
	if validResponse.Code != http.StatusOK {
		t.Fatalf("valid list status=%d body=%s, want %d", validResponse.Code, validResponse.Body.String(), http.StatusOK)
	}
	if !strings.Contains(validResponse.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("list response cache policy=%q, want no-store", validResponse.Header().Get("Cache-Control"))
	}
}


func TestListRoleAssignmentsRejectsInvalidFiltersAndPagination(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_list_boundaries")
	enableRoleAssignmentManagement(t, f, periodID)

	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	base := RoleAssignmentListFilter{
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Status: "active",
		Limit: defaultAssignmentListLimit,
	}

	cases := []struct {
		name string
		mutate func(*RoleAssignmentListFilter)
	}{
		{name: "unknown status", mutate: func(filter *RoleAssignmentListFilter) { filter.Status = "pending" }},
		{name: "negative limit", mutate: func(filter *RoleAssignmentListFilter) { filter.Limit = -1 }},
		{name: "limit above maximum", mutate: func(filter *RoleAssignmentListFilter) { filter.Limit = maxAssignmentListLimit + 1 }},
		{name: "negative offset", mutate: func(filter *RoleAssignmentListFilter) { filter.Offset = -1 }},
		{name: "offset above maximum", mutate: func(filter *RoleAssignmentListFilter) { filter.Offset = 10001 }},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			filter := base
			testCase.mutate(&filter)
			if _, err := service.ListRoleAssignments(context.Background(), f.userID, filter); !errors.Is(err, ErrInvalidAssignment) {
				t.Fatalf("ListRoleAssignments error=%v, want ErrInvalidAssignment", err)
			}
		})
	}
}
