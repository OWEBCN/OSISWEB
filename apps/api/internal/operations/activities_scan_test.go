package operations

import (
 "database/sql"
 "fmt"
 "testing"
)

type activityTestRow []any
func (r activityTestRow) Scan(dest ...any) error {
 if len(r)!=len(dest) { return fmt.Errorf("scan arity %d != %d",len(r),len(dest)) }
 for i,value:=range r {
  switch target:=dest[i].(type) {
  case *string:
   v,ok:=value.(string); if !ok { return fmt.Errorf("column %d is not string",i) }; *target=v
  case *int:
   v,ok:=value.(int); if !ok { return fmt.Errorf("column %d is not int",i) }; *target=v
  case *sql.NullString:
   if value==nil { target.Valid=false; continue }
   v,ok:=value.(string); if !ok { return fmt.Errorf("column %d is not nullable string",i) }; target.String=v; target.Valid=true
  default: return fmt.Errorf("unsupported scan target %T",dest[i])
  }
 }
 return nil
}

func TestScanActivityNullableTimes(t *testing.T) {
 t.Run("null schedule",func(t *testing.T){
  got,err:=scanActivity(activityTestRow{"activity-1","proker-1","Title","Concept",nil,nil,"Venue","planned",0,"2026-12-23T00:00:00Z"})
  if err!=nil { t.Fatal(err) }
  if got.StartsAt!=nil || got.EndsAt!=nil { t.Fatalf("schedule=(%v,%v), want nil",got.StartsAt,got.EndsAt) }
 })
 t.Run("present schedule",func(t *testing.T){
  starts,ends:="2026-12-23T09:00:00Z","2026-12-23T10:00:00Z"
  got,err:=scanActivity(activityTestRow{"activity-2","proker-1","Title","Concept",starts,ends,"Venue","planned",50,"2026-12-23T00:00:00Z"})
  if err!=nil { t.Fatal(err) }
  if got.StartsAt==nil || *got.StartsAt!=starts { t.Fatalf("startsAt=%v, want %s",got.StartsAt,starts) }
  if got.EndsAt==nil || *got.EndsAt!=ends { t.Fatalf("endsAt=%v, want %s",got.EndsAt,ends) }
 })
}