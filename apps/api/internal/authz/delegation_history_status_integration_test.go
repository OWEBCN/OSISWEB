package authz

import (
	"context"
	"testing"
	"time"
)

func TestDelegationHistoryDerivesScheduledExpiredAndRevokedStates(t *testing.T) {
	tests := []struct {
		name       string
		wantStatus string
		transition func(context.Context, *testing.T, *DelegationService, executiveFixture)
	}{
		{
			name:       "scheduled",
			wantStatus: "scheduled",
			transition: func(ctx context.Context, t *testing.T, service *DelegationService, executive executiveFixture) {
				startsAt := time.Now().UTC().Add(time.Hour)
				endsAt := startsAt.Add(time.Hour)
				if err := service.Amend(ctx, executive.grantorID, DelegationAmendment{
					DelegationID: executive.delegationID,
					Scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID},
					StartsAt: startsAt,
					EndsAt: &endsAt,
					PermissionCodes: []string{DelegableProposalStageApproval},
					Reason: "Schedule future delegation coverage",
				}); err != nil {
					t.Fatalf("Amend scheduled delegation: %v", err)
				}
			},
		},
		{
			name:       "expired",
			wantStatus: "expired",
			transition: func(ctx context.Context, t *testing.T, service *DelegationService, executive executiveFixture) {
				endsAt := time.Now().UTC().Add(-time.Hour)
				startsAt := endsAt.Add(-time.Hour)
				if err := service.Amend(ctx, executive.grantorID, DelegationAmendment{
					DelegationID: executive.delegationID,
					Scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID},
					StartsAt: startsAt,
					EndsAt: &endsAt,
					PermissionCodes: []string{DelegableProposalStageApproval},
					Reason: "Record elapsed delegation coverage window",
				}); err != nil {
					t.Fatalf("Amend expired delegation: %v", err)
				}
			},
		},
		{
			name:       "revoked",
			wantStatus: "revoked",
			transition: func(ctx context.Context, t *testing.T, service *DelegationService, executive executiveFixture) {
				if err := service.Revoke(ctx, executive.grantorID, executive.delegationID, "Revoke temporary delegation coverage"); err != nil {
					t.Fatalf("Revoke delegation: %v", err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
			if _, err := f.db.ExecContext(context.Background(), `
				UPDATE access.permissions SET is_delegable=TRUE WHERE permission_code=$1
			`, DelegableProposalStageApproval); err != nil {
				t.Fatalf("enable approved delegation permission: %v", err)
			}
			ctx := context.Background()

			authorization := configuredDelegationService(t, f, executive)
			mutations, err := NewDelegationService(f.db, authorization)
			if err != nil {
				t.Fatalf("NewDelegationService: %v", err)
			}
			history, err := NewDelegationHistoryService(f.db, executive.config)
			if err != nil {
				t.Fatalf("NewDelegationHistoryService: %v", err)
			}

			tt.transition(ctx, t, mutations, executive)

			for _, actorID := range []string{executive.grantorID, executive.delegateID} {
				all, err := history.ListVisible(ctx, actorID, DelegationHistoryFilter{Status: "all"})
				if err != nil {
					t.Fatalf("ListVisible all for actor %s: %v", actorID, err)
				}
				if len(all.Items) != 1 || all.Items[0].ID != executive.delegationID {
					t.Fatalf("actor %s should retain one immutable history record: %+v", actorID, all.Items)
				}
				if all.Items[0].Status != tt.wantStatus {
					t.Fatalf("actor %s derived status = %q, want %q", actorID, all.Items[0].Status, tt.wantStatus)
				}

				matching, err := history.ListVisible(ctx, actorID, DelegationHistoryFilter{Status: tt.wantStatus})
				if err != nil {
					t.Fatalf("ListVisible matching status %q for actor %s: %v", tt.wantStatus, actorID, err)
				}
				if len(matching.Items) != 1 || matching.Items[0].ID != executive.delegationID {
					t.Fatalf("actor %s status filter %q should retain the record: %+v", actorID, tt.wantStatus, matching.Items)
				}

				active, err := history.ListVisible(ctx, actorID, DelegationHistoryFilter{Status: "active"})
				if err != nil {
					t.Fatalf("ListVisible active for actor %s: %v", actorID, err)
				}
				if len(active.Items) != 0 {
					t.Fatalf("actor %s non-active delegation must not match active filter: %+v", actorID, active.Items)
				}
			}
		})
	}
}
