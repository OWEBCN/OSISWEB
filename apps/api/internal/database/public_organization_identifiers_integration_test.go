package database

import (
	"database/sql"
	"context"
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

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO organization.memberships(member_id, period_id, status, starts_on)
		VALUES ($1::uuid, $2::uuid, 'active', CURRENT_DATE)
	`, memberOneID, periodID); err != nil {
		t.Fatalf("create first membership: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT id::text FROM organization.memberships
		WHERE member_id=$1::uuid AND period_id=$2::uuid
	`, memberOneID, periodID).Scan(&membershipOneID); err != nil {
		t.Fatalf("read first membership: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.memberships(member_id, period_id, status, starts_on)
		VALUES ($1::uuid, $2::uuid, 'active', CURRENT_DATE)
		RETURNING id::text
	`, memberTwoID, periodID).Scan(&membershipTwoID); err != nil {
		t.Fatalf("create second membership: %v", err)
	}

	var firstNumber, secondNumber int64
	if err := tx.QueryRowContext(ctx, `
		SELECT period_person_number FROM organization.memberships WHERE id=$1::uuid
	`, membershipOneID).Scan(&firstNumber); err != nil {
		t.Fatalf("read first period person number: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT period_person_number FROM organization.memberships WHERE id=$1::uuid
	`, membershipTwoID).Scan(&secondNumber); err != nil {
		t.Fatalf("read second period person number: %v", err)
	}
	if firstNumber != 1 || secondNumber != 2 {
		t.Fatalf("expected global per-period numbers 1 and 2, got %d and %d", firstNumber, secondNumber)
	}

	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.positions(period_id, position_code, name, status)
		VALUES ($1::uuid, $2, 'Identifier Test Position', 'active')
		RETURNING id::text
	`, periodID, "pid_"+suffix).Scan(&positionID); err != nil {
		t.Fatalf("create position: %v", err)
	}

	var appointmentID, initialCode string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.member_appointments(
			membership_id, period_id, position_id, status, starts_on
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'active', CURRENT_DATE)
		RETURNING id::text, COALESCE(public_code, '')
	`, membershipOneID, periodID, positionID).Scan(&appointmentID, &initialCode); err != nil {
		t.Fatalf("create appointment before catalog mapping: %v", err)
	}
	if initialCode != "" {
		t.Fatalf("appointment code should remain unset before explicit mappings, got %q", initialCode)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE organization.positions SET public_role_code='KO' WHERE id=$1::uuid
	`, positionID); err != nil {
		t.Fatalf("configure explicit role code: %v", err)
	}
	// First-time period-code configuration invokes the AFTER UPDATE trigger,
	// which calls refresh_member_appointment_public_codes in the same
	// transaction. This also verifies the function's parent-row FOR UPDATE is
	// safely re-entrant while the period row is already being updated.
	if _, err := tx.ExecContext(ctx, `
		UPDATE organization.periods SET public_period_code='267' WHERE id=$1::uuid
	`, periodID); err != nil {
		t.Fatalf("configure explicit period code and refresh appointment codes: %v", err)
	}

	var firstCode string
	if err := tx.QueryRowContext(ctx, `
		SELECT public_code FROM organization.member_appointments WHERE id=$1::uuid
	`, appointmentID).Scan(&firstCode); err != nil {
		t.Fatalf("read backfilled appointment code: %v", err)
	}
	if firstCode != "OKO.267.01" {
		t.Fatalf("expected OKO.267.01, got %q", firstCode)
	}

	var secondAppointmentCode string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.member_appointments(
			membership_id, period_id, position_id, status, starts_on
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'active', CURRENT_DATE)
		RETURNING public_code
	`, membershipOneID, periodID, positionID).Scan(&secondAppointmentCode); err != nil {
		t.Fatalf("create reappointment: %v", err)
	}
	if secondAppointmentCode != firstCode {
		t.Fatalf("reappointment must reuse structural role ID: got %q want %q", secondAppointmentCode, firstCode)
	}

	var otherPersonCode string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.member_appointments(
			membership_id, period_id, position_id, status, starts_on
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'active', CURRENT_DATE)
		RETURNING public_code
	`, membershipTwoID, periodID, positionID).Scan(&otherPersonCode); err != nil {
		t.Fatalf("create second member appointment: %v", err)
	}
	if otherPersonCode != "OKO.267.02" {
		t.Fatalf("expected second member code OKO.267.02, got %q", otherPersonCode)
	}

	assertRejected := func(name, query string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, "SAVEPOINT public_identifier_test"); err != nil {
			t.Fatalf("%s: create savepoint: %v", name, err)
		}
		_, operationErr := tx.ExecContext(ctx, query, args...)
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT public_identifier_test"); err != nil {
			t.Fatalf("%s: rollback savepoint: %v", name, err)
		}
		if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT public_identifier_test"); err != nil {
			t.Fatalf("%s: release savepoint: %v", name, err)
		}
		if operationErr == nil {
			t.Fatalf("%s: expected database trigger/constraint to reject operation", name)
		}
	}

	assertRejected("member public ID immutable", `
		UPDATE organization.members SET public_id='OID.999999' WHERE id=$1::uuid
	`, memberOneID)
	assertRejected("period person number immutable", `
		UPDATE organization.memberships SET period_person_number=99 WHERE id=$1::uuid
	`, membershipOneID)
	assertRejected("membership person identity immutable", `
		UPDATE organization.memberships SET member_id=$2::uuid WHERE id=$1::uuid
	`, membershipOneID, memberTwoID)
	assertRejected("membership history cannot be deleted", `
		DELETE FROM organization.memberships WHERE id=$1::uuid
	`, membershipOneID)
	assertRejected("appointment public code immutable", `
		UPDATE organization.member_appointments SET public_code='OKO.267.99' WHERE id=$1::uuid
	`, appointmentID)
	assertRejected("period public code immutable", `
		UPDATE organization.periods SET public_period_code='268' WHERE id=$1::uuid
	`, periodID)
	assertRejected("position role code immutable", `
		UPDATE organization.positions SET public_role_code='WO' WHERE id=$1::uuid
	`, positionID)
	assertRejected("membership role identifier immutable", `
		UPDATE organization.membership_role_identifiers
		SET public_code='OKO.267.99'
		WHERE membership_id=$1::uuid AND period_id=$2::uuid AND role_code='KO'
	`, membershipOneID, periodID)
	assertRejected("period membership counter cannot reset", `
		UPDATE organization.period_membership_counters SET last_number=0 WHERE period_id=$1::uuid
	`, periodID)
	assertRejected("period membership counter cannot be deleted", `
		DELETE FROM organization.period_membership_counters WHERE period_id=$1::uuid
	`, periodID)

	if _, err := tx.ExecContext(ctx, `
		UPDATE organization.periods SET status='archived' WHERE id=$1::uuid
	`, periodID); err != nil {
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
	err = tx.QueryRowContext(ctx, \`
		SELECT id::text
		FROM organization.periods
		WHERE status='active'
		ORDER BY starts_on DESC, id
		LIMIT 1
	\`).Scan(&periodID)
	if err == sql.ErrNoRows {
		if err := tx.QueryRowContext(ctx, \`
			INSERT INTO organization.periods(period_code, name, starts_on, status)
			VALUES ($1, 'Active public identifier test', CURRENT_DATE, 'active')
			RETURNING id::text
		\`, fmt.Sprintf("active_identifier_%d", time.Now().UnixNano())).Scan(&periodID); err != nil {
			t.Fatalf("create active test period: %v", err)
		}
	} else if err != nil {
		t.Fatalf("find active test period: %v", err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var memberID, membershipID, positionID, appointmentID string
	if err := tx.QueryRowContext(ctx, \`
		INSERT INTO organization.members(member_number, full_name, status)
		VALUES ($1, 'Active Identifier Member', 'active')
		RETURNING id::text
	\`, "active_identifier_member_"+suffix).Scan(&memberID); err != nil {
		t.Fatalf("create active-period test member: %v", err)
	}
	var personNumber int64
	if err := tx.QueryRowContext(ctx, \`
		INSERT INTO organization.memberships(member_id, period_id, status, starts_on)
		VALUES ($1::uuid, $2::uuid, 'active', CURRENT_DATE)
		RETURNING id::text, period_person_number
	\`, memberID, periodID).Scan(&membershipID, &personNumber); err != nil {
		t.Fatalf("active period must allow membership and number allocation: %v", err)
	}
	if personNumber < 1 {
		t.Fatalf("active-period membership number must be positive, got %d", personNumber)
	}
	if err := tx.QueryRowContext(ctx, \`
		INSERT INTO organization.positions(period_id, position_code, name, status)
		VALUES ($1::uuid, $2, 'Active Identifier Position', 'active')
		RETURNING id::text
	\`, periodID, "active_identifier_position_"+suffix).Scan(&positionID); err != nil {
		t.Fatalf("create active-period test position: %v", err)
	}
	if err := tx.QueryRowContext(ctx, \`
		INSERT INTO organization.member_appointments(
			membership_id, period_id, position_id, status, starts_on
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'active', CURRENT_DATE)
		RETURNING id::text
	\`, membershipID, periodID, positionID).Scan(&appointmentID); err != nil {
		t.Fatalf("active period must allow appointment creation: %v", err)
	}
	if appointmentID == "" {
		t.Fatal("expected active-period appointment identity")
	}
}
