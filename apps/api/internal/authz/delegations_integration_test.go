package authz

import (
	"context"
	"testing"
	"time"
)

func TestDelegationServiceCreateAmendAndRevokeAtomically(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	if _, err := f.db.ExecContext(context.Background(), `
		UPDATE access.permissions
		SET is_delegable=TRUE
		WHERE permission_code=$1
	`, DelegableProposalStageApproval); err != nil {
		t.Fatalf("enable approved test permission: %v", err)
	}
	authorization := configuredDelegationService(t, f, executive)
	service, err := NewDelegationService(f.db, authorization)
	if err != nil {
		t.Fatalf("NewDelegationService: %v", err)
	}

	scope := Scope{Type: ScopePeriod, PeriodID: executive.periodID}
	startsAt := time.Now().UTC().Add(-time.Minute)
	ctx := context.Background()
	delegationID, err := service.Create(ctx, executive.grantorID, DelegationInput{
		DelegateUserID: executive.delegateID,
		GrantPeriodID: executive.periodID,
		Scope: scope,
		StartsAt: &startsAt,
		PermissionCodes: []string{DelegableProposalStageApproval},
		Reason: "Temporary proposal stage approval coverage",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	var revision int
	var afterStateMatches bool
	if err := f.db.QueryRowContext(ctx, `
		SELECT revision_number,
		       after_state = access.delegation_state_snapshot(delegation_id)
		FROM access.delegation_events
		WHERE delegation_id=$1::uuid AND event_type='created'
	`, delegationID).Scan(&revision, &afterStateMatches); err != nil {
		t.Fatalf("read creation event: %v", err)
	}
	if revision != 1 || !afterStateMatches {
		t.Fatalf("creation event not canonical: revision=%d snapshot_matches=%v", revision, afterStateMatches)
	}

	amendedStart := time.Now().UTC().Add(-30 * time.Second)
	if err := service.Amend(ctx, executive.grantorID, DelegationAmendment{
		DelegationID: delegationID,
		Scope: scope,
		StartsAt: amendedStart,
		PermissionCodes: []string{DelegableProposalStageApproval},
		Reason: "Extended temporary proposal approval coverage",
	}); err != nil {
		t.Fatalf("Amend: %v", err)
	}
	if err := f.db.QueryRowContext(ctx, `
		SELECT revision_number,
		       after_state = access.delegation_state_snapshot(delegation_id)
		FROM access.delegation_events
		WHERE delegation_id=$1::uuid AND event_type='amended'
	`, delegationID).Scan(&revision, &afterStateMatches); err != nil {
		t.Fatalf("read amendment event: %v", err)
	}
	if revision != 2 || !afterStateMatches {
		t.Fatalf("amendment event not canonical: revision=%d snapshot_matches=%v", revision, afterStateMatches)
	}

	if err := service.Revoke(ctx, executive.grantorID, delegationID, "Temporary coverage is no longer required"); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	var eventCount int
	var revoked bool
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*), BOOL_OR(event_type='revoked')
		FROM access.delegation_events
		WHERE delegation_id=$1::uuid
	`, delegationID).Scan(&eventCount, &revoked); err != nil {
		t.Fatalf("read terminal delegation history: %v", err)
	}
	if eventCount != 3 || !revoked {
		t.Fatalf("expected three immutable lifecycle revisions with terminal revoke, count=%d revoked=%v", eventCount, revoked)
	}
}

func TestDelegationServiceRejectsGlobalAndWrongGrantorMutations(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	if _, err := f.db.ExecContext(context.Background(), `
		UPDATE access.permissions SET is_delegable=TRUE WHERE permission_code=$1
	`, DelegableProposalStageApproval); err != nil {
		t.Fatalf("enable approved test permission: %v", err)
	}
	authorization := configuredDelegationService(t, f, executive)
	service, err := NewDelegationService(f.db, authorization)
	if err != nil {
		t.Fatalf("NewDelegationService: %v", err)
	}
	startsAt := time.Now().UTC()
	_, err = service.Create(context.Background(), executive.grantorID, DelegationInput{
		DelegateUserID: executive.delegateID,
		GrantPeriodID: executive.periodID,
		Scope: Scope{Type: ScopeGlobal},
		StartsAt: &startsAt,
		PermissionCodes: []string{DelegableProposalStageApproval},
		Reason: "Global delegation is not yet approved",
	})
	if err == nil {
		t.Fatal("global scope must remain disabled until explicitly approved")
	}

	delegationID, err := service.Create(context.Background(), executive.grantorID, DelegationInput{
		DelegateUserID: executive.delegateID,
		GrantPeriodID: executive.periodID,
		Scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID},
		StartsAt: &startsAt,
		PermissionCodes: []string{DelegableProposalStageApproval},
		Reason: "Temporary proposal stage approval coverage",
	})
	if err != nil {
		t.Fatalf("Create valid delegation: %v", err)
	}
	if err := service.Revoke(context.Background(), executive.delegateID, delegationID, "Wrong user attempts to revoke grant"); err == nil {
		t.Fatal("delegate must not revoke a grant issued by the Ketua")
	}
	var revoked bool
	if err := f.db.QueryRowContext(context.Background(),
		"SELECT revoked_at IS NOT NULL FROM access.delegations WHERE id=$1::uuid", delegationID,
	).Scan(&revoked); err != nil {
		t.Fatalf("check delegation after denied revoke: %v", err)
	}
	if revoked {
		t.Fatal("denied revoke must not change effective delegation state")
	}
}
