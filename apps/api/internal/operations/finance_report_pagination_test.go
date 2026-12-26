package operations

import (
	"net/http/httptest"
	"testing"
)

func TestFinanceReportListPaginationDefaultsAndBounds(t *testing.T) {
	tests := []struct {
		name string
		query string
		wantLimit int
		wantOffset int
	}{
		{name: "defaults", query: "", wantLimit: 100, wantOffset: 0},
		{name: "minimum limit", query: "?limit=1", wantLimit: 1, wantOffset: 0},
		{name: "maximum limit and offset", query: "?limit=100&offset=10000", wantLimit: 100, wantOffset: 10000},
		{name: "independent offset", query: "?offset=25", wantLimit: 100, wantOffset: 25},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/reports"+test.query, nil)
			limit, offset, ok := financeReportListPagination(req)
			if !ok || limit != test.wantLimit || offset != test.wantOffset {
				t.Fatalf("pagination=(%d,%d,%v), want (%d,%d,true)", limit, offset, ok, test.wantLimit, test.wantOffset)
			}
		})
	}
}

func TestFinanceReportListPaginationRejectsOutOfRangeValues(t *testing.T) {
	for _, query := range []string{
		"?limit=0",
		"?limit=-1",
		"?limit=101",
		"?limit=not-a-number",
		"?offset=-1",
		"?offset=10001",
		"?offset=not-a-number",
	} {
		t.Run(query, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/reports"+query, nil)
			if limit, offset, ok := financeReportListPagination(req); ok {
				t.Fatalf("pagination=(%d,%d,true) unexpectedly accepted", limit, offset)
			}
		})
	}
}
