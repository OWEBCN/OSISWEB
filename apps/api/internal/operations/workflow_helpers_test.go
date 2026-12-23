package operations

import "testing"

func TestNullableStringValue(t *testing.T) {
 if got := nullableStringValue(""); got != nil { t.Fatalf("empty value=%v, want nil", got) }
 if got := nullableStringValue("division-1"); got != "division-1" { t.Fatalf("non-empty value=%v, want division-1", got) }
}