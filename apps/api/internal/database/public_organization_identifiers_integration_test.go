package database

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"sync"
	"testing"
	"time"
)

func TestPublicOrganizationIdentifiers(t *testing.T) {
	db := openAuditIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin identifier test transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var periodID, memberOneID, memberTwoID, membershipOneID, membershipTwoID, positionID string

	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.periods(period_code, name, starts_on, status)
		VALUES ($1, 'Public identifier test', CURRENT_DATE, 'draft')
		RETURNING id::text
	`, "public_id_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create period: %v", err)
	}

	readMember := func(memberNumber, name string) (string, string) {
		t.Helper()
		var id, publicID string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO organization.members(member_number, full_name, status)
			VALUES ($1, $2, 'active')
			RETURNING id::text, public_id
		`, memberNumber, name).Scan(&id, &publicID); err != nil {
			t.Fatalf("create member: %v", err)
		}
		if matched, _ := regexp.MatchString("^OID\\.[0-9]{6,}$", publicID); !matched {
			t.Fatalf("unexpected permanent member ID %q", publicID)
		}
		return id, publicID
	}
	memberOneID, _ = readMember("public_id_member_1_"+suffix, "Public ID Member One")
	memberTwoID, _ = readMember("public_id_member_2_"+suffix, "Public ID Member Two")

	if err := archivePeriodFixtureTx(ctx, tx, periodID); err != nil {
		t.Fatalf("archive test period: %v", err)
	}
	assertRejected("archived period membership rejected", `
		INSERT INTO organization.memberships(member_id, period_id, status)
		VALUES ($1::uuid, $2::uuid, 'active')
	`, memberOneID, periodID)
	assertRejected("archived period appointment rejected", `
		INSERT INTO organization.member_appointments(membership_id, period_id, position_id, status)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'active')
	`, membershipOneID, periodID, positionID)
}


func TestPeriodPersonNumberAllocationSerializesConcurrentMemberships(t *testing.T) {
	db := openAuditIntegrationDB(t)
	db.SetMaxOpenConns(4)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var periodID, firstMemberID, secondMemberID, thirdMemberID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.periods(period_code, name, starts_on, status)
		VALUES ($1, 'Concurrent period identifier test', CURRENT_DATE, 'draft')
		RETURNING id::text
	`, "concurrent_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create concurrent test period: %v", err)
	}

	createMember := func(number string) string {
		t.Helper()
		var memberID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO organization.members(member_number, full_name, status)
			VALUES ($1, 'Concurrent Identifier Member', 'active')
			RETURNING id::text
		`, number+"_"+suffix).Scan(&memberID); err != nil {
			t.Fatalf("create concurrent test member: %v", err)
		}
		return memberID
	}
	firstMemberID = createMember("concurrent_a")
	secondMemberID = createMember("concurrent_b")
	thirdMemberID = createMember("concurrent_c")

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, memberID := range []string{firstMemberID, secondMemberID} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			_, err := db.ExecContext(ctx, `
				INSERT INTO organization.memberships(member_id, period_id, status, starts_on)
				VALUES ($1::uuid, $2::uuid, 'active', CURRENT_DATE)
			`, id, periodID)
			errs <- err
		}(memberID)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent membership allocation: %v", err)
		}
	}

	rows, err := db.QueryContext(ctx, `
		SELECT period_person_number
		FROM organization.memberships
		WHERE period_id=$1::uuid
		ORDER BY period_person_number
	`, periodID)
	if err != nil {
		t.Fatalf("read concurrently allocated numbers: %v", err)
	}
	var numbers []int64
	for rows.Next() {
		var number int64
		if err := rows.Scan(&number); err != nil {
			_ = rows.Close()
			t.Fatalf("scan allocated number: %v", err)
		}
		numbers = append(numbers, number)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		t.Fatalf("iterate allocated numbers: %v", err)
	}
	if err := rows.Close(); err != nil {
		t.Fatalf("close allocated number rows: %v", err)
	}
	if len(numbers) != 2 || numbers[0] != 1 || numbers[1] != 2 {
		t.Fatalf("concurrent allocations must be unique and ordered [1 2], got %v", numbers)
	}

	if _, err := db.ExecContext(ctx, `
		DELETE FROM organization.memberships
		WHERE member_id=$1::uuid AND period_id=$2::uuid
	`, firstMemberID, periodID); err == nil {
		t.Fatal("membership history must not be deletable")
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO organization.memberships(member_id, period_id, status, starts_on)
		VALUES ($1::uuid, $2::uuid, 'active', CURRENT_DATE)
	`, thirdMemberID, periodID); err != nil {
		t.Fatalf("create membership after deletion: %v", err)
	}
	var nextNumber int64
	if err := db.QueryRowContext(ctx, `
		SELECT period_person_number FROM organization.memberships
		WHERE member_id=$1::uuid AND period_id=$2::uuid
	`, thirdMemberID, periodID).Scan(&nextNumber); err != nil {
		t.Fatalf("read membership number after deletion: %v", err)
	}
	if nextNumber != 3 {
		t.Fatalf("deleted membership number must not be reused; got next number %d, want 3", nextNumber)
	}
}


func TestPublicIdentifiersAllowActivePeriodWrites(t *testing.T) {
	db := openAuditIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin active-period identifier test: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Reuse the persisted active period when one exists. The integration
	// database has a single-active-period invariant, so never create a second
	// active period merely to make this test fixture unique.
	var periodID string
	err = tx.QueryRowContext(ctx, `
		SELECT id::text
		FROM organization.periods
		WHERE status='active'
		ORDER BY starts_on DESC, id
		LIMIT 1
	`).Scan(&periodID)
	if err == sql.ErrNoRows {
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO organization.periods(period_code, name, starts_on, status)
			VALUES ($1, 'Active public identifier test', CURRENT_DATE, 'active')
			RETURNING id::text
		`, fmt.Sprintf("act_%d", time.Now().UnixNano())).Scan(&periodID); err != nil {
			t.Fatalf("create active test period: %v", err)
		}
	} else if err != nil {
		t.Fatalf("find active test period: %v", err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var memberID, membershipID, positionID, appointmentID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.members(member_number, full_name, status)
		VALUES ($1, 'Active Identifier Member', 'active')
		RETURNING id::text
	`, "active_identifier_member_"+suffix).Scan(&memberID); err != nil {
		t.Fatalf("create active-period test member: %v", err)
	}
	var personNumber int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.memberships(member_id, period_id, status, starts_on)
		VALUES ($1::uuid, $2::uuid, 'active', CURRENT_DATE)
		RETURNING id::text, period_person_number
	`, memberID, periodID).Scan(&membershipID, &personNumber); err != nil {
		t.Fatalf("active period must allow membership and number allocation: %v", err)
	}
	if personNumber < 1 {
		t.Fatalf("active-period membership number must be positive, got %d", personNumber)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.positions(period_id, position_code, name, status)
		VALUES ($1::uuid, $2, 'Active Identifier Position', 'active')
		RETURNING id::text
	`, periodID, "actp_"+suffix).Scan(&positionID); err != nil {
		t.Fatalf("create active-period test position: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.member_appointments(
			membership_id, period_id, position_id, status, starts_on
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'active', CURRENT_DATE)
		RETURNING id::text
	`, membershipID, periodID, positionID).Scan(&appointmentID); err != nil {
		t.Fatalf("active period must allow appointment creation: %v", err)
	}
	if appointmentID == "" {
		t.Fatal("expected active-period appointment identity")
	}
}
