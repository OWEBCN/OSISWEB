package authz

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

func TestPeriodClosureIsAuthorizedAtomicFinalAndAudited(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	periodID, _ := f.periodAndDivision(t, "close")
	if _, err := f.db.ExecContext(ctx, "UPDATE organization.periods SET status='active' WHERE id=$1::uuid", periodID); err != nil {
		t.Fatalf("activate period fixture: %v", err)
	}
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id, permission_id)
		SELECT $1::uuid, id FROM access.permissions WHERE permission_code=$2
		ON CONFLICT DO NOTHING
	`, f.roleID, PermissionOrganizationPeriodClose); err != nil {
		t.Fatalf("grant test-only close permission: %v", err)
	}
	f.assign(t, ScopePeriod, periodID, "")
	service, err := NewAssignmentService(f.db, f.service)
	if err != nil {
		t.Fatal(err)
	}
	otherUserID := createAssignmentTarget(t, f.db)
	actorCtx := auditlog.WithActor(ctx, auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	closedAt, err := service.ClosePeriod(actorCtx, f.userID, periodID)
	if err != nil {
		t.Fatalf("ClosePeriod: %v", err)
	}
	if closedAt.IsZero() || closedAt.After(time.Now().Add(time.Second)) {
		t.Fatalf("invalid server closure timestamp: %s", closedAt)
	}
	var status, closedBy string
	var storedClosedAt time.Time
	if err := f.db.QueryRowContext(ctx, `
		SELECT status, closed_at, closed_by::text
		FROM organization.periods WHERE id=$1::uuid
	`, periodID).Scan(&status, &storedClosedAt, &closedBy); err != nil {
		t.Fatal(err)
	}
	if status != "archived" || closedBy != f.userID || !storedClosedAt.Equal(closedAt) {
		t.Fatalf("closure metadata status=%q closed_by=%q closed_at=%s returned=%s", status, closedBy, storedClosedAt, closedAt)
	}
	var successAudit int
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='organization.period.closed'
		  AND entity_type='organization_period' AND entity_id=$2::uuid
		  AND outcome='success' AND reason_code='period_closed'
	`, f.userID, periodID).Scan(&successAudit); err != nil {
		t.Fatal(err)
	}
	if successAudit != 1 {
		t.Fatalf("period closure audit count=%d, want 1", successAudit)
	}
	if _, err := service.ClosePeriod(actorCtx, f.userID, periodID); !errors.Is(err, ErrPeriodAlreadyClosed) {
		t.Fatalf("duplicate closure error=%v, want ErrPeriodAlreadyClosed", err)
	}
	for _, query := range []string{
		"UPDATE organization.periods SET status='active' WHERE id=$1::uuid",
		"UPDATE organization.periods SET closed_at=clock_timestamp() WHERE id=$1::uuid",
	} {
		if _, err := f.db.ExecContext(ctx, query, periodID); err == nil {
			t.Errorf("closed period accepted forbidden mutation: %s", query)
		}
	}
	if _, err := f.db.ExecContext(ctx,
		"UPDATE organization.periods SET closed_by=$2::uuid WHERE id=$1::uuid", periodID, otherUserID); err == nil {
		t.Error("closed period accepted a different closing actor")
	}
	var auditCount int
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND entity_id=$2::uuid
		  AND action IN ('organization.period.closed','organization.period.close.denied')
	`, f.userID, periodID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 2 {
		t.Fatalf("success + duplicate denial audit count=%d, want 2", auditCount)
	}
}

func TestPeriodClosureRejectsUnauthorizedAndNonActivePeriods(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	activeID, _ := f.periodAndDivision(t, "close_denied_active")
	draftID, _ := f.periodAndDivision(t, "close_denied_draft")
	if _, err := f.db.ExecContext(ctx, "UPDATE organization.periods SET status='active' WHERE id=$1::uuid", activeID); err != nil {
		t.Fatal(err)
	}
	otherUser := fmt.Sprintf("period_close_denied_%d", time.Now().UnixNano())
	var otherID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-placeholder','active') RETURNING id::text
	`, otherUser).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	service, err := NewAssignmentService(f.db, f.service)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ClosePeriod(ctx, otherID, activeID); !errors.Is(err, ErrPeriodCloseDenied) {
		t.Fatalf("unauthorized closure error=%v, want ErrPeriodCloseDenied", err)
	}
	if _, err := service.ClosePeriod(ctx, f.userID, draftID); !errors.Is(err, ErrPeriodCloseDenied) {
		t.Fatalf("unprivileged draft closure error=%v, want ErrPeriodCloseDenied", err)
	}
	var status string
	if err := f.db.QueryRowContext(ctx, "SELECT status FROM organization.periods WHERE id=$1::uuid", activeID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "active" {
		t.Fatalf("unauthorized closure changed period to %q", status)
	}
}

func TestPeriodClosePermissionIsSeededOnlyForApprovedRoles(t *testing.T) {
	f := newFixture(t)
	for _, roleCode := range []string{"ketua_osis", "pembina"} {
		var granted bool
		if err := f.db.QueryRowContext(context.Background(), `
			SELECT EXISTS (
				SELECT 1 FROM access.role_permissions rp
				JOIN access.roles r ON r.id=rp.role_id
				JOIN access.permissions p ON p.id=rp.permission_id
				WHERE r.role_code=$1 AND p.permission_code=$2
			)
		`, roleCode, PermissionOrganizationPeriodClose).Scan(&granted); err != nil {
			t.Fatal(err)
		}
		if !granted {
			t.Errorf("approved role %q lacks period-close permission", roleCode)
		}
	}
	for _, roleCode := range []string{"admin", "wakil_ketua_osis", "bendahara", "sekretaris"} {
		var granted bool
		if err := f.db.QueryRowContext(context.Background(), `
			SELECT EXISTS (
				SELECT 1 FROM access.role_permissions rp
				JOIN access.roles r ON r.id=rp.role_id
				JOIN access.permissions p ON p.id=rp.permission_id
				WHERE r.role_code=$1 AND p.permission_code=$2
			)
		`, roleCode, PermissionOrganizationPeriodClose).Scan(&granted); err != nil {
			t.Fatal(err)
		}
		if granted {
			t.Errorf("unapproved role %q received period-close permission", roleCode)
		}
	}
}
