package authz

import (
	"context"
	"testing"
	"time"
)

func TestDelegationMutationsRollBackWhenAuditWriteFails(t *testing.T) {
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

	_, err = f.db.ExecContext(context.Background(), `
		DROP TRIGGER IF EXISTS reject_delegation_audit_for_test ON audit.events;
		DROP FUNCTION IF EXISTS public.reject_delegation_audit_for_test();
		CREATE FUNCTION public.reject_delegation_audit_for_test()
		RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'forced delegation audit failure';
		END;
		$$;
		CREATE TRIGGER reject_delegation_audit_for_test
		BEFORE INSERT ON audit.events
		FOR EACH ROW WHEN (
			NEW.action IN (
				'authz.delegation.created',
				'authz.delegation.amended',
				'authz.delegation.revoked'
			)
		)
		EXECUTE FUNCTION public.reject_delegation_audit_for_test();
	`)
	if err != nil {
		t.Fatalf("install delegation audit failure trigger: %v", err)
	}
	defer func() {
		_, _ = f.db.ExecContext(context.Background(), "DROP TRIGGER IF EXISTS reject_delegation_audit_for_test ON audit.events")
		_, _ = f.db.ExecContext(context.Background(), "DROP FUNCTION IF EXISTS public.reject_delegation_audit_for_test()")
	}()

	ctx := context.Background()
	startsAt := time.Now().UTC().Add(-time.Minute)
	createReason := "Create must roll back when delegation audit storage fails"
	_, err = service.Create(ctx, executive.grantorID, DelegationInput{
		DelegateUserID: executive.delegateID,
		GrantPeriodID: executive.periodID,
		Scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID},
		StartsAt: &startsAt,
		PermissionCodes: []string{DelegableProposalStageApproval},
		Reason: createReason,
	})
	if err == nil {
		t.Fatal("delegation creation succeeded while its required audit write failed")
	}
	var failedCreates int
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM access.delegations
		WHERE grantor_user_id=$1::uuid AND reason=$2
	`, executive.grantorID, createReason).Scan(&failedCreates); err != nil {
		t.Fatal(err)
	}
	if failedCreates != 0 {
		t.Fatalf("failed creation left %d effective delegation rows", failedCreates)
	}

	var before []byte
	var beforeEvents, beforeAudits int
	if err := f.db.QueryRowContext(ctx,
		"SELECT access.delegation_state_snapshot($1::uuid)", executive.delegationID,
	).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM access.delegation_events WHERE delegation_id=$1::uuid", executive.delegationID,
	).Scan(&beforeEvents); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE entity_type='delegation' AND entity_id=$1::uuid
	`, executive.delegationID).Scan(&beforeAudits); err != nil {
		t.Fatal(err)
	}

	amendedStart := startsAt.Add(time.Minute)
	if err := service.Amend(ctx, executive.grantorID, DelegationAmendment{
		DelegationID: executive.delegationID,
		Scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID},
		StartsAt: amendedStart,
		PermissionCodes: []string{DelegableProposalStageApproval},
		Reason: "Amend must roll back when delegation audit storage fails",
	}); err == nil {
		t.Fatal("delegation amendment succeeded while its required audit write failed")
	}
	if err := service.Revoke(ctx, executive.grantorID, executive.delegationID,
		"Revoke must roll back when delegation audit storage fails"); err == nil {
		t.Fatal("delegation revocation succeeded while its required audit write failed")
	}

	var after []byte
	var afterEvents, afterAudits int
	if err := f.db.QueryRowContext(ctx,
		"SELECT access.delegation_state_snapshot($1::uuid)", executive.delegationID,
	).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM access.delegation_events WHERE delegation_id=$1::uuid", executive.delegationID,
	).Scan(&afterEvents); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE entity_type='delegation' AND entity_id=$1::uuid
	`, executive.delegationID).Scan(&afterAudits); err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) || beforeEvents != afterEvents || beforeAudits != afterAudits {
		t.Fatalf("failed delegation mutations escaped transaction: state_changed=%v events=%d->%d audits=%d->%d",
			string(before) != string(after), beforeEvents, afterEvents, beforeAudits, afterAudits)
	}
}
