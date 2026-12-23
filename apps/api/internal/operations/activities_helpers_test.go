package operations

import "testing"

func TestActivityNormalizationHelpers(t *testing.T) {
 t.Run("oneOf", func(t *testing.T) {
  if !oneOf("incoming", "incoming", "outgoing") { t.Fatal("allowed value rejected") }
  if oneOf("unknown", "incoming", "outgoing") { t.Fatal("unknown value accepted") }
 })
 t.Run("nullIfBlank", func(t *testing.T) {
  if got := nullIfBlank("  "); got != nil { t.Fatalf("blank=%v, want nil", got) }
  if got := nullIfBlank("  title  "); got != "title" { t.Fatalf("trimmed=%v, want title", got) }
 })
 t.Run("nullableUUID", func(t *testing.T) {
  if got := nullableUUID(nil); got != nil { t.Fatalf("nil=%v, want nil", got) }
  blank := "  "
  if got := nullableUUID(&blank); got != nil { t.Fatalf("blank=%v, want nil", got) }
  id := "11111111-1111-4111-8111-111111111111"
  if got := nullableUUID(&id); got != id { t.Fatalf("id=%v, want %s", got, id) }
 })
 t.Run("defaultNeedStatus", func(t *testing.T) {
  if got := defaultNeedStatus(""); got != "needed" { t.Fatalf("empty status=%q", got) }
  if got := defaultNeedStatus("ordered"); got != "ordered" { t.Fatalf("explicit status=%q", got) }
 })
}