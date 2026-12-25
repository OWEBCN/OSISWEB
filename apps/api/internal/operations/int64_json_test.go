package operations

import (
	"encoding/json"
	"testing"
)

func TestInt64JSONAcceptsLegacyNumbersAndExactDecimalStrings(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want int64
	}{
		{name: "legacy integer", raw: `123`, want: 123},
		{name: "exact value above JavaScript safe integer", raw: `"9007199254740993"`, want: 9007199254740993},
		{name: "maximum signed BIGINT string", raw: `"9223372036854775807"`, want: 9223372036854775807},
		{name: "minimum signed BIGINT", raw: `-9223372036854775808`, want: -9223372036854775808},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got int64JSON
			if err := json.Unmarshal([]byte(test.raw), &got); err != nil {
				t.Fatalf("unmarshal %s: %v", test.raw, err)
			}
			if int64(got) != test.want {
				t.Fatalf("value = %d, want %d", got, test.want)
			}
		})
	}
}

func TestInt64JSONRejectsOverflowAndNonIntegerValues(t *testing.T) {
	for _, raw := range []string{
		`"9223372036854775808"`,
		`"-9223372036854775809"`,
		`1.0`,
		`1e3`,
		`""`,
		`" 1"`,
		`null`,
		`true`,
		`[]`,
	} {
		t.Run(raw, func(t *testing.T) {
			var got int64JSON
			if err := json.Unmarshal([]byte(raw), &got); err == nil {
				t.Fatalf("accepted invalid BIGINT input %s as %d", raw, got)
			}
		})
	}
}
