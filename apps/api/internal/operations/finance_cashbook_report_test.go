package operations

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"net/url"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestCashbookReportSnapshotIsStableDuringConcurrentLedgerAppend(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var ownerID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active') RETURNING id::text
	`, "cashbook_snapshot_"+suffix).Scan(&ownerID); err != nil {
		t.Fatalf("create user: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	createCashbookIncomeFixture(t, db, periodID, ownerID, "snapshot_first_"+suffix, "First row", 100, time.Now().UTC())

	tx, err := beginCashbookReportSnapshot(ctx, db)
	if err != nil {
		t.Fatalf("begin report snapshot: %v", err)
	}
	defer tx.Rollback()
	var firstCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.cashbook_transactions WHERE period_id=$1::uuid`, periodID).Scan(&firstCount); err != nil {
		t.Fatalf("read initial snapshot: %v", err)
	}
	if firstCount != 1 {
		t.Fatalf("initial snapshot count=%d, want 1", firstCount)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'income','in',200,'IDR','cash','donation','Concurrent append',CURRENT_TIMESTAMP,$2,$3::uuid)
	`, periodID, "snapshot_second_"+suffix, ownerID); err != nil {
		t.Fatalf("append concurrent ledger row: %v", err)
	}
	var snapshotCount, latestCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.cashbook_transactions WHERE period_id=$1::uuid`, periodID).Scan(&snapshotCount); err != nil {
		t.Fatalf("read stable report snapshot: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance.cashbook_transactions WHERE period_id=$1::uuid`, periodID).Scan(&latestCount); err != nil {
		t.Fatalf("read latest ledger count: %v", err)
	}
	if snapshotCount != 1 || latestCount != 2 {
		t.Fatalf("snapshot count=%d latest count=%d, want 1 and 2", snapshotCount, latestCount)
	}
}

func TestParseCashbookReportRange(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	valid := url.Values{}
	valid.Set("from", now.Format(time.RFC3339Nano))
	valid.Set("to", now.Add(time.Hour).Format(time.RFC3339Nano))
	req := httptest.NewRequest(http.MethodGet, "/?"+valid.Encode(), nil)
	from, to, err := parseCashbookReportRange(req)
	if err != nil || from == nil || to == nil || !from.Equal(now) || !to.Equal(now.Add(time.Hour)) {
		t.Fatalf("valid range=(%v,%v,%v), want exact UTC boundaries", from, to, err)
	}
	for _, raw := range []string{
		"?from=not-a-date",
		"?to=not-a-date",
		"?from=" + now.Format(time.RFC3339) + "&to=" + now.Format(time.RFC3339),
		"?from=" + now.Add(time.Hour).Format(time.RFC3339) + "&to=" + now.Format(time.RFC3339),
		"?from=" + now.Format(time.RFC3339) + "&from=" + now.Add(time.Hour).Format(time.RFC3339),
	} {
		req := httptest.NewRequest(http.MethodGet, "/"+raw, nil)
		if _, _, err := parseCashbookReportRange(req); err == nil {
			t.Errorf("parseCashbookReportRange(%q) unexpectedly succeeded", raw)
		}
	}
}

func TestCashbookReportAggregatesByCurrencyDirectionAndPeriod(t *testing.T) {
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
			t.Fatalf("create user: %v", err)
		}
		return id
	}
	ownerID := createUser("cashbook_report_owner")
	otherID := createUser("cashbook_report_other")
	periodID := createPeriodLockFixture(t, db, "draft")
	otherPeriodID := createPeriodLockFixture(t, db, "draft")
	now := time.Now().UTC().Truncate(time.Second)
	createCashbookIncomeFixture(t, db, periodID, ownerID, "report_idr_a_"+suffix, "IDR income A", 100, now.Add(-2*time.Hour))
	createCashbookIncomeFixture(t, db, periodID, ownerID, "report_idr_b_"+suffix, "IDR income B", 200, now.Add(-time.Hour))
	if _, err := db.ExecContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'income','in',300,'USD','cash','donation','USD income',$2,$3,$4::uuid)
	`, periodID, now.Add(-30*time.Minute), "report_usd_"+suffix, ownerID); err != nil {
		t.Fatalf("create USD income: %v", err)
	}
	createCashbookIncomeFixture(t, db, otherPeriodID, otherID, "report_other_"+suffix, "Other period income", 999, now)
	// PostgreSQL SUM(bigint) must remain exact when a per-currency report
	// aggregate exceeds the signed BIGINT range.
	for index, occurredAt := range []time.Time{now.Add(-40 * time.Minute), now.Add(-35 * time.Minute)} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO finance.cashbook_transactions(
				period_id,transaction_type,direction,amount,currency_code,account_code,
				category_code,description,occurred_at,idempotency_key,created_by
			) VALUES($1::uuid,'income','in',9223372036854775807,'XTS','vault','precision',
				'Large exact aggregate',$2,$3,$4::uuid)
		`, periodID, occurredAt, fmt.Sprintf("report_bigint_%d_%s", index, suffix), ownerID); err != nil {
			t.Fatalf("create large exact aggregate row %d: %v", index, err)
		}
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'adjustment','out',50,'IDR','bank','expense','IDR expense',$2,$3,$4::uuid)
	`, periodID, now.Add(-15*time.Minute), "report_expense_"+suffix, ownerID); err != nil {
		t.Fatalf("create report expense: %v", err)
	}

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name) VALUES($1,'Cashbook report integration role') RETURNING id::text
	`, "cb_report_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM access.permissions WHERE permission_code='finance.cashbook.read'`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve read permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)`, roleID, permissionID); err != nil {
		t.Fatalf("grant test permission: %v", err)
	}
	for _, assignment := range []struct{ userID, periodID string }{{ownerID, periodID}, {otherID, otherPeriodID}} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
			VALUES($1::uuid,$2::uuid,'period',$3::uuid)
		`, assignment.userID, roleID, assignment.periodID); err != nil {
			t.Fatalf("assign test role: %v", err)
		}
	}
	handler, err := NewHandler(db, cashbookReadIntegrationSession{userID: ownerID}, authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil { t.Fatal(err) }
	mux := http.NewServeMux()
	handler.Register(mux)
	call := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-cashbook-read-integration-session"})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	path := "/api/v1/operations/periods/" + periodID + "/cashbook/report"
	otherHandler, err := NewHandler(db, cashbookReadIntegrationSession{userID: otherID}, authz.NewService(db), func(next http.Handler) http.Handler { return next })
	if err != nil { t.Fatal(err) }
	otherMux := http.NewServeMux()
	otherHandler.Register(otherMux)
	otherRequest := httptest.NewRequest(http.MethodGet, path, nil)
	otherRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-cashbook-read-integration-session"})
	otherResponse := httptest.NewRecorder()
	otherMux.ServeHTTP(otherResponse, otherRequest)
	if otherResponse.Code != http.StatusForbidden { t.Fatalf("cross-period report status=%d body=%s, want 403", otherResponse.Code, otherResponse.Body.String()) }
	response := call(path)
	if response.Code != http.StatusOK { t.Fatalf("report status=%d body=%s", response.Code, response.Body.String()) }
	if got := response.Header().Get("Cache-Control"); got != "no-store" { t.Fatalf("Cache-Control=%q, want no-store", got) }
	exported := call(path + "/export.xlsx")
	if exported.Code != http.StatusOK {
		t.Fatalf("XLSX export status=%d body=%s", exported.Code, exported.Body.String())
	}
	if got := exported.Header().Get("Cache-Control"); got != "no-store" { t.Fatalf("XLSX Cache-Control=%q, want no-store", got) }
	if got := exported.Header().Get("Content-Type"); got != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" { t.Fatalf("XLSX Content-Type=%q", got) }
	archive, err := zip.NewReader(bytes.NewReader(exported.Body.Bytes()), int64(exported.Body.Len()))
	if err != nil { t.Fatalf("open XLSX archive: %v", err) }
	if len(archive.File) != 8 { t.Fatalf("XLSX archive entries=%d, want 8", len(archive.File)) }
	readSheet := func(name string) string {
		t.Helper()
		for _, file := range archive.File {
			if file.Name == name {
				rc, err := file.Open(); if err != nil { t.Fatal(err) }
				data, err := io.ReadAll(rc); _ = rc.Close(); if err != nil { t.Fatal(err) }
				return string(data)
			}
		}
		t.Fatalf("XLSX missing %s", name)
		return ""
	}
	if sheet := readSheet("xl/worksheets/sheet1.xml"); !strings.Contains(sheet, "18446744073709551614") || !strings.Contains(sheet, "IDR") {
		t.Fatalf("XLSX summary sheet lost exact report values: %s", sheet)
	}
	if sheet := readSheet("xl/worksheets/sheet2.xml"); !strings.Contains(sheet, "vault") || !strings.Contains(sheet, "precision") {
		t.Fatalf("XLSX breakdown sheet missing account/category rows: %s", sheet)
	}
	if sheet := readSheet("xl/worksheets/sheet3.xml"); !strings.Contains(sheet, "2026-") {
		t.Fatalf("XLSX monthly sheet missing UTC month: %s", sheet)
	}
	if sheet := readSheet("xl/worksheets/sheet4.xml"); !strings.Contains(sheet, "cash") || !strings.Contains(sheet, "IDR") {
		t.Fatalf("XLSX account balance sheet missing account/currency rows: %s", sheet)
	}
	otherExportRequest := httptest.NewRequest(http.MethodGet, path+"/export.xlsx", nil)
	otherExportRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "finance-cashbook-read-integration-session"})
	otherExportResponse := httptest.NewRecorder()
	otherMux.ServeHTTP(otherExportResponse, otherExportRequest)
	if otherExportResponse.Code != http.StatusForbidden { t.Fatalf("cross-period XLSX export status=%d body=%s, want 403", otherExportResponse.Code, otherExportResponse.Body.String()) }
	var payload struct {
		PeriodID string `json:"period_id"`
		Totals []struct { Currency string `json:"currency_code"`; Direction string `json:"direction"`; Count int64 `json:"transaction_count"`; Amount string `json:"amount"` } `json:"totals"`
		Breakdown []struct { Account string `json:"account_code"`; Category string `json:"category_code"`; Currency string `json:"currency_code"`; Direction string `json:"direction"`; Amount string `json:"amount"` } `json:"by_account_category"`
		Balances []struct { Account string `json:"account_code"`; Currency string `json:"currency_code"`; Balance string `json:"balance"`; Count int64 `json:"transaction_count"` } `json:"balance_by_account_currency"`
		Monthly []struct { Month string `json:"month"`; Currency string `json:"currency_code"`; Amount string `json:"amount"` } `json:"by_month"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil { t.Fatalf("decode report: %v", err) }
	if payload.PeriodID != periodID || len(payload.Totals) != 4 || len(payload.Breakdown) != 4 || len(payload.Monthly) != 4 {
		t.Fatalf("unexpected report dimensions: period=%s totals=%+v breakdown=%+v monthly=%+v", payload.PeriodID, payload.Totals, payload.Breakdown, payload.Monthly)
	}
	got := map[string]string{}
	for _, row := range payload.Totals { got[row.Currency+":"+row.Direction] = row.Amount }
	if got["IDR:in"] != "300" || got["IDR:out"] != "50" || got["USD:in"] != "300" || got["XTS:in"] != "18446744073709551614" {
		t.Fatalf("currency/direction totals=%v, want IDR in=300, IDR out=50, USD in=300, XTS in=18446744073709551614", got)
	}
	if len(payload.Balances) != 4 {
		t.Fatalf("account/currency balances=%+v, want four isolated account balances", payload.Balances)
	}
	accountBalances := map[string]struct{ balance string; count int64 }{}
	for _, row := range payload.Balances { accountBalances[row.Currency+":"+row.Account] = struct{ balance string; count int64 }{row.Balance,row.Count} }
	if accountBalances["IDR:cash"].balance != "300" || accountBalances["IDR:cash"].count != 2 || accountBalances["IDR:bank"].balance != "-50" || accountBalances["IDR:bank"].count != 1 || accountBalances["USD:cash"].balance != "300" || accountBalances["USD:cash"].count != 1 || accountBalances["XTS:vault"].balance != "18446744073709551614" || accountBalances["XTS:vault"].count != 2 {
		t.Fatalf("account/currency balances=%v, want independent signed balances and counts", accountBalances)
	}
	// The exact aggregate dimensions and amounts above prove that no
	// other-period transaction contributes to this report. Do not search the
	// serialized response for "999": a random UUID may contain those digits.
	from := now.Add(-90*time.Minute).Format(time.RFC3339)
	filtered := call(path+"?from="+url.QueryEscape(from))
	if filtered.Code != http.StatusOK { t.Fatalf("filtered report status=%d body=%s", filtered.Code, filtered.Body.String()) }
	var filteredPayload struct { Totals []struct { Currency string `json:"currency_code"`; Direction string `json:"direction"`; Amount string `json:"amount"` } `json:"totals"` }
	if err := json.Unmarshal(filtered.Body.Bytes(), &filteredPayload); err != nil { t.Fatal(err) }
	filteredTotals := map[string]string{}
	for _, row := range filteredPayload.Totals { filteredTotals[row.Currency+":"+row.Direction] = row.Amount }
	if filteredTotals["IDR:in"] != "200" || filteredTotals["IDR:out"] != "50" || filteredTotals["USD:in"] != "300" || filteredTotals["XTS:in"] != "18446744073709551614" {
		t.Fatalf("filtered totals=%v, want older IDR income excluded", filteredTotals)
	}
	invalid := call(path+"?from=invalid")
	if invalid.Code != http.StatusBadRequest { t.Fatalf("invalid date range status=%d, want 400", invalid.Code) }
}


func TestParseCashbookReportRangeNormalizesOffsetsAndSupportsOpenBounds(t *testing.T) {
	instant := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		query string
		wantFrom *time.Time
		wantTo *time.Time
	}{
		{name: "offset lower bound", query: "?from=2026-12-26T19:00:00%2B07:00", wantFrom: &instant},
		{name: "offset upper bound", query: "?to=2026-12-26T07:00:00-05:00", wantTo: func() *time.Time { v := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC); return &v }()},
		{name: "both bounds with different offsets", query: "?from=2026-12-26T19:00:00%2B07:00&to=2026-12-26T08:00:00-05:00", wantFrom: &instant, wantTo: func() *time.Time { v := time.Date(2026, 12, 26, 13, 0, 0, 0, time.UTC); return &v }()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/"+tc.query, nil)
			from, to, err := parseCashbookReportRange(req)
			if err != nil { t.Fatalf("parse range: %v", err) }
			if (from == nil) != (tc.wantFrom == nil) || (from != nil && !from.Equal(*tc.wantFrom)) {
				t.Fatalf("from=%v, want %v", from, tc.wantFrom)
			}
			if (to == nil) != (tc.wantTo == nil) || (to != nil && !to.Equal(*tc.wantTo)) {
				t.Fatalf("to=%v, want %v", to, tc.wantTo)
			}
		})
	}
}

func TestParseCashbookReportRangeRejectsRepeatedUpperBound(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	req := httptest.NewRequest(http.MethodGet, "/?to="+url.QueryEscape(now.Format(time.RFC3339))+"&to="+url.QueryEscape(now.Add(time.Hour).Format(time.RFC3339)), nil)
	if _, _, err := parseCashbookReportRange(req); err == nil {
		t.Fatal("repeated upper bound unexpectedly accepted")
	}
}
