package database

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestFinanceBudgetAndFundRequestEventHistoryRejectMutationAndTruncation(t *testing.T) {
	db := openAuditIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin finance event immutability fixture: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var id string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active')
			RETURNING id::text
		`, prefix+"_"+suffix).Scan(&id); err != nil {
			t.Fatalf("create %s actor: %v", prefix, err)
		}
		return id
	}
	submitterID := createUser("finance_event_submitter")
	reviewerID := createUser("finance_event_reviewer")
	approverID := createUser("finance_event_approver")
	var periodID, planID, revisionID, lineID, fundRequestID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.periods(period_code,name,starts_on,status)
		VALUES($1,'Finance event immutability integration test',CURRENT_DATE,'draft')
		RETURNING id::text
	`, "fei_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create finance event period: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,created_by)
		VALUES($1::uuid,'organization',$2,'Event immutability budget',$3::uuid)
		RETURNING id::text
	`, periodID, "finance_event_"+suffix, submitterID).Scan(&planID); err != nil {
		t.Fatalf("create budget plan: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by)
		VALUES($1::uuid,$2::uuid,1,'IDR',$3::uuid)
		RETURNING id::text
	`, planID, periodID, submitterID).Scan(&revisionID); err != nil {
		t.Fatalf("create budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.budget_lines(
			budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount
		) VALUES($1::uuid,$2::uuid,$3::uuid,'venue','facility','Finance event fixture line',5000)
		RETURNING id::text
	`, revisionID, planID, periodID).Scan(&lineID); err != nil {
		t.Fatalf("create budget line: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, submitterID); err != nil {
		t.Fatalf("submit budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, reviewerID); err != nil {
		t.Fatalf("review budget revision: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, revisionID, approverID); err != nil {
		t.Fatalf("approve budget revision: %v", err)
	}

	var budgetEventID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.budget_events(
			budget_plan_id,budget_revision_id,period_id,actor_user_id,event_type,after_state,reason
		) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'created',$5::jsonb,'Original budget event')
		RETURNING id::text
	`, planID, revisionID, periodID, submitterID, `{"status":"approved","title":"Event immutability budget"}`).Scan(&budgetEventID); err != nil {
		t.Fatalf("create budget event: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_requests(
			period_id,budget_plan_id,budget_revision_id,budget_line_id,
			purpose,category_code,requested_amount,created_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'Finance event history fixture','facility',1000,$5::uuid)
		RETURNING id::text
	`, periodID, planID, revisionID, lineID, submitterID).Scan(&fundRequestID); err != nil {
		t.Fatalf("create fund request: %v", err)
	}
	var fundRequestEventID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO finance.fund_request_events(
			fund_request_id,period_id,actor_user_id,event_type,after_state,reason
		) VALUES($1::uuid,$2::uuid,$3::uuid,'created',$4::jsonb,'Original fund request event')
		RETURNING id::text
	`, fundRequestID, periodID, submitterID, `{"status":"draft","purpose":"Finance event history fixture"}`).Scan(&fundRequestEventID); err != nil {
		t.Fatalf("create fund request event: %v", err)
	}

	assertRejected := func(t *testing.T, query string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, "SAVEPOINT finance_event_immutability"); err != nil {
			t.Fatalf("create event immutability savepoint: %v", err)
		}
		_, operationErr := tx.ExecContext(ctx, query, args...)
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT finance_event_immutability"); err != nil {
			t.Fatalf("rollback rejected event operation: %v", err)
		}
		if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT finance_event_immutability"); err != nil {
			t.Fatalf("release event immutability savepoint: %v", err)
		}
		if operationErr == nil {
			t.Fatalf("event history mutation unexpectedly succeeded: %s", query)
		}
	}

	for _, tc := range []struct {
		name  string
		query string
		args  []any
	}{
		{name: "budget_event_update", query: "UPDATE finance.budget_events SET reason='rewritten budget history' WHERE id=$1::uuid", args: []any{budgetEventID}},
		{name: "budget_event_delete", query: "DELETE FROM finance.budget_events WHERE id=$1::uuid", args: []any{budgetEventID}},
		{name: "budget_event_truncate", query: "TRUNCATE finance.budget_events"},
		{name: "fund_request_event_update", query: "UPDATE finance.fund_request_events SET reason='rewritten request history' WHERE id=$1::uuid", args: []any{fundRequestEventID}},
		{name: "fund_request_event_delete", query: "DELETE FROM finance.fund_request_events WHERE id=$1::uuid", args: []any{fundRequestEventID}},
		{name: "fund_request_event_truncate", query: "TRUNCATE finance.fund_request_events"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertRejected(t, tc.query, tc.args...)
		})
	}

	var budgetCount, requestCount int
	var budgetReason, requestReason string
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*),MAX(reason) FROM finance.budget_events WHERE id=$1::uuid", budgetEventID).Scan(&budgetCount, &budgetReason); err != nil {
		t.Fatalf("verify immutable budget event: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*),MAX(reason) FROM finance.fund_request_events WHERE id=$1::uuid", fundRequestEventID).Scan(&requestCount, &requestReason); err != nil {
		t.Fatalf("verify immutable fund request event: %v", err)
	}
	if budgetCount != 1 || budgetReason != "Original budget event" ||
		requestCount != 1 || requestReason != "Original fund request event" {
		t.Fatalf("event rows after rejected mutations: budget=%d/%q fund_request=%d/%q", budgetCount, budgetReason, requestCount, requestReason)
	}
}
