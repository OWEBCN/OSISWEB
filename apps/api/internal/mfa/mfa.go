package mfa

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

const (
	totpPeriod       = 30 * time.Second
	totpDigits       = 6
	totpSkew         = 1
	defaultIssuer    = "OWEB"
	recoveryCodeSize = 16
	recoveryCodeCount = 10
)

var (
	ErrUnavailable      = errors.New("MFA service database is required")
	ErrInvalidKey       = errors.New("MFA encryption key must contain exactly 32 bytes")
	ErrNotEnrolled      = errors.New("MFA factor is not enrolled")
	ErrAlreadyEnrolled  = errors.New("MFA factor is already enrolled")
	ErrInvalidCode      = errors.New("invalid or already-used MFA code")
	ErrInvalidRecovery  = errors.New("invalid or already-used recovery code")
)

type Service struct {
	db     *sql.DB
	key    []byte
	issuer string
}

type Enrollment struct {
	Secret          string
	ProvisioningURI string
}

func NewService(db *sql.DB, key []byte, issuer string) (*Service, error) {
	if db == nil {
		return nil, ErrUnavailable
	}
	if len(key) != 32 {
		return nil, ErrInvalidKey
	}
	if strings.TrimSpace(issuer) == "" {
		issuer = defaultIssuer
	}
	keyCopy := append([]byte(nil), key...)
	return &Service{db: db, key: keyCopy, issuer: issuer}, nil
}

// DecodeEncryptionKey accepts standard or raw standard base64 and requires 32 bytes.
func DecodeEncryptionKey(encoded string) ([]byte, error) {
	encoded = strings.TrimSpace(encoded)
	if encoded == "" {
		return nil, ErrInvalidKey
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		key, err = base64.RawStdEncoding.DecodeString(encoded)
	}
	if err != nil || len(key) != 32 {
		return nil, ErrInvalidKey
	}
	return key, nil
}

// StartEnrollment creates a pending TOTP factor and returns the secret once.
func (s *Service) StartEnrollment(ctx context.Context, userID, username string) (Enrollment, error) {
	if s == nil || s.db == nil {
		return Enrollment{}, ErrUnavailable
	}
	if userID == "" {
		return Enrollment{}, ErrNotEnrolled
	}

	secret := make([]byte, 20)
	if _, err := rand.Read(secret); err != nil {
		return Enrollment{}, fmt.Errorf("generate TOTP secret: %w", err)
	}
	encodedSecret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
	ciphertext, err := s.encrypt(secret)
	if err != nil {
		return Enrollment{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Enrollment{}, fmt.Errorf("begin MFA enrollment: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	if err := tx.QueryRowContext(ctx, `
		SELECT status FROM identity.users WHERE id = $1::uuid FOR UPDATE
	`, userID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Enrollment{}, ErrNotEnrolled
		}
		return Enrollment{}, fmt.Errorf("read MFA account: %w", err)
	}
	if status != "active" {
		return Enrollment{}, ErrNotEnrolled
	}

	var active bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM identity.mfa_factors
			WHERE user_id = $1::uuid
			  AND confirmed_at IS NOT NULL
			  AND disabled_at IS NULL
		)
	`, userID).Scan(&active); err != nil {
		return Enrollment{}, fmt.Errorf("check active MFA factor: %w", err)
	}
	if active {
		return Enrollment{}, ErrAlreadyEnrolled
	}

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM identity.mfa_factors
		WHERE user_id = $1::uuid
		  AND confirmed_at IS NULL
	`, userID); err != nil {
		return Enrollment{}, fmt.Errorf("replace pending MFA enrollment: %w", err)
	}

	var factorID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO identity.mfa_factors (user_id, factor_type, secret_ciphertext)
		VALUES ($1::uuid, 'totp', $2)
		RETURNING id::text
	`, userID, ciphertext).Scan(&factorID); err != nil {
		return Enrollment{}, fmt.Errorf("save pending MFA factor: %w", err)
	}

	event := auditlog.EventFromContext(ctx, "auth.mfa.enrollment.started", auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "mfa_factor", factorID
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil {
		return Enrollment{}, fmt.Errorf("audit MFA enrollment start: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Enrollment{}, fmt.Errorf("commit MFA enrollment: %w", err)
	}

	label := url.PathEscape(s.issuer + ":" + username)
	query := url.Values{}
	query.Set("secret", encodedSecret)
	query.Set("issuer", s.issuer)
	query.Set("algorithm", "SHA1")
	query.Set("digits", fmt.Sprint(totpDigits))
	query.Set("period", fmt.Sprint(int(totpPeriod.Seconds())))
	uri := "otpauth://totp/" + label + "?" + query.Encode()

	return Enrollment{Secret: encodedSecret, ProvisioningURI: uri}, nil
}

// ConfirmEnrollment verifies the initial TOTP, activates the factor, and returns
// recovery codes exactly once. Only their SHA-256 hashes are persisted.
func (s *Service) ConfirmEnrollment(ctx context.Context, userID, code string) ([]string, error) {
	if s == nil || s.db == nil {
		return nil, ErrUnavailable
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin MFA confirmation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var factorID string
	var ciphertext []byte
	err = tx.QueryRowContext(ctx, `
		SELECT id::text, secret_ciphertext
		FROM identity.mfa_factors
		WHERE user_id = $1::uuid
		  AND confirmed_at IS NULL
		  AND disabled_at IS NULL
		ORDER BY created_at DESC
		LIMIT 1
		FOR UPDATE
	`, userID).Scan(&factorID, &ciphertext)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotEnrolled
	}
	if err != nil {
		return nil, fmt.Errorf("load pending MFA factor: %w", err)
	}

	secret, err := s.decrypt(ciphertext)
	if err != nil {
		return nil, err
	}
	step, ok := matchingStep(secret, code, time.Now(), nil)
	if !ok {
		event := auditlog.EventFromContext(ctx, "auth.mfa.enrollment.confirmed", auditlog.OutcomeFailure)
		event.EntityType, event.EntityID, event.ReasonCode = "mfa_factor", factorID, "invalid_totp"
		if auditErr := auditlog.NewWriter(tx).Write(ctx, event); auditErr != nil {
			return nil, fmt.Errorf("audit failed MFA enrollment confirmation: %w", auditErr)
		}
		if commitErr := tx.Commit(); commitErr != nil {
			return nil, fmt.Errorf("commit failed MFA enrollment audit: %w", commitErr)
		}
		return nil, ErrInvalidCode
	}

	codes, hashes, err := generateRecoveryCodes()
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE identity.mfa_factors
		SET confirmed_at = clock_timestamp(),
		    last_used_at = to_timestamp($2)
		WHERE id = $1::uuid
	`, factorID, step*int64(totpPeriod.Seconds())); err != nil {
		return nil, fmt.Errorf("activate MFA factor: %w", err)
	}
	for _, hash := range hashes {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO identity.mfa_recovery_codes (factor_id, code_hash)
			VALUES ($1::uuid, $2)
		`, factorID, hash); err != nil {
			return nil, fmt.Errorf("store MFA recovery code: %w", err)
		}
	}

	event := auditlog.EventFromContext(ctx, "auth.mfa.enrollment.confirmed", auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "mfa_factor", factorID
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil {
		return nil, fmt.Errorf("audit MFA enrollment confirmation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit MFA enrollment confirmation: %w", err)
	}
	return codes, nil
}

// VerifyTOTP verifies and atomically consumes a TOTP time step, preventing replay.
func (s *Service) VerifyTOTP(ctx context.Context, userID, code string) error {
	if s == nil || s.db == nil {
		return ErrUnavailable
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin TOTP verification: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var factorID string
	var ciphertext []byte
	var lastUsed sql.NullTime
	err = tx.QueryRowContext(ctx, `
		SELECT id::text, secret_ciphertext, last_used_at
		FROM identity.mfa_factors
		WHERE user_id = $1::uuid
		  AND confirmed_at IS NOT NULL
		  AND disabled_at IS NULL
		ORDER BY confirmed_at DESC
		LIMIT 1
		FOR UPDATE
	`, userID).Scan(&factorID, &ciphertext, &lastUsed)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotEnrolled
	}
	if err != nil {
		return fmt.Errorf("load active TOTP factor: %w", err)
	}

	secret, err := s.decrypt(ciphertext)
	if err != nil {
		return err
	}
	var lastStep *int64
	if lastUsed.Valid {
		step := lastUsed.Time.Unix() / int64(totpPeriod.Seconds())
		lastStep = &step
	}
	step, ok := matchingStep(secret, code, time.Now(), lastStep)
	if !ok {
		event := auditlog.EventFromContext(ctx, "auth.mfa.challenge.failed", auditlog.OutcomeFailure)
		event.EntityType, event.EntityID, event.ReasonCode = "mfa_factor", factorID, "invalid_or_replayed_totp"
		if auditErr := auditlog.NewWriter(tx).Write(ctx, event); auditErr != nil {
			return fmt.Errorf("audit failed TOTP challenge: %w", auditErr)
		}
		if commitErr := tx.Commit(); commitErr != nil {
			return fmt.Errorf("commit failed TOTP challenge audit: %w", commitErr)
		}
		return ErrInvalidCode
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE identity.mfa_factors
		SET last_used_at = to_timestamp($2),
		    last_used_at = to_timestamp($2)
		WHERE id = $1::uuid
	`, factorID, step*int64(totpPeriod.Seconds()))
	if err != nil {
		return fmt.Errorf("consume TOTP time step: %w", err)
	}

	event := auditlog.EventFromContext(ctx, "auth.mfa.challenge.succeeded", auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "mfa_factor", factorID
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil {
		return fmt.Errorf("audit successful TOTP challenge: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit TOTP verification: %w", err)
	}
	return nil
}

// UseRecoveryCode consumes one recovery code atomically. Reuse is rejected.
func (s *Service) UseRecoveryCode(ctx context.Context, userID, code string) error {
	if s == nil || s.db == nil {
		return ErrUnavailable
	}
	codeHash, err := hashRecoveryCode(code)
	if err != nil {
		return ErrInvalidRecovery
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin recovery-code verification: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var recoveryID, factorID string
	err = tx.QueryRowContext(ctx, `
		UPDATE identity.mfa_recovery_codes AS rc
		SET used_at = clock_timestamp()
		FROM identity.mfa_factors AS mf
		WHERE rc.factor_id = mf.id
		  AND mf.user_id = $1::uuid
		  AND mf.confirmed_at IS NOT NULL
		  AND mf.disabled_at IS NULL
		  AND rc.code_hash = $2
		  AND rc.used_at IS NULL
		RETURNING rc.id::text, rc.factor_id::text
	`, userID, codeHash[:]).Scan(&recoveryID, &factorID)
	if errors.Is(err, sql.ErrNoRows) {
		event := auditlog.EventFromContext(ctx, "auth.mfa.recovery_code.used", auditlog.OutcomeFailure)
		event.ReasonCode = "invalid_or_reused_recovery_code"
		if auditErr := auditlog.NewWriter(tx).Write(ctx, event); auditErr != nil {
			return fmt.Errorf("audit failed recovery-code verification: %w", auditErr)
		}
		if commitErr := tx.Commit(); commitErr != nil {
			return fmt.Errorf("commit failed recovery-code audit: %w", commitErr)
		}
		return ErrInvalidRecovery
	}
	if err != nil {
		return fmt.Errorf("consume recovery code: %w", err)
	}

	event := auditlog.EventFromContext(ctx, "auth.mfa.recovery_code.used", auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "mfa_factor", factorID
	event.ReasonCode = "single_use_recovery_code"
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil {
		return fmt.Errorf("audit recovery-code use: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit recovery-code use: %w", err)
	}
	_ = recoveryID
	return nil
}

// RegenerateRecoveryCodes requires a fresh, unused TOTP, then replaces all old
// recovery codes atomically. The returned codes cannot be retrieved again.
func (s *Service) RegenerateRecoveryCodes(ctx context.Context, userID, totpCode string) ([]string, error) {
	if s == nil || s.db == nil {
		return nil, ErrUnavailable
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin recovery-code rotation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var factorID string
	var ciphertext []byte
	var lastUsed sql.NullTime
	err = tx.QueryRowContext(ctx, `
		SELECT id::text, secret_ciphertext, last_used_at
		FROM identity.mfa_factors
		WHERE user_id = $1::uuid
		  AND confirmed_at IS NOT NULL
		  AND disabled_at IS NULL
		ORDER BY confirmed_at DESC
		LIMIT 1
		FOR UPDATE
	`, userID).Scan(&factorID, &ciphertext, &lastUsed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotEnrolled
	}
	if err != nil {
		return nil, fmt.Errorf("load MFA factor for recovery rotation: %w", err)
	}
	secret, err := s.decrypt(ciphertext)
	if err != nil {
		return nil, err
	}
	var lastStep *int64
	if lastUsed.Valid {
		step := lastUsed.Time.Unix() / int64(totpPeriod.Seconds())
		lastStep = &step
	}
	step, ok := matchingStep(secret, totpCode, time.Now(), lastStep)
	if !ok {
		return nil, ErrInvalidCode
	}

	codes, hashes, err := generateRecoveryCodes()
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM identity.mfa_recovery_codes WHERE factor_id = $1::uuid", factorID); err != nil {
		return nil, fmt.Errorf("invalidate old recovery codes: %w", err)
	}
	for _, hash := range hashes {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO identity.mfa_recovery_codes (factor_id, code_hash)
			VALUES ($1::uuid, $2)
		`, factorID, hash); err != nil {
			return nil, fmt.Errorf("store replacement recovery code: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE identity.mfa_factors SET last_used_at = to_timestamp($2) WHERE id = $1::uuid", factorID, step*int64(totpPeriod.Seconds())); err != nil {
		return nil, fmt.Errorf("consume TOTP for recovery rotation: %w", err)
	}
	event := auditlog.EventFromContext(ctx, "auth.mfa.recovery_codes.regenerated", auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "mfa_factor", factorID
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil {
		return nil, fmt.Errorf("audit recovery-code rotation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit recovery-code rotation: %w", err)
	}
	return codes, nil
}

// RequiresMFA checks the authoritative active role assignments, not client input.
func (s *Service) RequiresMFA(ctx context.Context, userID string) (bool, error) {
	if s == nil || s.db == nil {
		return false, ErrUnavailable
	}
	var required bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM access.user_role_assignments AS ura
			INNER JOIN access.roles AS r ON r.id = ura.role_id
			WHERE ura.user_id = $1::uuid
			  AND r.role_code IN ('admin', 'pembina')
			  AND ura.revoked_at IS NULL
			  AND ura.starts_at <= CURRENT_TIMESTAMP
			  AND (ura.ends_at IS NULL OR ura.ends_at > CURRENT_TIMESTAMP)
		)
	`, userID).Scan(&required)
	if err != nil {
		return false, fmt.Errorf("check mandatory MFA role: %w", err)
	}
	return required, nil
}

func (s *Service) HasActiveFactor(ctx context.Context, userID string) (bool, error) {
	if s == nil || s.db == nil {
		return false, ErrUnavailable
	}
	var active bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM identity.mfa_factors
			WHERE user_id = $1::uuid
			  AND confirmed_at IS NOT NULL
			  AND disabled_at IS NULL
		)
	`, userID).Scan(&active)
	if err != nil {
		return false, fmt.Errorf("check active MFA factor: %w", err)
	}
	return active, nil
}

func (s *Service) encrypt(plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return nil, fmt.Errorf("initialize MFA encryption: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("initialize MFA authenticated encryption: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate MFA encryption nonce: %w", err)
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

func (s *Service) decrypt(ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return nil, fmt.Errorf("initialize MFA decryption: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("initialize MFA authenticated decryption: %w", err)
	}
	if len(ciphertext) < gcm.NonceSize()+gcm.Overhead() {
		return nil, errors.New("MFA ciphertext is malformed")
	}
	nonce, sealed := ciphertext[:gcm.NonceSize()], ciphertext[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return nil, errors.New("MFA ciphertext authentication failed")
	}
	return plaintext, nil
}

func matchingStep(secret []byte, code string, now time.Time, lastStep *int64) (int64, bool) {
	if len(code) != totpDigits {
		return 0, false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	current := now.Unix() / int64(totpPeriod.Seconds())
	matched := int64(-1)
	for offset := -totpSkew; offset <= totpSkew; offset++ {
		step := current + int64(offset)
		if step < 0 || (lastStep != nil && step <= *lastStep) {
			continue
		}
		expected := totpCode(secret, step)
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 && step > matched {
			matched = step
		}
	}
	if matched < 0 {
		return 0, false
	}
	return matched, true
}

func totpCode(secret []byte, counter int64) string {
	var message [8]byte
	binary.BigEndian.PutUint64(message[:], uint64(counter))
	mac := hmac.New(sha1.New, secret)
	_, _ = mac.Write(message[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff) % 1_000_000
	return fmt.Sprintf("%06d", value)
}

func generateRecoveryCodes() ([]string, [][]byte, error) {
	codes := make([]string, 0, recoveryCodeCount)
	hashes := make([][]byte, 0, recoveryCodeCount)
	for i := 0; i < recoveryCodeCount; i++ {
		raw := make([]byte, recoveryCodeSize)
		if _, err := rand.Read(raw); err != nil {
			return nil, nil, fmt.Errorf("generate MFA recovery code: %w", err)
		}
		encoded := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
		grouped := make([]string, 0, 6)
		for start := 0; start < len(encoded); start += 5 {
			end := start + 5
			if end > len(encoded) {
				end = len(encoded)
			}
			grouped = append(grouped, encoded[start:end])
		}
		code := strings.Join(grouped, "-")
		hash, err := hashRecoveryCode(code)
		if err != nil {
			return nil, nil, err
		}
		codes = append(codes, code)
		hashes = append(hashes, hash[:])
	}
	return codes, hashes, nil
}

func hashRecoveryCode(code string) ([sha256.Size]byte, error) {
	var zero [sha256.Size]byte
	canonical := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(code), "-", ""), " ", ""))
	if len(canonical) != base32.StdEncoding.WithPadding(base32.NoPadding).EncodedLen(recoveryCodeSize) {
		return zero, ErrInvalidRecovery
	}
	if _, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(canonical); err != nil {
		return zero, ErrInvalidRecovery
	}
	return sha256.Sum256([]byte(canonical)), nil
}
