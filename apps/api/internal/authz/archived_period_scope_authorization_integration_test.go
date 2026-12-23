package authz

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Archived historical reads must continue to use the caller's exact persisted
// period assignment. The evaluator must not silently widen that assignment to
// another archived or draft period.
func TestArchivedPeriodAssignmentAuthorizesOnlyItsExactPeriod(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	archivedPeriodID, _ := f.periodAndDivision(t, "archived_scope")
	otherPeriodID, _ := f.periodAndDivision(t, "other_scope")
	if _, err := f.db.ExecContext(ctx, `
		UPDATE organization.periods
		SET status='archived'
		WHERE id=$1::uuid
	`, archivedPeriodID); err != nil {
		t.Fatalf("archive test period: %v", err)
	}

	f.assign(t, ScopePeriod, archivedPeriodID, "")
	exact := f.authorize(t, Scope{Type: ScopePeriod, PeriodID: archivedPeriodID})
	if !exact.Allowed {
		t.Fatalf("exact archived-period assignment denied: %+v", exact)
	}

	for _, scope := range []Scope{
		{Type: ScopePeriod, PeriodID: otherPeriodID},
		{Type: ScopeGlobal},
	} {
		if decision := f.authorize(t, scope); decision.Allowed {
			t.Errorf("archived-period assignment incorrectly granted %s: %+v", scope, decision)
		}
	}

	var status string
	if err := f.db.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid
	`, archivedPeriodID).Scan(&status); err != nil {
		t.Fatalf("read archived period status: %v", err)
	}
	if status != "archived" {
		t.Fatalf("historical authorization changed period lifecycle: status=%q", status)
	}
}

// A revoked assignment must not become valid merely because the target period
// is archived and the request is read-only.
func TestRevokedArchivedPeriodAssignmentRemainsDenied(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	periodID, _ := f.periodAndDivision(t, "archived_revoked")
	if _, err := f.db.ExecContext(ctx, `
		UPDATE organization.periods SET status='archived' WHERE id=$1::uuid
	`, periodID); err != nil {
		t.Fatalf("archive test period: %v", err)
	}
	f.assign(t, ScopePeriod, periodID, "")
	if _, err := f.db.ExecContext(ctx, `
		UPDATE access.user_role_assignments
		SET revoked_at=clock_timestamp()
		WHERE user_id=$1::uuid
	`, f.userID); err != nil {
		t.Fatalf("revoke test assignment: %v", err)
	}
	if decision := f.authorize(t, Scope{Type: ScopePeriod, PeriodID: periodID}); decision.Allowed {
		t.Fatalf("revoked assignment authorized archived-period read: %+v", decision)
	}
}

// Ensure each fixture period is isolated even when the database has a partial
// unique index for the active period; this test intentionally creates no active period.
func TestArchivedPeriodScopeFixtureUsesUniquePeriodCodes(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		code := fmt.Sprintf("archive_scope_%d_%d", time.Now().UnixNano(), i)
		var id string
		if err := f.db.QueryRowContext(ctx, `
			INSERT INTO organization.periods (period_code, name, starts_on, status)
			VALUES ($1, $1, CURRENT_DATE, 'archived')
			RETURNING id::text
		`, code).Scan(&id); err != nil {
			t.Fatalf("create archived fixture period: %v", err)
		}
		if id == "" {
			t.Fatal("archived fixture period ID is empty")
		}
	}
}
