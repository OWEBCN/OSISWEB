package operations

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestActivityAndCommitteeHistoryAreImmutableAndAssignmentEndsOnce(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "operations_history_actor_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create history actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	projectID := createProjectPeriodLockFixture(t, db, periodID)

	var activityID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.activities(proker_id,period_id,title,concept,created_by)
		VALUES($1::uuid,$2::uuid,'Immutable activity history fixture','',$3::uuid)
		RETURNING id::text
	`, projectID, periodID, actorID).Scan(&activityID); err != nil {
		t.Fatalf("create activity: %v", err)
	}
	var activityEventID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.activity_events(activity_id,actor_user_id,event_type,after_state)
		VALUES($1::uuid,$2::uuid,'activity_created',$3::jsonb)
		RETURNING id::text
	`, activityID, actorID, `{"title":"Original activity"}`).Scan(&activityEventID); err != nil {
		t.Fatalf("create activity event: %v", err)
	}

	createSection := func(name string) string {
		t.Helper()
		var sectionID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.committee_sections(proker_id,name,description,sort_order)
			VALUES($1::uuid,$2,'Immutable committee history fixture',1)
			RETURNING id::text
		`, projectID, name).Scan(&sectionID); err != nil {
			t.Fatalf("create committee section %s: %v", name, err)
		}
		return sectionID
	}
	sectionID := createSection("Immutable committee source "+suffix)
	otherSectionID := createSection("Immutable committee replacement "+suffix)

	var committeeEventID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.committee_events(proker_id,section_id,actor_user_id,event_type,after_state)
		VALUES($1::uuid,$2::uuid,$3::uuid,'section_created',$4::jsonb)
		RETURNING id::text
	`, projectID, sectionID, actorID, `{"name":"Original committee section"}`).Scan(&committeeEventID); err != nil {
		t.Fatalf("create committee event: %v", err)
	}

	createMembership := func(name string) string {
		t.Helper()
		var memberID, membershipID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO organization.members(full_name,status)
			VALUES($1,'active')
			RETURNING id::text
		`, name+" "+suffix).Scan(&memberID); err != nil {
			t.Fatalf("create committee member %s: %v", name, err)
		}
		if err := db.QueryRowContext(ctx, `
			INSERT INTO organization.memberships(member_id,period_id,status,starts_on)
			VALUES($1::uuid,$2::uuid,'active',CURRENT_DATE)
			RETURNING id::text
		`, memberID, periodID).Scan(&membershipID); err != nil {
			t.Fatalf("create committee membership %s: %v", name, err)
		}
		return membershipID
	}
	membershipID := createMembership("Committee original member")
	otherMembershipID := createMembership("Committee replacement member")

	var committeeMemberID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.committee_members(
			proker_id,period_id,membership_id,section_id,role_label,is_person_in_charge,assigned_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Original committee role',TRUE,$5::uuid)
		RETURNING id::text
	`, projectID, periodID, membershipID, sectionID, actorID).Scan(&committeeMemberID); err != nil {
		t.Fatalf("create committee member assignment: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		UPDATE operations.activity_events
		SET after_state='{"title":"tampered activity"}'::jsonb
		WHERE id=$1::uuid
	`, activityEventID); err == nil {
		t.Fatal("activity event UPDATE unexpectedly succeeded")
	}
	if _, err := db.ExecContext(ctx, `
		DELETE FROM operations.activity_events WHERE id=$1::uuid
	`, activityEventID); err == nil {
		t.Fatal("activity event DELETE unexpectedly succeeded")
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE operations.committee_events
		SET after_state='{"name":"tampered committee"}'::jsonb
		WHERE id=$1::uuid
	`, committeeEventID); err == nil {
		t.Fatal("committee event UPDATE unexpectedly succeeded")
	}
	if _, err := db.ExecContext(ctx, `
		DELETE FROM operations.committee_events WHERE id=$1::uuid
	`, committeeEventID); err == nil {
		t.Fatal("committee event DELETE unexpectedly succeeded")
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE operations.committee_members
		SET membership_id=$2::uuid
		WHERE id=$1::uuid
	`, committeeMemberID, otherMembershipID); err == nil {
		t.Fatal("committee membership identity rewrite unexpectedly succeeded")
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE operations.committee_members
		SET section_id=$2::uuid
		WHERE id=$1::uuid
	`, committeeMemberID, otherSectionID); err == nil {
		t.Fatal("committee section rewrite unexpectedly succeeded")
	}
	if _, err := db.ExecContext(ctx, `
		DELETE FROM operations.committee_members WHERE id=$1::uuid
	`, committeeMemberID); err == nil {
		t.Fatal("committee assignment DELETE unexpectedly succeeded")
	}

	var activityEvents, committeeEvents int
	var activityTitle, committeeTitle string
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*),MIN(after_state->>'title')
		FROM operations.activity_events WHERE id=$1::uuid
	`, activityEventID).Scan(&activityEvents, &activityTitle); err != nil {
		t.Fatalf("verify activity event retention: %v", err)
	}
	if activityEvents != 1 || activityTitle != "Original activity" {
		t.Fatalf("activity event changed after denied mutation: count=%d title=%q", activityEvents, activityTitle)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*),MIN(after_state->>'name')
		FROM operations.committee_events WHERE id=$1::uuid
	`, committeeEventID).Scan(&committeeEvents, &committeeTitle); err != nil {
		t.Fatalf("verify committee event retention: %v", err)
	}
	if committeeEvents != 1 || committeeTitle != "Original committee section" {
		t.Fatalf("committee event changed after denied mutation: count=%d title=%q", committeeEvents, committeeTitle)
	}

	if _, err := db.ExecContext(ctx, `
		UPDATE operations.committee_members
		SET ends_at=clock_timestamp(),ended_by=$2::uuid
		WHERE id=$1::uuid
	`, committeeMemberID, actorID); err != nil {
		t.Fatalf("first committee assignment end transition failed: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE operations.committee_members
		SET ends_at=clock_timestamp()+INTERVAL '1 second',ended_by=$2::uuid
		WHERE id=$1::uuid
	`, committeeMemberID, actorID); err == nil {
		t.Fatal("committee assignment end transition repeated unexpectedly")
	}
	var persistedMembership, persistedSection, endedBy string
	var endsAtPresent bool
	if err := db.QueryRowContext(ctx, `
		SELECT membership_id::text,section_id::text,ended_by::text,ends_at IS NOT NULL
		FROM operations.committee_members WHERE id=$1::uuid
	`, committeeMemberID).Scan(&persistedMembership, &persistedSection, &endedBy, &endsAtPresent); err != nil {
		t.Fatalf("read retained committee assignment: %v", err)
	}
	if persistedMembership != membershipID || persistedSection != sectionID || endedBy != actorID || !endsAtPresent {
		t.Fatalf("committee assignment history changed: membership=%s section=%s ended_by=%s ended=%v", persistedMembership, persistedSection, endedBy, endsAtPresent)
	}
}
