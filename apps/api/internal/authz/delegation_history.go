package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	MaxDelegationHistoryPageSize = 100
	DefaultDelegationHistoryPageSize = 25
	MaxDelegationHistoryEventsPerPage = 5000
)

var (
	ErrInvalidDelegationHistoryFilter = errors.New("delegation history filter is invalid")
	ErrDelegationHistoryEventsExceeded = errors.New("delegation history event count exceeds the bounded page limit")
)

type DelegationHistoryFilter struct {
	GrantPeriodID string
	Status        string
	CreatedFrom   *time.Time
	CreatedUntil  *time.Time
	BeforeCreatedAt *time.Time
	BeforeID      string
	Limit         int
}

type DelegationHistoryEvent struct {
	RevisionNumber int64     `json:"revision_number"`
	EventType      string    `json:"event_type"`
	ActorName      string    `json:"actor_name"`
	OccurredAt     time.Time `json:"occurred_at"`
	Reason         string    `json:"reason"`
}

type DelegationHistoryItem struct {
	ID             string                    `json:"id"`
	GrantPeriodID  string                    `json:"grant_period_id"`
	PeriodName     string                    `json:"period_name"`
	GrantorName    string                    `json:"grantor_name"`
	DelegateName   string                    `json:"delegate_name"`
	PermissionCodes []string                 `json:"permission_codes"`
	ScopeType      ScopeType                 `json:"scope_type"`
	ScopeLabel     string                    `json:"scope_label,omitempty"`
	StartsAt       time.Time                 `json:"starts_at"`
	EndsAt         *time.Time                `json:"ends_at,omitempty"`
	CreatedAt      time.Time                 `json:"created_at"`
	Status         string                    `json:"status"`
	Events         []DelegationHistoryEvent  `json:"events"`
}

type DelegationHistoryPage struct {
	Items           []DelegationHistoryItem `json:"items"`
	NextCreatedAt   *time.Time              `json:"next_created_at,omitempty"`
	NextID          string                  `json:"next_id,omitempty"`
	HasMore         bool                    `json:"has_more"`
}

// DelegationHistoryService is a read-only personal history projection. Access
// is limited to the immutable grantor/delegate identities; no role or
// caller-supplied visibility flag can broaden the result.
type DelegationHistoryService struct {
	db     *sql.DB
	config Config
}

func NewDelegationHistoryService(db *sql.DB, config Config) (*DelegationHistoryService, error) {
	if db == nil {
		return nil, ErrDelegationUnavailable
	}
	if strings.TrimSpace(config.KetuaPositionCode) == "" || strings.TrimSpace(config.WakilPositionCode) == "" {
		return nil, ErrDelegationUnavailable
	}
	return &DelegationHistoryService{db: db, config: config}, nil
}

func (s *DelegationHistoryService) ListVisible(
	ctx context.Context,
	actorUserID string,
	filter DelegationHistoryFilter,
) (DelegationHistoryPage, error) {
	var page DelegationHistoryPage
	if s == nil || s.db == nil {
		return page, ErrDelegationUnavailable
	}
	actorUserID = strings.TrimSpace(actorUserID)
	if !isUUIDLike(actorUserID) {
		return page, ErrInvalidDelegationHistoryFilter
	}
	filter.Status = strings.ToLower(strings.TrimSpace(filter.Status))
	if filter.Status == "" {
		filter.Status = "all"
	}
	switch filter.Status {
	case "all", "active", "scheduled", "expired", "revoked", "period_closed":
	default:
		return page, ErrInvalidDelegationHistoryFilter
	}
	filter.GrantPeriodID = strings.TrimSpace(filter.GrantPeriodID)
	if filter.GrantPeriodID != "" && !isUUIDLike(filter.GrantPeriodID) {
		return page, ErrInvalidDelegationHistoryFilter
	}
	if filter.BeforeID != "" && (!isUUIDLike(filter.BeforeID) || filter.BeforeCreatedAt == nil) {
		return page, ErrInvalidDelegationHistoryFilter
	}
	if filter.BeforeCreatedAt != nil && filter.BeforeID == "" {
		return page, ErrInvalidDelegationHistoryFilter
	}
	if filter.CreatedFrom != nil && filter.CreatedUntil != nil && !filter.CreatedUntil.After(*filter.CreatedFrom) {
		return page, ErrInvalidDelegationHistoryFilter
	}
	if filter.Limit == 0 {
		filter.Limit = DefaultDelegationHistoryPageSize
	}
	if filter.Limit < 1 || filter.Limit > MaxDelegationHistoryPageSize {
		return page, ErrInvalidDelegationHistoryFilter
	}

	var beforeID any
	if filter.BeforeID != "" {
		beforeID = filter.BeforeID
	}

	rows, err := s.db.QueryContext(ctx, `
		WITH visible AS (
			SELECT
				delegation.id,
				delegation.grant_period_id,
				grant_period.name AS period_name,
				delegation.grantor_user_id,
				COALESCE(NULLIF(BTRIM(grantor_member.full_name), ''), 'Pengguna') AS grantor_name,
				delegation.delegate_user_id,
				COALESCE(NULLIF(BTRIM(delegate_member.full_name), ''), 'Pengguna') AS delegate_name,
				delegation.scope_type,
				CASE
					WHEN delegation.scope_type = 'period' THEN grant_period.name
					WHEN delegation.scope_type = 'division' THEN division.name
					ELSE NULL
				END AS scope_label,
				delegation.starts_at,
				delegation.ends_at,
				delegation.revoked_at,
				delegation.created_at,
				COALESCE((
					SELECT string_agg(permission.permission_code, ',' ORDER BY permission.permission_code)
					FROM access.delegation_permissions AS membership
					JOIN access.permissions AS permission ON permission.id = membership.permission_id
					WHERE membership.delegation_id = delegation.id
				), '') AS permission_codes,
				CASE
					WHEN delegation.revoked_at IS NOT NULL THEN 'revoked'
					WHEN grant_period.status = 'archived' THEN 'period_closed'
					WHEN delegation.ends_at IS NOT NULL AND delegation.ends_at <= clock_timestamp() THEN 'expired'
					WHEN delegation.starts_at > clock_timestamp() THEN 'scheduled'
					ELSE 'active'
				END AS derived_status
			FROM access.delegations AS delegation
			JOIN organization.periods AS grant_period ON grant_period.id = delegation.grant_period_id
			LEFT JOIN organization.divisions AS division
				ON division.id = delegation.division_id AND division.period_id = delegation.grant_period_id
			LEFT JOIN identity.users AS grantor ON grantor.id = delegation.grantor_user_id
			LEFT JOIN organization.members AS grantor_member ON grantor_member.id = grantor.member_id
			LEFT JOIN identity.users AS delegate ON delegate.id = delegation.delegate_user_id
			LEFT JOIN organization.members AS delegate_member ON delegate_member.id = delegate.member_id
			WHERE delegation.grant_period_id IS NOT NULL
			  AND (
				  (delegation.grantor_user_id = $1::uuid AND EXISTS (
					SELECT 1
					FROM identity.users AS officer_account
					JOIN organization.members AS officer_member ON officer_member.id = officer_account.member_id
					JOIN organization.memberships AS officer_membership ON officer_membership.member_id = officer_member.id
					JOIN organization.member_appointments AS officer_appointment ON officer_appointment.membership_id = officer_membership.id
					JOIN organization.positions AS officer_position ON officer_position.id = officer_appointment.position_id
					WHERE officer_account.id = delegation.grantor_user_id
					  AND officer_account.status = 'active'
					  AND officer_member.status = 'active'
					  AND officer_membership.period_id = delegation.grant_period_id
					  AND officer_membership.status = 'active'
					  AND (officer_membership.starts_on IS NULL OR officer_membership.starts_on <= CURRENT_DATE)
					  AND (officer_membership.ends_on IS NULL OR officer_membership.ends_on >= CURRENT_DATE)
					  AND officer_appointment.period_id = delegation.grant_period_id
					  AND officer_appointment.status = 'active'
					  AND officer_appointment.division_id IS NULL
					  AND (officer_appointment.starts_on IS NULL OR officer_appointment.starts_on <= CURRENT_DATE)
					  AND (officer_appointment.ends_on IS NULL OR officer_appointment.ends_on >= CURRENT_DATE)
					  AND officer_position.period_id = delegation.grant_period_id
					  AND officer_position.status = 'active'
					  AND officer_position.position_code = $9
				  ))
				  OR
				  (delegation.delegate_user_id = $1::uuid AND EXISTS (
					SELECT 1
					FROM identity.users AS officer_account
					JOIN organization.members AS officer_member ON officer_member.id = officer_account.member_id
					JOIN organization.memberships AS officer_membership ON officer_membership.member_id = officer_member.id
					JOIN organization.member_appointments AS officer_appointment ON officer_appointment.membership_id = officer_membership.id
					JOIN organization.positions AS officer_position ON officer_position.id = officer_appointment.position_id
					WHERE officer_account.id = delegation.delegate_user_id
					  AND officer_account.status = 'active'
					  AND officer_member.status = 'active'
					  AND officer_membership.period_id = delegation.grant_period_id
					  AND officer_membership.status = 'active'
					  AND (officer_membership.starts_on IS NULL OR officer_membership.starts_on <= CURRENT_DATE)
					  AND (officer_membership.ends_on IS NULL OR officer_membership.ends_on >= CURRENT_DATE)
					  AND officer_appointment.period_id = delegation.grant_period_id
					  AND officer_appointment.status = 'active'
					  AND officer_appointment.division_id IS NULL
					  AND (officer_appointment.starts_on IS NULL OR officer_appointment.starts_on <= CURRENT_DATE)
					  AND (officer_appointment.ends_on IS NULL OR officer_appointment.ends_on >= CURRENT_DATE)
					  AND officer_position.period_id = delegation.grant_period_id
					  AND officer_position.status = 'active'
					  AND officer_position.position_code = $10
				  ))
				)
			  AND (NULLIF($2, '') IS NULL OR delegation.grant_period_id = NULLIF($2, '')::uuid)
			  AND ($3 = 'all' OR
				CASE
					WHEN delegation.revoked_at IS NOT NULL THEN 'revoked'
					WHEN grant_period.status = 'archived' THEN 'period_closed'
					WHEN delegation.ends_at IS NOT NULL AND delegation.ends_at <= clock_timestamp() THEN 'expired'
					WHEN delegation.starts_at > clock_timestamp() THEN 'scheduled'
					ELSE 'active'
				END = $3)
			  AND ($4::timestamptz IS NULL OR delegation.created_at >= $4::timestamptz)
			  AND ($5::timestamptz IS NULL OR delegation.created_at < $5::timestamptz)
			  AND ($6::timestamptz IS NULL OR (delegation.created_at, delegation.id) < ($6::timestamptz, $7::uuid))
			ORDER BY delegation.created_at DESC, delegation.id DESC
			LIMIT $8
		)
		SELECT id::text, grant_period_id::text, period_name,
		       grantor_name, delegate_name,
		       permission_codes, scope_type, COALESCE(scope_label, ''),
		       starts_at, ends_at, created_at, derived_status
		FROM visible
		ORDER BY created_at DESC, id DESC
	`, actorUserID, filter.GrantPeriodID, filter.Status, filter.CreatedFrom, filter.CreatedUntil,
		filter.BeforeCreatedAt, beforeID, filter.Limit+1,
		s.config.KetuaPositionCode, s.config.WakilPositionCode)
	if err != nil {
		return page, fmt.Errorf("query visible delegation history: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var item DelegationHistoryItem
		var permissionCodes string
		var endsAt sql.NullTime
		if err := rows.Scan(
			&item.ID, &item.GrantPeriodID, &item.PeriodName,
			&item.GrantorName, &item.DelegateName,
			&permissionCodes, &item.ScopeType, &item.ScopeLabel,
			&item.StartsAt, &endsAt, &item.CreatedAt, &item.Status,
		); err != nil {
			return page, fmt.Errorf("scan delegation history item: %w", err)
		}
		if endsAt.Valid {
			value := endsAt.Time
			item.EndsAt = &value
		}
		if permissionCodes != "" {
			item.PermissionCodes = strings.Split(permissionCodes, ",")
		} else {
			item.PermissionCodes = []string{}
		}
		item.Events = []DelegationHistoryEvent{}
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return page, fmt.Errorf("iterate delegation history: %w", err)
	}
	if len(page.Items) > filter.Limit {
		page.HasMore = true
		page.Items = page.Items[:filter.Limit]
	}
	if page.HasMore && len(page.Items) > 0 {
		last := page.Items[len(page.Items)-1]
		cursorTime, cursorID := last.CreatedAt, last.ID
		page.NextCreatedAt, page.NextID = &cursorTime, cursorID
	}
	totalEvents := 0
	for index := range page.Items {
		remaining := MaxDelegationHistoryEventsPerPage - totalEvents
		events, err := s.listEvents(ctx, page.Items[index].ID, remaining)
		if err != nil {
			return DelegationHistoryPage{}, err
		}
		totalEvents += len(events)
		page.Items[index].Events = events
	}
	return page, nil
}

func (s *DelegationHistoryService) listEvents(ctx context.Context, delegationID string, remaining int) ([]DelegationHistoryEvent, error) {
	if remaining < 0 {
		return nil, ErrDelegationHistoryEventsExceeded
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT event.revision_number, event.event_type,
		       COALESCE(NULLIF(BTRIM(member.full_name), ''), 'Pengguna') AS actor_name,
		       event.occurred_at, event.reason
		FROM access.delegation_events AS event
		LEFT JOIN identity.users AS account ON account.id = event.actor_user_id
		LEFT JOIN organization.members AS member ON member.id = account.member_id
		WHERE event.delegation_id = $1::uuid
		ORDER BY event.revision_number ASC
		LIMIT $2
	`, delegationID, remaining+1)
	if err != nil {
		return nil, fmt.Errorf("query delegation history events: %w", err)
	}
	defer rows.Close()
	events := make([]DelegationHistoryEvent, 0, min(remaining, 16))
	for rows.Next() {
		var event DelegationHistoryEvent
		if err := rows.Scan(&event.RevisionNumber, &event.EventType,
			&event.ActorName, &event.OccurredAt, &event.Reason); err != nil {
			return nil, fmt.Errorf("scan delegation history event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate delegation history events: %w", err)
	}
	if len(events) > remaining {
		return nil, ErrDelegationHistoryEventsExceeded
	}
	return events, nil
}
}

func (s *DelegationHistoryService) listEvents(ctx context.Context, delegationID string) ([]DelegationHistoryEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT event.revision_number, event.event_type,
		       COALESCE(NULLIF(BTRIM(member.full_name), ''), 'Pengguna') AS actor_name,
		       event.occurred_at, event.reason
		FROM access.delegation_events AS event
		LEFT JOIN identity.users AS account ON account.id = event.actor_user_id
		LEFT JOIN organization.members AS member ON member.id = account.member_id
		WHERE event.delegation_id = $1::uuid
		ORDER BY event.revision_number ASC
	`, delegationID)
	if err != nil {
		return nil, fmt.Errorf("query delegation history events: %w", err)
	}
	defer rows.Close()
	events := make([]DelegationHistoryEvent, 0, 3)
	for rows.Next() {
		var event DelegationHistoryEvent
		if err := rows.Scan(&event.RevisionNumber, &event.EventType,
			&event.ActorName, &event.OccurredAt, &event.Reason); err != nil {
			return nil, fmt.Errorf("scan delegation history event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate delegation history events: %w", err)
	}
	return events, nil
}
