package database

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestMemberChangeRequestSchemaAndImmutableHistory(t *testing.T) {
	db := openAuditIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin test transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var userID, periodID, memberID, membershipID, requestID, eventID string

	if err := tx.QueryRowContext(ctx, `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, 'integration-test-only-placeholder', 'active')
		RETURNING id::text
	`, "member_change_"+suffix).Scan(&userID); err != nil {
		t.Fatalf("create request actor: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.periods (period_code, name, starts_on, status)
		VALUES ($1, 'Member change request test', CURRENT_DATE, 'draft')
		RETURNING id::text
	`, "mcr_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create test period: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.members (member_number, full_name, status)
		VALUES ($1, 'Integration Test Member', 'active')
		RETURNING id::text
	`, "mcr_member_"+suffix).Scan(&memberID); err != nil {
		t.Fatalf("create test member: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.memberships (member_id, period_id, status, starts_on)
		VALUES ($1::uuid, $2::uuid, 'active', CURRENT_DATE)
		RETURNING id::text
	`, memberID, periodID).Scan(&membershipID); err != nil {
		t.Fatalf("create test membership: %v", err)
	}

	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.member_change_requests
			(membership_id, period_id, submitted_by, requested_changes, reason, status, submitted_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, '{"full_name":"Updated Test Member"}'::jsonb,
			'Correcting the registered member name', 'submitted', CURRENT_TIMESTAMP)
		RETURNING id::text
	`, membershipID, periodID, userID).Scan(&requestID); err != nil {
		t.Fatalf("insert valid member change request: %v", err)
	}

	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.member_change_request_events
			(request_id, actor_user_id, event_type, from_status, to_status, reason)
		VALUES ($1::uuid, $2::uuid, 'submitted', 'draft', 'submitted',
			'Submitted for review with supporting context')
		RETURNING id::text
	`, requestID, userID).Scan(&eventID); err != nil {
		t.Fatalf("insert request transition event: %v", err)
	}

	assertRejected := func(t *testing.T, query string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, "SAVEPOINT member_change_constraint_test"); err != nil {
			t.Fatalf("create savepoint: %v", err)
		}
		_, operationErr := tx.ExecContext(ctx, query, args...)
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT member_change_constraint_test"); err != nil {
			t.Fatalf("rollback to savepoint after constraint check: %v", err)
		}
		if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT member_change_constraint_test"); err != nil {
			t.Fatalf("release savepoint: %v", err)
		}
		if operationErr == nil {
			t.Fatal("expected database constraint/trigger to reject the operation")
		}
	}

	t.Run("history_rejects_update", func(t *testing.T) {
		assertRejected(t,
			"UPDATE organization.member_change_request_events SET reason = 'rewritten event' WHERE id = $1::uuid",
			eventID,
		)
	})
	t.Run("history_rejects_delete", func(t *testing.T) {
		assertRejected(t,
			"DELETE FROM organization.member_change_request_events WHERE id = $1::uuid",
			eventID,
		)
	})
	t.Run("request_rejects_short_reason", func(t *testing.T) {
		assertRejected(t, `
			INSERT INTO organization.member_change_requests
				(membership_id, period_id, submitted_by, requested_changes, reason)
			VALUES ($1::uuid, $2::uuid, $3::uuid, '{"full_name":"Another Name"}'::jsonb, 'too short')
		`, membershipID, periodID, userID)
	})
	t.Run("request_rejects_empty_change_set", func(t *testing.T) {
		assertRejected(t, `
			INSERT INTO organization.member_change_requests
				(membership_id, period_id, submitted_by, requested_changes, reason)
			VALUES ($1::uuid, $2::uuid, $3::uuid, '{}'::jsonb, 'A valid reason for this request')
		`, membershipID, periodID, userID)
	})
}
