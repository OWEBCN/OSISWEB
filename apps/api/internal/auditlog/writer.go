package auditlog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type ActorType string

const (
	ActorUser      ActorType = "user"
	ActorSystem    ActorType = "system"
	ActorAnonymous ActorType = "anonymous"
)

type Outcome string

const (
	OutcomeSuccess Outcome = "success"
	OutcomeFailure Outcome = "failure"
	OutcomeDenied  Outcome = "denied"
)

// DBTX is implemented by both *sql.DB and *sql.Tx. Passing a transaction
// lets the caller commit or roll back the business change and audit event
// atomically.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Event contains the explicitly supported audit fields. Arbitrary JSON
// snapshots and metadata are intentionally excluded until entity-specific
// field allowlists are defined.
type Event struct {
	ActorUserID string
	ActorType   ActorType
	ActorLabel  string
	Action      string
	EntityType  string
	EntityID    string
	Outcome     Outcome
	ReasonCode  string
	RequestID   string
	IPAddress   string
	UserAgent   string
}

type Writer struct {
	db DBTX
}

func NewWriter(db DBTX) *Writer {
	return &Writer{db: db}
}

// Write appends one audit event. It never updates or deletes existing events.
func (w *Writer) Write(ctx context.Context, event Event) error {
	if w == nil || w.db == nil {
		return errors.New("audit log writer database is required")
	}
	if err := validateEvent(event); err != nil {
		return err
	}

	_, err := w.db.ExecContext(ctx, `
		INSERT INTO audit.events (
			actor_user_id,
			actor_type,
			actor_label,
			action,
			entity_type,
			entity_id,
			outcome,
			reason_code,
			request_id,
			ip_address,
			user_agent
		)
		VALUES (
			NULLIF(BTRIM($1), '')::uuid,
			$2,
			NULLIF(BTRIM($3), ''),
			$4,
			NULLIF(BTRIM($5), ''),
			NULLIF(BTRIM($6), '')::uuid,
			$7,
			NULLIF(BTRIM($8), ''),
			NULLIF(BTRIM($9), ''),
			NULLIF(BTRIM($10), '')::inet,
			NULLIF(BTRIM($11), '')
		)
	`,
		event.ActorUserID,
		string(event.ActorType),
		event.ActorLabel,
		event.Action,
		event.EntityType,
		event.EntityID,
		string(event.Outcome),
		event.ReasonCode,
		event.RequestID,
		event.IPAddress,
		event.UserAgent,
	)
	if err != nil {
		return fmt.Errorf("insert audit event: %w", err)
	}
	return nil
}

func validateEvent(event Event) error {
	switch event.ActorType {
	case ActorUser:
		if strings.TrimSpace(event.ActorUserID) == "" {
			return errors.New("user audit actor requires actor user ID")
		}
	case ActorSystem, ActorAnonymous:
		if strings.TrimSpace(event.ActorUserID) != "" {
			return fmt.Errorf("%s audit actor must not include actor user ID", event.ActorType)
		}
	default:
		return errors.New("audit actor type must be user, system, or anonymous")
	}

	if strings.TrimSpace(event.Action) == "" {
		return errors.New("audit action is required")
	}
	if len(event.Action) > 120 {
		return errors.New("audit action exceeds 120 characters")
	}
	if len(event.ActorLabel) > 160 {
		return errors.New("audit actor label exceeds 160 characters")
	}
	if len(event.EntityType) > 80 {
		return errors.New("audit entity type exceeds 80 characters")
	}
	if len(event.ReasonCode) > 120 {
		return errors.New("audit reason code exceeds 120 characters")
	}
	if len(event.RequestID) > 128 {
		return errors.New("audit request ID exceeds 128 characters")
	}
	if (strings.TrimSpace(event.EntityType) == "") != (strings.TrimSpace(event.EntityID) == "") {
		return errors.New("audit entity type and entity ID must be provided together")
	}

	switch event.Outcome {
	case OutcomeSuccess, OutcomeFailure, OutcomeDenied:
	default:
		return errors.New("audit outcome must be success, failure, or denied")
	}
	return nil
}
