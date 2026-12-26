package operations

import (
	"net/http/httptest"
	"testing"
)

func TestEligibleMembersListPaginationRejectsRepeatedParameters(t *testing.T) {
	for _, query := range []string{
		"?limit=10&limit=20",
		"?offset=1&offset=2",
		"?limit=10&offset=1&offset=2",
	} {
		t.Run(query, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/eligible-members"+query, nil)
			if limit, offset, ok := eligibleMembersListPagination(req); ok {
				t.Fatalf("pagination=(%d,%d,true) unexpectedly accepted repeated parameters", limit, offset)
			}
		})
	}
}
