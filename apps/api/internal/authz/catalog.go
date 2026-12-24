package authz

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

const (
	defaultCatalogLimit = 25
	maxCatalogLimit = 100
)

type OrganizationPeriod struct {
	ID string `json:"id"`
	Code string `json:"period_code"`
	Name string `json:"name"`
	StartsOn string `json:"starts_on"`
	EndsOn *string `json:"ends_on,omitempty"`
	Status string `json:"status"`
}

type OrganizationDivision struct {
	ID string `json:"id"`
	PeriodID string `json:"period_id"`
	Code string `json:"division_code"`
	Name string `json:"name"`
	Description string `json:"description,omitempty"`
	SortOrder int `json:"sort_order"`
}

type AssignmentCandidate struct {
	UserID string `json:"user_id"`
	Username string `json:"username"`
	FullName string `json:"full_name"`
	MemberNumber string `json:"member_number,omitempty"`
}

type CatalogList[T any] struct {
	Items []T `json:"items"`
	Limit int `json:"limit"`
	Offset int `json:"offset"`
}

func (s *AssignmentService) ListManageablePeriods(ctx context.Context, actorUserID string) ([]OrganizationPeriod, error) {
	if s == nil || s.db == nil || s.authorization == nil {
		return nil, ErrAssignmentUnavailable
	}
	actorUserID = strings.TrimSpace(actorUserID)
	if !isUUIDLike(actorUserID) {
		return nil, ErrInvalidAssignment
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, period_code, name, starts_on::text, ends_on::text, status
		FROM organization.periods
		WHERE status = 'active'
		ORDER BY starts_on DESC, period_code DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("query organization periods: %w", err)
	}
	defer rows.Close()

	result := make([]OrganizationPeriod, 0)
	for rows.Next() {
		var item OrganizationPeriod
		var endsOn sql.NullString
		if err := rows.Scan(&item.ID, &item.Code, &item.Name, &item.StartsOn, &endsOn, &item.Status); err != nil {
			return nil, fmt.Errorf("scan organization period: %w", err)
		}
		periodDecision, err := s.authorization.evaluate(ctx, s.db, actorUserID, PermissionRoleAssignmentManage,
			Scope{Type: ScopePeriod, PeriodID: item.ID})
		if err != nil {
			return nil, fmt.Errorf("authorize period catalog entry: %w", err)
		}
		allowed := periodDecision.Allowed
		if !allowed {
			var divisions []string
			divisionRows, queryErr := s.db.QueryContext(ctx, `
				SELECT id::text FROM organization.divisions
				WHERE period_id = $1::uuid AND status = 'active'
				ORDER BY sort_order, division_code
			`, item.ID)
			if queryErr != nil {
				return nil, fmt.Errorf("query period divisions for catalog authorization: %w", queryErr)
			}
			for divisionRows.Next() {
				var divisionID string
				if scanErr := divisionRows.Scan(&divisionID); scanErr != nil {
					divisionRows.Close()
					return nil, fmt.Errorf("scan division for catalog authorization: %w", scanErr)
				}
				divisions = append(divisions, divisionID)
			}
			if queryErr := divisionRows.Err(); queryErr != nil {
				divisionRows.Close()
				return nil, fmt.Errorf("iterate divisions for catalog authorization: %w", queryErr)
			}
			divisionRows.Close()
			for _, divisionID := range divisions {
				decision, evalErr := s.authorization.evaluate(ctx, s.db, actorUserID, PermissionRoleAssignmentManage,
					Scope{Type: ScopeDivision, PeriodID: item.ID, DivisionID: divisionID})
				if evalErr != nil {
					return nil, fmt.Errorf("authorize division period catalog entry: %w", evalErr)
				}
				if decision.Allowed {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			continue
		}
		if endsOn.Valid {
			value := endsOn.String
			item.EndsOn = &value
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate organization periods: %w", err)
	}
	return result, nil
}

func (s *AssignmentService) ListManageableDivisions(ctx context.Context, actorUserID, periodID string) ([]OrganizationDivision, error) {
	if s == nil || s.db == nil || s.authorization == nil {
		return nil, ErrAssignmentUnavailable
	}
	actorUserID, periodID = strings.TrimSpace(actorUserID), strings.TrimSpace(periodID)
	if !isUUIDLike(actorUserID) || !isUUIDLike(periodID) {
		return nil, ErrInvalidAssignment
	}
	periodDecision, err := s.authorization.evaluate(ctx, s.db, actorUserID, PermissionRoleAssignmentManage,
		Scope{Type: ScopePeriod, PeriodID: periodID})
	if err != nil {
		return nil, fmt.Errorf("authorize period division catalog: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, period_id::text, division_code, name, COALESCE(description, ''), sort_order
		FROM organization.divisions
		WHERE period_id = $1::uuid AND status = 'active'
		ORDER BY sort_order, division_code
	`, periodID)
	if err != nil {
		return nil, fmt.Errorf("query organization divisions: %w", err)
	}
	defer rows.Close()
	result := make([]OrganizationDivision, 0)
	for rows.Next() {
		var item OrganizationDivision
		if err := rows.Scan(&item.ID, &item.PeriodID, &item.Code, &item.Name, &item.Description, &item.SortOrder); err != nil {
			return nil, fmt.Errorf("scan organization division: %w", err)
		}
		allowed := periodDecision.Allowed
		if !allowed {
			decision, evalErr := s.authorization.evaluate(ctx, s.db, actorUserID, PermissionRoleAssignmentManage,
				Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: item.ID})
			if evalErr != nil {
				return nil, fmt.Errorf("authorize division catalog entry: %w", evalErr)
			}
			allowed = decision.Allowed
		}
		if allowed {
			result = append(result, item)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate organization divisions: %w", err)
	}
	if len(result) == 0 && !periodDecision.Allowed {
		if _, err := s.authorization.deny(ctx, PermissionRoleAssignmentManage, "no_manageable_division_in_period"); err != nil {
			return nil, err
		}
		return nil, ErrAssignmentDenied
	}
	return result, nil
}

func (s *AssignmentService) SearchAssignmentCandidates(ctx context.Context, actorUserID string, scope Scope, search string, limit, offset int) (CatalogList[AssignmentCandidate], error) {
	if s == nil || s.db == nil || s.authorization == nil {
		return CatalogList[AssignmentCandidate]{}, ErrAssignmentUnavailable
	}
	actorUserID, search = strings.TrimSpace(actorUserID), strings.TrimSpace(search)
	if !isUUIDLike(actorUserID) || scope.Validate() != nil ||
		(scope.Type != ScopePeriod && scope.Type != ScopeDivision) ||
		len([]rune(search)) < 2 || len([]rune(search)) > 80 {
		return CatalogList[AssignmentCandidate]{}, ErrInvalidAssignment
	}
	if limit == 0 {
		limit = defaultCatalogLimit
	}
	if limit < 1 || limit > maxCatalogLimit || offset < 0 || offset > 10000 {
		return CatalogList[AssignmentCandidate]{}, ErrInvalidAssignment
	}
	decision, err := s.authorization.evaluate(ctx, s.db, actorUserID, PermissionRoleAssignmentManage, scope)
	if err != nil {
		return CatalogList[AssignmentCandidate]{}, fmt.Errorf("authorize assignment candidate search: %w", err)
	}
	if !decision.Allowed {
		if _, auditErr := s.authorization.deny(ctx, PermissionRoleAssignmentManage, decision.ReasonCode); auditErr != nil {
			return CatalogList[AssignmentCandidate]{}, auditErr
		}
		return CatalogList[AssignmentCandidate]{}, ErrAssignmentDenied
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT account.id::text, account.username, member.full_name, COALESCE(member.member_number, '')
		FROM identity.users AS account
		INNER JOIN organization.members AS member ON member.id = account.member_id
		INNER JOIN organization.memberships AS membership ON membership.member_id = member.id
		WHERE account.status = 'active'
		  AND member.status = 'active'
		  AND membership.period_id = $1::uuid
		  AND membership.status = 'active'
		  AND (membership.starts_on IS NULL OR membership.starts_on <= CURRENT_DATE)
		  AND (membership.ends_on IS NULL OR membership.ends_on >= CURRENT_DATE)
		  AND (
		    $2::uuid IS NULL OR EXISTS (
		      SELECT 1
		      FROM organization.member_appointments AS appointment
		      INNER JOIN organization.positions AS position ON position.id = appointment.position_id
		      WHERE appointment.membership_id = membership.id
		        AND appointment.period_id = membership.period_id
		        AND appointment.division_id = $2::uuid
		        AND appointment.status = 'active'
		        AND position.status = 'active'
		        AND position.period_id = appointment.period_id
		        AND (appointment.starts_on IS NULL OR appointment.starts_on <= CURRENT_DATE)
		        AND (appointment.ends_on IS NULL OR appointment.ends_on >= CURRENT_DATE)
		    )
		  )
		  AND (
		    position(lower($3) in lower(account.username)) > 0
		    OR position(lower($3) in lower(member.full_name)) > 0
		    OR position(lower($3) in lower(COALESCE(member.member_number, ''))) > 0
		  )
		ORDER BY member.full_name, account.username
		LIMIT $4 OFFSET $5
	`, scope.PeriodID, nullableUUID(scope.DivisionID), search, limit, offset)
	if err != nil {
		return CatalogList[AssignmentCandidate]{}, fmt.Errorf("query assignment candidates: %w", err)
	}
	defer rows.Close()
	result := CatalogList[AssignmentCandidate]{Items: make([]AssignmentCandidate, 0), Limit: limit, Offset: offset}
	for rows.Next() {
		var item AssignmentCandidate
		if err := rows.Scan(&item.UserID, &item.Username, &item.FullName, &item.MemberNumber); err != nil {
			return CatalogList[AssignmentCandidate]{}, fmt.Errorf("scan assignment candidate: %w", err)
		}
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return CatalogList[AssignmentCandidate]{}, fmt.Errorf("iterate assignment candidates: %w", err)
	}
	return result, nil
}


// ListAuthorizedPeriods returns only periods where the user currently has the
// requested permission. It evaluates every persisted period with the same
// authorization engine used by protected resource routes.
func (s *Service) ListAuthorizedPeriods(ctx context.Context, userID, permissionCode string) ([]OrganizationPeriod, error) {
	if s == nil || s.db == nil {
		return nil, ErrUnavailable
	}
	userID = strings.TrimSpace(userID)
	if !isUUIDLike(userID) || !permissionCodePattern.MatchString(permissionCode) {
		return nil, ErrInvalidAssignment
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, period_code, name, starts_on::text, ends_on::text, status
		FROM organization.periods
		ORDER BY starts_on DESC, period_code DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("query organization periods: %w", err)
	}
	candidates := make([]OrganizationPeriod, 0)
	for rows.Next() {
		var item OrganizationPeriod
		var endsOn sql.NullString
		if err := rows.Scan(&item.ID, &item.Code, &item.Name, &item.StartsOn, &endsOn, &item.Status); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan organization period: %w", err)
		}
		if endsOn.Valid {
			value := endsOn.String
			item.EndsOn = &value
		}
		candidates = append(candidates, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate organization periods: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close organization periods: %w", err)
	}

	authorized := make([]OrganizationPeriod, 0, len(candidates))
	for _, item := range candidates {
		decision, err := s.evaluate(ctx, s.db, userID, permissionCode,
			Scope{Type: ScopePeriod, PeriodID: item.ID})
		if err != nil {
			return nil, fmt.Errorf("authorize period catalog entry: %w", err)
		}
		if decision.Allowed {
			authorized = append(authorized, item)
		}
	}
	return authorized, nil
}
