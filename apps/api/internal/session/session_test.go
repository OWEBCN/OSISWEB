package session

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
)

func TestHashTokenRequiresCanonical256BitToken(t *testing.T) {
	raw := make([]byte, tokenBytes)
	for i := range raw {
		raw[i] = byte(i)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)

	got, err := hashToken(token)
	if err != nil {
		t.Fatalf("hashToken returned error: %v", err)
	}
	want := sha256.Sum256(raw)
	if got != want {
		t.Fatal("hashToken did not return the expected SHA-256 digest")
	}

	for _, invalid := range []string{"", "not-a-token", token + "=", strings.Repeat("a", 200)} {
		if _, err := hashToken(invalid); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("hashToken(%q) error = %v, want ErrInvalidToken", invalid, err)
		}
	}
}

func TestNilServiceReturnsUnavailable(t *testing.T) {
	var service *Service
	if _, err := service.Issue(context.Background(), "user", ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Issue error = %v, want ErrUnavailable", err)
	}
	if _, err := service.Authenticate(context.Background(), ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Authenticate error = %v, want ErrUnavailable", err)
	}
	if _, err := service.Revoke(context.Background(), ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Revoke error = %v, want ErrUnavailable", err)
	}
	if _, err := service.RevokeAll(context.Background(), ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("RevokeAll error = %v, want ErrUnavailable", err)
	}
}

const testDatabaseEnv = "OWEB_TEST_DATABASE_URL"

func openSessionTestDB(t *testing.T) *sql.DB {
	t.Helper()
	databaseURL := strings.TrimSpace(os.Getenv(testDatabaseEnv))
	if databaseURL == "" {
		t.Skipf("set %s to a dedicated PostgreSQL database ending in _test to run session integration tests", testDatabaseEnv)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open session integration database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	var databaseName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		t.Fatalf("read database name: %v", err)
	}
	if !strings.HasSuffix(databaseName, "_test") {
		t.Fatalf("refusing to run session integration tests against database %q: name must end in _test", databaseName)
	}
	var sessionsTable sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('identity.sessions')").Scan(&sessionsTable); err != nil {
		t.Fatalf("check identity.sessions: %v", err)
	}
	if !sessionsTable.Valid {
		t.Fatal("identity.sessions does not exist; apply database migrations first")
	}
	var auditTable sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('audit.events')").Scan(&auditTable); err != nil {
		t.Fatalf("check audit.events: %v", err)
	}
	if !auditTable.Valid {
		t.Fatal("audit.events does not exist; apply database migrations first")
	}
	return db
}

func createSessionTestUser(t *testing.T, ctx context.Context, db *sql.DB, status string) string {
	t.Helper()
	username := fmt.Sprintf("session_test_%d", time.Now().UnixNano())
	var userID string
	err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, 'integration-test-placeholder-not-a-real-password-hash', $2)
		RETURNING id::text
	`, username, status).Scan(&userID)
	if err != nil {
		t.Fatalf("create session test user: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = db.ExecContext(cleanupCtx, "DELETE FROM identity.users WHERE id = $1::uuid", userID)
	})
	return userID
}

func TestIssueAuthenticateAndRevokeSession(t *testing.T) {
	db := openSessionTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	userID := createSessionTestUser(t, ctx, db, "active")
	service := NewService(db)

	token, err := service.Issue(ctx, userID, "session integration test")
	if err != nil {
		t.Fatalf("Issue returned error: %v", err)
	}
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		t.Fatalf("session token has unexpected length: %d", len(token))
	}

	principal, err := service.Authenticate(ctx, token)
	if err != nil {
		t.Fatalf("Authenticate returned error: %v", err)
	}
	if principal.UserID != userID || principal.SessionID == "" {
		t.Fatalf("unexpected principal: %+v", principal)
	}

	var createdAuditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM audit.events
		WHERE action = 'auth.session.created'
		  AND entity_type = 'session'
		  AND entity_id = $1::uuid
	`, principal.SessionID).Scan(&createdAuditCount); err != nil {
		t.Fatalf("read session creation audit event: %v", err)
	}
	if createdAuditCount != 1 {
		t.Fatalf("session creation audit count = %d, want 1", createdAuditCount)
	}

	var storedHash []byte
	if err := db.QueryRowContext(ctx, "SELECT token_hash FROM identity.sessions WHERE id = $1::uuid", principal.SessionID).Scan(&storedHash); err != nil {
		t.Fatalf("read stored token hash: %v", err)
	}
	raw, _ := base64.RawURLEncoding.DecodeString(token)
	expectedHash := sha256.Sum256(raw)
	if string(storedHash) != string(expectedHash[:]) {
		t.Fatal("database did not store the SHA-256 token hash")
	}

	revoked, err := service.Revoke(ctx, token)
	if err != nil {
		t.Fatalf("Revoke returned error: %v", err)
	}
	if !revoked {
		t.Fatal("expected the session to be revoked")
	}
	var revokedAuditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM audit.events
		WHERE action = 'auth.session.revoked'
		  AND entity_type = 'session'
		  AND entity_id = $1::uuid
	`, principal.SessionID).Scan(&revokedAuditCount); err != nil {
		t.Fatalf("read session revocation audit event: %v", err)
	}
	if revokedAuditCount != 1 {
		t.Fatalf("session revocation audit count = %d, want 1", revokedAuditCount)
	}
	if _, err := service.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("Authenticate after revoke error = %v, want ErrUnauthenticated", err)
	}

	revoked, err = service.Revoke(ctx, token)
	if err != nil {
		t.Fatalf("second Revoke returned error: %v", err)
	}
	if revoked {
		t.Fatal("second Revoke should be idempotent")
	}
}

func TestIssueRejectsInactiveAccounts(t *testing.T) {
	db := openSessionTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	service := NewService(db)
	for _, status := range []string{"pending", "locked", "disabled"} {
		t.Run(status, func(t *testing.T) {
			userID := createSessionTestUser(t, ctx, db, status)
			if _, err := service.Issue(ctx, userID, ""); !errors.Is(err, ErrInactiveAccount) {
				t.Fatalf("Issue(%s account) error = %v, want ErrInactiveAccount", status, err)
			}
		})
	}
}

func TestAuthenticateRejectsExpiredIdleAndAbsoluteSessions(t *testing.T) {
	db := openSessionTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	service := NewService(db)

	t.Run("idle_expiry", func(t *testing.T) {
		userID := createSessionTestUser(t, ctx, db, "active")
		token, err := service.Issue(ctx, userID, "")
		if err != nil { t.Fatalf("Issue: %v", err) }
		hash, _ := hashToken(token)
		if _, err := db.ExecContext(ctx, "UPDATE identity.sessions SET idle_expires_at = CURRENT_TIMESTAMP - INTERVAL '1 second' WHERE token_hash = $1", hash[:]); err != nil {
			t.Fatalf("expire idle session: %v", err)
		}
		if _, err := service.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("Authenticate error = %v, want ErrUnauthenticated", err)
		}
	})

	t.Run("absolute_expiry", func(t *testing.T) {
		userID := createSessionTestUser(t, ctx, db, "active")
		token, err := service.Issue(ctx, userID, "")
		if err != nil { t.Fatalf("Issue: %v", err) }
		hash, _ := hashToken(token)
		_, err = db.ExecContext(ctx, `
			UPDATE identity.sessions
			SET created_at = CURRENT_TIMESTAMP - INTERVAL '31 days',
			    absolute_expires_at = CURRENT_TIMESTAMP - INTERVAL '1 second',
			    idle_expires_at = CURRENT_TIMESTAMP - INTERVAL '2 seconds'
			WHERE token_hash = $1
		`, hash[:])
		if err != nil { t.Fatalf("expire absolute session: %v", err) }
		if _, err := service.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("Authenticate error = %v, want ErrUnauthenticated", err)
		}
	})
}

func TestAuthenticateRejectsAccountThatBecomesInactive(t *testing.T) {
	db := openSessionTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	service := NewService(db)
	for _, status := range []string{"pending", "locked", "disabled"} {
		t.Run(status, func(t *testing.T) {
			userID := createSessionTestUser(t, ctx, db, "active")
			token, err := service.Issue(ctx, userID, "")
			if err != nil { t.Fatalf("Issue: %v", err) }
			if _, err := db.ExecContext(ctx, "UPDATE identity.users SET status = $2 WHERE id = $1::uuid", userID, status); err != nil {
				t.Fatalf("change account status to %s: %v", status, err)
			}
			if _, err := service.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("Authenticate after account status %s error = %v, want ErrUnauthenticated", status, err)
			}
		})
	}
}

func TestRevokeAllSessionsForUser(t *testing.T) {
	db := openSessionTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	userID := createSessionTestUser(t, ctx, db, "active")
	service := NewService(db)

	first, err := service.Issue(ctx, userID, "")
	if err != nil { t.Fatalf("Issue first session: %v", err) }
	second, err := service.Issue(ctx, userID, "")
	if err != nil { t.Fatalf("Issue second session: %v", err) }

	count, err := service.RevokeAll(ctx, userID)
	if err != nil { t.Fatalf("RevokeAll: %v", err) }
	if count != 2 {
		t.Fatalf("RevokeAll count = %d, want 2", count)
	}
	for _, token := range []string{first, second} {
		if _, err := service.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("Authenticate after RevokeAll error = %v, want ErrUnauthenticated", err)
		}
	}
}

func TestAuthenticateRefreshesIdleExpiryWithoutExtendingAbsoluteExpiry(t *testing.T) {
	db := openSessionTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	userID := createSessionTestUser(t, ctx, db, "active")
	service := NewService(db)

	token, err := service.Issue(ctx, userID, "")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	hash, err := hashToken(token)
	if err != nil {
		t.Fatalf("hashToken: %v", err)
	}
	_, err = db.ExecContext(ctx, `
		UPDATE identity.sessions
		SET last_seen_at = CURRENT_TIMESTAMP - INTERVAL '10 minutes',
		    idle_expires_at = CURRENT_TIMESTAMP + INTERVAL '1 hour'
		WHERE token_hash = $1
	`, hash[:])
	if err != nil {
		t.Fatalf("age session activity: %v", err)
	}

	var absoluteBefore time.Time
	if err := db.QueryRowContext(ctx,
		"SELECT absolute_expires_at FROM identity.sessions WHERE token_hash = $1", hash[:],
	).Scan(&absoluteBefore); err != nil {
		t.Fatalf("read absolute expiry: %v", err)
	}

	principal, err := service.Authenticate(ctx, token)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if principal.ExpiresAt.IsZero() {
		t.Fatal("expected an effective expiry on the authenticated principal")
	}

	var lastSeen, idleAfter, absoluteAfter time.Time
	if err := db.QueryRowContext(ctx, `
		SELECT last_seen_at, idle_expires_at, absolute_expires_at
		FROM identity.sessions
		WHERE token_hash = $1
	`, hash[:]).Scan(&lastSeen, &idleAfter, &absoluteAfter); err != nil {
		t.Fatalf("read refreshed session: %v", err)
	}
	if lastSeen.Before(time.Now().Add(-time.Minute)) {
		t.Fatalf("last_seen_at was not refreshed: %v", lastSeen)
	}
	if idleAfter.Before(time.Now().Add(23 * time.Hour)) {
		t.Fatalf("idle expiry was not extended: %v", idleAfter)
	}
	if !absoluteAfter.Equal(absoluteBefore) {
		t.Fatal("idle refresh must not extend absolute expiry")
	}
	if !principal.ExpiresAt.Equal(idleAfter) {
		t.Fatal("principal expiry should match the refreshed idle expiry")
	}
}
