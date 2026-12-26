package member

import (
	"net/http/httptest"
	"testing"
)

func TestBoundedQueryIntRejectsRepeatedParameters(t *testing.T) {
	for _, target := range []string{
		"/members?limit=10&limit=20",
		"/members?offset=1&offset=2",
		"/members?limit=10&offset=1&offset=2",
	} {
		t.Run(target, func(t *testing.T) {
			req := httptest.NewRequest("GET", target, nil)
			key := "limit"
			if req.URL.Query().Get("offset") != "" {
				key = "offset"
			}
			if value, err := boundedQueryInt(req, key, 25, 1, 10000); err == nil {
				t.Fatalf("bounded query value %d unexpectedly accepted repeated parameter %q", value, key)
			}
		})
	}
}

func TestBoundedQueryIntPreservesSingleValueAndDefaultBehavior(t *testing.T) {
	tests := []struct {
		target string
		key string
		fallback int
		want int
	}{
		{target: "/members", key: "limit", fallback: 25, want: 25},
		{target: "/members?limit=50", key: "limit", fallback: 25, want: 50},
		{target: "/members?offset=0", key: "offset", fallback: 10, want: 0},
	}
	for _, test := range tests {
		t.Run(test.target, func(t *testing.T) {
			req := httptest.NewRequest("GET", test.target, nil)
			got, err := boundedQueryInt(req, test.key, test.fallback, 0, 100)
			if err != nil || got != test.want {
				t.Fatalf("bounded query=(%d,%v), want (%d,nil)", got, err, test.want)
			}
		})
	}
}
