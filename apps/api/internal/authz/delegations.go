package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

const DelegableProposalStageApproval = "proposal.approve.stage"

var (
	ErrDelegationUnavailable = errors.New("delegation service dependencies are required")
	ErrInvalidDelegation = errors.New("delegation request is invalid")
	ErrDelegationDenied = errors.New("actor is not authorized to manage this delegation")
	ErrDelegationNotFound = errors.New("delegation was not found")
	ErrDelegationNotActive = errors.New("delegation is not active")
	ErrDelegationConflict = errors.New("delegation conflicts with its current state")
	ErrDelegationExecutiveAppointmentRequired = errors.New("current executive appointment is required")
)

// DelegationService implements the approved internal mutation workflow. It is
// deliberately not registered as an HTTP handler: production runtime database
// ownership and direct-DML privileges must be verified before routes or the
// management permission can be enabled.
type DelegationService struct {
	db            *sql.DB
	ketuaPosition string
	wakilPosition string
}

type DelegationInput struct {
	DelegateUserID string
	GrantPeriodID  string
	Scope          Scope
	StartsAt       *time.Time
	EndsAt         *time.Time
	PermissionCodes []string
	Reason         string
}

type DelegationAmendment struct {
	DelegationID   string
	Scope          Scope
	StartsAt       time.Time
	EndsAt         *time.Time
	PermissionCodes []string
	Reason         string
}

func NewDelegationService(db *sql.DB, authorization *Service) (*DelegationService, error) {
	if db == nil || authorization == nil || authorization.db == nil || db != authorization.db {
		return nil, ErrDelegationUnavailable
	}
	if authorization.ketuaPositionCode == "" || authorization.wakilPositionCode == "" {
		return nil, ErrInvalidConfig
	}
	return &DelegationService{
		db: db, ketuaPosition: authorization.ketuaPositionCode,
		wakilPosition: authorization.wakilPositionCode,
	}, nil
}

// Create writes the delegation, exact permission membership, revision-one
// lifecycle event, and audit record in one transaction.
func (s *DelegationService) Create(ctx context.Context, actorUserID string, input DelegationInput) (string, error) {
	if s == nil || s.db == nil {
		return "", ErrDelegationUnavailable
	}
	actorUserID = strings.TrimSpace(actorUserID)
	input.DelegateUserID = strings.TrimSpace(input.DelegateUserID)
	input.GrantPeriodID = strings.TrimSpace(input.GrantPeriodID)
	input.Reason = strings.TrimSpace(input.Reason)
	if !isUUIDLike(actorUserID) || !isUUIDLike(input.DelegateUserID) ||
		!isUUIDLike(input.GrantPeriodID) || actorUserID == input.DelegateUserID ||
		!validAssignmentReason(input.Reason) || !validDelegationPermissions(input.PermissionCodes) ||
		validateDelegationScope(input.Scope, input.GrantPeriodID) != nil {
		return "", ErrInvalidDelegation
	}
	startsAt := time.Now().UTC()
	if input.StartsAt != nil {
		startsAt = input.StartsAt.UTC()
	}
	if input.EndsAt != nil && !input.EndsAt.After(startsAt) {
		return "", ErrInvalidDelegation
	}

	auditCtx := auditlog.WithActor(ctx, auditlog.Actor{UserID: actorUserID, Type: auditlog.ActorUser})
	tx, err := s.db.BeginTx(auditCtx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return "", fmt.Errorf("begin delegation creation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := lockActiveGrantPeriod(auditCtx, tx, input.GrantPeriodID); err != nil {
		return "", err
	}
	if err := s.requireExecutiveAppointment(auditCtx, tx, actorUserID, input.GrantPeriodID, s.ketuaPosition); err != nil {
		return "", err
	}
	if err := s.requireExecutiveAppointment(auditCtx, tx, input.DelegateUserID, input.GrantPeriodID, s.wakilPosition); err != nil {
		return "", err
	}
	if err := requireDelegablePermissions(auditCtx, tx, input.PermissionCodes); err != nil {
		return "", err
	}

	var delegationID string
	err = tx.QueryRowContext(auditCtx, `
		INSERT INTO access.delegations (
			grantor_user_id, delegate_user_id, scope_type, period_id,
			division_id, project_id, grant_period_id, starts_at, ends_at,
			created_by, reason
		)
		VALUES (
			$1::uuid, $2::uuid, $3,
			NULLIF($4, '')::uuid, NULLIF($5, '')::uuid, NULL,
			$6::uuid, $7::timestamptz, $8::timestamptz,
			$1::uuid, $9
		)
		RETURNING id::text
	`, actorUserID, input.DelegateUserID, string(input.Scope.Type),
		input.Scope.PeriodID, input.Scope.DivisionID, input.GrantPeriodID,
		startsAt, input.EndsAt, input.Reason).Scan(&delegationID)
	if err != nil {
		return "", fmt.Errorf("insert delegation: %w", err)
	}
	if err := replaceDelegationPermissions(auditCtx, tx, delegationID, input.PermissionCodes); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(auditCtx, `
		INSERT INTO access.delegation_events (
			delegation_id, event_type, actor_user_id, grant_period_id,
			revision_number, before_state, after_state, reason
		)
		VALUES ($1::uuid, 'created', $2::uuid, $3::uuid, 1, NULL, '{}'::jsonb, $4)
	`, delegationID, actorUserID, input.GrantPeriodID, input.Reason); err != nil {
		return "", fmt.Errorf("append delegation creation revision: %w", err)
	}
	if err := writeDelegationAudit(auditCtx, tx, "authz.delegation.created", delegationID, "delegation_created"); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit delegation creation: %w", err)
	}
	return delegationID, nil
}

// Amend replaces the complete mutable term set and exact permission set as one
// immutable revision. Grantor, delegate, creator, and grant period cannot change.
func (s *DelegationService) Amend(ctx context.Context, actorUserID string, input DelegationAmendment) error {
	if s == nil || s.db == nil {
		return ErrDelegationUnavailable
	}
	actorUserID = strings.TrimSpace(actorUserID)
	input.DelegationID = strings.TrimSpace(input.DelegationID)
	input.Reason = strings.TrimSpace(input.Reason)
	if !isUUIDLike(actorUserID) || !isUUIDLike(input.DelegationID) ||
		input.StartsAt.IsZero() || !validAssignmentReason(input.Reason) ||
		!validDelegationPermissions(input.PermissionCodes) {
		return ErrInvalidDelegation
	}
	input.StartsAt = input.StartsAt.UTC()
	if input.EndsAt != nil && !input.EndsAt.After(input.StartsAt) {
		return ErrInvalidDelegation
	}

	auditCtx := auditlog.WithActor(ctx, auditlog.Actor{UserID: actorUserID, Type: auditlog.ActorUser})
	tx, err := s.db.BeginTx(auditCtx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return fmt.Errorf("begin delegation amendment: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	grantPeriodID, err := lockDelegationPeriodAndRow(auditCtx, tx, input.DelegationID)
	if err != nil {
		return err
	}
	if err := s.requireGrantor(auditCtx, tx, actorUserID, input.DelegationID, grantPeriodID); err != nil {
		return err
	}
	if err := validateDelegationScope(input.Scope, grantPeriodID); err != nil {
		return ErrInvalidDelegation
	}
	if err := requireDelegablePermissions(auditCtx, tx, input.PermissionCodes); err != nil {
		return err
	}

	var before []byte
	if err := tx.QueryRowContext(auditCtx,
		"SELECT access.delegation_state_snapshot($1::uuid)", input.DelegationID,
	).Scan(&before); err != nil {
		return fmt.Errorf("read canonical delegation before-state: %w", err)
	}
	permissions := append([]string(nil), input.PermissionCodes...)
	sort.Strings(permissions)
	// Build the after-state from stored immutable identity and caller-supplied
	// validated mutable terms. The deferred database constraint compares it to
	// the actual final row and permission membership before commit.
	var after []byte
	err = tx.QueryRowContext(auditCtx, `
		SELECT jsonb_build_object(
			'version', 1,
			'delegation_id', delegation.id,
			'grantor_user_id', delegation.grantor_user_id,
			'delegate_user_id', delegation.delegate_user_id,
			'created_by', delegation.created_by,
			'grant_period_id', delegation.grant_period_id,
			'scope_type', $2::text,
			'period_id', NULLIF($3, '')::uuid,
			'division_id', NULLIF($4, '')::uuid,
			'project_id', NULL,
			'starts_at', $5::timestamptz,
			'ends_at', $6::timestamptz,
			'revoked_at', NULL,
			'reason', $7::text,
			'created_at', delegation.created_at,
			'permissions', COALESCE((
				SELECT jsonb_agg(permission.permission_code ORDER BY permission.permission_code)
				FROM access.permissions AS permission
				WHERE permission.permission_code = ANY($8::text[])
			), '[]'::jsonb)
		)
		FROM access.delegations AS delegation
		WHERE delegation.id = $1::uuid
	`, input.DelegationID, string(input.Scope.Type), input.Scope.PeriodID,
		input.Scope.DivisionID, input.StartsAt, input.EndsAt, input.Reason, permissions).Scan(&after)
	if err != nil {
		return fmt.Errorf("build canonical delegation after-state: %w", err)
	}
	if string(before) == string(after) {
		return ErrDelegationConflict
	}
	var revision int64
	if err := tx.QueryRowContext(auditCtx,
		"SELECT COALESCE(MAX(revision_number), 0) + 1 FROM access.delegation_events WHERE delegation_id=$1::uuid",
		input.DelegationID,
	).Scan(&revision); err != nil {
		return fmt.Errorf("resolve next delegation revision: %w", err)
	}
	if _, err := tx.ExecContext(auditCtx, `
		INSERT INTO access.delegation_events (
			delegation_id, event_type, actor_user_id, grant_period_id,
			revision_number, before_state, after_state, reason
		)
		VALUES ($1::uuid, 'amended', $2::uuid, $3::uuid, $4, $5::jsonb, $6::jsonb, $7)
	`, input.DelegationID, actorUserID, grantPeriodID, revision, string(before), string(after), input.Reason); err != nil {
		return fmt.Errorf("append delegation amendment revision: %w", err)
	}
	if _, err := tx.ExecContext(auditCtx, `
		UPDATE access.delegations
		SET scope_type=$2, period_id=NULLIF($3, '')::uuid,
		    division_id=NULLIF($4, '')::uuid, project_id=NULL,
		    starts_at=$5::timestamptz, ends_at=$6::timestamptz, reason=$7
		WHERE id=$1::uuid AND revoked_at IS NULL
	`, input.DelegationID, string(input.Scope.Type), input.Scope.PeriodID,
		input.Scope.DivisionID, input.StartsAt, input.EndsAt, input.Reason); err != nil {
		return fmt.Errorf("apply delegation amendment: %w", err)
	}
	if err := replaceDelegationPermissions(auditCtx, tx, input.DelegationID, input.PermissionCodes); err != nil {
		return err
	}
	if err := writeDelegationAudit(auditCtx, tx, "authz.delegation.amended", input.DelegationID, "delegation_amended"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delegation amendment: %w", err)
	}
	return nil
}

// Revoke appends the terminal lifecycle event. The database trigger authors
// revoked_at; the grantor cannot revoke after the original period is closed.
func (s *DelegationService) Revoke(ctx context.Context, actorUserID, delegationID, reason string) error {
	if s == nil || s.db == nil {
		return ErrDelegationUnavailable
	}
	actorUserID = strings.TrimSpace(actorUserID)
	delegationID = strings.TrimSpace(delegationID)
	reason = strings.TrimSpace(reason)
	if !isUUIDLike(actorUserID) || !isUUIDLike(delegationID) || !validAssignmentReason(reason) {
		return ErrInvalidDelegation
	}
	auditCtx := auditlog.WithActor(ctx, auditlog.Actor{UserID: actorUserID, Type: auditlog.ActorUser})
	tx, err := s.db.BeginTx(auditCtx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return fmt.Errorf("begin delegation revocation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	grantPeriodID, err := lockDelegationPeriodAndRow(auditCtx, tx, delegationID)
	if err != nil {
		return err
	}
	if err := s.requireGrantor(auditCtx, tx, actorUserID, delegationID, grantPeriodID); err != nil {
		return err
	}
	var revision int64
	if err := tx.QueryRowContext(auditCtx,
		"SELECT COALESCE(MAX(revision_number), 0) + 1 FROM access.delegation_events WHERE delegation_id=$1::uuid",
		delegationID,
	).Scan(&revision); err != nil {
		return fmt.Errorf("resolve next delegation revocation revision: %w", err)
	}
	if _, err := tx.ExecContext(auditCtx, `
		INSERT INTO access.delegation_events (
			delegation_id, event_type, actor_user_id, grant_period_id,
			revision_number, before_state, after_state, reason
		)
		VALUES ($1::uuid, 'revoked', $2::uuid, $3::uuid, $4, '{}'::jsonb, '{}'::jsonb, $5)
	`, delegationID, actorUserID, grantPeriodID, revision, reason); err != nil {
		return fmt.Errorf("append terminal delegation revision: %w", err)
	}
	if err := writeDelegationAudit(auditCtx, tx, "authz.delegation.revoked", delegationID, "delegation_revoked"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delegation revocation: %w", err)
	}
	return nil
}

func (s *DelegationService) requireGrantor(ctx context.Context, tx *sql.Tx, actorUserID, delegationID, grantPeriodID string) error {
	var grantorID string
	err := tx.QueryRowContext(ctx, `
		SELECT grantor_user_id::text
		FROM access.delegations
		WHERE id=$1::uuid AND grant_period_id=$2::uuid AND revoked_at IS NULL
	`, delegationID, grantPeriodID).Scan(&grantorID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrDelegationNotActive
	}
	if err != nil {
		return fmt.Errorf("verify delegation grantor: %w", err)
	}
	if grantorID != actorUserID {
		return ErrDelegationDenied
	}
	return s.requireExecutiveAppointment(ctx, tx, actorUserID, grantPeriodID, s.ketuaPosition)
}

func (s *DelegationService) requireExecutiveAppointment(ctx context.Context, tx *sql.Tx, userID, periodID, positionCode string) error {
	var found bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM organization.periods AS period
			INNER JOIN identity.users AS account ON account.id=$1::uuid
			INNER JOIN organization.members AS member ON member.id=account.member_id
			INNER JOIN organization.memberships AS membership ON membership.member_id=member.id
			INNER JOIN organization.member_appointments AS appointment ON appointment.membership_id=membership.id
			INNER JOIN organization.positions AS position ON position.id=appointment.position_id
			WHERE period.id=$2::uuid AND period.status='active'
			  AND account.status='active' AND member.status='active'
			  AND membership.period_id=period.id AND membership.status='active'
			  AND (membership.starts_on IS NULL OR membership.starts_on<=CURRENT_DATE)
			  AND (membership.ends_on IS NULL OR membership.ends_on>=CURRENT_DATE)
			  AND appointment.period_id=period.id AND appointment.status='active'
			  AND appointment.division_id IS NULL
			  AND (appointment.starts_on IS NULL OR appointment.starts_on<=CURRENT_DATE)
			  AND (appointment.ends_on IS NULL OR appointment.ends_on>=CURRENT_DATE)
			  AND position.period_id=period.id AND position.status='active'
			  AND position.position_code=$3
		)
	`, userID, periodID, positionCode).Scan(&found)
	if err != nil {
		return fmt.Errorf("verify current delegation executive appointment: %w", err)
	}
	if !found {
		return ErrDelegationExecutiveAppointmentRequired
	}
	return nil
}

func lockActiveGrantPeriod(ctx context.Context, tx *sql.Tx, periodID string) error {
	var status string
	err := tx.QueryRowContext(ctx,
		"SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE", periodID,
	).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && status != "active") {
		return ErrDelegationNotActive
	}
	if err != nil {
		return fmt.Errorf("lock delegation grant period: %w", err)
	}
	return nil
}

func lockDelegationPeriodAndRow(ctx context.Context, tx *sql.Tx, delegationID string) (string, error) {
	var periodID sql.NullString
	err := tx.QueryRowContext(ctx,
		"SELECT grant_period_id::text FROM access.delegations WHERE id=$1::uuid", delegationID,
	).Scan(&periodID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrDelegationNotFound
	}
	if err != nil {
		return "", fmt.Errorf("resolve delegation grant period: %w", err)
	}
	if !periodID.Valid {
		return "", ErrDelegationNotActive
	}
	if err := lockActiveGrantPeriod(ctx, tx, periodID.String); err != nil {
		return "", err
	}
	var lockedPeriodID string
	var revokedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `
		SELECT grant_period_id::text, revoked_at
		FROM access.delegations
		WHERE id=$1::uuid
		FOR UPDATE
	`, delegationID).Scan(&lockedPeriodID, &revokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrDelegationNotFound
	}
	if err != nil {
		return "", fmt.Errorf("lock delegation row: %w", err)
	}
	if lockedPeriodID != periodID.String || revokedAt.Valid {
		return "", ErrDelegationNotActive
	}
	return periodID.String, nil
}

func validateDelegationScope(scope Scope, grantPeriodID string) error {
	if scope.Validate() != nil {
		return ErrInvalidDelegation
	}
	switch scope.Type {
	case ScopePeriod:
		if scope.PeriodID != grantPeriodID {
			return ErrInvalidDelegation
		}
	case ScopeDivision:
		if scope.PeriodID != grantPeriodID {
			return ErrInvalidDelegation
		}
	case ScopeGlobal:
		// Global resource scope is not enabled until the permission catalog and
		// grantor authority explicitly approve it for this permission.
		return ErrInvalidDelegation
	default:
		return ErrInvalidDelegation
	}
	return nil
}

func validDelegationPermissions(codes []string) bool {
	if len(codes) != 1 || strings.TrimSpace(codes[0]) != DelegableProposalStageApproval {
		return false
	}
	return true
}

func requireDelegablePermissions(ctx context.Context, tx *sql.Tx, codes []string) error {
	if !validDelegationPermissions(codes) {
		return ErrInvalidDelegation
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM access.permissions
			WHERE permission_code=$1 AND is_delegable=TRUE
		)
	`, DelegableProposalStageApproval).Scan(&exists); err != nil {
		return fmt.Errorf("verify delegation permission allowlist: %w", err)
	}
	if !exists {
		return ErrInvalidDelegation
	}
	return nil
}

func replaceDelegationPermissions(ctx context.Context, tx *sql.Tx, delegationID string, codes []string) error {
	if !validDelegationPermissions(codes) {
		return ErrInvalidDelegation
	}
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM access.delegation_permissions WHERE delegation_id=$1::uuid", delegationID,
	); err != nil {
		return fmt.Errorf("replace delegation permission set: %w", err)
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO access.delegation_permissions (delegation_id, permission_id)
		SELECT $1::uuid, id FROM access.permissions
		WHERE permission_code=$2 AND is_delegable=TRUE
	`, delegationID, DelegableProposalStageApproval)
	if err != nil {
		return fmt.Errorf("insert delegation permission: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify delegation permission insert: %w", err)
	}
	if affected != 1 {
		return ErrInvalidDelegation
	}
	return nil
}

func writeDelegationAudit(ctx context.Context, tx *sql.Tx, action, delegationID, reasonCode string) error {
	event := auditlog.EventFromContext(ctx, action, auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "delegation", delegationID
	event.ReasonCode = reasonCode
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil {
		return fmt.Errorf("write delegation audit event: %w", err)
	}
	return nil
}
