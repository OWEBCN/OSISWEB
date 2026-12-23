package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

var (
	permissionCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_.:-]{0,119}$`)
	positionCodePattern   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
)

var (
	ErrUnavailable  = errors.New("authorization service database is required")
	ErrInvalidConfig = errors.New("authorization delegation position codes are invalid")
)

const (
	PermissionRoleAssignmentManage = "access.role_assignment.manage"
)

type Config struct {
	KetuaPositionCode string
	WakilPositionCode string
}

type Decision struct {
	Allowed       bool
	ReasonCode    string
	Delegated     bool
	DelegationID  string
	GrantorUserID string
}

type Service struct {
	db                *sql.DB
	ketuaPositionCode string
	wakilPositionCode string
}

// queryRower is implemented by both *sql.DB and *sql.Tx. It allows callers
// such as RoleAssignmentService to evaluate authorization inside the same
// transaction as a protected state change.
type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// NewServiceWithConfig enables executive role checks and delegated permissions
// only when both canonical organization position codes are explicitly set.
// Empty values keep executive direct authorization and delegation disabled;
// partial or malformed configuration is rejected.
func NewServiceWithConfig(db *sql.DB, config Config) (*Service, error) {
	ketua := strings.ToLower(strings.TrimSpace(config.KetuaPositionCode))
	wakil := strings.ToLower(strings.TrimSpace(config.WakilPositionCode))
	if (ketua == "") != (wakil == "") {
		return nil, ErrInvalidConfig
	}
	if ketua != "" && (!positionCodePattern.MatchString(ketua) || !positionCodePattern.MatchString(wakil) || ketua == wakil) {
		return nil, ErrInvalidConfig
	}
	return &Service{
		db:                db,
		ketuaPositionCode: ketua,
		wakilPositionCode: wakil,
	}, nil
}

// Authorize applies default-deny RBAC + scope ABAC. Direct assignments are
// checked first; then a bounded delegation is checked. Executive direct roles
// (Ketua/Wakil) are only effective when the corresponding active organization
// appointment is verified for the resource period.
func (s *Service) Authorize(ctx context.Context, userID, permissionCode string, scope Scope) (Decision, error) {
	if s == nil || s.db == nil {
		return Decision{}, ErrUnavailable
	}
	decision, err := s.evaluate(ctx, s.db, userID, permissionCode, scope)
	if err != nil {
		return Decision{}, err
	}
	if !decision.Allowed {
		return s.deny(ctx, permissionCode, decision.ReasonCode)
	}
	return decision, nil
}

// evaluate performs the authorization query without writing an audit event.
// Public calls use Authorize, while trusted transactional services use this
// method with their transaction and append the denial event in that same tx.
func (s *Service) evaluate(
	ctx context.Context,
	queryer queryRower,
	userID, permissionCode string,
	scope Scope,
) (Decision, error) {
	if s == nil || queryer == nil {
		return Decision{}, ErrUnavailable
	}
	if strings.TrimSpace(userID) == "" {
		return Decision{ReasonCode: "subject_missing"}, nil
	}
	if !permissionCodePattern.MatchString(permissionCode) {
		return Decision{ReasonCode: "permission_code_invalid"}, nil
	}
	if err := scope.Validate(); err != nil {
		return Decision{ReasonCode: "invalid_scope"}, nil
	}
	// Resolve project scope exclusively from the persisted Proker record.
	// Client-supplied period/division identifiers are never accepted here.
	if scope.Type == ScopeProject {
		var periodID string
		var divisionID sql.NullString
		err := queryer.QueryRowContext(ctx, "SELECT period_id::text, division_id::text FROM operations.prokers WHERE id = $1::uuid", scope.ProjectID).Scan(&periodID, &divisionID)
		if errors.Is(err, sql.ErrNoRows) {
			return Decision{ReasonCode: "project_not_found"}, nil
		}
		if err != nil {
			return Decision{}, fmt.Errorf("resolve project authorization scope: %w", err)
		}
		scope = Scope{Type: ScopePeriod, PeriodID: periodID}
		if divisionID.Valid {
			scope.Type = ScopeDivision
			scope.DivisionID = divisionID.String
		}
	}

	var permissionExists bool
	if err := queryer.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM access.permissions
			WHERE permission_code = $1
		)
	`, permissionCode).Scan(&permissionExists); err != nil {
		return Decision{}, fmt.Errorf("lookup authorization permission: %w", err)
	}
	if !permissionExists {
		return Decision{ReasonCode: "unknown_permission"}, nil
	}

	periodID, divisionID := scopeParameters(scope)
	var directlyAllowed bool
	err := queryer.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM identity.users AS account
			INNER JOIN access.user_role_assignments AS assignment
			    ON assignment.user_id = account.id
			INNER JOIN access.roles AS role
			    ON role.id = assignment.role_id
			INNER JOIN access.role_permissions AS role_permission
			    ON role_permission.role_id = assignment.role_id
			INNER JOIN access.permissions AS permission
			    ON permission.id = role_permission.permission_id
			WHERE account.id = $1::uuid
			  AND account.status = 'active'
			  AND permission.permission_code = $2
			  AND assignment.revoked_at IS NULL
			  AND assignment.starts_at <= clock_timestamp()
			  AND (assignment.ends_at IS NULL OR assignment.ends_at > clock_timestamp())
			  AND (
			      assignment.scope_type = 'global'
			      OR (
			          $3 = 'period'
			          AND assignment.scope_type = 'period'
			          AND assignment.period_id = $4::uuid
			      )
			      OR (
			          $3 = 'division'
			          AND assignment.scope_type = 'period'
			          AND assignment.period_id = $4::uuid
			      )
			      OR (
			          $3 = 'division'
			          AND assignment.scope_type = 'division'
			          AND assignment.period_id = $4::uuid
			          AND assignment.division_id = $5::uuid
			      )
			  )
			  AND (
			      role.role_code NOT IN ('ketua_osis', 'wakil_ketua_osis')
			      OR (
			          $6 <> ''
			          AND $7 <> ''
			          AND EXISTS (
			              SELECT 1
			              FROM organization.periods AS authority_period
			              WHERE authority_period.status = 'active'
			                AND authority_period.id = CASE
			                    WHEN $3 = 'global'
			                    THEN (
			                        SELECT active_period.id
			                        FROM organization.periods AS active_period
			                        WHERE active_period.status = 'active'
			                        LIMIT 1
			                    )
			                    ELSE $4::uuid
			                END
			                AND EXISTS (
			                    SELECT 1
			                    FROM identity.users AS officer_account
			                    INNER JOIN organization.members AS officer_member
			                        ON officer_member.id = officer_account.member_id
			                    INNER JOIN organization.memberships AS officer_membership
			                        ON officer_membership.member_id = officer_member.id
			                    INNER JOIN organization.member_appointments AS officer_appointment
			                        ON officer_appointment.membership_id = officer_membership.id
			                    INNER JOIN organization.positions AS officer_position
			                        ON officer_position.id = officer_appointment.position_id
			                    WHERE officer_account.id = account.id
			                      AND officer_account.status = 'active'
			                      AND officer_member.status = 'active'
			                      AND officer_membership.period_id = authority_period.id
			                      AND officer_membership.status = 'active'
			                      AND (officer_membership.starts_on IS NULL OR officer_membership.starts_on <= CURRENT_DATE)
			                      AND (officer_membership.ends_on IS NULL OR officer_membership.ends_on >= CURRENT_DATE)
			                      AND officer_appointment.period_id = authority_period.id
			                      AND officer_appointment.status = 'active'
			                      AND officer_appointment.division_id IS NULL
			                      AND (officer_appointment.starts_on IS NULL OR officer_appointment.starts_on <= CURRENT_DATE)
			                      AND (officer_appointment.ends_on IS NULL OR officer_appointment.ends_on >= CURRENT_DATE)
			                      AND officer_position.period_id = authority_period.id
			                      AND officer_position.status = 'active'
			                      AND officer_position.position_code = CASE
			                          WHEN role.role_code = 'ketua_osis' THEN $6
			                          ELSE $7
			                      END
			                )
			          )
			      )
			  )
		)
	`, userID, permissionCode, string(scope.Type), periodID, divisionID,
		s.ketuaPositionCode, s.wakilPositionCode).Scan(&directlyAllowed)
	if err != nil {
		return Decision{}, fmt.Errorf("evaluate direct role permission and scope: %w", err)
	}
	if directlyAllowed {
		return Decision{Allowed: true, ReasonCode: "matched_active_assignment"}, nil
	}

	delegated, found, err := s.authorizeDelegation(ctx, queryer, userID, permissionCode, scope)
	if err != nil {
		return Decision{}, err
	}
	if found {
		return delegated, nil
	}
	return Decision{ReasonCode: "no_matching_active_assignment_or_delegation"}, nil
}

func scopeParameters(scope Scope) (any, any) {
	var periodID, divisionID any
	if scope.PeriodID != "" {
		periodID = scope.PeriodID
	}
	if scope.DivisionID != "" {
		divisionID = scope.DivisionID
	}
	return periodID, divisionID
}

// authorizeDelegation only accepts the exact permission stored on an active
// delegation, and re-validates both people's current organization appointments
// on every check. The grantor must be Ketua and the delegate Wakil Ketua in the
// same active period. Only global/period/division scopes are supported.
func (s *Service) authorizeDelegation(
	ctx context.Context,
	queryer queryRower,
	delegateUserID, permissionCode string,
	scope Scope,
) (Decision, bool, error) {
	if s.ketuaPositionCode == "" || s.wakilPositionCode == "" {
		return Decision{}, false, nil
	}
	periodID, divisionID := scopeParameters(scope)
	var delegationID, grantorUserID string
	err := queryer.QueryRowContext(ctx, `
		SELECT delegation.id::text, delegation.grantor_user_id::text
		FROM access.delegations AS delegation
		INNER JOIN access.delegation_permissions AS delegated_permission
		    ON delegated_permission.delegation_id = delegation.id
		INNER JOIN access.permissions AS permission
		    ON permission.id = delegated_permission.permission_id
		INNER JOIN identity.users AS delegate_account
		    ON delegate_account.id = delegation.delegate_user_id
		WHERE delegation.delegate_user_id = $1::uuid
		  AND delegation.created_by = delegation.grantor_user_id
		  AND delegate_account.status = 'active'
		  AND permission.permission_code = $2
		  AND permission.is_delegable = TRUE
		  AND delegation.revoked_at IS NULL
		  AND delegation.grant_period_id IS NOT NULL
          AND EXISTS (
              SELECT 1
              FROM access.delegation_events AS creation_event
              WHERE creation_event.delegation_id = delegation.id
                AND creation_event.event_type = 'created'
                AND creation_event.revision_number = 1
                AND creation_event.grant_period_id = delegation.grant_period_id
                AND creation_event.actor_user_id = delegation.grantor_user_id
          )
		  AND delegation.starts_at <= clock_timestamp()
		  AND (delegation.ends_at IS NULL OR delegation.ends_at > clock_timestamp())
		  AND (
		      delegation.scope_type = 'global'
		      OR (
		          $3 IN ('period', 'division')
		          AND delegation.scope_type = 'period'
		          AND delegation.period_id = $4::uuid
		      )
		      OR (
		          $3 = 'division'
		          AND delegation.scope_type = 'division'
		          AND delegation.period_id = $4::uuid
		          AND delegation.division_id = $5::uuid
		      )
		  )
		  AND EXISTS (
		      SELECT 1
		      FROM organization.periods AS authority_period
		      WHERE authority_period.status = 'active'
		        AND authority_period.id = delegation.grant_period_id
		        AND EXISTS (
		            SELECT 1
		            FROM identity.users AS grantor_account
		            INNER JOIN organization.members AS grantor_member
		                ON grantor_member.id = grantor_account.member_id
		            INNER JOIN organization.memberships AS grantor_membership
		                ON grantor_membership.member_id = grantor_member.id
		            INNER JOIN organization.member_appointments AS grantor_appointment
		                ON grantor_appointment.membership_id = grantor_membership.id
		            INNER JOIN organization.positions AS grantor_position
		                ON grantor_position.id = grantor_appointment.position_id
		            WHERE grantor_account.id = delegation.grantor_user_id
		              AND grantor_account.status = 'active'
		              AND grantor_member.status = 'active'
		              AND grantor_membership.period_id = authority_period.id
		              AND grantor_membership.status = 'active'
		              AND (grantor_membership.starts_on IS NULL OR grantor_membership.starts_on <= CURRENT_DATE)
		              AND (grantor_membership.ends_on IS NULL OR grantor_membership.ends_on >= CURRENT_DATE)
		              AND grantor_appointment.period_id = authority_period.id
		              AND grantor_appointment.status = 'active'
		              AND grantor_appointment.division_id IS NULL
		              AND (grantor_appointment.starts_on IS NULL OR grantor_appointment.starts_on <= CURRENT_DATE)
		              AND (grantor_appointment.ends_on IS NULL OR grantor_appointment.ends_on >= CURRENT_DATE)
		              AND grantor_position.period_id = authority_period.id
		              AND grantor_position.status = 'active'
		              AND grantor_position.position_code = $6
		        )
		        AND EXISTS (
		            SELECT 1
		            FROM organization.members AS delegate_member
		            INNER JOIN organization.memberships AS delegate_membership
		                ON delegate_membership.member_id = delegate_member.id
		            INNER JOIN organization.member_appointments AS delegate_appointment
		                ON delegate_appointment.membership_id = delegate_membership.id
		            INNER JOIN organization.positions AS delegate_position
		                ON delegate_position.id = delegate_appointment.position_id
		            WHERE delegate_member.id = delegate_account.member_id
		              AND delegate_member.status = 'active'
		              AND delegate_membership.period_id = authority_period.id
		              AND delegate_membership.status = 'active'
		              AND (delegate_membership.starts_on IS NULL OR delegate_membership.starts_on <= CURRENT_DATE)
		              AND (delegate_membership.ends_on IS NULL OR delegate_membership.ends_on >= CURRENT_DATE)
		              AND delegate_appointment.period_id = authority_period.id
		              AND delegate_appointment.status = 'active'
		              AND delegate_appointment.division_id IS NULL
		              AND (delegate_appointment.starts_on IS NULL OR delegate_appointment.starts_on <= CURRENT_DATE)
		              AND (delegate_appointment.ends_on IS NULL OR delegate_appointment.ends_on >= CURRENT_DATE)
		              AND delegate_position.period_id = authority_period.id
		              AND delegate_position.status = 'active'
		              AND delegate_position.position_code = $7
		        )
		  )
		ORDER BY delegation.created_at DESC
		LIMIT 1
	`, delegateUserID, permissionCode, string(scope.Type), periodID, divisionID,
		s.ketuaPositionCode, s.wakilPositionCode).Scan(&delegationID, &grantorUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return Decision{}, false, nil
	}
	if err != nil {
		return Decision{}, false, fmt.Errorf("evaluate delegated permission: %w", err)
	}
	return Decision{
		Allowed:       true,
		ReasonCode:    "matched_active_delegation",
		Delegated:     true,
		DelegationID:  delegationID,
		GrantorUserID: grantorUserID,
	}, true, nil
}

func (s *Service) deny(ctx context.Context, permissionCode, reason string) (Decision, error) {
	event := auditlog.EventFromContext(ctx, "authz.access.denied", auditlog.OutcomeDenied)
	if permissionCode != "" && len(permissionCode) <= 120 {
		event.ReasonCode = permissionCode
	} else {
		event.ReasonCode = reason
	}
	if err := auditlog.NewWriter(s.db).Write(ctx, event); err != nil {
		return Decision{}, fmt.Errorf("audit denied authorization decision: %w", err)
	}
	return Decision{Allowed: false, ReasonCode: reason}, nil
}
