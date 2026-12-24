package operations

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestSecretariatCorrespondenceEventHistoryRejectsUpdateAndDelete(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "correspondence_event_immutable_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create correspondence event actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	var correspondenceID, eventID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.correspondence_records(
			period_id,direction,reference_number,subject,counterparty_name,notes,created_by
		) VALUES($1::uuid,'incoming',$2,'Immutable correspondence fixture','External sender','Original record',$3::uuid)
		RETURNING id::text
	`, periodID, "CE-"+suffix, actorID).Scan(&correspondenceID); err != nil {
		t.Fatalf("create correspondence record: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.correspondence_events(
			correspondence_id,actor_user_id,event_type,after_state,reason
		) VALUES($1::uuid,$2::uuid,'created',$3::jsonb,'Original audit history')
		RETURNING id::text
	`, correspondenceID, actorID, `{"subject":"Immutable correspondence fixture","status":"registered"}`).Scan(&eventID); err != nil {
		t.Fatalf("create immutable correspondence event: %v", err)
	}

	assertRejected := func(query string, args ...any) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatalf("begin event mutation attempt: %v", err)
		}
		_, operationErr := tx.ExecContext(ctx, query, args...)
		_ = tx.Rollback()
		if operationErr == nil {
			t.Fatalf("immutable correspondence event mutation unexpectedly succeeded: %s", query)
		}
	}
	assertRejected(`
		UPDATE operations.correspondence_events SET reason='rewritten history'
		WHERE id=$1::uuid
	`, eventID)
	assertRejected("DELETE FROM operations.correspondence_events WHERE id=$1::uuid", eventID)

	var eventCount int
	var reason string
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*),MAX(reason) FROM operations.correspondence_events WHERE id=$1::uuid
	`, eventID).Scan(&eventCount, &reason); err != nil {
		t.Fatalf("read immutable correspondence event after rejected mutations: %v", err)
	}
	if eventCount != 1 || reason != "Original audit history" {
		t.Fatalf("correspondence event after rejected mutations count=%d reason=%q", eventCount, reason)
	}
}
