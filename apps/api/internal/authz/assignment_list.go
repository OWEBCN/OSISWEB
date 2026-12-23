package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

const (
	defaultAssignmentListLimit = 50
	maxAssignmentListLimit     = 100
)

type RoleAssignmentListFilter struct {
	Scope  Scope
	Status string
	Limit  int
	Offset int
}

type RoleAssignmentRecord struct {
	AssignmentID      string     `json:"assignment_id"`
	UserID            string     `json:"user_id"`
	Username          string     `json:"username"`
	FullName          string     `json:"full_name,omitempty"`
	AccountStatus     string     `json:"account_status"`
	RoleCode          string     `json:"role_code"`
	ScopeType         string     `json:"scope_type"`
	PeriodID          string     `json:"period_id"`
	DivisionID        string     `json:"division_id,omitempty"`
	StartsAt          time.Time  `json:"starts_at"`
	EndsAt            *time.Time `json:"ends_at,omitempty"`
	AssignedBy        string     `json:"assigned_by"`
	AssignedByName    string     `json:"assigned_by_name,omitempty"`
	Reason            string     `json:"reason"`
	CreatedAt         time.Time  `json:"created_at"`
	RevokedAt         *time.Time `json:"revoked_at,omitempty"`
	RevokedBy         string     `json:"revoked_by,omitempty"`
	RevocationReason  string     `json:"revocation_reason,omitempty"`
}

type RoleAssignmentListResult struct {
	Items  []RoleAssignmentRecord `json:"items"`
	Limit  int                    `json:"limit"`
	Offset int                    `json:"offset"`
}

func (s *AssignmentService) ListRoleAssignments(
	ctx context.Context,
	actorUserID string,
	filter RoleAssignmentListFilter,
) (RoleAssignmentListResult, error) {
	if s == nil || s.db == nil || s.authorization == nil {
		return RoleAssignmentListResult{}, ErrAssignmentUnavailable
	}
	actorUserID = strings.TrimSpace(actorUserID)
	filter.Status = strings.ToLower(strings.TrimSpace(filter.Status))
	if !isUUIDLike(actorUserID) || filter.Scope.Validate() != nil ||
		(filter.Scope.Type != ScopePeriod && filter.Scope.Type != ScopeDivision) {
		return RoleAssignmentListResult{}, ErrInvalidAssignment
	}
	if filter.Status == "" {
		filter.Status = "active"
	}
	if filter.Status != "active" && filter.Status != "revoked" && filter.Status != "all" {
		return RoleAssignmentListResult{}, ErrInvalidAssignment
	}
	if filter.Limit == 0 {
		filter.Limit = defaultAssignmentListLimit
	}
	if filter.Limit < 1 || filter.Limit > maxAssignmentListLimit || filter.Offset < 0 || filter.Offset > 10000 {
		return RoleAssignmentListResult{}, ErrInvalidAssignment
	}

	decision, err := s.authorization.evaluate(ctx, s.db, actorUserID, PermissionRoleAssignmentManage, filter.Scope)
	if err != nil {
		return RoleAssignmentListResult{}, fmt.Errorf("authorize role assignment listing: %w", err)
	}
	if !decision.Allowed {
		denialCtx := auditlog.WithActor(ctx, auditlog.Actor{UserID: actorUserID, Type: auditlog.ActorUser})
		_, auditErr := s.authorization.deny(denialCtx, PermissionRoleAssignmentManage, decision.ReasonCode)
		if auditErr != nil {
			return RoleAssignmentListResult{}, auditErr
		}
		return RoleAssignmentListResult{}, ErrAssignmentDenied
	}

	// Division identifiers are period-bound. Validate this only after
	// authorization so an unauthorized caller cannot probe division existence.
	if filter.Scope.Type == ScopeDivision {
		var divisionBelongsToPeriod bool
		if err := s.db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM organization.divisions
				WHERE id = $1::uuid
				  AND period_id = $2::uuid
			)
		`, filter.Scope.DivisionID, filter.Scope.PeriodID).Scan(&divisionBelongsToPeriod); err != nil {
			return RoleAssignmentListResult{}, fmt.Errorf("validate role assignment list division scope: %w", err)
		}
		if !divisionBelongsToPeriod {
			return RoleAssignmentListResult{}, ErrInvalidAssignment
		}
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT
			assignment.id::text,
			account.id::text,
			account.username,
			COALESCE(member.full_name, ''),
			account.status,
			role.role_code,
			assignment.scope_type,
			assignment.period_id::text,
			COALESCE(assignment.division_id::text, ''),
			assignment.starts_at,
			assignment.ends_at,
			assignment.assigned_by::text,
			COALESCE(assigner_member.full_name, ''),
			assignment.reason,
			assignment.created_at,
			assignment.revoked_at,
			COALESCE(assignment.revoked_by::text, ''),
			COALESCE(assignment.revocation_reason, '')
		FROM access.user_role_assignments AS assignment
		INNER JOIN identity.users AS account ON account.id = assignment.user_id
		LEFT JOIN organization.members AS member ON member.id = account.member_id
		INNER JOIN access.roles AS role ON role.id = assignment.role_id
		INNER JOIN identity.users AS assigner ON assigner.id = assignment.assigned_by
		LEFT JOIN organization.members AS assigner_member ON assigner_member.id = assigner.member_id
		WHERE assignment.period_id = $1::uuid
		  AND (
		      $2::uuid IS NULL
		      OR assignment.scope_type = 'period'
		      OR (assignment.scope_type = 'division' AND assignment.division_id = $2::uuid)
		  )
		  AND (
		      $3 = 'all'
		      OR ($3 = 'active' AND assignment.revoked_at IS NULL
		          AND assignment.starts_at <= clock_timestamp()
		          AND (assignment.ends_at IS NULL OR assignment.ends_at > clock_timestamp()))
		      OR ($3 = 'revoked' AND assignment.revoked_at IS NOT NULL)
		  )
		ORDER BY assignment.created_at DESC, assignment.id DESC
		LIMIT $4 OFFSET $5
	`, filter.Scope.PeriodID, nullableUUID(filter.Scope.DivisionID), filter.Status, filter.Limit, filter.Offset)
	if err != nil {
		return RoleAssignmentListResult{}, fmt.Errorf("query role assignments: %w", err)
	}
	defer rows.Close()

	result := RoleAssignmentListResult{Items: make([]RoleAssignmentRecord, 0), Limit: filter.Limit, Offset: filter.Offset}
	for rows.Next() {
		var item RoleAssignmentRecord
		var fullName, divisionID, assignerName, revokedBy, revocationReason sql.NullString
		var endsAt, revokedAt sql.NullTime
		if err := rows.Scan(
			&item.AssignmentID, &item.UserID, &item.Username, &fullName, &item.AccountStatus,
			&item.RoleCode, &item.ScopeType, &item.PeriodID, &divisionID, &item.StartsAt,
			&endsAt, &item.AssignedBy, &assignerName, &item.Reason, &item.CreatedAt,
			&revokedAt, &revokedBy, &revocationReason,
		); err != nil {
			return RoleAssignmentListResult{}, fmt.Errorf("scan role assignment: %w", err)
		}
		item.FullName = fullName.String
		item.DivisionID = divisionID.String
		item.AssignedByName = assignerName.String
		item.RevokedBy = revokedBy.String
		item.RevocationReason = revocationReason.String
		if endsAt.Valid {
			value := endsAt.Time
			item.EndsAt = &value
		}
		if revokedAt.Valid {
			value := revokedAt.Time
			item.RevokedAt = &value
		}
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return RoleAssignmentListResult{}, fmt.Errorf("iterate role assignments: %w", err)
	}
	return result, nil
}

func nullableUUID(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func (h *AssignmentHTTPHandler) list(w http.ResponseWriter, r *http.Request) {
	principal, err := h.authenticate(r)
	if err != nil {
		writeAssignmentAuthenticationError(w, err)
		return
	}
	query := r.URL.Query()
	periodID := strings.TrimSpace(query.Get("period_id"))
	divisionID := strings.TrimSpace(query.Get("division_id"))
	if !isUUIDLike(periodID) || (divisionID != "" && !isUUIDLike(divisionID)) {
		writeAssignmentHTTPError(w, http.StatusBadRequest, "valid period_id and optional division_id are required")
		return
	}
	scope := Scope{Type: ScopePeriod, PeriodID: periodID}
	if divisionID != "" {
		scope.Type = ScopeDivision
		scope.DivisionID = divisionID
	}
	limit := defaultAssignmentListLimit
	offset := 0
	if raw := query.Get("limit"); raw != "" {
		parsed, parseErr := strconv.Atoi(raw)
		if parseErr != nil {
			writeAssignmentHTTPError(w, http.StatusBadRequest, "invalid pagination")
			return
		}
		limit = parsed
	}
	if raw := query.Get("offset"); raw != "" {
		parsed, parseErr := strconv.Atoi(raw)
		if parseErr != nil {
			writeAssignmentHTTPError(w, http.StatusBadRequest, "invalid pagination")
			return
		}
		offset = parsed
	}
	result, err := h.assignments.ListRoleAssignments(r.Context(), principal.UserID, RoleAssignmentListFilter{
		Scope: scope, Status: query.Get("status"), Limit: limit, Offset: offset,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidAssignment) {
			writeAssignmentHTTPError(w, http.StatusBadRequest, "invalid role assignment list filter")
			return
		}
		writeAssignmentServiceError(w, err)
		return
	}
	writeAssignmentJSON(w, http.StatusOK, result)
}
