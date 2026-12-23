package authz

import (
	"context"
	"testing"
)

func TestDelegationRejectsSelfDelegationAndRoleAssignmentManagementPermission(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	ctx := context.Background()

	_, err := f.db.ExecContext(ctx, `
		INSERT INTO access.delegations (
			grantor_user_id, delegate_user_id, scope_type,
			period_id, grant_period_id, starts_at, ends_at, created_by, reason
		)
		VALUES (
			$1::uuid, $1::uuid, 'period',
			$2::uuid, $2::uuid, clock_timestamp()-INTERVAL '1 minute',
			clock_timestamp()+INTERVAL '1 hour', $1::uuid,
			'Self-delegation must be rejected'
		)
	`, f.userID, executive.periodID)
	if err == nil {
		t.Fatal("database constraint must reject a user delegating authority to themself")
	}

	var permissionID string
	var delegable bool
	if err := f.db.QueryRowContext(ctx, `
		SELECT id::text,is_delegable
		FROM access.permissions
		WHERE permission_code=$1
	`, PermissionRoleAssignmentManage).Scan(&permissionID, &delegable); err != nil {
		t.Fatalf("resolve role-assignment management permission: %v", err)
	}
	if delegable {
		t.Fatal("role-assignment management permission must remain non-delegable")
	}

	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO access.delegation_permissions(delegation_id,permission_id)
		VALUES($1::uuid,$2::uuid)
	`, executive.delegationID, permissionID); err == nil {
		t.Fatal("database trigger must reject delegating role-assignment management")
	}

	var attached int
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM access.delegation_permissions
		WHERE delegation_id=$1::uuid AND permission_id=$2::uuid
	`, executive.delegationID, permissionID).Scan(&attached); err != nil {
		t.Fatalf("verify protected permission was not attached: %v", err)
	}
	if attached != 0 {
		t.Fatalf("protected role-assignment permission attached %d times, want 0", attached)
	}
}
