package challenge

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

const (
	PurposeLoginMFA  = "login_mfa"
	PurposeMFAEnroll = "mfa_enroll"
)

var (
	ErrInvalidChallenge = errors.New("challenge is invalid or expired")
	ErrUnavailable      = errors.New("challenge service database is required")
)

type Service struct {
	db *sql.DB
}

type Challenge struct {
	UserID  string
	Purpose string
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// Issue returns a random, purpose-bound five-minute challenge. Only its SHA-256
// hash is persisted; the raw token is returned once to the caller.
func (s *Service) Issue(ctx context.Context, userID, purpose string) (string, error) {
	if s == nil || s.db == nil {
		return "", ErrUnavailable
	}
	if purpose != PurposeLoginMFA && purpose != PurposeMFAEnroll {
		return "", ErrInvalidChallenge
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate authentication challenge: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256(raw)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin challenge creation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var id string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO identity.auth_challenges (user_id, token_hash, purpose, expires_at)
		SELECT id, $2, $3, clock_timestamp() + INTERVAL '5 minutes'
		FROM identity.users
		WHERE id = $1::uuid AND status = 'active'
		RETURNING id::text
	`, userID, hash[:], purpose).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInvalidChallenge
	}
	if err != nil {
		return "", fmt.Errorf("insert authentication challenge: %w", err)
	}
	event := auditlog.EventFromContext(ctx, "auth.mfa.challenge.issued", auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "auth_challenge", id
	event.ReasonCode = purpose
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil {
		return "", fmt.Errorf("audit challenge issuance: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit challenge issuance: %w", err)
	}
	return token, nil
}

// Lookup validates a challenge without consuming it.
func (s *Service) Lookup(ctx context.Context, token, purpose string) (Challenge, error) {
	if s == nil || s.db == nil {
		return Challenge{}, ErrUnavailable
	}
	hash, err := hashToken(token)
	if err != nil {
		return Challenge{}, ErrInvalidChallenge
	}
	var result Challenge
	err = s.db.QueryRowContext(ctx, `
		SELECT user_id::text, purpose
		FROM identity.auth_challenges
		WHERE token_hash = $1
		  AND purpose = $2
		  AND consumed_at IS NULL
		  AND attempts < 5
		  AND expires_at > clock_timestamp()
	`, hash[:], purpose).Scan(&result.UserID, &result.Purpose)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Challenge{}, ErrInvalidChallenge
		}
		return Challenge{}, fmt.Errorf("lookup authentication challenge: %w", err)
	}
	return result, nil
}

// Fail increments the challenge's attempt count and consumes it at five failures.
func (s *Service) Fail(ctx context.Context, token string) error {
	if s == nil || s.db == nil {
		return ErrUnavailable
	}
	hash, err := hashToken(token)
	if err != nil {
		return ErrInvalidChallenge
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin challenge failure update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var id string
	err = tx.QueryRowContext(ctx, `
		UPDATE identity.auth_challenges
		SET attempts = attempts + 1,
		    consumed_at = CASE WHEN attempts + 1 >= 5 THEN clock_timestamp() ELSE consumed_at END
		WHERE token_hash = $1
		  AND consumed_at IS NULL
		  AND attempts < 5
		  AND expires_at > clock_timestamp()
		RETURNING id::text
	`, hash[:]).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidChallenge
	}
	if err != nil {
		return fmt.Errorf("increment challenge attempts: %w", err)
	}
	event := auditlog.EventFromContext(ctx, "auth.mfa.challenge.failed", auditlog.OutcomeFailure)
	event.EntityType, event.EntityID = "auth_challenge", id
	event.ReasonCode = "invalid_factor"
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil {
		return fmt.Errorf("audit failed challenge attempt: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit failed challenge attempt: %w", err)
	}
	return nil
}

// Consume atomically completes a challenge. A token can complete only once.
func (s *Service) Consume(ctx context.Context, token, userID, purpose string) error {
	if s == nil || s.db == nil {
		return ErrUnavailable
	}
	hash, err := hashToken(token)
	if err != nil {
		return ErrInvalidChallenge
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin challenge completion: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var id string
	err = tx.QueryRowContext(ctx, `
		UPDATE identity.auth_challenges
		SET consumed_at = clock_timestamp()
		WHERE token_hash = $1
		  AND user_id = $2::uuid
		  AND purpose = $3
		  AND consumed_at IS NULL
		  AND attempts < 5
		  AND expires_at > clock_timestamp()
		RETURNING id::text
	`, hash[:], userID, purpose).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidChallenge
	}
	if err != nil {
		return fmt.Errorf("consume authentication challenge: %w", err)
	}
	event := auditlog.EventFromContext(ctx, "auth.mfa.challenge.succeeded", auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "auth_challenge", id
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil {
		return fmt.Errorf("audit completed challenge: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit challenge completion: %w", err)
	}
	return nil
}

func hashToken(token string) ([sha256.Size]byte, error) {
	var zero [sha256.Size]byte
	if len(token) != 43 {
		return zero, ErrInvalidChallenge
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 || base64.RawURLEncoding.EncodeToString(raw) != token {
		return zero, ErrInvalidChallenge
	}
	return sha256.Sum256(raw), nil
}
