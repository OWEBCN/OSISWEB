package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

func enableRoleAssignmentManagement(t *testing.T, f *fixture, periodID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO access.role_permissions (role_id, permission_id)
		SELECT $1::uuid, permission.id
		FROM access.permissions AS permission
		WHERE permission.permission_code = $2
		ON CONFLICT (role_id, permission_id) DO NOTHING
	`, f.roleID, PermissionRoleAssignmentManage); err != nil {
		t.Fatalf("grant test role assignment management permission: %v", err)
	}
	f.assign(t, ScopePeriod, periodID, "")
}

func createAssignmentTarget(t *testing.T, db *sql.DB) string {
	t.Helper()
	username := fmt.Sprintf("assignment_target_%d", time.Now().UnixNano())
	var userID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, 'integration-test-placeholder', 'active')
		RETURNING id::text
	`, username).Scan(&userID); err != nil {
		t.Fatalf("create role assignment target: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(),
			"UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", userID)
	})
	return userID
}

func createAssignmentTargetInPeriod(t *testing.T, db *sql.DB, periodID string) string {
	t.Helper()
	userID := createAssignmentTarget(t, db)
	suffix := time.Now().UnixNano()
	var memberID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO organization.members (full_name, status)
		VALUES ($1, 'active')
		RETURNING id::text
	`, fmt.Sprintf("Assignment Target %d", suffix)).Scan(&memberID); err != nil {
		t.Fatalf("create target organization member: %v", err)
	}
	if _, err := db.ExecContext(context.Background(),
		"UPDATE identity.users SET member_id=$2::uuid WHERE id=$1::uuid", userID, memberID); err != nil {
		t.Fatalf("link target user to member: %v", err)
	}
	if _, err := db.ExecContext(context.Background(), `
		INSERT INTO organization.memberships (member_id, period_id, status, starts_on)
		VALUES ($1::uuid, $2::uuid, 'active', CURRENT_DATE)
	`, memberID, periodID); err != nil {
		t.Fatalf("create target period membership: %v", err)
	}
	return userID
}

func TestRoleAssignmentCreateDuplicateAndRevokeAreAudited(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)

	authorization := NewService(f.db)
	service, err := NewAssignmentService(f.db, authorization)
	if err != nil {
		t.Fatalf("NewAssignmentService: %v", err)
	}
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	input := RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Membership was verified by the organization administrator.",
	}
	assignmentID, err := service.AssignRole(ctx, f.userID, input)
	if err != nil {
		t.Fatalf("AssignRole: %v", err)
	}
	if !isUUIDLike(assignmentID) {
		t.Fatalf("assignment ID is not a UUID: %q", assignmentID)
	}

	var storedRole, storedScope, assignedBy, reason string
	var startsAt time.Time
	var endsAt sql.NullTime
	if err := f.db.QueryRowContext(ctx, `
		SELECT role.role_code, assignment.scope_type, assignment.assigned_by::text,
		       assignment.reason, assignment.starts_at, assignment.ends_at
		FROM access.user_role_assignments AS assignment
		INNER JOIN access.roles AS role ON role.id = assignment.role_id
		WHERE assignment.id = $1::uuid
	`, assignmentID).Scan(&storedRole, &storedScope, &assignedBy, &reason, &startsAt, &endsAt); err != nil {
		t.Fatal(err)
	}
	if storedRole != "anggota" || storedScope != "period" || assignedBy != f.userID ||
		reason != input.Reason || !startsAt.Before(time.Now().Add(time.Second)) || endsAt.Valid {
		t.Fatalf("unexpected stored assignment: role=%s scope=%s assigned_by=%s reason=%q start=%s end=%v",
			storedRole, storedScope, assignedBy, reason, startsAt, endsAt)
	}

	if _, err := service.AssignRole(ctx, f.userID, input); !errors.Is(err, ErrAssignmentAlreadyExists) {
		t.Fatalf("duplicate AssignRole error=%v, want ErrAssignmentAlreadyExists", err)
	}

	// The target cannot revoke their own role assignment, even if they know its ID.
	if err := service.RevokeRoleAssignment(ctx, targetID, assignmentID, "Users cannot revoke their own role assignment."); !errors.Is(err, ErrSelfAssignment) {
		t.Fatalf("self role revocation error=%v, want ErrSelfAssignment", err)
	}
	var selfRevokeAudit int
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.role_assignment.denied'
		  AND reason_code='self_role_revocation_denied'
		  AND reason_code='self_role_revocation_denied'
	`, targetID).Scan(&selfRevokeAudit); err != nil {
		t.Fatal(err)
	}
	if selfRevokeAudit != 1 {
		t.Fatalf("self role revocation audit count=%d, want 1", selfRevokeAudit)
	}

	revokeReason := "Membership scope ended after the term review."
	if err := service.RevokeRoleAssignment(ctx, f.userID, assignmentID, revokeReason); err != nil {
		t.Fatalf("RevokeRoleAssignment: %v", err)
	}
	var revokedAt sql.NullTime
	var revokedBy sql.NullString
	var storedRevocationReason sql.NullString
	if err := f.db.QueryRowContext(ctx, `
		SELECT revoked_at, revoked_by::text, revocation_reason
		FROM access.user_role_assignments
		WHERE id=$1::uuid
	`, assignmentID).Scan(&revokedAt, &revokedBy, &storedRevocationReason); err != nil {
		t.Fatal(err)
	}
	if !revokedAt.Valid || !revokedBy.Valid || revokedBy.String != f.userID ||
		!storedRevocationReason.Valid || storedRevocationReason.String != revokeReason {
		t.Fatalf("revocation metadata incomplete: revoked_at=%v revoked_by=%v reason=%v",
			revokedAt, revokedBy, storedRevocationReason)
	}
	if err := service.RevokeRoleAssignment(ctx, f.userID, assignmentID, "Repeat revocation should not change history."); !errors.Is(err, ErrAssignmentNotActive) {
		t.Fatalf("second revocation error=%v, want ErrAssignmentNotActive", err)
	}

	var createdAudit, revokedAudit int
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.role_assignment.created'
		  AND entity_id=$2::uuid
	`, f.userID, assignmentID).Scan(&createdAudit); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.role_assignment.revoked'
		  AND entity_id=$2::uuid
	`, f.userID, assignmentID).Scan(&revokedAudit); err != nil {
		t.Fatal(err)
	}
	if createdAudit != 1 || revokedAudit != 1 {
		t.Fatalf("assignment audit counts created=%d revoked=%d, want one each", createdAudit, revokedAudit)
	}
}

func TestRoleAssignmentManagerCannotEscapeScopeOrSelfAssign(t *testing.T) {
	f := newFixture(t)
	periodA, _ := f.periodAndDivision(t, "manager_a")
	periodB, _ := f.periodAndDivision(t, "manager_b")
	enableRoleAssignmentManagement(t, f, periodA)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodA)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	_, err = service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodB},
		Reason: "Attempted assignment outside the manager period.",
	})
	if !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("out-of-scope assignment error=%v, want ErrAssignmentDenied", err)
	}
	var assignmentCount int
	if err := f.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM access.user_role_assignments WHERE user_id=$1::uuid AND role_id=(SELECT id FROM access.roles WHERE role_code='anggota')",
		targetID,
	).Scan(&assignmentCount); err != nil {
		t.Fatal(err)
	}
	if assignmentCount != 0 {
		t.Fatalf("out-of-scope attempt created %d assignments", assignmentCount)
	}

	// Even after the manager receives authority in Period B, the target's
	// active membership in Period A must not be enough for a Period B grant.
	enableRoleAssignmentManagement(t, f, periodB)
	_, err = service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodB},
		Reason: "Target has no membership in the requested period.",
	})
	if !errors.Is(err, ErrAssignmentTargetScopeMismatch) {
		t.Fatalf("target outside period membership error=%v, want ErrAssignmentTargetScopeMismatch", err)
	}
	if err := f.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM access.user_role_assignments WHERE user_id=$1::uuid AND role_id=(SELECT id FROM access.roles WHERE role_code='anggota')",
		targetID,
	).Scan(&assignmentCount); err != nil {
		t.Fatal(err)
	}
	if assignmentCount != 0 {
		t.Fatalf("membership-mismatched assignment attempt created %d assignments", assignmentCount)
	}

	_, err = service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: f.userID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodA},
		Reason: "Attempted self assignment must be blocked.",
	})
	if !errors.Is(err, ErrSelfAssignment) {
		t.Fatalf("self assignment error=%v, want ErrSelfAssignment", err)
	}

	_, err = service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "pembina",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodA},
		Reason: "Attempted protected role assignment must be blocked.",
	})
	if !errors.Is(err, ErrProtectedRole) {
		t.Fatalf("protected role assignment error=%v, want ErrProtectedRole", err)
	}

	var deniedSelf, deniedProtected int
	if err := f.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='authz.role_assignment.denied' AND reason_code='self_role_assignment_denied'", f.userID).Scan(&deniedSelf); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='authz.role_assignment.denied' AND reason_code='protected_role_requires_manual_provisioning'", f.userID).Scan(&deniedProtected); err != nil {
		t.Fatal(err)
	}
	if deniedSelf != 1 || deniedProtected != 1 {
		t.Fatalf("assignment denial audits self=%d protected=%d, want one each", deniedSelf, deniedProtected)
	}
}

func TestExecutiveRoleAssignmentRequiresMatchingActivePosition(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	enableRoleAssignmentManagement(t, f, executive.periodID)
	authorization, err := NewServiceWithConfig(f.db, executive.config)
	if err != nil {
		t.Fatalf("NewServiceWithConfig: %v", err)
	}
	service, err := NewAssignmentService(f.db, authorization)
	if err != nil {
		t.Fatalf("NewAssignmentService: %v", err)
	}
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})

	assignmentID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: executive.grantorID,
		RoleCode: "ketua_osis",
		Scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID},
		Reason: "Chairperson appointment verified for this period.",
	})
	if err != nil {
		t.Fatalf("AssignRole to current Ketua: %v", err)
	}
	if !isUUIDLike(assignmentID) {
		t.Fatalf("assignment ID is not UUID: %q", assignmentID)
	}

	decision, err := authorization.Authorize(ctx, executive.grantorID, "proposal.approve.stage",
		Scope{Type: ScopePeriod, PeriodID: executive.periodID})
	if err != nil || !decision.Allowed || decision.Delegated {
		t.Fatalf("current Ketua direct stage approval decision=%+v err=%v", decision, err)
	}

	_, err = service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: f.userID,
		RoleCode: "ketua_osis",
		Scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID},
		Reason: "Wakil user cannot be assigned Ketua role.",
	})
	if !errors.Is(err, ErrSelfAssignment) {
		// Self assignment is blocked before appointment verification.
		t.Fatalf("self executive assignment error=%v, want ErrInvalidAssignment", err)
	}

	// Simulate an out-of-band incorrect role assignment. Authorization must
	// still refuse the direct Ketua permission because the account is Wakil.
	var ketuaRoleID string
	if err := f.db.QueryRowContext(ctx, "SELECT id::text FROM access.roles WHERE role_code='ketua_osis'").Scan(&ketuaRoleID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments (
			user_id, role_id, scope_type, period_id, assigned_by, reason
		)
		VALUES ($1::uuid, $2::uuid, 'period', $3::uuid, $1::uuid, 'integration test invalid role')
	`, f.userID, ketuaRoleID, executive.periodID); err != nil {
		t.Fatal(err)
	}
	decision, err = authorization.Authorize(ctx, f.userID, "proposal.approve.stage",
		Scope{Type: ScopePeriod, PeriodID: executive.periodID})
	if err != nil {
		t.Fatalf("Authorize Wakil with incorrect direct Ketua role: %v", err)
	}
	if decision.Allowed {
		t.Fatal("Wakil must not receive direct Ketua stage approval from an incorrect role assignment")
	}
}

func TestProtectedRoleRevocationRequiresSeparateProvisioning(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	periodID, _ := f.periodAndDivision(t, "protected_revoke")
	enableRoleAssignmentManagement(t, f, periodID)
	var pembinaAssignmentID string
	protectedTargetID := createAssignmentTarget(t, f.db)
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO access.user_role_assignments (
			user_id, role_id, scope_type, period_id, assigned_by, reason
		)
		SELECT $1::uuid, role.id, 'period', $2::uuid, $3::uuid, 'test protected assignment'
		FROM access.roles AS role
		WHERE role.role_code='pembina'
		RETURNING id::text
	`, protectedTargetID, periodID, f.userID).Scan(&pembinaAssignmentID); err != nil {
		t.Fatal(err)
	}
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	err = service.RevokeRoleAssignment(ctx, f.userID, pembinaAssignmentID, "Protected provisioning path required.")
	if !errors.Is(err, ErrProtectedRole) {
		t.Fatalf("protected role revoke error=%v, want ErrProtectedRole", err)
	}
	var protectedRevokeAudit int
	if err := f.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='authz.role_assignment.denied' AND reason_code='protected_role_requires_manual_provisioning'", f.userID).Scan(&protectedRevokeAudit); err != nil {
		t.Fatal(err)
	}
	if protectedRevokeAudit != 1 {
		t.Fatalf("protected role revocation denial audit count=%d, want 1", protectedRevokeAudit)
	}
}

func TestDivisionRoleAssignmentRequiresAppointmentInExactDivision(t *testing.T) {
	f := newFixture(t)
	periodID, divisionA := f.periodAndDivision(t, "target_division")
	divisionB := f.divisionInPeriod(t, periodID)
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)

	var memberID, membershipID string
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT member.id::text, membership.id::text
		FROM identity.users AS account
		INNER JOIN organization.members AS member ON member.id=account.member_id
		INNER JOIN organization.memberships AS membership ON membership.member_id=member.id
		WHERE account.id=$1::uuid AND membership.period_id=$2::uuid
	`, targetID, periodID).Scan(&memberID, &membershipID); err != nil {
		t.Fatalf("load target member and membership: %v", err)
	}
	positionCode := fmt.Sprintf("assg_%d", time.Now().UnixNano()%1000000000)
	var positionID string
	if err := f.db.QueryRowContext(context.Background(), `
		INSERT INTO organization.positions (period_id, position_code, name, status)
		VALUES ($1::uuid, $2, $2, 'active')
		RETURNING id::text
	`, periodID, positionCode).Scan(&positionID); err != nil {
		t.Fatalf("create active division appointment position: %v", err)
	}
	if _, err := f.db.ExecContext(context.Background(), `
		INSERT INTO organization.member_appointments (
			membership_id, period_id, division_id, position_id, status, starts_on
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'active', CURRENT_DATE)
	`, membershipID, periodID, divisionA, positionID); err != nil {
		t.Fatalf("create target appointment in Division A: %v", err)
	}
	_ = memberID

	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	input := RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: divisionA},
		Reason: "Target appointment is active in this exact division.",
	}
	assignmentID, err := service.AssignRole(context.Background(), f.userID, input)
	if err != nil {
		t.Fatalf("AssignRole in target's current division: %v", err)
	}
	if !isUUIDLike(assignmentID) {
		t.Fatalf("assignment ID is not UUID: %q", assignmentID)
	}

	input.Scope.DivisionID = divisionB
	input.Reason = "Target has no appointment in the requested sibling division."
	if _, err := service.AssignRole(context.Background(), f.userID, input); !errors.Is(err, ErrAssignmentTargetScopeMismatch) {
		t.Fatalf("sibling division assignment error=%v, want ErrAssignmentTargetScopeMismatch", err)
	}
}

func TestKetuaAloneCanManageRoleAssignmentsWithinActivePeriodScope(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	targetID := createAssignmentTargetInPeriod(t, f.db, executive.periodID)

	// The actor's Ketua role assignment is established by the test fixture;
	// production provisioning must use the protected appointment workflow.
	if _, err := f.db.ExecContext(context.Background(), `
		INSERT INTO access.user_role_assignments (
			user_id, role_id, scope_type, period_id, reason
		)
		SELECT $1::uuid, role.id, 'period', $2::uuid, 'integration test current Ketua'
		FROM access.roles AS role
		WHERE role.role_code = 'ketua_osis'
	`, executive.grantorID, executive.periodID); err != nil {
		t.Fatalf("assign Ketua role to current appointed chair: %v", err)
	}

	authorization, err := NewServiceWithConfig(f.db, executive.config)
	if err != nil {
		t.Fatalf("NewServiceWithConfig: %v", err)
	}
	service, err := NewAssignmentService(f.db, authorization)
	if err != nil {
		t.Fatalf("NewAssignmentService: %v", err)
	}

	assignmentID, err := service.AssignRole(context.Background(), executive.grantorID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID},
		Reason: "Current Ketua manages an ordinary member role within the active period.",
	})
	if err != nil {
		t.Fatalf("current Ketua should manage role in assigned period: %v", err)
	}
	if !isUUIDLike(assignmentID) {
		t.Fatalf("assignment ID is not UUID: %q", assignmentID)
	}

	otherPeriodID, _ := f.periodAndDivision(t, "ketua_manager_other")
	_, err = service.AssignRole(context.Background(), executive.grantorID, RoleAssignmentInput{
		TargetUserID: createAssignmentTargetInPeriod(t, f.db, otherPeriodID),
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: otherPeriodID},
		Reason: "Attempt to manage a role outside the Ketua's assigned period.",
	})
	if !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("Ketua out-of-period assignment error=%v, want ErrAssignmentDenied", err)
	}

	// Wakil's appointment and role do not grant role-assignment
	// management, and this permission is not delegated from Ketua.
	if _, err := f.db.ExecContext(context.Background(), `
		INSERT INTO access.user_role_assignments (
			user_id, role_id, scope_type, period_id, reason
		)
		SELECT $1::uuid, role.id, 'period', $2::uuid, 'integration test Wakil'
		FROM access.roles AS role
		WHERE role.role_code = 'wakil_ketua_osis'
	`, f.userID, executive.periodID); err != nil {
		t.Fatalf("assign Wakil role to appointed deputy: %v", err)
	}
	_, err = service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: createAssignmentTargetInPeriod(t, f.db, executive.periodID),
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID},
		Reason: "Wakil cannot manage role assignments without a separate grant.",
	})
	if !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("Wakil assignment error=%v, want ErrAssignmentDenied", err)
	}

	// Technical Admin is deliberately not granted the organizational
	// role-assignment permission, even when assigned a global admin role.
	adminID := createAssignmentTarget(t, f.db)
	if _, err := f.db.ExecContext(context.Background(), `
		INSERT INTO access.user_role_assignments (user_id, role_id, scope_type, reason)
		SELECT $1::uuid, role.id, 'global', 'integration test technical Admin'
		FROM access.roles AS role
		WHERE role.role_code = 'admin'
	`, adminID); err != nil {
		t.Fatalf("assign technical Admin test role: %v", err)
	}
	_, err = service.AssignRole(context.Background(), adminID, RoleAssignmentInput{
		TargetUserID: createAssignmentTargetInPeriod(t, f.db, executive.periodID),
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID},
		Reason: "Technical Admin must not manage organizational role assignments.",
	})
	if !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("technical Admin assignment error=%v, want ErrAssignmentDenied", err)
	}
}



func TestRoleAssignmentCreateRejectsArchivedPeriod(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_create_archived")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	if err := archivePeriodFixture(context.Background(), f.db, periodID); err != nil {
		t.Fatalf("archive assignment period: %v", err)
	}
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	_, err = service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Attempted role assignment after the period was archived.",
	})
	if !errors.Is(err, ErrAssignmentPeriodUnavailable) {
		t.Fatalf("AssignRole archived period error=%v, want ErrAssignmentPeriodUnavailable", err)
	}
	var count int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM access.user_role_assignments
		WHERE user_id=$1::uuid AND period_id=$2::uuid
	`, targetID, periodID).Scan(&count); err != nil { t.Fatal(err) }
	if count != 0 { t.Fatalf("archived-period assignment created %d rows", count) }
}

func TestRoleAssignmentRevokeRejectsArchivedPeriod(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_revoke_archived")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatal(err) }
	assignmentID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Create a valid assignment before closing its period.",
	})
	if err != nil { t.Fatalf("create pre-closure assignment: %v", err) }
	if err := archivePeriodFixture(context.Background(), f.db, periodID); err != nil {
		t.Fatalf("archive assignment period: %v", err)
	}
	err = service.RevokeRoleAssignment(context.Background(), f.userID, assignmentID,
		"Attempted ordinary revocation after the period was archived.")
	if !errors.Is(err, ErrAssignmentPeriodUnavailable) {
		t.Fatalf("RevokeRoleAssignment archived period error=%v, want ErrAssignmentPeriodUnavailable", err)
	}
	var revoked bool
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT revoked_at IS NOT NULL FROM access.user_role_assignments WHERE id=$1::uuid
	`, assignmentID).Scan(&revoked); err != nil { t.Fatal(err) }
	if revoked { t.Fatal("archived-period assignment was revoked") }
}

func TestRoleAssignmentPeriodLockSerializesWithClosure(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_period_lock")
	f.db.SetMaxOpenConns(3)
	closer, err := f.db.Begin()
	if err != nil { t.Fatal(err) }
	defer func() { _ = closer.Rollback() }()
	var status string
	if err := closer.QueryRow(`
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status); err != nil { t.Fatalf("lock period for closure: %v", err) }
	if status != "draft" { t.Fatalf("fixture period status=%q, want draft", status) }

	writer, err := f.db.Begin()
	if err != nil { t.Fatal(err) }
	defer func() { _ = writer.Rollback() }()
	var writerPID int
	if err := writer.QueryRow("SELECT pg_backend_pid()").Scan(&writerPID); err != nil { t.Fatal(err) }
	result := make(chan error, 1)
	go func() { result <- lockWritableAssignmentPeriod(context.Background(), writer, periodID) }()

	deadline := time.Now().Add(3 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var isWaiting bool
		if err := f.db.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE pid=$1 AND wait_event_type='Lock'
			)
		`, writerPID).Scan(&isWaiting); err != nil { t.Fatalf("inspect writer lock wait: %v", err) }
		if isWaiting { waiting = true; break }
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting { t.Fatal("role assignment writer did not wait for the authoritative period row lock") }
	if err := closer.Commit(); err != nil { t.Fatalf("release period lock: %v", err) }
	select {
	case err := <-result:
		if err != nil { t.Fatalf("assignment period lock after release: %v", err) }
	case <-time.After(3 * time.Second):
		t.Fatal("role assignment writer did not resume after period lock release")
	}
	if err := writer.Rollback(); err != nil { t.Fatalf("rollback writer transaction: %v", err) }
}


func TestRoleAssignmentCannotBeRevokedAfterPeriodIsArchived(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "archived_revoke")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)

	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	assignmentID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Assignment created before the period was archived.",
	})
	if err != nil {
		t.Fatalf("create role assignment before archival: %v", err)
	}
	if err := archivePeriodFixture(context.Background(), f.db, periodID); err != nil {
		t.Fatalf("archive assignment period: %v", err)
	}
	if err := service.RevokeRoleAssignment(ctx, f.userID, assignmentID,
		"Ordinary revocation must not rewrite a closed period."); !errors.Is(err, ErrAssignmentPeriodUnavailable) {
		t.Fatalf("RevokeRoleAssignment after archival error=%v, want ErrAssignmentPeriodUnavailable", err)
	}
	var revokedAt sql.NullTime
	if err := f.db.QueryRowContext(context.Background(),
		"SELECT revoked_at FROM access.user_role_assignments WHERE id=$1::uuid", assignmentID,
	).Scan(&revokedAt); err != nil {
		t.Fatal(err)
	}
	if revokedAt.Valid {
		t.Fatalf("closed-period assignment was revoked at %s", revokedAt.Time)
	}
	var revokedAuditCount int
	if err := f.db.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='authz.role_assignment.revoked' AND entity_id=$2::uuid",
		f.userID, assignmentID,
	).Scan(&revokedAuditCount); err != nil {
		t.Fatal(err)
	}
	if revokedAuditCount != 0 {
		t.Fatalf("closed-period revocation audit count=%d, want 0", revokedAuditCount)
	}
}

func TestRoleAssignmentCannotBeCreatedAfterPeriodIsArchived(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "archived_create")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	if err := archivePeriodFixture(context.Background(), f.db, periodID); err != nil {
		t.Fatalf("archive assignment period: %v", err)
	}
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	_, err = service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Closed periods must reject new ordinary role assignments.",
	})
	if !errors.Is(err, ErrAssignmentPeriodUnavailable) {
		t.Fatalf("AssignRole after archival error=%v, want ErrAssignmentPeriodUnavailable", err)
	}
	var assignmentCount int
	if err := f.db.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM access.user_role_assignments WHERE user_id=$1::uuid", targetID,
	).Scan(&assignmentCount); err != nil {
		t.Fatal(err)
	}
	if assignmentCount != 0 {
		t.Fatalf("closed-period assignment created %d role rows, want 0", assignmentCount)
	}
}


func TestRoleAssignmentRevocationRequiresMatchingManagementScope(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_revoke_scope")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}

	assignmentID, err := service.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Create an assignment for scoped revocation authorization testing.",
	})
	if err != nil {
		t.Fatalf("create role assignment: %v", err)
	}

	// This actor is a valid active member of the same period, but has no
	// role-assignment management grant. Knowing the assignment ID is not
	// sufficient authority to revoke it.
	unauthorizedActorID := createAssignmentTargetInPeriod(t, f.db, periodID)
	err = service.RevokeRoleAssignment(context.Background(), unauthorizedActorID, assignmentID,
		"Attempted revocation without management authority.")
	if !errors.Is(err, ErrAssignmentDenied) {
		t.Fatalf("unauthorized RevokeRoleAssignment error=%v, want ErrAssignmentDenied", err)
	}

	var revokedAt sql.NullTime
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT revoked_at FROM access.user_role_assignments WHERE id=$1::uuid
	`, assignmentID).Scan(&revokedAt); err != nil {
		t.Fatal(err)
	}
	if revokedAt.Valid {
		t.Fatalf("unauthorized actor revoked assignment at %s", revokedAt.Time)
	}

	var deniedAuditCount, revokedAuditCount int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.access.denied'
		  AND reason_code='access.role_assignment.manage'
	`, unauthorizedActorID).Scan(&deniedAuditCount); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.role_assignment.revoked'
		  AND entity_id=$2::uuid
	`, unauthorizedActorID, assignmentID).Scan(&revokedAuditCount); err != nil {
		t.Fatal(err)
	}
	if deniedAuditCount != 1 || revokedAuditCount != 0 {
		t.Fatalf("unauthorized revocation audit counts denied=%d revoked=%d, want 1 and 0",
			deniedAuditCount, revokedAuditCount)
	}
}


func TestRoleAssignmentRequiresCurrentlyEffectiveTargetMembership(t *testing.T) {
	tests := []struct {
		name      string
		updateSQL string
		wantError error
	}{
		{
			name: "future membership is rejected",
			updateSQL: `UPDATE organization.memberships
				SET starts_on=CURRENT_DATE+1,ends_on=NULL
				WHERE member_id=(SELECT member_id FROM identity.users WHERE id=$1::uuid)
				  AND period_id=$2::uuid`,
			wantError: ErrAssignmentTargetScopeMismatch,
		},
		{
			name: "expired membership is rejected",
			updateSQL: `UPDATE organization.memberships
				SET starts_on=NULL,ends_on=CURRENT_DATE-1
				WHERE member_id=(SELECT member_id FROM identity.users WHERE id=$1::uuid)
				  AND period_id=$2::uuid`,
			wantError: ErrAssignmentTargetScopeMismatch,
		},
		{
			name: "same-day membership boundaries are inclusive",
			updateSQL: `UPDATE organization.memberships
				SET starts_on=CURRENT_DATE,ends_on=CURRENT_DATE
				WHERE member_id=(SELECT member_id FROM identity.users WHERE id=$1::uuid)
				  AND period_id=$2::uuid`,
			wantError: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			periodID, _ := f.periodAndDivision(t, "assignment_effective_dates")
			enableRoleAssignmentManagement(t, f, periodID)
			targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
			if _, err := f.db.ExecContext(context.Background(), tt.updateSQL, targetID, periodID); err != nil {
				t.Fatalf("set target membership effective dates: %v", err)
			}

			service, err := NewAssignmentService(f.db, NewService(f.db))
			if err != nil {
				t.Fatalf("NewAssignmentService: %v", err)
			}
			ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
			assignmentID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
				TargetUserID: targetID,
				RoleCode: "anggota",
				Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
				Reason: "Membership eligibility was verified for the target assignment.",
			})
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("AssignRole error=%v, want %v", err, tt.wantError)
				}
				var count int
				if err := f.db.QueryRowContext(context.Background(), `
					SELECT COUNT(*) FROM access.user_role_assignments
					WHERE user_id=$1::uuid AND period_id=$2::uuid
				`, targetID, periodID).Scan(&count); err != nil {
					t.Fatal(err)
				}
				if count != 0 {
					t.Fatalf("ineligible membership created %d role assignments", count)
				}
				return
			}
			if err != nil {
				t.Fatalf("AssignRole on inclusive same-day boundary: %v", err)
			}
			if !isUUIDLike(assignmentID) {
				t.Fatalf("assignment ID is not a UUID: %q", assignmentID)
			}
		})
	}
}


func TestRoleAssignmentConcurrentDuplicateCreationLeavesSingleActiveGrant(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_concurrent")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)

	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatalf("NewAssignmentService: %v", err)
	}
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	input := RoleAssignmentInput{
		TargetUserID: targetID,
		RoleCode:     "anggota",
		Scope:        Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason:       "Concurrent duplicate assignment integration test.",
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			_, assignErr := service.AssignRole(ctx, f.userID, input)
			results <- assignErr
		}()
	}
	close(start)
	wait.Wait()
	close(results)

	successes, failures := 0, 0
	for assignErr := range results {
		if assignErr == nil {
			successes++
		} else {
			failures++
		}
	}
	if successes != 1 || failures != 1 {
		t.Fatalf("concurrent assignment outcomes: successes=%d failures=%d, want exactly one success and one denial/conflict", successes, failures)
	}

	var activeAssignments, createdAuditEvents int
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM access.user_role_assignments AS assignment
		INNER JOIN access.roles AS role ON role.id=assignment.role_id
		WHERE assignment.user_id=$1::uuid
		  AND role.role_code='anggota'
		  AND assignment.scope_type='period'
		  AND assignment.period_id=$2::uuid
		  AND assignment.revoked_at IS NULL
		  AND (assignment.ends_at IS NULL OR assignment.ends_at > clock_timestamp())
	`, targetID, periodID).Scan(&activeAssignments); err != nil {
		t.Fatalf("count active duplicate assignments: %v", err)
	}
	if activeAssignments != 1 {
		t.Fatalf("active duplicate assignments=%d, want exactly 1", activeAssignments)
	}
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM audit.events
		WHERE actor_user_id=$1::uuid
		  AND action='authz.role_assignment.created'
		  AND entity_type='user_role_assignment'
	`, f.userID).Scan(&createdAuditEvents); err != nil {
		t.Fatalf("count assignment creation audit events: %v", err)
	}
	if createdAuditEvents != 1 {
		t.Fatalf("successful assignment audit events=%d, want exactly 1", createdAuditEvents)
	}
}

func waitForAssignmentPeriodLockWait(t *testing.T, db *sql.DB) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var waiting bool
		if err := db.QueryRowContext(context.Background(), "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE wait_event_type='Lock' AND state='active' AND query ILIKE '%organization.periods%')").Scan(&waiting); err != nil {
			t.Fatalf("inspect assignment period lock wait: %v", err)
		}
		if waiting { return }
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("assignment service did not wait for the authoritative period lock")
}

func TestAssignRoleCloseWinsWithoutAssignmentOrAuditSideEffects(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_close_wins_create")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatalf("NewAssignmentService: %v", err) }
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})

	closer, err := f.db.BeginTx(context.Background(), nil)
	if err != nil { t.Fatal(err) }
	defer func() { _ = closer.Rollback() }()
	var status string
	if err := closer.QueryRowContext(context.Background(), "SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE", periodID).Scan(&status); err != nil {
		t.Fatalf("lock authoritative period for close: %v", err)
	}
	result := make(chan error, 1)
	go func() {
		_, assignErr := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
			TargetUserID: targetID, RoleCode: "anggota",
			Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
			Reason: "Create role assignment under deterministic close race test.",
		})
		result <- assignErr
	}()
	waitForAssignmentPeriodLockWait(t, f.db)
	if err := archivePeriodFixtureTx(context.Background(), closer, periodID); err != nil {
		t.Fatalf("archive period while assignment waits: %v", err)
	}
	if err := closer.Commit(); err != nil { t.Fatalf("commit period archival: %v", err) }
	select {
	case assignErr := <-result:
		if !errors.Is(assignErr, ErrAssignmentPeriodUnavailable) {
			t.Fatalf("AssignRole after close won error=%v, want ErrAssignmentPeriodUnavailable", assignErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("AssignRole did not finish after period archival committed")
	}
	var assignmentCount, auditCount int
	if err := f.db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM access.user_role_assignments WHERE user_id=$1::uuid AND period_id=$2::uuid", targetID, periodID).Scan(&assignmentCount); err != nil { t.Fatal(err) }
	if err := f.db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='authz.role_assignment.created' AND entity_type='user_role_assignment'", f.userID).Scan(&auditCount); err != nil { t.Fatal(err) }
	if assignmentCount != 0 || auditCount != 0 {
		t.Fatalf("close-wins assignment race left side effects: assignments=%d audit=%d, want 0/0", assignmentCount, auditCount)
	}
}

func TestRevokeRoleAssignmentCloseWinsWithoutRevocationSideEffects(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_close_wins_revoke")
	enableRoleAssignmentManagement(t, f, periodID)
	targetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	service, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil { t.Fatalf("NewAssignmentService: %v", err) }
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	assignmentID, err := service.AssignRole(ctx, f.userID, RoleAssignmentInput{
		TargetUserID: targetID, RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Create assignment before deterministic close race test.",
	})
	if err != nil { t.Fatalf("create assignment before close race: %v", err) }

	closer, err := f.db.BeginTx(context.Background(), nil)
	if err != nil { t.Fatal(err) }
	defer func() { _ = closer.Rollback() }()
	var status string
	if err := closer.QueryRowContext(context.Background(), "SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE", periodID).Scan(&status); err != nil {
		t.Fatalf("lock authoritative period for close: %v", err)
	}
	result := make(chan error, 1)
	go func() {
		result <- service.RevokeRoleAssignment(ctx, f.userID, assignmentID,
			"Revoke role assignment under deterministic close race test.")
	}()
	waitForAssignmentPeriodLockWait(t, f.db)
	if err := archivePeriodFixtureTx(context.Background(), closer, periodID); err != nil {
		t.Fatalf("archive period while revocation waits: %v", err)
	}
	if err := closer.Commit(); err != nil { t.Fatalf("commit period archival: %v", err) }
	select {
	case revokeErr := <-result:
		if !errors.Is(revokeErr, ErrAssignmentPeriodUnavailable) {
			t.Fatalf("RevokeRoleAssignment after close won error=%v, want ErrAssignmentPeriodUnavailable", revokeErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("RevokeRoleAssignment did not finish after period archival committed")
	}
	var revoked bool
	if err := f.db.QueryRowContext(context.Background(), "SELECT revoked_at IS NOT NULL FROM access.user_role_assignments WHERE id=$1::uuid", assignmentID).Scan(&revoked); err != nil { t.Fatal(err) }
	var revocationAuditCount int
	if err := f.db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='authz.role_assignment.revoked' AND entity_id=$2::uuid", f.userID, assignmentID).Scan(&revocationAuditCount); err != nil { t.Fatal(err) }
	if revoked || revocationAuditCount != 0 {
		t.Fatalf("close-wins revocation race left side effects: revoked=%v audit=%d, want false/0", revoked, revocationAuditCount)
	}
}
