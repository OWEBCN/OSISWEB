package operations

import (
	"context"
	"testing"
	"time"
)

func TestHasActivePeriodMembershipRequiresCurrentEffectiveMembership(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	periodID := createPeriodLockFixture(t, db, "draft")

	createMembership := func(name, memberStatus, membershipStatus, startsOn, endsOn string) string {
		t.Helper()
		var memberID, membershipID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO organization.members(full_name,status)
			VALUES($1,$2)
			RETURNING id::text
		`, name, memberStatus).Scan(&memberID); err != nil {
			t.Fatalf("create %s member: %v", name, err)
		}
		if err := db.QueryRowContext(ctx, `
			INSERT INTO organization.memberships(member_id,period_id,status,starts_on,ends_on)
			VALUES($1::uuid,$2::uuid,$3,NULLIF($4,'')::date,NULLIF($5,'')::date)
			RETURNING id::text
		`, memberID, periodID, membershipStatus, startsOn, endsOn).Scan(&membershipID); err != nil {
			t.Fatalf("create %s membership: %v", name, err)
		}
		return membershipID
	}

	active := createMembership("Active operational member", "active", "active", "", "")
	inactiveMember := createMembership("Inactive global member", "inactive", "active", "", "")
	inactiveMembership := createMembership("Inactive period membership", "active", "inactive", "", "")
	futureMembership := createMembership("Future operational member", "active", "active", time.Now().AddDate(0, 0, 1).Format("2006-01-02"), "")
	expiredMembership := createMembership("Expired operational member", "active", "active", "", time.Now().AddDate(0, 0, -1).Format("2006-01-02"))

	tests := []struct {
		name         string
		membershipID string
		want         bool
	}{
		{name: "both active", membershipID: active, want: true},
		{name: "global member inactive", membershipID: inactiveMember, want: false},
		{name: "period membership inactive", membershipID: inactiveMembership, want: false},
		{name: "membership starts in future", membershipID: futureMembership, want: false},
		{name: "membership already ended", membershipID: expiredMembership, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := hasActivePeriodMembership(ctx, db, tc.membershipID, periodID)
			if err != nil {
				t.Fatalf("hasActivePeriodMembership: %v", err)
			}
			if got != tc.want {
				t.Fatalf("eligibility = %v, want %v", got, tc.want)
			}
		})
	}
}
