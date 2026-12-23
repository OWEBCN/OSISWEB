package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidDelegationExportAudit = errors.New("delegation export audit record is invalid")

type DelegationExportAuditRecord struct {
	ActorUserID   string
	GrantPeriodID string
	StatusFilter  string
	CreatedFrom   *time.Time
	CreatedUntil  *time.Time
	Outcome       string
	ResultCount   int
	RequestID     string
}

// RecordDelegationExportAttempt writes the structured, append-only audit entry
// required for a delegation-history export. Callers must treat any error as a
// hard failure and must not return a PDF to the client.
func RecordDelegationExportAttempt(ctx context.Context, db *sql.DB, record DelegationExportAuditRecord) (string, error) {
	if db == nil {
		return "", ErrDelegationUnavailable
	}
	record.ActorUserID = strings.TrimSpace(record.ActorUserID)
	record.GrantPeriodID = strings.TrimSpace(record.GrantPeriodID)
	record.StatusFilter = strings.ToLower(strings.TrimSpace(record.StatusFilter))
	record.Outcome = strings.ToLower(strings.TrimSpace(record.Outcome))
	record.RequestID = strings.TrimSpace(record.RequestID)
	if !isUUIDLike(record.ActorUserID) || !isUUIDLike(record.GrantPeriodID) {
		return "", ErrInvalidDelegationExportAudit
	}
	switch record.StatusFilter {
	case "all", "active", "scheduled", "expired", "revoked", "period_closed":
	default:
		return "", ErrInvalidDelegationExportAudit
	}
	switch record.Outcome {
	case "success", "failure", "denied":
	default:
		return "", ErrInvalidDelegationExportAudit
	}
	if record.ResultCount < 0 || record.ResultCount > MaxDelegationPDFExportRecords ||
		(record.Outcome != "success" && record.ResultCount != 0) {
		return "", ErrInvalidDelegationExportAudit
	}
	if record.CreatedFrom != nil && record.CreatedUntil != nil && !record.CreatedUntil.After(*record.CreatedFrom) {
		return "", ErrInvalidDelegationExportAudit
	}
	if len(record.RequestID) > 128 {
		return "", ErrInvalidDelegationExportAudit
	}

	var id string
	err := db.QueryRowContext(ctx, `
		INSERT INTO audit.delegation_export_events (
			actor_user_id, grant_period_id, status_filter,
			created_from, created_until, outcome, result_count, request_id
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, NULLIF($8, ''))
		RETURNING id::text
	`, record.ActorUserID, record.GrantPeriodID, record.StatusFilter,
		record.CreatedFrom, record.CreatedUntil, record.Outcome, record.ResultCount, record.RequestID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("write delegation export audit event: %w", err)
	}
	return id, nil
}
