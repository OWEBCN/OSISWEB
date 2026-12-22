package database

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestFinanceBudgetRevisionGuardsAndHistory(t *testing.T) {
	db := openAuditIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin finance integration transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var id string
		if err := tx.QueryRowContext(ctx, "INSERT INTO identity.users (username,password_hash,status) VALUES ($1,'integration-test-only-placeholder','active') RETURNING id::text", prefix+"_"+suffix).Scan(&id); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return id
	}
	treasurerID := createUser("finance_treasurer")
	chairID := createUser("finance_chair")
	pembinaID := createUser("finance_pembina")

	var periodID, planID, revisionID, lineID, eventID string
	if err := tx.QueryRowContext(ctx, "INSERT INTO organization.periods (period_code,name,starts_on,status) VALUES ($1,'Finance budget integration test',CURRENT_DATE,'draft') RETURNING id::text", "finance_"+suffix).Scan(&periodID); err != nil {
		t.Fatalf("create finance test period: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_plans (period_id,scope_type,plan_key,title,created_by) VALUES ($1::uuid,'organization','annual','Organization budget',$2::uuid) RETURNING id::text", periodID, treasurerID).Scan(&planID); err != nil {
		t.Fatalf("create budget plan: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_revisions (budget_plan_id,period_id,revision_number,currency_code,created_by) VALUES ($1::uuid,$2::uuid,1,'IDR',$3::uuid) RETURNING id::text", planID, periodID, treasurerID).Scan(&revisionID); err != nil {
		t.Fatalf("create budget revision: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_lines (budget_revision_id,budget_plan_id,period_id,line_key,category_code,description,planned_amount) VALUES ($1::uuid,$2::uuid,$3::uuid,'venue','facility','Venue rental',1500000) RETURNING id::text", revisionID, planID, periodID).Scan(&lineID); err != nil {
		t.Fatalf("create budget line: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "INSERT INTO finance.budget_events (budget_plan_id,budget_revision_id,period_id,actor_user_id,event_type,after_state) VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,'created','{\"status\":\"draft\"}'::jsonb) RETURNING id::text", planID, revisionID, periodID, treasurerID).Scan(&eventID); err != nil {
		t.Fatalf("create budget event: %v", err)
	}

	if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_lines SET planned_amount=1750000 WHERE id=$1::uuid", lineID); err != nil {
		t.Fatalf("draft budget line update was rejected: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, treasurerID); err != nil {
		t.Fatalf("submit budget revision: %v", err)
	}

	assertRejected := func(t *testing.T, query string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, "SAVEPOINT finance_budget_guard_test"); err != nil {
			t.Fatalf("create savepoint: %v", err)
		}
		_, operationErr := tx.ExecContext(ctx, query, args...)
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT finance_budget_guard_test"); err != nil {
			t.Fatalf("rollback savepoint: %v", err)
		}
		if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT finance_budget_guard_test"); err != nil {
			t.Fatalf("release savepoint: %v", err)
		}
		if operationErr == nil {
			t.Fatal("expected database trigger/constraint to reject the operation")
		}
	}

	t.Run("submitted_lines_are_immutable", func(t *testing.T) {
		assertRejected(t, "UPDATE finance.budget_lines SET planned_amount=2000000 WHERE id=$1::uuid", lineID)
		assertRejected(t, "DELETE FROM finance.budget_lines WHERE id=$1::uuid", lineID)
	})
	t.Run("revision_request_allows_correction_and_resubmission", func(t *testing.T) {
		if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET status='revision_required',reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, chairID); err != nil {
			t.Fatalf("request changes with chair review metadata: %v", err)
		}
		if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_lines SET planned_amount=1900000 WHERE id=$1::uuid", lineID); err != nil {
			t.Fatalf("edit line after revision request: %v", err)
		}
		if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP,reviewed_by=NULL,reviewed_at=NULL WHERE id=$1::uuid", revisionID, treasurerID); err != nil {
			t.Fatalf("resubmit corrected budget revision: %v", err)
		}
	})
	t.Run("chair_review_is_a_separate_step", func(t *testing.T) {
		if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='submitted'", revisionID, chairID); err != nil {
			t.Fatalf("record chair review while retaining submitted status: %v", err)
		}
		assertRejected(t, "UPDATE finance.budget_revisions SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, pembinaID)
	})
	t.Run("final_approval_follows_review", func(t *testing.T) {
		if _, err := tx.ExecContext(ctx, "UPDATE finance.budget_revisions SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", revisionID, pembinaID); err != nil {
			t.Fatalf("approve reviewed budget revision: %v", err)
		}
		assertRejected(t, "UPDATE finance.budget_revisions SET currency_code='USD' WHERE id=$1::uuid", revisionID)
		assertRejected(t, "UPDATE finance.budget_revisions SET status='submitted' WHERE id=$1::uuid", revisionID)
	})
	t.Run("budget_history_is_append_only", func(t *testing.T) {
		assertRejected(t, "UPDATE finance.budget_events SET reason='rewritten' WHERE id=$1::uuid", eventID)
		assertRejected(t, "DELETE FROM finance.budget_events WHERE id=$1::uuid", eventID)
		assertRejected(t, "DELETE FROM finance.budget_plans WHERE id=$1::uuid", planID)
	})
}
