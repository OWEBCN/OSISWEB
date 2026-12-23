package authz

import (
	"context"
	"testing"
)

func TestListRoleAssignmentsAcceptsInclusivePaginationUpperBounds(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_list_pagination_upper_bounds")
	enableRoleAssignmentManagement(t, f, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }

	result, err := service.ListRoleAssignments(context.Background(), f.userID, RoleAssignmentListFilter{
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Status: "all",
		Limit: maxAssignmentListLimit,
		Offset: 10000,
	})
	if err != nil { t.Fatalf("list at inclusive pagination bounds: %v", err) }
	if len(result.Items) != 0 {
		t.Fatalf("upper-bound page unexpectedly returned records: %+v", result.Items)
	}
	if result.Limit != maxAssignmentListLimit || result.Offset != 10000 {
		t.Fatalf("pagination metadata=%+v, want limit=%d offset=10000",
			result, maxAssignmentListLimit)
	}
}
