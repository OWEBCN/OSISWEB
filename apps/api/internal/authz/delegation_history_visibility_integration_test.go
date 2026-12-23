package authz

import (
	"context"
	"testing"
)

func TestDelegationHistoryRequiresActiveParticipantAccountAndAppointment(t *testing.T) {
	tests := []struct {
		name       string
		target     string
		updateSQL  string
	}{
		{
			name:   "inactive grantor account",
			target: "grantor",
			updateSQL: "UPDATE identity.users SET status='disabled' WHERE id=$1::uuid",
		},
		{
			name:   "inactive delegate account",
			target: "delegate",
			updateSQL: "UPDATE identity.users SET status='disabled' WHERE id=$1::uuid",
		},
		{
			name:   "ended grantor appointment",
			target: "grantor",
			updateSQL: "UPDATE organization.member_appointments SET status='ended', ends_on=CURRENT_DATE WHERE id=$1::uuid",
		},
		{
			name:   "ended delegate appointment",
			target: "delegate",
			updateSQL: "UPDATE organization.member_appointments SET status='ended', ends_on=CURRENT_DATE WHERE id=$1::uuid",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
			history, err := NewDelegationHistoryService(f.db, executive.config)
			if err != nil {
				t.Fatalf("NewDelegationHistoryService: %v", err)
			}

			grantorPage, err := history.ListVisible(context.Background(), executive.grantorID, DelegationHistoryFilter{Status: "all"})
			if err != nil || len(grantorPage.Items) != 1 {
				t.Fatalf("grantor baseline visibility: items=%d err=%v, want 1", len(grantorPage.Items), err)
			}
			delegatePage, err := history.ListVisible(context.Background(), executive.delegateID, DelegationHistoryFilter{Status: "all"})
			if err != nil || len(delegatePage.Items) != 1 {
				t.Fatalf("delegate baseline visibility: items=%d err=%v, want 1", len(delegatePage.Items), err)
			}

			var targetID string
			var unaffectedID string
			switch tt.target {
			case "grantor":
				targetID, unaffectedID = executive.grantorID, executive.delegateID
				if tt.name == "ended grantor appointment" {
					targetID = executive.grantorAppointmentID
				}
			case "delegate":
				targetID, unaffectedID = executive.delegateID, executive.grantorID
				if tt.name == "ended delegate appointment" {
					targetID = executive.delegateAppointmentID
				}
			default:
				t.Fatalf("unknown participant %q", tt.target)
			}
			if _, err := f.db.ExecContext(context.Background(), tt.updateSQL, targetID); err != nil {
				t.Fatalf("apply %s: %v", tt.name, err)
			}

			deniedPage, err := history.ListVisible(context.Background(), map[string]string{
				"grantor": executive.grantorID,
				"delegate": executive.delegateID,
			}[tt.target], DelegationHistoryFilter{Status: "all"})
			if err != nil {
				t.Fatalf("ListVisible for participant whose account/appointment is inactive: %v", err)
			}
			if len(deniedPage.Items) != 0 {
				t.Fatalf("inactive participant must not see delegation history: %+v", deniedPage.Items)
			}

			unaffectedPage, err := history.ListVisible(context.Background(), unaffectedID, DelegationHistoryFilter{Status: "all"})
			if err != nil {
				t.Fatalf("ListVisible for unaffected participant: %v", err)
			}
			if len(unaffectedPage.Items) != 1 || unaffectedPage.Items[0].ID != executive.delegationID {
				t.Fatalf("one participant becoming inactive must not hide the other participant's own history: %+v", unaffectedPage.Items)
			}
		})
	}
}
