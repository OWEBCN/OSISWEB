package operations

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

func parseCashbookReportRange(r *http.Request) (*time.Time, *time.Time, error) {
	query := r.URL.Query()
	if len(query["from"]) > 1 || len(query["to"]) > 1 {
		return nil, nil, errInvalidCashbookReportRange
	}
	var from, to *time.Time
	if raw := strings.TrimSpace(query.Get("from")); raw != "" {
		value, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return nil, nil, errInvalidCashbookReportRange
		}
		value = value.UTC()
		from = &value
	}
	if raw := strings.TrimSpace(query.Get("to")); raw != "" {
		value, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return nil, nil, errInvalidCashbookReportRange
		}
		value = value.UTC()
		to = &value
	}
	if from != nil && to != nil && !from.Before(*to) {
		return nil, nil, errInvalidCashbookReportRange
	}
	return from, to, nil
}

var errInvalidCashbookReportRange = errors.New("invalid cashbook report range")

// beginCashbookReportSnapshot keeps all report dimensions on one PostgreSQL
// snapshot so concurrent append-only ledger writes cannot make totals,
// breakdowns, and monthly rows disagree.
func beginCashbookReportSnapshot(ctx context.Context, db *sql.DB) (*sql.Tx, error) {
	return db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
}

func (h *Handler) getCashbookReport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	from, to, err := parseCashbookReportRange(r)
	if err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}

	tx, err := beginCashbookReportSnapshot(r.Context(), h.db)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()

	args := []any{scope.PeriodID, from, to}
	totalsRows, err := tx.QueryContext(r.Context(), `
		SELECT currency_code,direction,COUNT(*)::bigint,SUM(amount)::text
		FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid
		  AND ($2::timestamptz IS NULL OR occurred_at >= $2)
		  AND ($3::timestamptz IS NULL OR occurred_at < $3)
		GROUP BY currency_code,direction
		ORDER BY currency_code,direction
	`, args...)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	totals := make([]map[string]any, 0)
	for totalsRows.Next() {
		var currency, direction string
		var count int64
		var amount string
		if err := totalsRows.Scan(&currency, &direction, &count, &amount); err != nil {
			totalsRows.Close()
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		totals = append(totals, map[string]any{"currency_code": currency, "direction": direction, "transaction_count": count, "amount": amount})
	}
	if err := totalsRows.Err(); err != nil {
		totalsRows.Close()
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	totalsRows.Close()

	breakdownRows, err := tx.QueryContext(r.Context(), `
		SELECT currency_code,direction,account_code,category_code,COUNT(*)::bigint,SUM(amount)::text
		FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid
		  AND ($2::timestamptz IS NULL OR occurred_at >= $2)
		  AND ($3::timestamptz IS NULL OR occurred_at < $3)
		GROUP BY currency_code,direction,account_code,category_code
		ORDER BY currency_code,direction,account_code,category_code
	`, args...)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	breakdown := make([]map[string]any, 0)
	for breakdownRows.Next() {
		var currency, direction, account, category string
		var count int64
		var amount string
		if err := breakdownRows.Scan(&currency, &direction, &account, &category, &count, &amount); err != nil {
			breakdownRows.Close()
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		breakdown = append(breakdown, map[string]any{"currency_code": currency, "direction": direction, "account_code": account, "category_code": category, "transaction_count": count, "amount": amount})
	}
	if err := breakdownRows.Err(); err != nil {
		breakdownRows.Close()
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	breakdownRows.Close()

	balanceRows, err := tx.QueryContext(r.Context(), `
		SELECT currency_code,account_code,
		       SUM(CASE WHEN direction='in' THEN amount ELSE -amount END)::text,
		       COUNT(*)::bigint
		FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid
		  AND ($2::timestamptz IS NULL OR occurred_at >= $2)
		  AND ($3::timestamptz IS NULL OR occurred_at < $3)
		GROUP BY currency_code,account_code
		ORDER BY currency_code,account_code
	`, args...)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	balances := make([]map[string]any, 0)
	for balanceRows.Next() {
		var currency, account, balance string
		var count int64
		if err := balanceRows.Scan(&currency, &account, &balance, &count); err != nil {
			balanceRows.Close()
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		balances = append(balances, map[string]any{"currency_code": currency, "account_code": account, "balance": balance, "transaction_count": count})
	}
	if err := balanceRows.Err(); err != nil {
		balanceRows.Close()
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	balanceRows.Close()

	monthlyRows, err := tx.QueryContext(r.Context(), `
		SELECT to_char(date_trunc('month',occurred_at AT TIME ZONE 'UTC'),'YYYY-MM') AS month,
		       currency_code,direction,COUNT(*)::bigint,SUM(amount)::text
		FROM finance.cashbook_transactions
		WHERE period_id=$1::uuid
		  AND ($2::timestamptz IS NULL OR occurred_at >= $2)
		  AND ($3::timestamptz IS NULL OR occurred_at < $3)
		GROUP BY date_trunc('month',occurred_at AT TIME ZONE 'UTC'),currency_code,direction
		ORDER BY month,currency_code,direction
	`, args...)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	monthly := make([]map[string]any, 0)
	for monthlyRows.Next() {
		var month, currency, direction string
		var count int64
		var amount string
		if err := monthlyRows.Scan(&month, &currency, &direction, &count, &amount); err != nil {
			monthlyRows.Close()
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		monthly = append(monthly, map[string]any{"month": month, "currency_code": currency, "direction": direction, "transaction_count": count, "amount": amount})
	}
	if err := monthlyRows.Err(); err != nil {
		monthlyRows.Close()
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	monthlyRows.Close()

	if err := tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	var fromText, toText any
	if from != nil { fromText = from.Format(time.RFC3339Nano) }
	if to != nil { toText = to.Format(time.RFC3339Nano) }
	writeOperationsJSON(w, http.StatusOK, map[string]any{
		"period_id": scope.PeriodID,
		"from": fromText,
		"to": toText,
		"totals": totals,
		"by_account_category": breakdown,
		"balance_by_account_currency": balances,
		"by_month": monthly,
	})
}

