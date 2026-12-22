package authz

import (
	"context"
	"testing"
)

func TestDelegationHistoryIsVisibleOnlyToGrantorAndDelegate(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	if _, err := f.db.ExecContext(context.Background(), `
		UPDATE access.permissions SET is_delegable=TRUE WHERE permission_code=$1
	`, DelegableProposalStageApproval); err != nil {
		t.Fatalf("enable approved test permission: %v", err)
	}

	history, err := NewDelegationHistoryService(f.db)
	if err != nil {
		t.Fatalf("NewDelegationHistoryService: %v", err)
	}
	for _, actorID := range []string{executive.grantorID, executive.delegateID} {
		page, err := history.ListVisible(context.Background(), actorID, DelegationHistoryFilter{Status: "all"})
		if err != nil {
			t.Fatalf("ListVisible for grantor/delegate: %v", err)
		}
		if len(page.Items) != 1 || page.Items[0].ID != executive.delegationID {
			t.Fatalf("expected personal grant history for %s, got %+v", actorID, page.Items)
		}
		if len(page.Items[0].Events) != 1 || page.Items[0].Events[0].EventType != "created" {
			t.Fatalf("expected allowlisted creation event, got %+v", page.Items[0].Events)
		}
		if len(page.Items[0].PermissionCodes) != 1 || page.Items[0].PermissionCodes[0] != DelegableProposalStageApproval {
			t.Fatalf("unexpected permission projection: %+v", page.Items[0].PermissionCodes)
		}
	}

	outsiderPage, err := history.ListVisible(context.Background(),
		"00000000-0000-4000-8000-000000000099", DelegationHistoryFilter{Status: "all"})
	if err != nil {
		t.Fatalf("ListVisible for unrelated user: %v", err)
	}
	if len(outsiderPage.Items) != 0 {
		t.Fatalf("unrelated user must not see delegation: %+v", outsiderPage.Items)
	}
}

func TestDelegationHistoryShowsClosedPeriodAndSupportsFilters(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	if _, err := f.db.ExecContext(context.Background(), `
		UPDATE access.permissions SET is_delegable=TRUE WHERE permission_code=$1
	`, DelegableProposalStageApproval); err != nil {
		t.Fatalf("enable approved test permission: %v", err)
	}

	if _, err := f.db.ExecContext(context.Background(),
		"UPDATE organization.periods SET status='archived' WHERE id=$1::uuid", executive.periodID); err != nil {
		t.Fatalf("archive grant period: %v", err)
	}

	history, err := NewDelegationHistoryService(f.db)
	if err != nil {
		t.Fatalf("NewDelegationHistoryService: %v", err)
	}
	page, err := history.ListVisible(context.Background(), executive.grantorID, DelegationHistoryFilter{
		GrantPeriodID: executive.periodID,
		Status: "period_closed",
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListVisible closed period: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Status != "period_closed" {
		t.Fatalf("expected closed-period history, got %+v", page.Items)
	}
	invalid, err := history.ListVisible(context.Background(), executive.grantorID, DelegationHistoryFilter{Status: "unknown"})
	if err != ErrInvalidDelegationHistoryFilter {
		t.Fatalf("expected invalid filter error, got %v", err)
	}
	if len(invalid.Items) != 0 {
		t.Fatalf("invalid filter must not return partial results: %+v", invalid.Items)
	}
}
