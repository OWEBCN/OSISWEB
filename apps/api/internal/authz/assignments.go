package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

var roleCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

var (
	ErrAssignmentUnavailable = errors.New("role assignment service dependencies are required")
	ErrAssignmentDenied = errors.New("actor is not authorized to manage role assignments in this scope")
	ErrInvalidAssignment = errors.New("role assignment request is invalid")
	ErrProtectedRole = errors.New("admin and pembina roles require a separate protected provisioning procedure")
	ErrAssignmentTargetUnavailable = errors.New("target account or role is unavailable")
	ErrAssignmentTargetScopeMismatch = errors.New("target account does not belong to the requested organization scope")
	ErrAssignmentAlreadyExists = errors.New("an overlapping active role assignment already exists")
	ErrAssignmentNotFound = errors.New("role assignment was not found")
	ErrAssignmentNotActive = errors.New("role assignment is already revoked")
	ErrSelfAssignment = errors.New("users cannot assign or revoke their own roles")
	ErrExecutiveAppointmentRequired = errors.New("executive role requires a current organization-wide appointment")
	ErrAssignmentPeriodUnavailable = errors.New("role assignment period is not active")
)

type AssignmentService struct {
	db *sql.DB
	authorization *Service
}

type RoleAssignmentInput struct {
	TargetUserID string
	RoleCode string
	Scope Scope
	StartsAt *time.Time
	EndsAt *time.Time
	Reason string
}

func NewAssignmentService(db *sql.DB, authorization *Service) (*AssignmentService, error) {
	if db == nil || authorization == nil || authorization.db == nil {
		return nil, ErrAssignmentUnavailable
	}
	if db != authorization.db {
		return nil, errors.New("role assignment and authorization services must use the same database")
	}
	return &AssignmentService{db: db, authorization: authorization}, nil
}

// lockActiveAssignmentPeriod serializes assignment writes with period closure.
// Only an active period can receive or lose ordinary role assignments.
func lockActiveAssignmentPeriod(ctx context.Context, tx *sql.Tx, periodID string) error {
	var status string
	err := tx.QueryRowContext(ctx,
		"SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE", periodID,
	).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && status != "active") {
		return ErrAssignmentPeriodUnavailable
	}
	if err != nil {
		return fmt.Errorf("lock role assignment period: %w", err)
	}
	return nil
}

// AssignRole creates a scoped, time-bounded role assignment. The manager
// permission is evaluated inside the same SERIALIZABLE transaction as the
// insert and audit event. Global/admin/Pembina provisioning stays on a
// separate protected path; this API only creates period or division grants.
func (s *AssignmentService) AssignRole(
	ctx context.Context,
	actorUserID string,
	input RoleAssignmentInput,
) (string, error) {
	if s == nil || s.db == nil || s.authorization == nil {
		return "", ErrAssignmentUnavailable
	}
	actorUserID = strings.TrimSpace(actorUserID)
	input.TargetUserID = strings.TrimSpace(input.TargetUserID)
	input.RoleCode = strings.ToLower(strings.TrimSpace(input.RoleCode))
	input.Reason = strings.TrimSpace(input.Reason)

	if !isUUIDLike(actorUserID) || !isUUIDLike(input.TargetUserID) ||
		!roleCodePattern.MatchString(input.RoleCode) ||
		!validAssignmentReason(input.Reason) {
		return "", ErrInvalidAssignment
	}
	if actorUserID == input.TargetUserID {
		if err := s.writeStandaloneDenial(ctx, actorUserID, "self_role_assignment_denied"); err != nil {
			return "", err
		}
		return "", ErrSelfAssignment
	}
	if err := input.Scope.Validate(); err != nil {
		return "", ErrInvalidAssignment
	}
	if input.Scope.Type != ScopePeriod && input.Scope.Type != ScopeDivision {
		return "", ErrInvalidAssignment
	}
	if input.RoleCode == "admin" || input.RoleCode == "pembina" {
		if err := s.writeStandaloneDenial(ctx, actorUserID, "protected_role_requires_manual_provisioning"); err != nil {
			return "", err
		}
		return "", ErrProtectedRole
	}
	if (input.RoleCode == "ketua_osis" || input.RoleCode == "wakil_ketua_osis") &&
		input.Scope.Type != ScopePeriod {
		return "", ErrInvalidAssignment
	}
	if input.EndsAt != nil {
		start := time.Now()
		if input.StartsAt != nil {
			start = *input.StartsAt
		}
		if !input.EndsAt.After(start) {
			return "", ErrInvalidAssignment
		}
	}

	auditCtx := auditlog.WithActor(ctx, auditlog.Actor{UserID: actorUserID, Type: auditlog.ActorUser})
	tx, err := s.db.BeginTx(auditCtx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return "", fmt.Errorf("begin role assignment transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := lockActiveAssignmentPeriod(auditCtx, tx, input.Scope.PeriodID); err != nil {
		return "", err
	}

	decision, err := s.authorization.evaluate(
		auditCtx, tx, actorUserID, PermissionRoleAssignmentManage, input.Scope,
	)
	if err != nil {
		return "", err
	}
	if !decision.Allowed {
		if err := s.writeDenialTx(auditCtx, tx); err != nil {
			return "", err
		}
		if err := tx.Commit(); err != nil {
			return "", fmt.Errorf("commit denied role assignment audit: %w", err)
		}
		return "", ErrAssignmentDenied
	}

	inScope, err := s.hasTargetMembershipInScope(auditCtx, tx, input.TargetUserID, input.Scope)
	if err != nil {
		return "", fmt.Errorf("verify target membership in assignment scope: %w", err)
	}
	if !inScope {
		event := auditlog.EventFromContext(auditCtx, "authz.role_assignment.denied", auditlog.OutcomeDenied)
		event.ReasonCode = "target_not_in_assignment_scope"
		if err := auditlog.NewWriter(tx).Write(auditCtx, event); err != nil {
			return "", fmt.Errorf("audit target scope mismatch: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return "", fmt.Errorf("commit denied target scope audit: %w", err)
		}
		return "", ErrAssignmentTargetScopeMismatch
	}

	if input.RoleCode == "ketua_osis" || input.RoleCode == "wakil_ketua_osis" {
		ok, err := s.hasCurrentExecutiveAppointment(
			auditCtx, tx, input.TargetUserID, input.RoleCode, input.Scope.PeriodID,
		)
		if err != nil {
			return "", fmt.Errorf("verify target executive appointment: %w", err)
		}
		if !ok {
			event := auditlog.EventFromContext(auditCtx, "authz.role_assignment.denied", auditlog.OutcomeDenied)
			event.ReasonCode = "executive_appointment_required"
			if err := auditlog.NewWriter(tx).Write(auditCtx, event); err != nil {
				return "", fmt.Errorf("audit denied executive role assignment: %w", err)
			}
			if err := tx.Commit(); err != nil {
				return "", fmt.Errorf("commit denied executive role assignment audit: %w", err)
			}
			return "", ErrExecutiveAppointmentRequired
		}
	}

	var duplicate bool
	err = tx.QueryRowContext(auditCtx, `
		SELECT EXISTS (
			SELECT 1
			FROM access.user_role_assignments AS assignment
			INNER JOIN access.roles AS role ON role.id = assignment.role_id
			WHERE assignment.user_id = $1::uuid
			  AND role.role_code = $2
			  AND assignment.scope_type = $3
			  AND assignment.period_id IS NOT DISTINCT FROM NULLIF($4, '')::uuid
			  AND assignment.division_id IS NOT DISTINCT FROM NULLIF($5, '')::uuid
			  AND assignment.revoked_at IS NULL
			  AND (assignment.ends_at IS NULL OR assignment.ends_at > COALESCE($6::timestamptz, clock_timestamp()))
			  AND ($7::timestamptz IS NULL OR assignment.starts_at < $7::timestamptz)
		)
	`, input.TargetUserID, input.RoleCode, string(input.Scope.Type),
		input.Scope.PeriodID, input.Scope.DivisionID, input.StartsAt, input.EndsAt).Scan(&duplicate)
	if err != nil {
		return "", fmt.Errorf("check existing role assignment: %w", err)
	}
	if duplicate {
		return "", ErrAssignmentAlreadyExists
	}

	var assignmentID string
	err = tx.QueryRowContext(auditCtx, `
		INSERT INTO access.user_role_assignments (
			user_id, role_id, scope_type, period_id, division_id,
			starts_at, ends_at, assigned_by, reason
		)
		SELECT
			target.id,
			role.id,
			$3,
			NULLIF($4, '')::uuid,
			NULLIF($5, '')::uuid,
			COALESCE($6::timestamptz, clock_timestamp()),
			$7::timestamptz,
			actor.id,
			$8
		FROM identity.users AS target
		CROSS JOIN access.roles AS role
		CROSS JOIN identity.users AS actor
		WHERE target.id = $1::uuid
		  AND target.status = 'active'
		  AND role.role_code = $2
		  AND actor.id = $9::uuid
		  AND actor.status = 'active'
		RETURNING id::text
	`, input.TargetUserID, input.RoleCode, string(input.Scope.Type),
		input.Scope.PeriodID, input.Scope.DivisionID, input.StartsAt, input.EndsAt,
		input.Reason, actorUserID).Scan(&assignmentID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrAssignmentTargetUnavailable
	}
	if err != nil {
		return "", fmt.Errorf("insert role assignment: %w", err)
	}

	event := auditlog.EventFromContext(auditCtx, "authz.role_assignment.created", auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "user_role_assignment", assignmentID
	event.ReasonCode = "role_assignment_created"
	if err := auditlog.NewWriter(tx).Write(auditCtx, event); err != nil {
		return "", fmt.Errorf("audit role assignment creation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit role assignment: %w", err)
	}
	return assignmentID, nil
}

// RevokeRoleAssignment revokes one assignment after the same scoped management
// permission is verified inside the transaction. The historical row remains
// for auditability and is never deleted.
func (s *AssignmentService) RevokeRoleAssignment(
	ctx context.Context,
	actorUserID, assignmentID, reason string,
) error {
	if s == nil || s.db == nil || s.authorization == nil {
		return ErrAssignmentUnavailable
	}
	actorUserID = strings.TrimSpace(actorUserID)
	assignmentID = strings.TrimSpace(assignmentID)
	reason = strings.TrimSpace(reason)
	if !isUUIDLike(actorUserID) || !isUUIDLike(assignmentID) ||
		!validAssignmentReason(reason) {
		return ErrInvalidAssignment
	}

	auditCtx := auditlog.WithActor(ctx, auditlog.Actor{UserID: actorUserID, Type: auditlog.ActorUser})
	tx, err := s.db.BeginTx(auditCtx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return fmt.Errorf("begin role assignment revocation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Resolve immutable scope without locking the child row. The parent
	// period must always be locked first so revocation serializes with closure.
	var resolvedPeriodID sql.NullString
	var targetUserID, roleCode string
	err = tx.QueryRowContext(auditCtx, `
		SELECT assignment.user_id::text, role.role_code, assignment.period_id::text
		FROM access.user_role_assignments AS assignment
		INNER JOIN access.roles AS role ON role.id = assignment.role_id
		WHERE assignment.id = $1::uuid
	`, assignmentID).Scan(&targetUserID, &roleCode, &resolvedPeriodID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAssignmentNotFound
	}
	if err != nil {
		return fmt.Errorf("resolve role assignment for revocation: %w", err)
	}
	if actorUserID == targetUserID {
		event := auditlog.EventFromContext(auditCtx, "authz.role_assignment.denied", auditlog.OutcomeDenied)
		event.ReasonCode = "self_role_revocation_denied"
		if err := auditlog.NewWriter(tx).Write(auditCtx, event); err != nil {
			return fmt.Errorf("audit denied self role revocation: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit denied self role revocation audit: %w", err)
		}
		return ErrSelfAssignment
	}
	if roleCode == "admin" || roleCode == "pembina" {
		event := auditlog.EventFromContext(auditCtx, "authz.role_assignment.denied", auditlog.OutcomeDenied)
		event.ReasonCode = "protected_role_requires_manual_provisioning"
		if err := auditlog.NewWriter(tx).Write(auditCtx, event); err != nil {
			return fmt.Errorf("audit denied protected role revocation: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit denied protected role revocation audit: %w", err)
		}
		return ErrProtectedRole
	}
	if !resolvedPeriodID.Valid {
		return ErrAssignmentPeriodUnavailable
	}
	if err := lockActiveAssignmentPeriod(auditCtx, tx, resolvedPeriodID.String); err != nil {
		return err
	}

	var scopeType string
	var periodID, divisionID sql.NullString
	var revokedAt sql.NullTime
	err = tx.QueryRowContext(auditCtx, `
		SELECT assignment.user_id::text, role.role_code, assignment.scope_type,
		       assignment.period_id::text, assignment.division_id::text, assignment.revoked_at
		FROM access.user_role_assignments AS assignment
		INNER JOIN access.roles AS role ON role.id = assignment.role_id
		WHERE assignment.id = $1::uuid
		  AND assignment.period_id = $2::uuid
		FOR UPDATE OF assignment
	`, assignmentID, resolvedPeriodID.String).Scan(
		&targetUserID, &roleCode, &scopeType, &periodID, &divisionID, &revokedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAssignmentNotFound
	}
	if err != nil {
		return fmt.Errorf("lock role assignment for revocation: %w", err)
	}
	if !periodID.Valid || periodID.String != resolvedPeriodID.String {
		return ErrAssignmentPeriodUnavailable
	}
	if revokedAt.Valid {
		return ErrAssignmentNotActive
	}
	if actorUserID == targetUserID {
		event := auditlog.EventFromContext(auditCtx, "authz.role_assignment.denied", auditlog.OutcomeDenied)
		event.ReasonCode = "self_role_revocation_denied"
		if err := auditlog.NewWriter(tx).Write(auditCtx, event); err != nil {
			return fmt.Errorf("audit denied self role revocation: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit denied self role revocation audit: %w", err)
		}
		return ErrSelfAssignment
	}
	if roleCode == "admin" || roleCode == "pembina" {
		event := auditlog.EventFromContext(auditCtx, "authz.role_assignment.denied", auditlog.OutcomeDenied)
		event.ReasonCode = "protected_role_requires_manual_provisioning"
		if err := auditlog.NewWriter(tx).Write(auditCtx, event); err != nil {
			return fmt.Errorf("audit denied protected role revocation: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit denied protected role revocation audit: %w", err)
		}
		return ErrProtectedRole
	}

	scope := Scope{Type: ScopeType(scopeType)}
	if periodID.Valid {
		scope.PeriodID = periodID.String
	}
	if divisionID.Valid {
		scope.DivisionID = divisionID.String
	}
	if err := scope.Validate(); err != nil {
		return ErrInvalidAssignment
	}

	decision, err := s.authorization.evaluate(
		auditCtx, tx, actorUserID, PermissionRoleAssignmentManage, scope,
	)
	if err != nil {
		return err
	}
	if !decision.Allowed {
		if err := s.writeDenialTx(auditCtx, tx); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit denied role revocation audit: %w", err)
		}
		return ErrAssignmentDenied
	}

	result, err := tx.ExecContext(auditCtx, `
		UPDATE access.user_role_assignments
		SET revoked_at = clock_timestamp(),
		    revoked_by = $2::uuid,
		    revocation_reason = $3
		WHERE id = $1::uuid
		  AND revoked_at IS NULL
	`, assignmentID, actorUserID, reason)
	if err != nil {
		return fmt.Errorf("revoke role assignment: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read role assignment revocation result: %w", err)
	}
	if affected != 1 {
		return ErrAssignmentNotActive
	}

	event := auditlog.EventFromContext(auditCtx, "authz.role_assignment.revoked", auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "user_role_assignment", assignmentID
	event.ReasonCode = "role_assignment_revoked"
	if err := auditlog.NewWriter(tx).Write(auditCtx, event); err != nil {
		return fmt.Errorf("audit role assignment revocation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit role assignment revocation: %w", err)
	}
	return nil
}

func (s *AssignmentService) hasTargetMembershipInScope(
	ctx context.Context,
	queryer queryRower,
	targetUserID string,
	scope Scope,
) (bool, error) {
	var found bool
	err := queryer.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM identity.users AS account
			INNER JOIN organization.members AS member
			    ON member.id = account.member_id
			INNER JOIN organization.memberships AS membership
			    ON membership.member_id = member.id
			WHERE account.id = $1::uuid
			  AND account.status = 'active'
			  AND member.status = 'active'
			  AND membership.period_id = $2::uuid
			  AND membership.status = 'active'
			  AND (membership.starts_on IS NULL OR membership.starts_on <= CURRENT_DATE)
			  AND (membership.ends_on IS NULL OR membership.ends_on >= CURRENT_DATE)
			  AND (
			      $3 = 'period'
			      OR EXISTS (
			          SELECT 1
			          FROM organization.member_appointments AS appointment
			          INNER JOIN organization.positions AS position ON position.id = appointment.position_id
			          WHERE appointment.membership_id = membership.id
			            AND appointment.period_id = membership.period_id
			            AND appointment.division_id = NULLIF($4, '')::uuid
			            AND appointment.status = 'active'
			            AND position.status = 'active'
			            AND position.period_id = appointment.period_id
			            AND (appointment.starts_on IS NULL OR appointment.starts_on <= CURRENT_DATE)
			            AND (appointment.ends_on IS NULL OR appointment.ends_on >= CURRENT_DATE)
			      )
			  )
		)
	`, targetUserID, scope.PeriodID, string(scope.Type), scope.DivisionID).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("lookup target organization membership: %w", err)
	}
	return found, nil
}

func (s *AssignmentService) hasCurrentExecutiveAppointment(
	ctx context.Context,
	queryer queryRower,
	userID, roleCode, periodID string,
) (bool, error) {
	positionCode := ""
	switch roleCode {
	case "ketua_osis":
		positionCode = s.authorization.ketuaPositionCode
	case "wakil_ketua_osis":
		positionCode = s.authorization.wakilPositionCode
	}
	if positionCode == "" {
		return false, nil
	}

	var found bool
	err := queryer.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM organization.periods AS authority_period
			INNER JOIN identity.users AS account ON account.id = $1::uuid
			INNER JOIN organization.members AS member ON member.id = account.member_id
			INNER JOIN organization.memberships AS membership ON membership.member_id = member.id
			INNER JOIN organization.member_appointments AS appointment ON appointment.membership_id = membership.id
			INNER JOIN organization.positions AS position ON position.id = appointment.position_id
			WHERE authority_period.id = $2::uuid
			  AND authority_period.status = 'active'
			  AND account.status = 'active'
			  AND member.status = 'active'
			  AND membership.period_id = authority_period.id
			  AND membership.status = 'active'
			  AND (membership.starts_on IS NULL OR membership.starts_on <= CURRENT_DATE)
			  AND (membership.ends_on IS NULL OR membership.ends_on >= CURRENT_DATE)
			  AND appointment.period_id = authority_period.id
			  AND appointment.status = 'active'
			  AND appointment.division_id IS NULL
			  AND (appointment.starts_on IS NULL OR appointment.starts_on <= CURRENT_DATE)
			  AND (appointment.ends_on IS NULL OR appointment.ends_on >= CURRENT_DATE)
			  AND position.period_id = authority_period.id
			  AND position.status = 'active'
			  AND position.position_code = $3
		)
	`, userID, periodID, positionCode).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("check current executive appointment for assignment: %w", err)
	}
	return found, nil
}

func (s *AssignmentService) writeDenialTx(ctx context.Context, tx *sql.Tx) error {
	event := auditlog.EventFromContext(ctx, "authz.access.denied", auditlog.OutcomeDenied)
	event.ReasonCode = PermissionRoleAssignmentManage
	return auditlog.NewWriter(tx).Write(ctx, event)
}

func (s *AssignmentService) writeStandaloneDenial(ctx context.Context, actorUserID, reason string) error {
	auditCtx := auditlog.WithActor(ctx, auditlog.Actor{UserID: actorUserID, Type: auditlog.ActorUser})
	event := auditlog.EventFromContext(auditCtx, "authz.role_assignment.denied", auditlog.OutcomeDenied)
	event.ReasonCode = reason
	if err := auditlog.NewWriter(s.db).Write(auditCtx, event); err != nil {
		return fmt.Errorf("audit denied role assignment operation: %w", err)
	}
	return nil
}

func validAssignmentReason(reason string) bool {
	length := len([]byte(strings.TrimSpace(reason)))
	return length >= 10 && length <= 500
}
