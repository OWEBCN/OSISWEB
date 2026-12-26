package operations

import (
	"database/sql"
	"errors"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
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
	limit, offset, valid := cashbookListPagination(r)
	if !valid {
		writeOperationsError(w, http.StatusBadRequest)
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
		ORDER BY occurred_at DESC,transaction_number DESC,id DESC
		LIMIT $2 OFFSET $3
	`, scope.PeriodID, limit+1, offset)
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
			"direction": direction, "amount": strconv.FormatInt(amount, 10), "currency_code": currency,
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
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}

	writeOperationsJSON(w, http.StatusOK, map[string]any{
		"period_id": strings.TrimSpace(scope.PeriodID), "items": items,
		"limit": limit, "offset": offset, "has_more": hasMore,
	})
}

func cashbookListPagination(r *http.Request) (limit, offset int, ok bool) {
	limit, offset = 100, 0
	query := r.URL.Query()
	if len(query["limit"]) > 1 || len(query["offset"]) > 1 {
		return 0, 0, false
	}
	if raw := query.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			return 0, 0, false
		}
		limit = parsed
	}
	if raw := query.Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 || parsed > 10000 {
			return 0, 0, false
		}
		offset = parsed
	}
	return limit, offset, true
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


// cashbookIncomeInput records manually received income. Account and category
// codes are explicit caller inputs; this does not invent a chart of accounts,
// dues policy, or payment-provider reconciliation.
type cashbookIncomeInput struct {
	Amount int64JSON `json:"amount"`
	CurrencyCode string `json:"currency_code"`
	AccountCode string `json:"account_code"`
	CategoryCode string `json:"category_code"`
	Description string `json:"description"`
	OccurredAt string `json:"occurred_at"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (h *Handler) postCashbookIncome(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var input cashbookIncomeInput
	if !decodeBudgetJSON(w, r, &input) { return }
	input.CurrencyCode = strings.ToUpper(strings.TrimSpace(input.CurrencyCode))
	input.AccountCode = strings.TrimSpace(input.AccountCode)
	input.CategoryCode = strings.TrimSpace(input.CategoryCode)
	input.Description = strings.TrimSpace(input.Description)
	input.IdempotencyKey = strings.TrimSpace(input.IdempotencyKey)
	occurredAt, parseErr := time.Parse(time.RFC3339Nano, strings.TrimSpace(input.OccurredAt))
	if int64(input.Amount) <= 0 || len(input.CurrencyCode) != 3 || !isUpperAlpha(input.CurrencyCode) ||
		input.AccountCode == "" || len(input.AccountCode) > 48 ||
		input.CategoryCode == "" || len(input.CategoryCode) > 48 ||
		input.Description == "" || len(input.Description) > 2000 ||
		input.IdempotencyKey == "" || len(input.IdempotencyKey) > 120 || parseErr != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	actor, ok := budgetActor(r, "finance.cashbook.income_posted")
	if !ok {
		writeOperationsError(w, http.StatusUnauthorized)
		return
	}
	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	if err := lockWritablePeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var transactionID string
	var transactionNumber int64
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'income','in',$2,$3,$4,$5,$6,$7,$8,$9::uuid)
		ON CONFLICT (period_id,idempotency_key) DO NOTHING
		RETURNING id::text,transaction_number
	`, scope.PeriodID, int64(input.Amount), input.CurrencyCode, input.AccountCode,
		input.CategoryCode, input.Description, occurredAt, input.IdempotencyKey,
		actor.ActorUserID).Scan(&transactionID, &transactionNumber)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	actor.EntityType = "cashbook_transaction"
	actor.EntityID = transactionID
	if err := auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusCreated, map[string]any{
		"id": transactionID, "transaction_number": transactionNumber,
		"transaction_type": "income", "direction": "in",
	})
}

func isUpperAlpha(value string) bool {
	for _, r := range value {
		if r < 'A' || r > 'Z' { return false }
	}
	return true
}


// cashbookReversalInput captures an auditable reason and posting time for an
// exact offset of one original cashbook transaction.
type cashbookReversalInput struct {
	Reason string `json:"reason"`
	OccurredAt string `json:"occurred_at"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (h *Handler) postCashbookReversal(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scope, ok := authz.ScopeFromContext(r.Context())
	transactionID := strings.TrimSpace(r.PathValue("transactionID"))
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) || !validOperationsUUID(transactionID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var input cashbookReversalInput
	if !decodeBudgetJSON(w, r, &input) { return }
	input.Reason = strings.TrimSpace(input.Reason)
	input.IdempotencyKey = strings.TrimSpace(input.IdempotencyKey)
	occurredAt, parseErr := time.Parse(time.RFC3339Nano, strings.TrimSpace(input.OccurredAt))
	if input.Reason == "" || len(input.Reason) > 1900 ||
		input.IdempotencyKey == "" || len(input.IdempotencyKey) > 120 || parseErr != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	actor, ok := budgetActor(r, "finance.cashbook.reversed")
	if !ok {
		writeOperationsError(w, http.StatusUnauthorized)
		return
	}
	actor.ReasonCode = "manual_reversal"
	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	if err := lockWritablePeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}

	var originalType, originalDirection, currency, account, category string
	var amount int64
	err = tx.QueryRowContext(r.Context(), `
		SELECT transaction_type,direction,amount,currency_code,account_code,category_code
		FROM finance.cashbook_transactions
		WHERE id=$1::uuid AND period_id=$2::uuid
		FOR UPDATE
	`, transactionID, scope.PeriodID).Scan(
		&originalType, &originalDirection, &amount, &currency, &account, &category,
	)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if originalType != "income" {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	var alreadyReversed bool
	if err := tx.QueryRowContext(r.Context(), `
		SELECT EXISTS(
			SELECT 1 FROM finance.cashbook_transactions
			WHERE reverses_transaction_id=$1::uuid AND period_id=$2::uuid
		)
	`, transactionID, scope.PeriodID).Scan(&alreadyReversed); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if alreadyReversed {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	direction := "in"
	if originalDirection == "in" { direction = "out" }
	description := "Reversal of " + transactionID + ": " + input.Reason
	var reversalID string
	var transactionNumber int64
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,
			reverses_transaction_id,created_by
		) VALUES($1::uuid,'reversal',$2,$3,$4,$5,$6,$7,$8,$9,$10::uuid,$11::uuid)
		ON CONFLICT DO NOTHING
		RETURNING id::text,transaction_number
	`, scope.PeriodID, direction, amount, currency, account, category,
		description, occurredAt, input.IdempotencyKey, transactionID,
		actor.ActorUserID).Scan(&reversalID, &transactionNumber)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	actor.EntityType = "cashbook_transaction"
	actor.EntityID = reversalID
	if err := auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusCreated, map[string]any{
		"id": reversalID, "transaction_number": transactionNumber,
		"transaction_type": "reversal", "direction": direction,
		"reverses_transaction_id": transactionID,
	})
}


// cashbookAdjustmentInput records a one-sided cashbook adjustment. The account
// and category remain explicit caller inputs; this endpoint does not create a
// chart of accounts or infer accounting policy.
type cashbookAdjustmentInput struct {
	Amount int64JSON `json:"amount"`
	Direction string `json:"direction"`
	CurrencyCode string `json:"currency_code"`
	AccountCode string `json:"account_code"`
	CategoryCode string `json:"category_code"`
	Description string `json:"description"`
	Reason string `json:"reason"`
	OccurredAt string `json:"occurred_at"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (h *Handler) postCashbookAdjustment(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var input cashbookAdjustmentInput
	if !decodeBudgetJSON(w, r, &input) {
		return
	}
	input.Direction = strings.TrimSpace(input.Direction)
	input.CurrencyCode = strings.ToUpper(strings.TrimSpace(input.CurrencyCode))
	input.AccountCode = strings.TrimSpace(input.AccountCode)
	input.CategoryCode = strings.TrimSpace(input.CategoryCode)
	input.Description = strings.TrimSpace(input.Description)
	input.Reason = strings.TrimSpace(input.Reason)
	input.IdempotencyKey = strings.TrimSpace(input.IdempotencyKey)
	occurredAt, parseErr := time.Parse(time.RFC3339Nano, strings.TrimSpace(input.OccurredAt))
	if int64(input.Amount) <= 0 || (input.Direction != "in" && input.Direction != "out") ||
		len(input.CurrencyCode) != 3 || !isUpperAlpha(input.CurrencyCode) ||
		input.AccountCode == "" || len(input.AccountCode) > 48 ||
		input.CategoryCode == "" || len(input.CategoryCode) > 48 ||
		input.Description == "" || len(input.Description) > 1400 ||
		input.Reason == "" || len(input.Reason) > 500 ||
		len(input.IdempotencyKey) == 0 || len(input.IdempotencyKey) > 120 ||
		parseErr != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	description := input.Description + " | Alasan penyesuaian: " + input.Reason
	if len(description) > 2000 {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	actor, ok := budgetActor(r, "finance.cashbook.adjusted")
	if !ok {
		writeOperationsError(w, http.StatusUnauthorized)
		return
	}
	actor.ReasonCode = "manual_adjustment"
	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	if err := lockWritablePeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var transactionID string
	var transactionNumber int64
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'adjustment',$2,$3,$4,$5,$6,$7,$8,$9,$10::uuid)
		ON CONFLICT (period_id,idempotency_key) DO NOTHING
		RETURNING id::text,transaction_number
	`, scope.PeriodID, input.Direction, int64(input.Amount), input.CurrencyCode,
		input.AccountCode, input.CategoryCode, description, occurredAt,
		input.IdempotencyKey, actor.ActorUserID).Scan(&transactionID, &transactionNumber)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	actor.EntityType = "cashbook_transaction"
	actor.EntityID = transactionID
	if err := auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusCreated, map[string]any{
		"id": transactionID, "transaction_number": transactionNumber,
		"transaction_type": "adjustment", "direction": input.Direction,
	})
}
