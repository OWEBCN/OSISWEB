package operations

import (
 "database/sql"
 "testing"
)

type issueScanRow struct { values []any }
func (r issueScanRow) Scan(dest ...any) error {
 for i, value := range r.values {
  switch target := dest[i].(type) {
  case *string: *target = value.(string)
  case *sql.NullString:
   if value == nil { target.Valid = false } else { target.String = value.(string); target.Valid = true }
  }
 }
 return nil
}

func TestScanIssueNullableFields(t *testing.T) {
 row := issueScanRow{values: []any{
  "issue-1", "Title", "Description", "high", "open", nil, "Follow up", nil, "2026-12-23T00:00:00Z",
 }}
 got, err := scanIssue(row)
 if err != nil { t.Fatalf("scanIssue() error=%v", err) }
 if got.OwnerMembershipID != nil { t.Fatalf("owner=%v, want nil", got.OwnerMembershipID) }
 if got.ResolvedAt != nil { t.Fatalf("resolvedAt=%v, want nil", got.ResolvedAt) }

 row = issueScanRow{values: []any{
  "issue-2", "Title", "Description", "high", "resolved", "membership-1", "Follow up", "2026-12-22T00:00:00Z", "2026-12-23T00:00:00Z",
 }}
 got, err = scanIssue(row)
 if err != nil { t.Fatalf("scanIssue() with nullable values error=%v", err) }
 if got.OwnerMembershipID == nil || *got.OwnerMembershipID != "membership-1" { t.Fatalf("owner=%v, want membership-1", got.OwnerMembershipID) }
 if got.ResolvedAt == nil || *got.ResolvedAt != "2026-12-22T00:00:00Z" { t.Fatalf("resolvedAt=%v, want timestamp", got.ResolvedAt) }
}