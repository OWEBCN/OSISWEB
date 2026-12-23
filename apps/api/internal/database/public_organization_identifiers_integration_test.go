package database

import (
	"context"
	"fmt"
	"regexp"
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
	`, periodID, "public_id_position_"+suffix).Scan(&positionID); err != nil {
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
		UPDATE organization.periods SET public_period_code='267' WHERE id=$1::uuid
	`, periodID); err != nil {
		t.Fatalf("configure explicit period code: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE organization.positions SET public_role_code='KO' WHERE id=$1::uuid
	`, positionID); err != nil {
		t.Fatalf("configure explicit role code: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		SELECT organization.refresh_member_appointment_public_codes($1::uuid)
	`, periodID); err != nil {
		t.Fatalf("explicitly backfill appointment codes: %v", err)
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
	assertRejected("appointment public code immutable", `
		UPDATE organization.member_appointments SET public_code='OKO.267.99' WHERE id=$1::uuid
	`, appointmentID)
	assertRejected("period public code immutable", `
		UPDATE organization.periods SET public_period_code='268' WHERE id=$1::uuid
	`, periodID)
	assertRejected("position role code immutable", `
		UPDATE organization.positions SET public_role_code='WO' WHERE id=$1::uuid
	`, positionID)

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
