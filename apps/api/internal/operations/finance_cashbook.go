package operations

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

// listCashbookTransactions returns an immutable, period-scoped ledger view.
// Balances are calculated independently for each account and currency so
// amounts from unlike accounts/currencies are never combined.
func (h *Handler) listCashbookTransactions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		WITH ledger AS (
			SELECT
				id::text AS id,
				transaction_number,
				transaction_type,
				direction,
				amount,
				currency_code,
				account_code,
				category_code,
				description,
				occurred_at::text AS occurred_at,
				created_by::text AS created_by,
				created_at::text AS created_at,
				source_fund_request_id::text AS source_fund_request_id,
				reverses_transaction_id::text AS reverses_transaction_id,
				SUM(CASE WHEN direction='in' THEN amount ELSE -amount END) OVER (
					PARTITION BY account_code,currency_code
					ORDER BY occurred_at,transaction_number
					ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW
				) AS running_balance
			FROM finance.cashbook_transactions
			WHERE period_id=$1::uuid
		)
		SELECT id,transaction_number,transaction_type,direction,amount,currency_code,
		       account_code,category_code,description,occurred_at,created_by,created_at,
		       source_fund_request_id,reverses_transaction_id,running_balance
		FROM ledger
		ORDER BY occurred_at DESC,transaction_number DESC
		LIMIT 300
	`, scope.PeriodID)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()

	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, transactionType, direction, currency, account, category, description string
		var occurredAt, createdBy, createdAt string
		var sourceRequestID, reversesID sql.NullString
		var transactionNumber, amount int64
		var runningBalance string
		if err := rows.Scan(
			&id, &transactionNumber, &transactionType, &direction, &amount, &currency,
			&account, &category, &description, &occurredAt, &createdBy, &createdAt,
			&sourceRequestID, &reversesID, &runningBalance,
		); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		item := map[string]any{
			"id": id, "transaction_number": transactionNumber, "transaction_type": transactionType,
			"direction": direction, "amount": amount, "currency_code": currency,
			"account_code": account, "category_code": category, "description": description,
			"occurred_at": occurredAt, "created_by": createdBy, "created_at": createdAt,
			"running_balance": runningBalance,
		}
		if sourceRequestID.Valid {
			item["source_fund_request_id"] = sourceRequestID.String
		}
		if reversesID.Valid {
			item["reverses_transaction_id"] = reversesID.String
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	writeOperationsJSON(w, http.StatusOK, map[string]any{
		"period_id": strings.TrimSpace(scope.PeriodID), "items": items, "limit": 300,
	})
}

// listCashbookTransactionEvents exposes the immutable event automatically
// created by the database for each ledger transaction.
func (h *Handler) listCashbookTransactionEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scope, ok := authz.ScopeFromContext(r.Context())
	transactionID := strings.TrimSpace(r.PathValue("transactionID"))
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) || !validOperationsUUID(transactionID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id::text,event_type,after_state,actor_user_id::text,created_at::text
		FROM finance.cashbook_events
		WHERE transaction_id=$1::uuid AND period_id=$2::uuid
		ORDER BY created_at ASC,id ASC
		LIMIT 100
	`, transactionID, scope.PeriodID)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()

	items := make([]map[string]any, 0, 1)
	for rows.Next() {
		var id, eventType, actorID, createdAt string
		var afterState []byte
		if err := rows.Scan(&id, &eventType, &afterState, &actorID, &createdAt); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		var snapshot any
		if err := json.Unmarshal(afterState, &snapshot); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		items = append(items, map[string]any{
			"id": id, "event_type": eventType, "after_state": snapshot,
			"actor_user_id": actorID, "created_at": createdAt,
		})
	}
	if rows.Err() != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if len(items) == 0 {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]any{
		"transaction_id": transactionID, "period_id": scope.PeriodID, "items": items, "limit": 100,
	})
}
