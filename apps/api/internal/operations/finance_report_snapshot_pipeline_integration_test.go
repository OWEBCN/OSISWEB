package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/evidencescan"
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
	idrDraftID := insertRequest(idrRevision, idrLine, "IDR draft request", 75000)
	submittedID := insertRequest(idrRevision, idrLine, "IDR submitted request", 15000)
	usdDraftID := insertRequest(usdRevision, usdLine, "USD draft request", 30000)
	// Count one latest scan state per evidence item; a metadata item without
	// a version is reported as missing, not silently treated as clean.
	insertEvidence := func(requestID, label string, withPendingVersion bool) string {
		t.Helper()
		var evidenceID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by)
			VALUES($1::uuid,$2::uuid,$3,$4::uuid) RETURNING id::text
		`, requestID, periodID, label, creator).Scan(&evidenceID); err != nil {
			t.Fatalf("create evidence item %s: %v", label, err)
		}
		if !withPendingVersion { return "" }
		var firstVersionID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO finance.fund_request_evidence_versions(
				evidence_id,fund_request_id,period_id,version_number,storage_object_id,
				original_file_name,media_type,byte_size,checksum_sha256,uploaded_by
			) VALUES($1::uuid,$2::uuid,$3::uuid,1,gen_random_uuid(),$4,'application/pdf',1234,repeat('a',64),$5::uuid)
			RETURNING id::text
		`, evidenceID, requestID, periodID, label+".pdf", creator).Scan(&firstVersionID); err != nil {
			t.Fatalf("create pending evidence version %s: %v", label, err)
		}
		// A second historical version must not make this one evidence item count twice.
		if _, err := db.ExecContext(ctx, `
			INSERT INTO finance.fund_request_evidence_versions(
				evidence_id,fund_request_id,period_id,version_number,storage_object_id,
				original_file_name,media_type,byte_size,checksum_sha256,uploaded_by
			) VALUES($1::uuid,$2::uuid,$3::uuid,2,gen_random_uuid(),$4,'application/pdf',1234,repeat('b',64),$5::uuid)
		`, evidenceID, requestID, periodID, label+"-v2.pdf", creator); err != nil {
			t.Fatalf("create second pending evidence version %s: %v", label, err)
		}
		return firstVersionID
	}
	// Evidence metadata is only appendable while the Fund Request is editable;
	// create it before transitioning the request to submitted.
	idrHistoricalVersionID := insertEvidence(idrDraftID, "IDR pending receipt", true)
	insertEvidence(submittedID, "IDR missing receipt version", false)
	usdHistoricalVersionID := insertEvidence(usdDraftID, "USD pending receipt", true)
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
	// The first version is clean, but its newer replacement is still pending.
	// The snapshot must report only the latest version state for this item.
	for _, versionID := range []string{idrHistoricalVersionID, usdHistoricalVersionID} {
		if err := evidencescan.RecordTerminalResult(ctx, tx, versionID, evidencescan.VerdictClean); err != nil {
			t.Fatalf("mark historical evidence version clean: %v", err)
		}
	}
	raw, err := financeReportSnapshot(ctx, tx, periodID)
	if err != nil {
		t.Fatalf("build Finance report snapshot: %v", err)
	}
	var snapshot struct {
		EvidencePipeline struct {
			Basis string `json:"basis"`
			Items []struct {
				Currency string `json:"currency_code"`
				Status string `json:"scan_status"`
				Count int64 `json:"evidence_item_count"`
			} `json:"items"`
		} `json:"evidence_pipeline"`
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
	if strings.Contains(string(raw), "IDR pending receipt") || strings.Contains(string(raw), "USD pending receipt") || strings.Contains(string(raw), "storage_object_id") || strings.Contains(string(raw), "checksum_sha256") {
		t.Fatalf("Finance snapshot leaked evidence file metadata: %s", raw)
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

	if snapshot.EvidencePipeline.Basis != "latest_version_per_evidence_item;missing_means_no_version_uploaded;items_without_evidence_metadata_are_not_counted" {
		t.Fatalf("evidence pipeline basis=%q", snapshot.EvidencePipeline.Basis)
	}
	wantEvidence := []struct{ currency, status string; count int64 }{
		{"IDR", "missing", 1}, {"IDR", "pending", 1}, {"USD", "pending", 1},
	}
	if len(snapshot.EvidencePipeline.Items) != len(wantEvidence) {
		t.Fatalf("evidence pipeline groups=%+v, want %+v", snapshot.EvidencePipeline.Items, wantEvidence)
	}
	for i, expected := range wantEvidence {
		got := snapshot.EvidencePipeline.Items[i]
		if got.Currency != expected.currency || got.Status != expected.status || got.Count != expected.count {
			t.Fatalf("evidence pipeline group %d=%+v, want %+v", i, got, expected)
		}
	}
}


func TestFinanceReportSnapshotKeepsCashbookBalancesSeparateByAccountAndCurrency(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "finance_account_balance_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create Finance snapshot actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	now := time.Now().UTC()
	createCashbookIncomeFixture(t, db, periodID, actorID, "snapshot_cash_idr_"+suffix, "Cash IDR", 1000, now)
	if _, err := db.ExecContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'income','in',400,'IDR','bank','donation','Bank IDR',$2,$3,$4::uuid)
	`, periodID, now.Add(time.Second), "snapshot_bank_idr_"+suffix, actorID); err != nil {
		t.Fatalf("create bank IDR income: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'income','in',700,'USD','cash','donation','Cash USD',$2,$3,$4::uuid)
	`, periodID, now.Add(2*time.Second), "snapshot_cash_usd_"+suffix, actorID); err != nil {
		t.Fatalf("create cash USD income: %v", err)
	}

	var expenseID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'adjustment','out',250,'IDR','bank','expense','Bank expense',$2,$3,$4::uuid)
		RETURNING id::text
	`, periodID, now.Add(3*time.Second), "snapshot_bank_expense_"+suffix, actorID).Scan(&expenseID); err != nil {
		t.Fatalf("create bank expense: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,reverses_transaction_id,created_by
		) VALUES($1::uuid,'reversal','in',250,'IDR','bank','expense','Bank expense reversal',$2,$3,$4::uuid,$5::uuid)
	`, periodID, now.Add(4*time.Second), "snapshot_bank_expense_reversal_"+suffix, expenseID, actorID); err != nil {
		t.Fatalf("create bank expense reversal: %v", err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin Finance snapshot transaction: %v", err)
	}
	defer tx.Rollback()
	raw, err := financeReportSnapshot(ctx, tx, periodID)
	if err != nil {
		t.Fatalf("build Finance report snapshot: %v", err)
	}
	var snapshot struct {
		Cashbook struct {
			AccountBalances []struct {
				Currency string `json:"currency_code"`
				Account string `json:"account_code"`
				Balance string `json:"balance"`
				Count int64 `json:"transaction_count"`
			} `json:"balance_by_account_currency"`
		} `json:"cashbook"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatalf("decode Finance report snapshot: %v", err)
	}
	want := []struct{ currency, account, balance string; count int64 }{
		{"IDR", "bank", "400", 3},
		{"IDR", "cash", "1000", 1},
		{"USD", "cash", "700", 1},
	}
	if len(snapshot.Cashbook.AccountBalances) != len(want) {
		t.Fatalf("account/currency balances=%+v, want %+v", snapshot.Cashbook.AccountBalances, want)
	}
	for i, expected := range want {
		got := snapshot.Cashbook.AccountBalances[i]
		if got.Currency != expected.currency || got.Account != expected.account ||
			got.Balance != expected.balance || got.Count != expected.count {
			t.Fatalf("account/currency balance %d=%+v, want %+v", i, got, expected)
		}
	}
}
