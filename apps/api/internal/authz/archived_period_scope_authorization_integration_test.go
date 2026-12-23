package authz

import (
	"context"
	"fmt"
	"time"
	"testing"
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


func TestExecutiveAppointmentDoesNotAuthorizeArchivedPeriod(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	periodID, _ := f.periodAndDivision(t, "archived_executive")
	memberCode := fmt.Sprintf("archive_exec_member_%d", time.Now().UnixNano())
	var memberID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.members (member_number, full_name, status)
		VALUES ($1, 'Archived executive test member', 'active')
		RETURNING id::text
	`, memberCode).Scan(&memberID); err != nil {
		t.Fatalf("create executive member: %v", err)
	}
	if _, err := f.db.ExecContext(ctx, `
		UPDATE identity.users SET member_id=$2::uuid WHERE id=$1::uuid
	`, f.userID, memberID); err != nil {
		t.Fatalf("bind executive account to member: %v", err)
	}
	var membershipID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.memberships (member_id, period_id, status, starts_on)
		VALUES ($1::uuid, $2::uuid, 'active', CURRENT_DATE)
		RETURNING id::text
	`, memberID, periodID).Scan(&membershipID); err != nil {
		t.Fatalf("create archived executive membership: %v", err)
	}
	positionCode := "ketua_wave15"
	var positionID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.positions (period_id, position_code, name, status)
		VALUES ($1::uuid, $2, 'Ketua OSIS archived test', 'active')
		RETURNING id::text
	`, periodID, positionCode).Scan(&positionID); err != nil {
		t.Fatalf("create archived executive position: %v", err)
	}
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO organization.member_appointments
			(membership_id, period_id, position_id, status, starts_on)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'active', CURRENT_DATE)
	`, membershipID, periodID, positionID); err != nil {
		t.Fatalf("create archived executive appointment: %v", err)
	}
	var ketuaRoleID string
	if err := f.db.QueryRowContext(ctx, `
		SELECT id::text FROM access.roles WHERE role_code='ketua_osis'
	`).Scan(&ketuaRoleID); err != nil {
		t.Fatalf("lookup Ketua role: %v", err)
	}
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments (user_id, role_id, scope_type, period_id)
		VALUES ($1::uuid, $2::uuid, 'period', $3::uuid)
	`, f.userID, ketuaRoleID, periodID); err != nil {
		t.Fatalf("assign Ketua role in archived period: %v", err)
	}

	// Create the historical appointment while the period is writable, then
	// archive it before evaluating whether the former executive still has authority.
	if _, err := f.db.ExecContext(ctx, `
		UPDATE organization.periods SET status='archived' WHERE id=$1::uuid
	`, periodID); err != nil {
		t.Fatalf("archive test period: %v", err)
	}

	service, err := NewServiceWithConfig(f.db, Config{
		KetuaPositionCode: positionCode,
		WakilPositionCode: "wakil_wave15",
	})
	if err != nil {
		t.Fatalf("configure executive authorization: %v", err)
	}
	decision, err := service.Authorize(ctx, f.userID, "member.read", Scope{Type: ScopePeriod, PeriodID: periodID})
	if err != nil {
		t.Fatalf("authorize archived executive read: %v", err)
	}
	if decision.Allowed {
		t.Fatalf("archived-period Ketua appointment must not authorize current executive access: %+v", decision)
	}
}
