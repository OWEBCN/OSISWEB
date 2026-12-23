package authz

import (
	"context"
	"database/sql"
	"testing"
)

func TestDelegationHistoryRejectsEveryNonActiveParticipantLifecycleStatus(t *testing.T) {
	tests := []struct {
		name      string
		target    string
		kind      string
		status    string
		updateSQL string
	}{
		{name: "grantor account pending", target: "grantor", kind: "account", status: "pending", updateSQL: `UPDATE identity.users SET status=$1 WHERE id=$2::uuid`},
		{name: "delegate account pending", target: "delegate", kind: "account", status: "pending", updateSQL: `UPDATE identity.users SET status=$1 WHERE id=$2::uuid`},
		{name: "grantor account locked", target: "grantor", kind: "account", status: "locked", updateSQL: `UPDATE identity.users SET status=$1 WHERE id=$2::uuid`},
		{name: "delegate account locked", target: "delegate", kind: "account", status: "locked", updateSQL: `UPDATE identity.users SET status=$1 WHERE id=$2::uuid`},
		{name: "grantor member alumni", target: "grantor", kind: "member", status: "alumni", updateSQL: `UPDATE organization.members member SET status=$1 FROM identity.users account WHERE account.member_id=member.id AND account.id=$2::uuid`},
		{name: "delegate member alumni", target: "delegate", kind: "member", status: "alumni", updateSQL: `UPDATE organization.members member SET status=$1 FROM identity.users account WHERE account.member_id=member.id AND account.id=$2::uuid`},
		{name: "grantor member removed", target: "grantor", kind: "member", status: "removed", updateSQL: `UPDATE organization.members member SET status=$1 FROM identity.users account WHERE account.member_id=member.id AND account.id=$2::uuid`},
		{name: "delegate member removed", target: "delegate", kind: "member", status: "removed", updateSQL: `UPDATE organization.members member SET status=$1 FROM identity.users account WHERE account.member_id=member.id AND account.id=$2::uuid`},
		{name: "grantor membership completed", target: "grantor", kind: "membership", status: "completed", updateSQL: `UPDATE organization.memberships membership SET status=$1 FROM identity.users account WHERE account.member_id=membership.member_id AND account.id=$2::uuid AND membership.period_id=$3::uuid`},
		{name: "delegate membership completed", target: "delegate", kind: "membership", status: "completed", updateSQL: `UPDATE organization.memberships membership SET status=$1 FROM identity.users account WHERE account.member_id=membership.member_id AND account.id=$2::uuid AND membership.period_id=$3::uuid`},
		{name: "grantor appointment cancelled", target: "grantor", kind: "appointment", status: "cancelled", updateSQL: `UPDATE organization.member_appointments SET status=$1 WHERE id=$2::uuid`},
		{name: "delegate appointment cancelled", target: "delegate", kind: "appointment", status: "cancelled", updateSQL: `UPDATE organization.member_appointments SET status=$1 WHERE id=$2::uuid`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
			history, err := NewDelegationHistoryService(f.db, executive.config)
			if err != nil {
				t.Fatalf("NewDelegationHistoryService: %v", err)
			}

			participants := map[string]string{
				"grantor":  executive.grantorID,
				"delegate": executive.delegateID,
			}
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
			switch tt.kind {
			case "account":
				result, err = f.db.ExecContext(context.Background(), tt.updateSQL, tt.status, targetID)
			case "member":
				result, err = f.db.ExecContext(context.Background(), tt.updateSQL, tt.status, targetID)
			case "membership":
				result, err = f.db.ExecContext(context.Background(), tt.updateSQL, tt.status, targetID, executive.periodID)
			case "appointment":
				appointmentID := executive.grantorAppointmentID
				if tt.target == "delegate" {
					appointmentID = executive.delegateAppointmentID
				}
				result, err = f.db.ExecContext(context.Background(), tt.updateSQL, tt.status, appointmentID)
			default:
				t.Fatalf("unknown lifecycle entity %q", tt.kind)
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
				t.Fatalf("ListVisible for participant with non-active %s status: %v", tt.kind, err)
			}
			if len(deniedPage.Items) != 0 {
				t.Fatalf("participant with non-active %s status %q must not see delegation history: %+v", tt.kind, tt.status, deniedPage.Items)
			}

			unaffectedPage, err := history.ListVisible(context.Background(), unaffectedID, DelegationHistoryFilter{Status: "all"})
			if err != nil {
				t.Fatalf("ListVisible for unaffected participant: %v", err)
			}
			if len(unaffectedPage.Items) != 1 || unaffectedPage.Items[0].ID != executive.delegationID {
				t.Fatalf("one participant's non-active organization status must not hide the other participant's own history: %+v", unaffectedPage.Items)
			}
		})
	}
}
