package authz

import (
	"context"
	"testing"
	"time"
)

func TestDelegationHistoryCursorPaginationHasNoGapsOrDuplicates(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	if _, err := f.db.ExecContext(context.Background(), `
		UPDATE access.permissions SET is_delegable=TRUE WHERE permission_code=$1
	`, DelegableProposalStageApproval); err != nil {
		t.Fatalf("enable approved delegable permission: %v", err)
	}

	authorization := configuredDelegationService(t, f, executive)
	mutations, err := NewDelegationService(f.db, authorization)
	if err != nil {
		t.Fatalf("NewDelegationService: %v", err)
	}
	for i := 0; i < 2; i++ {
		startsAt := time.Now().UTC().Add(-time.Minute)
		endsAt := time.Now().UTC().Add(time.Hour)
		_, err := mutations.Create(context.Background(), executive.grantorID, DelegationInput{
			DelegateUserID: executive.delegateID,
			GrantPeriodID: executive.periodID,
			Scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID},
			StartsAt: &startsAt,
			EndsAt: &endsAt,
			PermissionCodes: []string{DelegableProposalStageApproval},
			Reason: "Cursor pagination integration fixture",
		})
		if err != nil {
			t.Fatalf("create pagination fixture %d: %v", i+1, err)
		}
	}

	history, err := NewDelegationHistoryService(f.db, executive.config)
	if err != nil {
		t.Fatalf("NewDelegationHistoryService: %v", err)
	}
	all, err := history.ListVisible(context.Background(), executive.grantorID, DelegationHistoryFilter{
		GrantPeriodID: executive.periodID,
		Status: "all",
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListVisible baseline: %v", err)
	}
	if len(all.Items) != 3 || all.HasMore {
		t.Fatalf("expected exactly three history records, got %+v", all)
	}

	first, err := history.ListVisible(context.Background(), executive.grantorID, DelegationHistoryFilter{
		GrantPeriodID: executive.periodID,
		Status: "all",
		Limit: 2,
	})
	if err != nil {
		t.Fatalf("ListVisible first page: %v", err)
	}
	if len(first.Items) != 2 || !first.HasMore || first.NextCreatedAt == nil || first.NextID != first.Items[1].ID {
		t.Fatalf("first page cursor is incomplete: %+v", first)
	}

	second, err := history.ListVisible(context.Background(), executive.grantorID, DelegationHistoryFilter{
		GrantPeriodID: executive.periodID,
		Status: "all",
		Limit: 2,
		BeforeCreatedAt: first.NextCreatedAt,
		BeforeID: first.NextID,
	})
	if err != nil {
		t.Fatalf("ListVisible second page: %v", err)
	}
	if len(second.Items) != 1 || second.HasMore || second.NextCreatedAt != nil || second.NextID != "" {
		t.Fatalf("second page should contain the final record and no next cursor: %+v", second)
	}

	got := []string{first.Items[0].ID, first.Items[1].ID, second.Items[0].ID}
	for i := range all.Items {
		if got[i] != all.Items[i].ID {
			t.Fatalf("cursor pagination diverged at index %d: paged=%v baseline=%v", i, got, []string{all.Items[0].ID, all.Items[1].ID, all.Items[2].ID})
		}
	}
	if got[0] == got[1] || got[1] == got[2] || got[0] == got[2] {
		t.Fatalf("cursor pagination returned duplicate records: %v", got)
	}

	empty, err := history.ListVisible(context.Background(), executive.grantorID, DelegationHistoryFilter{
		GrantPeriodID: executive.periodID,
		Status: "all",
		Limit: 2,
		BeforeCreatedAt: second.Items[0].CreatedAt.Add(-time.Nanosecond).AddDate(100, 0, 0),
		BeforeID: second.Items[0].ID,
	})
	if err != nil {
		t.Fatalf("ListVisible exhausted cursor: %v", err)
	}
	if len(empty.Items) != 0 || empty.HasMore {
		t.Fatalf("exhausted cursor should return no records: %+v", empty)
	}
}
