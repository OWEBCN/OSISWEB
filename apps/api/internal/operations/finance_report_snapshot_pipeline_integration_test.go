package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestFinanceReportSnapshotSeparatesFundRequestsByStatusAndCurrency(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	createUser := func(prefix string) string {
		t.Helper()
		var id string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
		`, prefix+"_"+suffix).Scan(&id); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return id
	}
	creator := createUser("finance_snapshot_creator")
	submitter := createUser("finance_snapshot_submitter")
	periodID := createPeriodLockFixture(t, db, "draft")

	_, idrRevision, idrLine := createBudgetReadFixture(t, db, periodID, creator, suffix, "pipeline-idr")
	_, usdRevision, usdLine := createBudgetReadFixture(t, db, periodID, creator, suffix, "pipeline-usd")
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.budget_revisions
		SET currency_code='USD'
		WHERE id=$1::uuid
	`, usdRevision); err != nil {
		t.Fatalf("set USD budget currency: %v", err)
	}
	for _, revision := range []string{idrRevision, usdRevision} {
		if _, err := db.ExecContext(ctx, `
			UPDATE finance.budget_revisions
			SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid
		`, revision, creator); err != nil {
			t.Fatalf("submit budget revision %s: %v", revision, err)
		}
		if _, err := db.ExecContext(ctx, `
			UPDATE finance.budget_revisions
			SET reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid
		`, revision, creator); err != nil {
			t.Fatalf("review budget revision %s: %v", revision, err)
		}
		if _, err := db.ExecContext(ctx, `
			UPDATE finance.budget_revisions
			SET status='approved',decided_by=$2::uuid,decided_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid
		`, revision, creator); err != nil {
			t.Fatalf("approve budget revision %s: %v", revision, err)
		}
	}

	insertRequest := func(revisionID, lineID, purpose string, amount int64) string {
		t.Helper()
		var id string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO finance.fund_requests(
				period_id,budget_plan_id,budget_revision_id,budget_line_id,
				purpose,category_code,requested_amount,created_by
			)
			SELECT $1::uuid,budget_plan_id,$2::uuid,$3::uuid,$4,'facility',$5,$6::uuid
			FROM finance.budget_revisions WHERE id=$2::uuid
			RETURNING id::text
		`, periodID, revisionID, lineID, purpose, amount, creator).Scan(&id); err != nil {
			t.Fatalf("create %s Fund Request: %v", purpose, err)
		}
		return id
	}
	_ = insertRequest(idrRevision, idrLine, "IDR draft request", 75000)
	submittedID := insertRequest(idrRevision, idrLine, "IDR submitted request", 15000)
	_ = insertRequest(usdRevision, usdLine, "USD draft request", 30000)
	if _, err := db.ExecContext(ctx, `
		UPDATE finance.fund_requests
		SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, submittedID, submitter); err != nil {
		t.Fatalf("submit second IDR request: %v", err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin report snapshot transaction: %v", err)
	}
	defer tx.Rollback()
	raw, err := financeReportSnapshot(ctx, tx, periodID)
	if err != nil {
		t.Fatalf("build Finance report snapshot: %v", err)
	}
	var snapshot struct {
		Pipeline struct {
			Basis string `json:"basis"`
			Items []struct {
				Currency string `json:"currency_code"`
				Status   string `json:"status"`
				Count    int64  `json:"request_count"`
				Amount   string `json:"requested_amount"`
			} `json:"items"`
		} `json:"fund_request_pipeline"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatalf("decode Finance report snapshot: %v", err)
	}
	if snapshot.Pipeline.Basis != "all_fund_requests_grouped_by_status_and_budget_currency" {
		t.Fatalf("pipeline basis=%q", snapshot.Pipeline.Basis)
	}
	if len(snapshot.Pipeline.Items) != 3 {
		t.Fatalf("pipeline groups=%+v, want IDR draft, IDR submitted, USD draft", snapshot.Pipeline.Items)
	}
	want := []struct {
		currency, status, amount string
		count                    int64
	}{
		{"IDR", "draft", "75000", 1},
		{"IDR", "submitted", "15000", 1},
		{"USD", "draft", "30000", 1},
	}
	for i, expected := range want {
		got := snapshot.Pipeline.Items[i]
		if got.Currency != expected.currency || got.Status != expected.status ||
			got.Amount != expected.amount || got.Count != expected.count {
			t.Fatalf("pipeline group %d=%+v, want %+v", i, got, expected)
		}
	}
}
