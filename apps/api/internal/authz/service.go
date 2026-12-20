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

var permissionCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_.:-]{0,119}$`)

var ErrUnavailable = errors.New("authorization service database is required")

type Decision struct {
	Allowed    bool
	ReasonCode string
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// Authorize applies default-deny RBAC + scope ABAC. A global assignment grants
// access to all supported scopes; a period assignment includes divisions in
// that period; a division assignment is limited to that exact division.
// Project scope remains denied until its domain table and FK are introduced.
func (s *Service) Authorize(ctx context.Context, userID, permissionCode string, scope Scope) (Decision, error) {
	if s == nil || s.db == nil {
		return Decision{}, ErrUnavailable
	}
	if strings.TrimSpace(userID) == "" {
		return s.deny(ctx, permissionCode, "subject_missing")
	}
	if !permissionCodePattern.MatchString(permissionCode) {
		return s.deny(ctx, "permission_code_invalid", "permission_code_invalid")
	}
	if err := scope.Validate(); err != nil {
		if errors.Is(err, ErrProjectScopeUnavailable) {
			return s.deny(ctx, permissionCode, "project_scope_unavailable")
		}
		return s.deny(ctx, permissionCode, "invalid_scope")
	}

	var permissionExists bool
	if err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM access.permissions
			WHERE permission_code = $1
		)
	`, permissionCode).Scan(&permissionExists); err != nil {
		return Decision{}, fmt.Errorf("lookup authorization permission: %w", err)
	}
	if !permissionExists {
		return s.deny(ctx, permissionCode, "unknown_permission")
	}

	var periodID, divisionID any
	if scope.PeriodID != "" {
		periodID = scope.PeriodID
	}
	if scope.DivisionID != "" {
		divisionID = scope.DivisionID
	}

	var allowed bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM identity.users AS account
			INNER JOIN access.user_role_assignments AS assignment
			    ON assignment.user_id = account.id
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
		)
	`, userID, permissionCode, string(scope.Type), periodID, divisionID).Scan(&allowed)
	if err != nil {
		return Decision{}, fmt.Errorf("evaluate role permission and scope: %w", err)
	}
	if !allowed {
		return s.deny(ctx, permissionCode, "no_matching_active_assignment")
	}
	return Decision{Allowed: true, ReasonCode: "matched_active_assignment"}, nil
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
