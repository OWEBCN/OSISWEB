package authz

import (
	"context"
	"testing"
)

func TestDelegationHistoryRequiresCurrentMembershipAndAppointmentDates(t *testing.T) {
	tests := []struct {
		name      string
		target    string
		updateSQL string
	}{
		{name: "grantor membership not started", target: "grantor", updateSQL: `UPDATE organization.memberships membership SET starts_on = CURRENT_DATE + 1 FROM identity.users account WHERE membership.member_id = account.member_id AND account.id = $1::uuid AND membership.period_id = $2::uuid`},
		{name: "delegate membership not started", target: "delegate", updateSQL: `UPDATE organization.memberships membership SET starts_on = CURRENT_DATE + 1 FROM identity.users account WHERE membership.member_id = account.member_id AND account.id = $1::uuid AND membership.period_id = $2::uuid`},
		{name: "grantor membership ended", target: "grantor", updateSQL: `UPDATE organization.memberships membership SET ends_on = CURRENT_DATE - 1 FROM identity.users account WHERE membership.member_id = account.member_id AND account.id = $1::uuid AND membership.period_id = $2::uuid`},
		{name: "delegate membership ended", target: "delegate", updateSQL: `UPDATE organization.memberships membership SET ends_on = CURRENT_DATE - 1 FROM identity.users account WHERE membership.member_id = account.member_id AND account.id = $1::uuid AND membership.period_id = $2::uuid`},
		{name: "grantor appointment not started", target: "grantor", updateSQL: `UPDATE organization.member_appointments appointment SET starts_on = CURRENT_DATE + 1 FROM organization.memberships membership JOIN organization.members member ON member.id = membership.member_id JOIN identity.users account ON account.member_id = member.id WHERE appointment.membership_id = membership.id AND appointment.period_id = membership.period_id AND account.id = $1::uuid AND membership.period_id = $2::uuid`},
		{name: "delegate appointment not started", target: "delegate", updateSQL: `UPDATE organization.member_appointments appointment SET starts_on = CURRENT_DATE + 1 FROM organization.memberships membership JOIN organization.members member ON member.id = membership.member_id JOIN identity.users account ON account.member_id = member.id WHERE appointment.membership_id = membership.id AND appointment.period_id = membership.period_id AND account.id = $1::uuid AND membership.period_id = $2::uuid`},
		{name: "grantor appointment ended", target: "grantor", updateSQL: `UPDATE organization.member_appointments appointment SET starts_on = CURRENT_DATE - 2, ends_on = CURRENT_DATE - 1 FROM organization.memberships membership JOIN organization.members member ON member.id = membership.member_id JOIN identity.users account ON account.member_id = member.id WHERE appointment.membership_id = membership.id AND appointment.period_id = membership.period_id AND account.id = $1::uuid AND membership.period_id = $2::uuid`},
		{name: "delegate appointment ended", target: "delegate", updateSQL: `UPDATE organization.member_appointments appointment SET starts_on = CURRENT_DATE - 2, ends_on = CURRENT_DATE - 1 FROM organization.memberships membership JOIN organization.members member ON member.id = membership.member_id JOIN identity.users account ON account.member_id = member.id WHERE appointment.membership_id = membership.id AND appointment.period_id = membership.period_id AND account.id = $1::uuid AND membership.period_id = $2::uuid`},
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
			if targetID == "" {
				t.Fatalf("unknown target participant %q", tt.target)
			}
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
			result, err := f.db.ExecContext(context.Background(), tt.updateSQL, targetID, executive.periodID)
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
				t.Fatalf("ListVisible for participant outside current date window: %v", err)
			}
			if len(deniedPage.Items) != 0 {
				t.Fatalf("participant outside current date window must not see delegation history: %+v", deniedPage.Items)
			}
			unaffectedPage, err := history.ListVisible(context.Background(), unaffectedID, DelegationHistoryFilter{Status: "all"})
			if err != nil {
				t.Fatalf("ListVisible for unaffected participant: %v", err)
			}
			if len(unaffectedPage.Items) != 1 || unaffectedPage.Items[0].ID != executive.delegationID {
				t.Fatalf("one participant outside current date window must not hide the other participant's own history: %+v", unaffectedPage.Items)
			}
		})
	}
}
