package authz

import (
	"strings"
	"testing"
)

func TestValidAssignmentReasonEnforcesTrimmedUTF8ByteBoundaries(t *testing.T) {
	cases := []struct {
		name   string
		reason string
		want   bool
	}{
		{name: "empty", reason: "", want: false},
		{name: "whitespace only", reason: "          ", want: false},
		{name: "nine bytes", reason: "123456789", want: false},
		{name: "minimum ten bytes", reason: "1234567890", want: true},
		{name: "trimmed minimum", reason: " 1234567890 ", want: true},
		{name: "maximum five hundred bytes", reason: strings.Repeat("x", 500), want: true},
		{name: "over maximum", reason: strings.Repeat("x", 501), want: false},
		{name: "four two-byte characters", reason: strings.Repeat("é", 4), want: false},
		{name: "five two-byte characters", reason: strings.Repeat("é", 5), want: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := validAssignmentReason(testCase.reason); got != testCase.want {
				t.Fatalf("validAssignmentReason(%q)=%v, want %v", testCase.reason, got, testCase.want)
			}
		})
	}
}
