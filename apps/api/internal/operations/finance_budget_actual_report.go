package operations

import (
	"net/http"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

// getBudgetActualReport compares the latest approved budget revision with
// append-only Cashbook outflows by exact currency and category code.
// Category-code matching is an explicit reporting convention, not a claim
// that an individual ledger row is allocated to a particular budget line.
func (h *Handler) getBudgetActualReport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		WITH latest_approved AS (
			SELECT DISTINCT ON (br.budget_plan_id)
			       br.id, br.budget_plan_id, br.period_id, br.currency_code, br.revision_number
			FROM finance.budget_revisions br
			WHERE br.period_id=$1::uuid AND br.status='approved'
			ORDER BY br.budget_plan_id, br.revision_number DESC
		),
		budget AS (
			SELECT la.currency_code, bl.category_code,
			       SUM(bl.planned_amount)::text AS planned_amount,
			       COUNT(*)::bigint AS budget_line_count
			FROM latest_approved la
			INNER JOIN finance.budget_lines bl
			  ON bl.budget_revision_id=la.id
			 AND bl.budget_plan_id=la.budget_plan_id
			 AND bl.period_id=la.period_id
			GROUP BY la.currency_code, bl.category_code
		),
		actual AS (
			SELECT cb.currency_code, cb.category_code,
			       SUM(CASE
			         WHEN cb.direction='out' AND cb.transaction_type<>'reversal' THEN cb.amount
			         WHEN cb.transaction_type='reversal' AND original.direction='out' THEN -cb.amount
			         ELSE 0
			       END)::text AS actual_amount,
			       COUNT(*) FILTER (WHERE
			         (cb.direction='out' AND cb.transaction_type<>'reversal')
			         OR (cb.transaction_type='reversal' AND original.direction='out')
			       )::bigint AS transaction_count
			FROM finance.cashbook_transactions cb
			LEFT JOIN finance.cashbook_transactions original
			  ON original.id=cb.reverses_transaction_id AND original.period_id=cb.period_id
			WHERE cb.period_id=$1::uuid
			GROUP BY cb.currency_code, cb.category_code
			HAVING COUNT(*) FILTER (WHERE
			  (cb.direction='out' AND cb.transaction_type<>'reversal')
			  OR (cb.transaction_type='reversal' AND original.direction='out')
			)>0
		)
		SELECT COALESCE(b.currency_code,a.currency_code),
		       COALESCE(b.category_code,a.category_code),
		       COALESCE(b.planned_amount,'0'),
		       COALESCE(a.actual_amount,'0'),
		       (COALESCE(b.planned_amount,'0')::numeric-COALESCE(a.actual_amount,'0')::numeric)::text,
		       COALESCE(b.budget_line_count,0),
		       COALESCE(a.transaction_count,0),
		       (b.category_code IS NOT NULL),
		       (a.category_code IS NOT NULL)
		FROM budget b
		FULL OUTER JOIN actual a
		  ON a.currency_code=b.currency_code AND a.category_code=b.category_code
		ORDER BY 1,2
	`, scope.PeriodID)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()

	type item struct {
		CurrencyCode string `json:"currency_code"`
		CategoryCode string `json:"category_code"`
		PlannedAmount string `json:"planned_amount"`
		ActualAmount string `json:"actual_amount"`
		VarianceAmount string `json:"variance_amount"`
		BudgetLineCount int64 `json:"budget_line_count"`
		TransactionCount int64 `json:"transaction_count"`
		HasBudget bool `json:"has_budget"`
		HasActual bool `json:"has_actual"`
	}
	items := make([]item, 0)
	for rows.Next() {
		var x item
		if err := rows.Scan(&x.CurrencyCode,&x.CategoryCode,&x.PlannedAmount,&x.ActualAmount,&x.VarianceAmount,&x.BudgetLineCount,&x.TransactionCount,&x.HasBudget,&x.HasActual); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		items = append(items,x)
	}
	if err := rows.Err(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w,http.StatusOK,map[string]any{
		"period_id":scope.PeriodID,
		"matching":"exact_currency_and_category_code",
		"budget_basis":"latest_approved_revision_per_plan",
		"actual_basis":"all_cashbook_outflows_in_period",
		"items":items,
	})
}
