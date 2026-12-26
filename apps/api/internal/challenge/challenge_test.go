package challenge

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"database/sql"
	"fmt"
	"os"
	"sync"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
)

func TestHashTokenRequiresCanonical256BitToken(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw { raw[i] = byte(i) }
	token := base64.RawURLEncoding.EncodeToString(raw)
	got, err := hashToken(token)
	if err != nil { t.Fatalf("hashToken: %v", err) }
	want := sha256.Sum256(raw)
	if got != want { t.Fatal("wrong challenge token digest") }
	for _, invalid := range []string{"", "not-a-token", token+"=", strings.Repeat("x", 80)} {
		if _, err := hashToken(invalid); !errors.Is(err, ErrInvalidChallenge) {
			t.Errorf("hashToken(%q) error = %v", invalid, err)
		}
	}
}

func TestNilService(t *testing.T) {
	var service *Service
	if _, err := service.Issue(context.Background(), "id", PurposeLoginMFA); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Issue error = %v", err)
	}
	if _, err := service.Lookup(context.Background(), "", PurposeLoginMFA); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Lookup error = %v", err)
	}
	if err := service.Fail(context.Background(), ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Fail error = %v", err)
	}
	if err := service.Consume(context.Background(), "", "", PurposeLoginMFA); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Consume error = %v", err)
	}
}

const testDatabaseEnv = "OWEB_TEST_DATABASE_URL"

func openChallengeTestDB(t *testing.T) *sql.DB {
	t.Helper()
	databaseURL := strings.TrimSpace(os.Getenv(testDatabaseEnv))
	if databaseURL == "" { t.Skipf("set %s to a dedicated PostgreSQL database ending in _test", testDatabaseEnv) }
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil { t.Fatalf("open challenge test database: %v", err) }
	t.Cleanup(func(){ _ = db.Close() })
	var name string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&name); err != nil { t.Fatal(err) }
	if !strings.HasSuffix(name, "_test") { t.Fatalf("refusing non-test database %q", name) }
	for _, table := range []string{"identity.auth_challenges", "audit.events"} {
		var exists sql.NullString
		if err := db.QueryRowContext(ctx, "SELECT to_regclass($1)", table).Scan(&exists); err != nil { t.Fatal(err) }
		if !exists.Valid { t.Fatalf("%s missing; apply migrations", table) }
	}
	return db
}

func TestChallengePurposeExpiryAttemptsAndSingleUse(t *testing.T) {
	db := openChallengeTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	username := fmt.Sprintf("challenge_test_%d", time.Now().UnixNano())
	var userID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, 'integration-test-placeholder', 'active')
		RETURNING id::text
	`, username).Scan(&userID); err != nil { t.Fatal(err) }
	t.Cleanup(func(){ _, _ = db.ExecContext(context.Background(), "DELETE FROM identity.users WHERE id=$1::uuid", userID) })

	service := NewService(db)
	token, err := service.Issue(ctx, userID, PurposeLoginMFA)
	if err != nil { t.Fatalf("Issue: %v", err) }
	challenge, err := service.Lookup(ctx, token, PurposeLoginMFA)
	if err != nil { t.Fatalf("Lookup: %v", err) }
	if challenge.UserID != userID || challenge.Purpose != PurposeLoginMFA { t.Fatalf("unexpected challenge: %+v", challenge) }
	if _, err := service.Lookup(ctx, token, PurposeMFAEnroll); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("wrong purpose error = %v", err)
	}
	if err := service.Consume(ctx, token, userID, PurposeLoginMFA); err != nil { t.Fatalf("Consume: %v", err) }
	if _, err := service.Lookup(ctx, token, PurposeLoginMFA); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("consumed challenge must be invalid: %v", err)
	}
	if err := service.Consume(ctx, token, userID, PurposeLoginMFA); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("challenge reuse must fail: %v", err)
	}

	limited, err := service.Issue(ctx, userID, PurposeLoginMFA)
	if err != nil { t.Fatalf("Issue limited: %v", err) }
	for i:=0; i<5; i++ {
		if err := service.Fail(ctx, limited); err != nil { t.Fatalf("Fail attempt %d: %v", i+1, err) }
	}
	if _, err := service.Lookup(ctx, limited, PurposeLoginMFA); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("challenge should be consumed after five failures: %v", err)
	}
}


func TestConcurrentChallengeFailuresStopAtFiveAndAuditEachAcceptedAttempt(t *testing.T) {
	db := openChallengeTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	username := fmt.Sprintf("challenge_concurrent_%d", time.Now().UnixNano())
	var userID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, 'integration-test-placeholder', 'active')
		RETURNING id::text
	`, username).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM identity.users WHERE id=$1::uuid", userID)
	})

	service := NewService(db)
	token, err := service.Issue(ctx, userID, PurposeLoginMFA)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	hash, err := hashToken(token)
	if err != nil {
		t.Fatalf("hashToken: %v", err)
	}
	var challengeID string
	if err := db.QueryRowContext(ctx,
		"SELECT id::text FROM identity.auth_challenges WHERE token_hash=$1", hash[:],
	).Scan(&challengeID); err != nil {
		t.Fatalf("read challenge ID: %v", err)
	}

	const attempts = 20
	start := make(chan struct{})
	results := make(chan error, attempts)
	var workers sync.WaitGroup
	for i := 0; i < attempts; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			results <- service.Fail(ctx, token)
		}()
	}
	close(start)
	workers.Wait()
	close(results)

	succeeded, rejected := 0, 0
	for err := range results {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrInvalidChallenge):
			rejected++
		default:
			t.Fatalf("concurrent Fail returned unexpected error: %v", err)
		}
	}
	if succeeded != 5 || rejected != attempts-5 {
		t.Fatalf("concurrent failure outcomes: accepted=%d rejected=%d, want accepted=5 rejected=%d",
			succeeded, rejected, attempts-5)
	}

	var storedAttempts int
	var consumedAt sql.NullTime
	if err := db.QueryRowContext(ctx,
		"SELECT attempts, consumed_at FROM identity.auth_challenges WHERE id=$1::uuid", challengeID,
	).Scan(&storedAttempts, &consumedAt); err != nil {
		t.Fatalf("read final challenge state: %v", err)
	}
	if storedAttempts != 5 || !consumedAt.Valid {
		t.Fatalf("final challenge state attempts=%d consumed_at=%v, want 5 and consumed", storedAttempts, consumedAt)
	}
	var auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE action='auth.mfa.challenge.failed'
		  AND entity_type='auth_challenge'
		  AND entity_id=$1::uuid
	`, challengeID).Scan(&auditCount); err != nil {
		t.Fatalf("count challenge failure audit events: %v", err)
	}
	if auditCount != 5 {
		t.Fatalf("challenge failure audit count=%d, want exactly five accepted failures", auditCount)
	}
	if _, err := service.Lookup(ctx, token, PurposeLoginMFA); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("challenge remained usable after concurrent failure limit: %v", err)
	}
}

func TestExpiredChallengeCannotBeConsumed(t *testing.T) {
	db := openChallengeTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	username := fmt.Sprintf("challenge_expired_%d", time.Now().UnixNano())
	var userID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, 'integration-test-placeholder', 'active')
		RETURNING id::text
	`, username).Scan(&userID); err != nil { t.Fatal(err) }
	t.Cleanup(func(){ _, _ = db.ExecContext(context.Background(), "DELETE FROM identity.users WHERE id=$1::uuid", userID) })
	service := NewService(db)
	token, err := service.Issue(ctx, userID, PurposeLoginMFA)
	if err != nil { t.Fatal(err) }
	hash, _ := hashToken(token)
	if _, err := db.ExecContext(ctx, "UPDATE identity.auth_challenges SET created_at=clock_timestamp()-INTERVAL '10 minutes', expires_at=clock_timestamp()-INTERVAL '1 second' WHERE token_hash=$1", hash[:]); err != nil { t.Fatal(err) }
	if err := service.Consume(ctx, token, userID, PurposeLoginMFA); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("expired challenge error = %v", err)
	}
}
