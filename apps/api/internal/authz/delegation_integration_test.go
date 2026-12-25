package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type executiveFixture struct {
	grantorID       string
	grantorPosition string
	delegateID      string
	delegatePosition string
	periodID        string
	divisionID      string
	delegationID    string
	grantorAppointmentID string
	delegateAppointmentID string
	config          Config
}

func setupExecutiveDelegation(t *testing.T, f *fixture, delegationScope ScopeType, delegable bool) executiveFixture {
	t.Helper()
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	positionSuffix := suffix
	if len(positionSuffix) > 8 {
		positionSuffix = positionSuffix[len(positionSuffix)-8:]
	}
	ketuaCode := "ketua_test_" + positionSuffix
	wakilCode := "wakil_test_" + positionSuffix

	var periodID string
	err := f.db.QueryRowContext(ctx, "SELECT id::text FROM organization.periods WHERE status='active' LIMIT 1").Scan(&periodID)
	if errors.Is(err, sql.ErrNoRows) {
		periodCode := "azd_" + positionSuffix
		if err := archivePeriodFixture(ctx, f.db, executive.periodID); err != nil {
		t.Fatalf("close original grant period: %v", err)
	}
	decision, err = service.Authorize(ctx, f.userID, f.permissionCode, Scope{Type: ScopePeriod, PeriodID: otherPeriodID})
	if err != nil {
		t.Fatalf("authorize after original grant period closes: %v", err)
	}
	if decision.Allowed {
		t.Fatal("global delegation must stop authorizing when its original grant period closes")
	}
}

func TestDelegationGrantorIdentityIsImmutableAndTimeWindowIsEnforced(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	service := configuredDelegationService(t, f, executive)
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	scope := Scope{Type: ScopePeriod, PeriodID: executive.periodID}

	if err := archivePeriodFixture(ctx, f.db, executive.periodID); err != nil {
		t.Fatalf("close original grant period: %v", err)
	}
	decision, err = service.Authorize(ctx, f.userID, f.permissionCode, scope)
	if err != nil {
		t.Fatalf("authorize after grant period closes: %v", err)
	}
	if decision.Allowed {
		t.Fatal("delegation without explicit expiry must stop when its grant period closes")
	}
}

func TestDelegationCannotBeRevokedAfterGrantPeriodIsArchived(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	authorization := configuredDelegationService(t, f, executive)
	service, err := NewDelegationService(f.db, authorization)
	if err != nil {
		t.Fatalf("NewDelegationService: %v", err)
	}
	ctx := context.Background()

	if err := archivePeriodFixture(ctx, f.db, executive.periodID); err != nil {
		t.Fatalf("archive delegation grant period: %v", err)
	}
	if err := service.Revoke(ctx, executive.grantorID, executive.delegationID,
		"Ordinary delegation revocation is not permitted after period closure."); !errors.Is(err, ErrDelegationNotActive) {
		t.Fatalf("Revoke after grant-period archival error=%v, want ErrDelegationNotActive", err)
	}

	var revokedAt sql.NullTime
	if err := f.db.QueryRowContext(ctx,
		"SELECT revoked_at FROM access.delegations WHERE id=$1::uuid", executive.delegationID,
	).Scan(&revokedAt); err != nil {
		t.Fatal(err)
	}
	if revokedAt.Valid {
		t.Fatalf("closed-period delegation was revoked at %s", revokedAt.Time)
	}
	var revokedEvents int
	if err := f.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM access.delegation_events WHERE delegation_id=$1::uuid AND event_type='revoked'",
		executive.delegationID,
	).Scan(&revokedEvents); err != nil {
		t.Fatal(err)
	}
	if revokedEvents != 0 {
		t.Fatalf("closed-period delegation has %d revocation events, want 0", revokedEvents)
	}
}


func TestDelegationDefaultDeniesAnonymousGrantorAndOrdinaryActorsAndMalformedScopes(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	service := configuredDelegationService(t, f, executive)
	ctx := context.Background()

	var ordinaryUserID string
	if err := f.db.QueryRowContext(ctx, "INSERT INTO identity.users (username, password_hash, status) VALUES ($1, 'integration-test-placeholder', 'active') RETURNING id::text",
		fmt.Sprintf("ordinary_delegation_%d", time.Now().UnixNano())).Scan(&ordinaryUserID); err != nil {
		t.Fatalf("create ordinary user without role assignments: %v", err)
	}
	t.Cleanup(func() {
		_, _ = f.db.ExecContext(context.Background(),
			"UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", ordinaryUserID)
	})

	validScope := Scope{Type: ScopePeriod, PeriodID: executive.periodID}
	divisionID := f.divisionInPeriod(t, executive.periodID)
	tests := []struct {
		name           string
		userID         string
		scope          Scope
		wantReasonCode string
	}{
		{name: "anonymous subject", userID: "", scope: validScope, wantReasonCode: "subject_missing"},
		{name: "grantor cannot consume delegate-only grant", userID: executive.grantorID, scope: validScope, wantReasonCode: "no_matching_active_assignment_or_delegation"},
		{name: "ordinary account without assignments", userID: ordinaryUserID, scope: validScope, wantReasonCode: "no_matching_active_assignment_or_delegation"},
		{name: "period scope missing period ID", userID: ordinaryUserID, scope: Scope{Type: ScopePeriod}, wantReasonCode: "invalid_scope"},
		{name: "period scope with extra division ID", userID: ordinaryUserID, scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID, DivisionID: divisionID}, wantReasonCode: "invalid_scope"},
		{name: "division scope missing division ID", userID: ordinaryUserID, scope: Scope{Type: ScopeDivision, PeriodID: executive.periodID}, wantReasonCode: "invalid_scope"},
		{name: "global scope with period identifier", userID: ordinaryUserID, scope: Scope{Type: ScopeGlobal, PeriodID: executive.periodID}, wantReasonCode: "invalid_scope"},
		{name: "unknown scope type", userID: ordinaryUserID, scope: Scope{Type: ScopeType("cross_period"), PeriodID: executive.periodID}, wantReasonCode: "invalid_scope"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			decision, err := service.evaluate(ctx, f.db, test.userID, f.permissionCode, test.scope)
			if err != nil {
				t.Fatalf("evaluate authorization: %v", err)
			}
			if decision.Allowed {
				t.Fatalf("authorization unexpectedly allowed: %+v", decision)
			}
			if decision.ReasonCode != test.wantReasonCode {
				t.Fatalf("denial reason=%q, want %q", decision.ReasonCode, test.wantReasonCode)
			}
		})
	}
}
