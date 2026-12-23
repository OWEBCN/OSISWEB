package authz

import (
	"context"
	"testing"
	"time"
)

func TestDelegationHistoryAcceptsNormalizedAllowlistedFilters(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	if _, err := f.db.ExecContext(context.Background(), `
		UPDATE access.permissions SET is_delegable=TRUE WHERE permission_code=$1
	`, f.permissionCode); err != nil {
		t.Fatalf("enable approved test permission: %v", err)
	}
	history, err := NewDelegationHistoryService(f.db, executive.config)
	if err != nil {
		t.Fatalf("NewDelegationHistoryService: %v", err)
	}

	// Status normalization is part of the public filter contract.
	page, err := history.ListVisible(context.Background(), executive.grantorID, DelegationHistoryFilter{
		GrantPeriodID: executive.periodID,
		Status:        "  ALL  ",
		Limit:         1,
	})
	if err != nil {
		t.Fatalf("normalized all filter: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != executive.delegationID {
		t.Fatalf("normalized all filter returned unexpected history: %+v", page)
	}

	// Every documented lifecycle selector is accepted. The fixture is active,
	// so other valid selectors may legitimately return an empty page.
	for _, status := range []string{"active", "scheduled", "expired", "revoked", "period_closed"} {
		if _, err := history.ListVisible(context.Background(), executive.grantorID, DelegationHistoryFilter{
			GrantPeriodID: executive.periodID,
			Status:        status,
			Limit:         1,
		}); err != nil {
			t.Errorf("documented status %q was rejected: %v", status, err)
		}
	}

	createdAt := page.Items[0].CreatedAt
	from := createdAt.Add(-time.Second)
	until := createdAt.Add(time.Second)
	ranged, err := history.ListVisible(context.Background(), executive.grantorID, DelegationHistoryFilter{
		GrantPeriodID: executive.periodID,
		Status:        "active",
		CreatedFrom:   &from,
		CreatedUntil:  &until,
		Limit:         1,
	})
	if err != nil {
		t.Fatalf("valid inclusive/exclusive date range: %v", err)
	}
	if len(ranged.Items) != 1 || ranged.Items[0].ID != executive.delegationID {
		t.Fatalf("valid date range omitted matching history: %+v", ranged)
	}
}

func TestDelegationHistoryRejectsMalformedFilterCombinations(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	if _, err := f.db.ExecContext(context.Background(), `
		UPDATE access.permissions SET is_delegable=TRUE WHERE permission_code=$1
	`, f.permissionCode); err != nil {
		t.Fatalf("enable approved test permission: %v", err)
	}
	history, err := NewDelegationHistoryService(f.db, executive.config)
	if err != nil {
		t.Fatalf("NewDelegationHistoryService: %v", err)
	}

	validTime := time.Now().UTC()
	invalid := []struct {
		name   string
		filter DelegationHistoryFilter
	}{
		{name: "unknown status", filter: DelegationHistoryFilter{Status: "active-ish"}},
		{name: "malformed period", filter: DelegationHistoryFilter{GrantPeriodID: "not-a-uuid"}},
		{name: "cursor without timestamp", filter: DelegationHistoryFilter{BeforeID: executive.delegationID}},
		{name: "timestamp without cursor id", filter: DelegationHistoryFilter{BeforeCreatedAt: &validTime}},
		{name: "reversed date range", filter: DelegationHistoryFilter{CreatedFrom: &validTime, CreatedUntil: ptrTime(validTime)}},
		{name: "negative page size", filter: DelegationHistoryFilter{Limit: -1}},
		{name: "page size above maximum", filter: DelegationHistoryFilter{Limit: MaxDelegationHistoryPageSize + 1}},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			page, err := history.ListVisible(context.Background(), executive.grantorID, tt.filter)
			if err != ErrInvalidDelegationHistoryFilter {
				t.Fatalf("expected ErrInvalidDelegationHistoryFilter, got %v", err)
			}
			if len(page.Items) != 0 || page.HasMore {
				t.Fatalf("invalid filter returned partial results: %+v", page)
			}
		})
	}
}
