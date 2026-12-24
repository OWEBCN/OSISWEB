package authz

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestConcurrentDelegationRevocationAppendsSingleTerminalRevision(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	authorization := configuredDelegationService(t, f, executive)
	delegations, err := NewDelegationService(f.db, authorization)
	if err != nil {
		t.Fatalf("NewDelegationService: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := make(chan struct{})
	results := make(chan error, 2)
	for attempt := 0; attempt < 2; attempt++ {
		go func() {
			<-start
			results <- delegations.Revoke(ctx, executive.grantorID, executive.delegationID, "Concurrent revocation integration test")
		}()
	}
	close(start)

	successes := 0
	conflicts := 0
	for attempt := 0; attempt < 2; attempt++ {
		err := <-results
		if err == nil {
			successes++
			continue
		}
		if errors.Is(err, ErrDelegationNotActive) || strings.Contains(strings.ToLower(err.Error()), "serializ") {
			conflicts++
			continue
		}
		t.Fatalf("unexpected concurrent revocation error: %v", err)
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent revocation outcomes: successes=%d conflicts=%d, want one each", successes, conflicts)
	}

	var totalEvents, revokedEvents, maxRevision int64
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE event_type='revoked'),
		       COALESCE(MAX(revision_number), 0)
		FROM access.delegation_events
		WHERE delegation_id=$1::uuid
	`, executive.delegationID).Scan(&totalEvents, &revokedEvents, &maxRevision); err != nil {
		t.Fatalf("read delegation lifecycle revisions: %v", err)
	}
	if totalEvents != 2 || revokedEvents != 1 || maxRevision != 2 {
		t.Fatalf("delegation lifecycle revisions total=%d revoked=%d max=%d, want 2/1/2",
			totalEvents, revokedEvents, maxRevision)
	}

	var revokedAt sql.NullTime
	if err := f.db.QueryRowContext(ctx,
		"SELECT revoked_at FROM access.delegations WHERE id=$1::uuid",
		executive.delegationID,
	).Scan(&revokedAt); err != nil {
		t.Fatalf("read terminal delegation state: %v", err)
	}
	if !revokedAt.Valid {
		t.Fatal("successful concurrent revocation did not set revoked_at")
	}

	var auditCount int
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM audit.events
		WHERE action='authz.delegation.revoked'
		  AND entity_id::text=$1
		  AND actor_user_id::text=$2
		  AND reason_code='delegation_revoked'
	`, executive.delegationID, executive.grantorID).Scan(&auditCount); err != nil {
		t.Fatalf("count delegation revocation audit events: %v", err)
	}
	if auditCount != 1 {
		t.Fatalf("delegation revocation audit count=%d, want exactly one", auditCount)
	}
}
