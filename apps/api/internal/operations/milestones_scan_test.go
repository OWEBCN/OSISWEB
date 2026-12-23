package operations

import (
 "database/sql"
 "fmt"
 "testing"
)

type milestoneTestRow []any
func (r milestoneTestRow) Scan(dest ...any) error {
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

func TestScanMilestoneNullableDates(t *testing.T) {
 t.Run("optional dates are null",func(t *testing.T){
  got,err:=scanMilestone(milestoneTestRow{"milestone-1","proker-1","Title","Description",nil,nil,"not_started",0,nil,"2026-12-23T00:00:00Z"})
  if err!=nil { t.Fatal(err) }
  if got.StartsOn!=nil || got.DueOn!=nil || got.CompletedAt!=nil { t.Fatalf("optional dates=(%v,%v,%v), want nil",got.StartsOn,got.DueOn,got.CompletedAt) }
  if got.DependsOn==nil || len(got.DependsOn)!=0 { t.Fatalf("DependsOn=%v, want initialized empty slice",got.DependsOn) }
 })
 t.Run("optional dates are populated",func(t *testing.T){
  starts,due,completed:="2026-12-01","2026-12-20","2026-12-21T00:00:00Z"
  got,err:=scanMilestone(milestoneTestRow{"milestone-2","proker-1","Title","Description",starts,due,"completed",1,completed,"2026-12-23T00:00:00Z"})
  if err!=nil { t.Fatal(err) }
  if got.StartsOn==nil || *got.StartsOn!=starts { t.Fatalf("StartsOn=%v",got.StartsOn) }
  if got.DueOn==nil || *got.DueOn!=due { t.Fatalf("DueOn=%v",got.DueOn) }
  if got.CompletedAt==nil || *got.CompletedAt!=completed { t.Fatalf("CompletedAt=%v",got.CompletedAt) }
 })
}