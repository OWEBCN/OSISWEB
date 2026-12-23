package authz

import (
	"context"
	"database/sql"
	"testing"
)

func TestDelegationHistoryRequiresActiveMemberMembershipAndPosition(t *testing.T) {
	tests := []struct {
		name      string
		target    string
		updateSQL string
	}{
		{name: "grantor member inactive", target: "grantor", updateSQL: `UPDATE organization.members member SET status='inactive' FROM identity.users account WHERE account.member_id=member.id AND account.id=$1::uuid`},
		{name: "delegate member inactive", target: "delegate", updateSQL: `UPDATE organization.members member SET status='inactive' FROM identity.users account WHERE account.member_id=member.id AND account.id=$1::uuid`},
		{name: "grantor membership inactive", target: "grantor", updateSQL: `UPDATE organization.memberships membership SET status='inactive' FROM identity.users account WHERE account.member_id=membership.member_id AND account.id=$1::uuid AND membership.period_id=$2::uuid`},
		{name: "delegate membership inactive", target: "delegate", updateSQL: `UPDATE organization.memberships membership SET status='inactive' FROM identity.users account WHERE account.member_id=membership.member_id AND account.id=$1::uuid AND membership.period_id=$2::uuid`},
		{name: "grantor position inactive", target: "grantor", updateSQL: `UPDATE organization.positions position SET status='inactive' WHERE position.period_id=$1::uuid AND position.position_code=$2`},
		{name: "delegate position inactive", target: "delegate", updateSQL: `UPDATE organization.positions position SET status='inactive' WHERE position.period_id=$1::uuid AND position.position_code=$2`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
			history, err := NewDelegationHistoryService(f.db, executive.config)
			if err != nil {
				t.Fatalf("NewDelegationHistoryService: %v", err)
			}
			participants := map[string]string{"grantor": executive.grantorID, "delegate": executive.delegateID}
			targetID := participants[tt.target]
			unaffectedID := executive.grantorID
			if tt.target == "grantor" {
				unaffectedID = executive.delegateID
			}
			for _, actorID := range []string{executive.grantorID, executive.delegateID} {
				page, err := history.ListVisible(context.Background(), actorID, DelegationHistoryFilter{Status: "all"})
				if err != nil || len(page.Items) != 1 {
					t.Fatalf("baseline visibility for %s: items=%d err=%v, want 1", actorID, len(page.Items), err)
				}
			}

			var result sql.Result
			switch tt.name {
			case "grantor position inactive", "delegate position inactive":
				positionCode := executive.grantorPosition
				if tt.target == "delegate" {
					positionCode = executive.delegatePosition
				}
				result, err = f.db.ExecContext(context.Background(), tt.updateSQL, executive.periodID, positionCode)
			case "grantor member inactive", "delegate member inactive":
				result, err = f.db.ExecContext(context.Background(), tt.updateSQL, targetID)
			default:
				result, err = f.db.ExecContext(context.Background(), tt.updateSQL, targetID, executive.periodID)
			}
			if err != nil {
				t.Fatalf("apply %s: %v", tt.name, err)
			}
			affected, err := result.RowsAffected()
			if err != nil {
				t.Fatalf("read affected rows: %v", err)
			}
			if affected != 1 {
				t.Fatalf("%s changed %d rows, want exactly 1", tt.name, affected)
			}

			deniedPage, err := history.ListVisible(context.Background(), targetID, DelegationHistoryFilter{Status: "all"})
			if err != nil {
				t.Fatalf("ListVisible for participant with inactive organization status: %v", err)
			}
			if len(deniedPage.Items) != 0 {
				t.Fatalf("participant with inactive member/membership/position must not see delegation history: %+v", deniedPage.Items)
			}
			unaffectedPage, err := history.ListVisible(context.Background(), unaffectedID, DelegationHistoryFilter{Status: "all"})
			if err != nil {
				t.Fatalf("ListVisible for unaffected participant: %v", err)
			}
			if len(unaffectedPage.Items) != 1 || unaffectedPage.Items[0].ID != executive.delegationID {
				t.Fatalf("one participant's inactive organization status must not hide the other participant's own history: %+v", unaffectedPage.Items)
			}
		})
	}
}
