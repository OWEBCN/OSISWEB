package operations

import (
 "database/sql"
 "fmt"
 "testing"
)

type issueTestRow []any
func (r issueTestRow) Scan(dest ...any) error {
 if len(r)!=len(dest) { return fmt.Errorf("scan arity %d != %d",len(r),len(dest)) }
 for i, value := range r {
  switch target := dest[i].(type) {
  case *string:
   v, ok := value.(string); if !ok { return fmt.Errorf("column %d is not string",i) }; *target=v
  case *sql.NullString:
   if value==nil { target.Valid=false; continue }
   v, ok := value.(string); if !ok { return fmt.Errorf("column %d is not nullable string",i) }; target.String=v; target.Valid=true
  default: return fmt.Errorf("unsupported scan target %T",dest[i])
  }
 }
 return nil
}

func TestScanIssueNullableFields(t *testing.T) {
 t.Run("null owner and resolution",func(t *testing.T){
  got,err:=scanIssue(issueTestRow{"issue-1","Title","Description","high","open",nil,"Follow up",nil,"2026-12-23T00:00:00Z"})
  if err!=nil { t.Fatal(err) }
  if got.OwnerMembershipID!=nil { t.Fatalf("owner=%v, want nil",got.OwnerMembershipID) }
  if got.ResolvedAt!=nil { t.Fatalf("resolvedAt=%v, want nil",got.ResolvedAt) }
 })
 t.Run("present owner and resolution",func(t *testing.T){
  got,err:=scanIssue(issueTestRow{"issue-2","Title","Description","high","resolved","membership-1","Follow up","2026-12-22T00:00:00Z","2026-12-23T00:00:00Z"})
  if err!=nil { t.Fatal(err) }
  if got.OwnerMembershipID==nil || *got.OwnerMembershipID!="membership-1" { t.Fatalf("owner=%v, want membership-1",got.OwnerMembershipID) }
  if got.ResolvedAt==nil || *got.ResolvedAt!="2026-12-22T00:00:00Z" { t.Fatalf("resolvedAt=%v, want timestamp",got.ResolvedAt) }
 })
}