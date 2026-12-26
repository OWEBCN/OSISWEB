package mfa

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/hmac"
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
)

func TestDecodeEncryptionKey(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	encoded := base64.StdEncoding.EncodeToString(key)
	decoded, err := DecodeEncryptionKey(encoded)
	if err != nil {
		t.Fatalf("DecodeEncryptionKey: %v", err)
	}
	if !bytes.Equal(decoded, key) {
		t.Fatal("decoded key does not match")
	}
	if _, err := DecodeEncryptionKey("not-base64"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("invalid key error = %v, want ErrInvalidKey", err)
	}
	if _, err := NewService(nil, key, "OWEB"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil database error = %v, want ErrUnavailable", err)
	}
	if _, err := NewService(nil, []byte("short"), "OWEB"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil database must be rejected first, got %v", err)
	}
}

func TestTOTPMatchesRFC6238SHA1Vector(t *testing.T) {
	secret := []byte("12345678901234567890")
	// RFC 6238 test timestamp 59 seconds, truncated to the six-digit variant.
	got := totpCode(secret, 59/30)
	if got != "287082" {
		t.Fatalf("totpCode = %s, want 287082", got)
	}
}

func TestMatchingStepRejectsInvalidAndReplay(t *testing.T) {
	secret := []byte("01234567890123456789")
	now := time.Unix(1_700_000_010, 0)
	current := now.Unix() / 30
	code := totpCode(secret, current)

	if _, ok := matchingStep(secret, code, now, nil); !ok {
		t.Fatal("current TOTP should match")
	}
	last := current
	if _, ok := matchingStep(secret, code, now, &last); ok {
		t.Fatal("already-used TOTP step must be rejected")
	}
	if _, ok := matchingStep(secret, "abcdef", now, nil); ok {
		t.Fatal("non-numeric TOTP must be rejected")
	}
	if _, ok := matchingStep(secret, "123", now, nil); ok {
		t.Fatal("wrong-length TOTP must be rejected")
	}
}

func TestRecoveryCodesAreRandomAndNormalized(t *testing.T) {
	codes, hashes, err := generateRecoveryCodes()
	if err != nil {
		t.Fatalf("generateRecoveryCodes: %v", err)
	}
	if len(codes) != recoveryCodeCount || len(hashes) != recoveryCodeCount {
		t.Fatalf("got %d codes and %d hashes", len(codes), len(hashes))
	}
	seen := map[string]bool{}
	for i, code := range codes {
		if seen[code] {
			t.Fatal("recovery codes must be unique")
		}
		seen[code] = true
		normalized := strings.ReplaceAll(code, "-", "")
		hash, err := hashRecoveryCode(strings.ToLower(normalized))
		if err != nil {
			t.Fatalf("hashRecoveryCode: %v", err)
		}
		if !bytes.Equal(hash[:], hashes[i]) {
			t.Fatal("normalized recovery code hash does not match stored hash")
		}
	}
	if _, err := hashRecoveryCode("short"); !errors.Is(err, ErrInvalidRecovery) {
		t.Fatalf("invalid recovery code error = %v", err)
	}
}

func TestEncryptDecryptAndAuthentication(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	service := &Service{key: key}
	plaintext := []byte("top-secret-totp-seed")
	ciphertext, err := service.encrypt(plaintext)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if bytes.Contains(ciphertext, plaintext) {
		t.Fatal("encrypted ciphertext must not contain plaintext secret")
	}
	decoded, err := service.decrypt(ciphertext)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if !bytes.Equal(decoded, plaintext) {
		t.Fatal("decrypted secret did not match")
	}
	ciphertext[len(ciphertext)-1] ^= 0xff
	if _, err := service.decrypt(ciphertext); err == nil {
		t.Fatal("tampered ciphertext must fail authentication")
	}
}

func TestNewServiceRequires32ByteKey(t *testing.T) {
	db := &sql.DB{}
	if _, err := NewService(db, []byte("short"), "OWEB"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("NewService error = %v, want ErrInvalidKey", err)
	}
}

const testDatabaseEnv = "OWEB_TEST_DATABASE_URL"

func openMFATestDB(t *testing.T) *sql.DB {
	t.Helper()
	databaseURL := strings.TrimSpace(os.Getenv(testDatabaseEnv))
	if databaseURL == "" {
		t.Skipf("set %s to a dedicated PostgreSQL database ending in _test to run MFA integration tests", testDatabaseEnv)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open MFA integration database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var name string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(name, "_test") {
		t.Fatalf("refusing to run MFA integration tests against database %q", name)
	}
	for _, table := range []string{"identity.mfa_factors", "identity.mfa_recovery_codes", "audit.events", "identity.auth_challenges"} {
		var exists sql.NullString
		if err := db.QueryRowContext(ctx, "SELECT to_regclass($1)", table).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if !exists.Valid {
			t.Fatalf("%s missing; apply all migrations", table)
		}
	}
	return db
}

func createMFAUser(t *testing.T, ctx context.Context, db *sql.DB) (string, string) {
	t.Helper()
	username := fmt.Sprintf("mfa_test_%d", time.Now().UnixNano())
	var userID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, 'integration-test-placeholder', 'active')
		RETURNING id::text
	`, username).Scan(&userID); err != nil {
		t.Fatalf("create MFA user: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = db.ExecContext(cleanupCtx, "DELETE FROM identity.users WHERE id=$1::uuid", userID)
	})
	return userID, username
}

func TestEnrollmentTOTPReplayAndRecoveryCodeSingleUse(t *testing.T) {
	db := openMFATestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	userID, username := createMFAUser(t, ctx, db)
	key := bytes.Repeat([]byte{11}, 32)
	service, err := NewService(db, key, "OWEB Test")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	enrollment, err := service.StartEnrollment(ctx, userID, username)
	if err != nil {
		t.Fatalf("StartEnrollment: %v", err)
	}
	if !strings.HasPrefix(enrollment.ProvisioningURI, "otpauth://totp/") {
		t.Fatalf("unexpected provisioning URI: %s", enrollment.ProvisioningURI)
	}
	secretBytes, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(enrollment.Secret)
	if err != nil {
		t.Fatalf("decode enrollment secret: %v", err)
	}

	var ciphertext []byte
	if err := db.QueryRowContext(ctx, "SELECT secret_ciphertext FROM identity.mfa_factors WHERE user_id=$1::uuid AND confirmed_at IS NULL", userID).Scan(&ciphertext); err != nil {
		t.Fatalf("read encrypted secret: %v", err)
	}
	if bytes.Contains(ciphertext, secretBytes) {
		t.Fatal("database ciphertext contains raw TOTP secret")
	}

	step := time.Now().Unix() / int64(totpPeriod.Seconds())
	code := totpCode(secretBytes, step)
	recoveryCodes, err := service.ConfirmEnrollment(ctx, userID, code)
	if err != nil {
		t.Fatalf("ConfirmEnrollment: %v", err)
	}
	if len(recoveryCodes) != recoveryCodeCount {
		t.Fatalf("got %d recovery codes, want %d", len(recoveryCodes), recoveryCodeCount)
	}
	if err := service.VerifyTOTP(ctx, userID, code); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("replaying enrollment TOTP error = %v, want ErrInvalidCode", err)
	}

	nextStep := time.Now().Unix()/int64(totpPeriod.Seconds()) + 1
	if nextStep < step+1 {
		nextStep = step + 1
	}
	nextCode := totpCode(secretBytes, nextStep)
	if err := service.VerifyTOTP(ctx, userID, nextCode); err != nil {
		t.Fatalf("VerifyTOTP with next time step: %v", err)
	}
	if err := service.VerifyTOTP(ctx, userID, nextCode); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("replayed TOTP error = %v, want ErrInvalidCode", err)
	}

	if err := service.UseRecoveryCode(ctx, userID, recoveryCodes[0]); err != nil {
		t.Fatalf("UseRecoveryCode first use: %v", err)
	}
	if err := service.UseRecoveryCode(ctx, userID, recoveryCodes[0]); !errors.Is(err, ErrInvalidRecovery) {
		t.Fatalf("reused recovery code error = %v, want ErrInvalidRecovery", err)
	}
	var storedCount int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM identity.mfa_recovery_codes WHERE factor_id=(SELECT id FROM identity.mfa_factors WHERE user_id=$1::uuid AND disabled_at IS NULL)", userID).Scan(&storedCount); err != nil {
		t.Fatal(err)
	}
	if storedCount != recoveryCodeCount {
		t.Fatalf("stored recovery code count = %d, want %d", storedCount, recoveryCodeCount)
	}
}

func TestConcurrentTOTPVerificationConsumesTimeStepExactlyOnce(t *testing.T) {
	db := openMFATestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	userID, username := createMFAUser(t, ctx, db)
	key := bytes.Repeat([]byte{23}, 32)
	service, err := NewService(db, key, "OWEB Test")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	enrollment, err := service.StartEnrollment(ctx, userID, username)
	if err != nil {
		t.Fatalf("StartEnrollment: %v", err)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(enrollment.Secret)
	if err != nil {
		t.Fatalf("decode enrollment secret: %v", err)
	}
	step := time.Now().Unix() / int64(totpPeriod.Seconds())
	if _, err := service.ConfirmEnrollment(ctx, userID, totpCode(secret, step)); err != nil {
		t.Fatalf("ConfirmEnrollment: %v", err)
	}
	code := totpCode(secret, step+1)

	const attempts = 20
	start := make(chan struct{})
	results := make(chan error, attempts)
	var workers sync.WaitGroup
	for i := 0; i < attempts; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			results <- service.VerifyTOTP(ctx, userID, code)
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
		case errors.Is(err, ErrInvalidCode):
			rejected++
		default:
			t.Fatalf("concurrent VerifyTOTP returned unexpected error: %v", err)
		}
	}
	if succeeded != 1 || rejected != attempts-1 {
		t.Fatalf("concurrent TOTP outcomes: accepted=%d rejected=%d, want accepted=1 rejected=%d",
			succeeded, rejected, attempts-1)
	}

	var auditSuccess, auditFailure int
	if err := db.QueryRowContext(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE action='auth.mfa.totp.verified'),
			COUNT(*) FILTER (WHERE action='auth.mfa.totp.failed')
		FROM audit.events
		WHERE entity_type='mfa_factor'
		  AND entity_id=(SELECT id FROM identity.mfa_factors WHERE user_id=$1::uuid AND disabled_at IS NULL)
		  AND action IN ('auth.mfa.totp.verified','auth.mfa.totp.failed')
	`, userID).Scan(&auditSuccess, &auditFailure); err != nil {
		t.Fatalf("count TOTP audit events: %v", err)
	}
	if auditSuccess != 1 || auditFailure != attempts-1 {
		t.Fatalf("TOTP audit counts: success=%d failure=%d, want success=1 failure=%d",
			auditSuccess, auditFailure, attempts-1)
	}
}

func TestRecoveryCodeRotationInvalidatesOldCodesAndAuditsAtomically(t *testing.T) {
	db := openMFATestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	userID, username := createMFAUser(t, ctx, db)
	key := bytes.Repeat([]byte{19}, 32)
	service, err := NewService(db, key, "OWEB Test")
	if err != nil { t.Fatalf("NewService: %v", err) }

	enrollment, err := service.StartEnrollment(ctx, userID, username)
	if err != nil { t.Fatalf("StartEnrollment: %v", err) }
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(enrollment.Secret)
	if err != nil { t.Fatalf("decode enrollment secret: %v", err) }

	currentStep := time.Now().Unix() / int64(totpPeriod.Seconds())
	oldCodes, err := service.ConfirmEnrollment(ctx, userID, totpCode(secret, currentStep))
	if err != nil { t.Fatalf("ConfirmEnrollment: %v", err) }
	if len(oldCodes) != recoveryCodeCount { t.Fatalf("initial recovery code count=%d, want %d", len(oldCodes), recoveryCodeCount) }

	// Use the next time step for rotation. It is accepted as the adjacent
	// future step and is then consumed, making an immediate replay invalid.
	rotationCode := totpCode(secret, currentStep+1)
	newCodes, err := service.RegenerateRecoveryCodes(ctx, userID, rotationCode)
	if err != nil { t.Fatalf("RegenerateRecoveryCodes: %v", err) }
	if len(newCodes) != recoveryCodeCount { t.Fatalf("rotated recovery code count=%d, want %d", len(newCodes), recoveryCodeCount) }

	for i, oldCode := range oldCodes {
		if err := service.UseRecoveryCode(ctx, userID, oldCode); !errors.Is(err, ErrInvalidRecovery) {
			t.Fatalf("old recovery code %d remained usable after rotation: %v", i, err)
		}
	}
	if err := service.UseRecoveryCode(ctx, userID, newCodes[0]); err != nil {
		t.Fatalf("new recovery code first use: %v", err)
	}
	if err := service.UseRecoveryCode(ctx, userID, newCodes[0]); !errors.Is(err, ErrInvalidRecovery) {
		t.Fatalf("new recovery code replay error=%v, want ErrInvalidRecovery", err)
	}
	if _, err := service.RegenerateRecoveryCodes(ctx, userID, rotationCode); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("replayed rotation TOTP error=%v, want ErrInvalidCode", err)
	}

	var storedCount, auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM identity.mfa_recovery_codes
		WHERE factor_id=(SELECT id FROM identity.mfa_factors WHERE user_id=$1::uuid AND disabled_at IS NULL)
		  AND used_at IS NULL
	`, userID).Scan(&storedCount); err != nil { t.Fatal(err) }
	if storedCount != recoveryCodeCount-1 {
		t.Fatalf("stored recovery code count after one use=%d, want %d", storedCount, recoveryCodeCount-1)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE action='auth.mfa.recovery_codes.regenerated' AND entity_type='mfa_factor'
		  AND entity_id=(SELECT id FROM identity.mfa_factors WHERE user_id=$1::uuid AND disabled_at IS NULL)
	`, userID).Scan(&auditCount); err != nil { t.Fatal(err) }
	if auditCount != 1 { t.Fatalf("recovery-code rotation audit count=%d, want 1", auditCount) }
}

func TestTotpCodeUsesHMACSHA1Truncation(t *testing.T) {
	secret := []byte("12345678901234567890")
	counter := int64(1)
	var message [8]byte
	binary.BigEndian.PutUint64(message[:], uint64(counter))
	mac := hmac.New(sha1.New, secret)
	_, _ = mac.Write(message[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	expected := (binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff) % 1_000_000
	if got := totpCode(secret, counter); got != fmt.Sprintf("%06d", expected) {
		t.Fatalf("TOTP = %s, want %06d", got, expected)
	}
}
