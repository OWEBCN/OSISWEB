package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

const (
	idleTimeout    = 24 * time.Hour
	absoluteMaxAge = 30 * 24 * time.Hour
	touchInterval  = 5 * time.Minute
	tokenBytes     = 32
)

var (
	ErrUnauthenticated = errors.New("session is not authenticated")
	ErrInactiveAccount = errors.New("account is not active")
	ErrInvalidToken    = errors.New("invalid session token")
	ErrUnavailable     = errors.New("session service database is required")
)

// Principal identifies the account authenticated by a session.
// The raw session token is deliberately not included.
type Principal struct {
	SessionID string
	UserID    string
	ExpiresAt time.Time
}

// Service manages opaque, server-side PostgreSQL sessions.
type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// Issue creates a new session only for an active account.
// The returned token is shown once to the caller; only its SHA-256 hash is stored.
func (s *Service) Issue(ctx context.Context, userID, userAgent string) (string, error) {
	if s == nil || s.db == nil {
		return "", ErrUnavailable
	}
	if userID == "" {
		return "", ErrInactiveAccount
	}

	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	tokenHash := sha256.Sum256(raw)

	var sessionID string
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO identity.sessions (
			user_id,
			token_hash,
			last_seen_at,
			idle_expires_at,
			absolute_expires_at,
			user_agent
		)
		SELECT
			id,
			$2,
			clock_timestamp(),
			clock_timestamp() + ($4::double precision * INTERVAL '1 second'),
			clock_timestamp() + ($5::double precision * INTERVAL '1 second'),
			NULLIF($3, '')
		FROM identity.users
		WHERE id = $1::uuid
		  AND status = 'active'
		RETURNING id::text
	`, userID, tokenHash[:], userAgent, int64(idleTimeout.Seconds()), int64(absoluteMaxAge.Seconds())).Scan(&sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInactiveAccount
	}
	if err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	return token, nil
}

// Authenticate validates a token, checks account status and both expiry limits,
// and refreshes idle expiry at most once every five minutes.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	if s == nil || s.db == nil {
		return Principal{}, ErrUnavailable
	}
	tokenHash, err := hashToken(token)
	if err != nil {
		return Principal{}, err
	}

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return Principal{}, fmt.Errorf("begin session lookup: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var principal Principal
	var lastSeen, idleExpires, absoluteExpires, databaseNow time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT
			s.id::text,
			s.user_id::text,
			s.last_seen_at,
			s.idle_expires_at,
			s.absolute_expires_at,
			clock_timestamp()
		FROM identity.sessions AS s
		INNER JOIN identity.users AS u ON u.id = s.user_id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.idle_expires_at > clock_timestamp()
		  AND s.absolute_expires_at > clock_timestamp()
		  AND u.status = 'active'
		FOR UPDATE OF s
	`, tokenHash[:]).Scan(
		&principal.SessionID,
		&principal.UserID,
		&lastSeen,
		&idleExpires,
		&absoluteExpires,
		&databaseNow,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, fmt.Errorf("lookup session: %w", err)
	}

	if !lastSeen.After(databaseNow.Add(-touchInterval)) {
		if err := tx.QueryRowContext(ctx, `
			UPDATE identity.sessions
			SET last_seen_at = clock_timestamp(),
			    idle_expires_at = LEAST(
			        clock_timestamp() + ($2::double precision * INTERVAL '1 second'),
			        absolute_expires_at
			    )
			WHERE id = $1::uuid
			RETURNING idle_expires_at
		`, principal.SessionID, int64(idleTimeout.Seconds())).Scan(&idleExpires); err != nil {
			return Principal{}, fmt.Errorf("refresh session idle expiry: %w", err)
		}
	}

	if idleExpires.Before(absoluteExpires) {
		principal.ExpiresAt = idleExpires
	} else {
		principal.ExpiresAt = absoluteExpires
	}
	if err := tx.Commit(); err != nil {
		return Principal{}, fmt.Errorf("commit session lookup: %w", err)
	}
	return principal, nil
}

// Revoke invalidates the supplied session token. It is safe to call repeatedly.
func (s *Service) Revoke(ctx context.Context, token string) (bool, error) {
	if s == nil || s.db == nil {
		return false, ErrUnavailable
	}
	tokenHash, err := hashToken(token)
	if err != nil {
		if errors.Is(err, ErrInvalidToken) {
			return false, nil
		}
		return false, err
	}

	result, err := s.db.ExecContext(ctx, `
		UPDATE identity.sessions
		SET revoked_at = clock_timestamp()
		WHERE token_hash = $1
		  AND revoked_at IS NULL
	`, tokenHash[:])
	if err != nil {
		return false, fmt.Errorf("revoke session: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read revoked session count: %w", err)
	}
	return affected > 0, nil
}

// RevokeAll invalidates every active session belonging to an account.
func (s *Service) RevokeAll(ctx context.Context, userID string) (int64, error) {
	if s == nil || s.db == nil {
		return 0, ErrUnavailable
	}
	if userID == "" {
		return 0, ErrInactiveAccount
	}
	result, err := s.db.ExecContext(ctx, `
		UPDATE identity.sessions
		SET revoked_at = clock_timestamp()
		WHERE user_id = $1::uuid
		  AND revoked_at IS NULL
	`, userID)
	if err != nil {
		return 0, fmt.Errorf("revoke all user sessions: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("read revoked session count: %w", err)
	}
	return affected, nil
}

func hashToken(token string) ([sha256.Size]byte, error) {
	var zero [sha256.Size]byte
	if len(token) > 64 {
		return zero, ErrInvalidToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != tokenBytes || base64.RawURLEncoding.EncodeToString(raw) != token {
		return zero, ErrInvalidToken
	}
	return sha256.Sum256(raw), nil
}
