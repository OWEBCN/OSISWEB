package operations

import (
	"context"
	"net/http/httptest"
	"testing"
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
			VALUES($1::uuid,$2::uuid,$3,CASE WHEN $4='future' THEN CURRENT_DATE+1 WHEN $4='today' THEN CURRENT_DATE END,CASE WHEN $5='past' THEN CURRENT_DATE-1 WHEN $5='today' THEN CURRENT_DATE END)
			RETURNING id::text
		`, memberID, periodID, membershipStatus, startsOn, endsOn).Scan(&membershipID); err != nil {
			t.Fatalf("create %s membership: %v", name, err)
		}
		return membershipID
	}

	active := createMembership("Active operational member", "active", "active", "", "")
	inactiveMember := createMembership("Inactive global member", "inactive", "active", "", "")
	inactiveMembership := createMembership("Inactive period membership", "active", "inactive", "", "")
	futureMembership := createMembership("Future operational member", "active", "active", "future", "")
	expiredMembership := createMembership("Expired operational member", "active", "active", "", "past")
	todayMembership := createMembership("Current-day operational member", "active", "active", "today", "today")

	otherPeriodID := createPeriodLockFixture(t, db, "draft")
	var otherMemberID, otherPeriodMembershipID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.members(full_name,status) VALUES($1,'active') RETURNING id::text
	`, "Other period member").Scan(&otherMemberID); err != nil {
		t.Fatalf("create other-period member: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.memberships(member_id,period_id,status) VALUES($1::uuid,$2::uuid,'active') RETURNING id::text
	`, otherMemberID, otherPeriodID).Scan(&otherPeriodMembershipID); err != nil {
		t.Fatalf("create other-period membership: %v", err)
	}
	if _,err:=db.ExecContext(ctx,`
		WITH new_members AS (
			INSERT INTO organization.members(full_name,status)
			SELECT 'Pagination eligible member '||n::text,'active' FROM generate_series(1,205) AS n
			RETURNING id
		)
		INSERT INTO organization.memberships(member_id,period_id,status)
		SELECT id,$1::uuid,'active' FROM new_members
	`,periodID);err!=nil{t.Fatalf("create eligible membership pagination fixtures: %v",err)}

	eligible := make(map[string]bool)
	eligibleTotal:=0
	for offset:=0;offset<=200;offset+=100{
		items,hasMore,err:=listEligibleProkerMembers(ctx,db,periodID,100,offset)
		if err!=nil{t.Fatalf("listEligibleProkerMembers offset=%d: %v",offset,err)}
		wantCount:=100;if offset==200{wantCount=7}
		if len(items)!=wantCount||hasMore!=(offset<200){t.Fatalf("eligible members page offset=%d count=%d hasMore=%v wantCount=%d",offset,len(items),hasMore,wantCount)}
		for _,item:=range items{if eligible[item.MembershipID]{t.Fatalf("duplicate eligible membership across pages: %s",item.MembershipID)};eligible[item.MembershipID]=true;eligibleTotal++}
	}
	if eligibleTotal!=207{t.Fatalf("eligible membership total=%d, want 207",eligibleTotal)}
	for _,query:=range []string{"?limit=0","?limit=101","?limit=bad","?offset=-1","?offset=10001","?offset=bad"}{
		req:=httptest.NewRequest("GET","/eligible-members"+query,nil)
		if _,_,ok:=eligibleMembersListPagination(req);ok{t.Fatalf("eligible pagination accepted invalid query %q",query)}
	}
	for _, membershipID := range []string{active, todayMembership} {
		if !eligible[membershipID] { t.Errorf("currently effective membership %s missing from eligible picker", membershipID) }
	}
	for _, membershipID := range []string{inactiveMember, inactiveMembership, futureMembership, expiredMembership, otherPeriodMembershipID} {
		if eligible[membershipID] { t.Errorf("ineligible membership %s leaked into eligible picker", membershipID) }
	}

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
		{name: "membership starts and ends today", membershipID: todayMembership, want: true},
		{name: "membership belongs to another period", membershipID: otherPeriodMembershipID, want: false},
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
