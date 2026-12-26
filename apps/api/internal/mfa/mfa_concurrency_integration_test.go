package mfa

import (
	"bytes"
	"context"
	"encoding/base32"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

func TestConcurrentRecoveryCodeUseSucceedsExactlyOnce(t *testing.T) {
	db := openMFATestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	userID, username := createMFAUser(t, ctx, db)
	service, err := NewService(db, bytes.Repeat([]byte{29}, 32), "OWEB Test")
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
	codes, err := service.ConfirmEnrollment(ctx, userID, totpCode(secret, step))
	if err != nil {
		t.Fatalf("ConfirmEnrollment: %v", err)
	}
	if len(codes) == 0 {
		t.Fatal("ConfirmEnrollment returned no recovery codes")
	}
	code := codes[0]
	auditCtx := auditlog.WithActor(ctx, auditlog.Actor{UserID: userID, Type: auditlog.ActorUser})

	const attempts = 20
	start := make(chan struct{})
	results := make(chan error, attempts)
	var workers sync.WaitGroup
	for i := 0; i < attempts; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			results <- service.UseRecoveryCode(auditCtx, userID, code)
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
		case errors.Is(err, ErrInvalidRecovery):
			rejected++
		default:
			t.Fatalf("concurrent UseRecoveryCode returned unexpected error: %v", err)
		}
	}
	if succeeded != 1 || rejected != attempts-1 {
		t.Fatalf("concurrent recovery-code outcomes: accepted=%d rejected=%d, want accepted=1 rejected=%d",
			succeeded, rejected, attempts-1)
	}

	var usedCount, successAudit, failureAudit int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM identity.mfa_recovery_codes
		WHERE factor_id=(SELECT id FROM identity.mfa_factors WHERE user_id=$1::uuid AND disabled_at IS NULL)
		  AND used_at IS NOT NULL
	`, userID).Scan(&usedCount); err != nil {
		t.Fatalf("count consumed recovery codes: %v", err)
	}
	if usedCount != 1 {
		t.Fatalf("consumed recovery-code count=%d, want 1", usedCount)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE reason_code='single_use_recovery_code'),
			COUNT(*) FILTER (WHERE reason_code='invalid_or_reused_recovery_code')
		FROM audit.events
		WHERE action='auth.mfa.recovery_code.used'
		  AND actor_user_id=$1::uuid
	`, userID).Scan(&successAudit, &failureAudit); err != nil {
		t.Fatalf("count recovery-code audit events: %v", err)
	}
	if successAudit != 1 || failureAudit != attempts-1 {
		t.Fatalf("recovery-code audit counts: success=%d failure=%d, want success=1 failure=%d",
			successAudit, failureAudit, attempts-1)
	}
}
