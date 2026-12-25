package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

const PermissionOrganizationPeriodClose = "organization.period.close"

var (
	ErrPeriodCloseDenied = errors.New("actor is not authorized to close this organization period")
	ErrPeriodNotFound = errors.New("organization period was not found")
	ErrPeriodNotActive = errors.New("only an active organization period can be closed")
	ErrPeriodAlreadyClosed = errors.New("organization period is already closed")
)

// ClosePeriod serializes the one-way active-to-archived transition with all
// period-first writers. The database supplies the authoritative close time;
// actor identity comes only from the authenticated session.
func (s *AssignmentService) ClosePeriod(ctx context.Context, actorUserID, periodID string) (time.Time, error) {
	if s == nil || s.db == nil || s.authorization == nil {
		return time.Time{}, ErrAssignmentUnavailable
	}
	actorUserID, periodID = strings.TrimSpace(actorUserID), strings.TrimSpace(periodID)
	if !isUUIDLike(actorUserID) || !isUUIDLike(periodID) {
		return time.Time{}, ErrInvalidAssignment
	}

	auditCtx := auditlog.WithActor(ctx, auditlog.Actor{UserID: actorUserID, Type: auditlog.ActorUser})
	// READ COMMITTED plus the period row lock gives concurrent close retries a stable
	// post-wait state (already closed) instead of a serialization-failure response.
	tx, err := s.db.BeginTx(auditCtx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return time.Time{}, fmt.Errorf("begin period closure transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	var closedBy sql.NullString
	err = tx.QueryRowContext(auditCtx, `
		SELECT status, closed_by::text FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status, &closedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, ErrPeriodNotFound
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("lock organization period for closure: %w", err)
	}

	// The original closer receives a stable conflict on retry even though
	// executive authorization is intentionally limited to active appointments.
	if status == "archived" && closedBy.Valid && closedBy.String == actorUserID {
		event := auditlog.EventFromContext(auditCtx, "organization.period.close.denied", auditlog.OutcomeDenied)
		event.EntityType, event.EntityID = "organization_period", periodID
		event.ReasonCode = "period_already_closed"
		if err := auditlog.NewWriter(tx).Write(auditCtx, event); err != nil {
			return time.Time{}, fmt.Errorf("audit duplicate period closure: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return time.Time{}, fmt.Errorf("commit duplicate period closure audit: %w", err)
		}
		return time.Time{}, ErrPeriodAlreadyClosed
	}

	decision, err := s.authorization.evaluate(
		auditCtx, tx, actorUserID, PermissionOrganizationPeriodClose,
		Scope{Type: ScopePeriod, PeriodID: periodID},
	)
	if err != nil {
		return time.Time{}, fmt.Errorf("evaluate period closure authority: %w", err)
	}
	if !decision.Allowed {
		event := auditlog.EventFromContext(auditCtx, "organization.period.close.denied", auditlog.OutcomeDenied)
		event.EntityType, event.EntityID = "organization_period", periodID
		event.ReasonCode = "period_close_permission_denied"
		if err := auditlog.NewWriter(tx).Write(auditCtx, event); err != nil {
			return time.Time{}, fmt.Errorf("audit denied period closure: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return time.Time{}, fmt.Errorf("commit denied period closure audit: %w", err)
		}
		return time.Time{}, ErrPeriodCloseDenied
	}
	if status != "active" {
		event := auditlog.EventFromContext(auditCtx, "organization.period.close.denied", auditlog.OutcomeDenied)
		event.EntityType, event.EntityID = "organization_period", periodID
		if status == "archived" {
			event.ReasonCode = "period_already_closed"
		} else {
			event.ReasonCode = "period_not_active"
		}
		if err := auditlog.NewWriter(tx).Write(auditCtx, event); err != nil {
			return time.Time{}, fmt.Errorf("audit invalid period closure state: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return time.Time{}, fmt.Errorf("commit invalid period closure audit: %w", err)
		}
		if status == "archived" {
			return time.Time{}, ErrPeriodAlreadyClosed
		}
		return time.Time{}, ErrPeriodNotActive
	}

	var closedAt time.Time
	err = tx.QueryRowContext(auditCtx, `
		UPDATE organization.periods
		SET status='archived', closed_at=clock_timestamp(), closed_by=$2::uuid
		WHERE id=$1::uuid AND status='active'
		RETURNING closed_at
	`, periodID, actorUserID).Scan(&closedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, ErrPeriodNotActive
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("close organization period: %w", err)
	}

	event := auditlog.EventFromContext(auditCtx, "organization.period.closed", auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "organization_period", periodID
	event.ReasonCode = "period_closed"
	if err := auditlog.NewWriter(tx).Write(auditCtx, event); err != nil {
		return time.Time{}, fmt.Errorf("audit organization period closure: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return time.Time{}, fmt.Errorf("commit organization period closure: %w", err)
	}
	return closedAt, nil
}
