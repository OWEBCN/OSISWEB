package operations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type fundRequestCreateInput struct {
	BudgetRevisionID string `json:"budget_revision_id"`
	BudgetLineID     string `json:"budget_line_id"`
	Purpose          string `json:"purpose"`
	CategoryCode     string `json:"category_code"`
	RequestedAmount  int64JSON `json:"requested_amount"`
}

type fundRequestUpdateInput struct {
	Purpose         string `json:"purpose"`
	CategoryCode    string `json:"category_code"`
	RequestedAmount int64JSON `json:"requested_amount"`
}

type fundRequestReviewInput struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

type fundRequestDecisionInput struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

type fundRequestDisbursementInput struct {
	Reference   string `json:"reference"`
	AccountCode string `json:"account_code"`
}

func writeFundRequestEvent(ctx context.Context, tx *sql.Tx, requestID, periodID, actorID, eventType string, before, after any, reason string) error {
	afterJSON, err := json.Marshal(after)
	if err != nil {
		return err
	}
	var beforeJSON any
	if before != nil {
		raw, marshalErr := json.Marshal(before)
		if marshalErr != nil {
			return marshalErr
		}
		beforeJSON = string(raw)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO finance.fund_request_events
			(fund_request_id,period_id,actor_user_id,event_type,before_state,after_state,reason)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4,$5::jsonb,$6::jsonb,$7)`,
		requestID, periodID, actorID, eventType, beforeJSON, string(afterJSON), reason)
	return err
}

func fundRequestPeriod(r *http.Request) (string, bool) {
	scope, ok := authz.ScopeFromContext(r.Context())
	return scope.PeriodID, ok && scope.Type == authz.ScopePeriod && validOperationsUUID(scope.PeriodID)
}

func fundRequestActor(r *http.Request, action string) (auditlog.Event, bool) {
	return budgetActor(r, action)
}

func (h *Handler) listFundRequests(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	periodID, ok := fundRequestPeriod(r)
	if !ok {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	limit, offset, valid := fundRequestListPagination(r)
	if !valid {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id::text,budget_plan_id::text,budget_revision_id::text,budget_line_id::text,
		       purpose,category_code,requested_amount,evidence_status,status,
		       created_by::text,created_at::text,submitted_by::text,submitted_at::text,
		       reviewed_by::text,reviewed_at::text,decided_by::text,decided_at::text,
		       verified_by::text,verified_at::text,disbursed_by::text,disbursed_at::text,disbursement_reference
		FROM finance.fund_requests
		WHERE period_id=$1::uuid
		ORDER BY created_at DESC,id DESC
		LIMIT $2 OFFSET $3`, periodID, limit+1, offset)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0, limit+1)
	for rows.Next() {
		var id, budgetPlanID, budgetRevisionID, budgetLineID string
		var purpose, category, evidence, status, creator, created string
		var amount int64
		var disbursementReference sql.NullString
		var submittedBy, submittedAt, reviewedBy, reviewedAt, decidedBy, decidedAt sql.NullString
		var verifiedBy, verifiedAt, disbursedBy, disbursedAt sql.NullString
		if err := rows.Scan(&id, &budgetPlanID, &budgetRevisionID, &budgetLineID,
			&purpose, &category, &amount, &evidence, &status, &creator, &created,
			&submittedBy, &submittedAt, &reviewedBy, &reviewedAt, &decidedBy, &decidedAt,
			&verifiedBy, &verifiedAt, &disbursedBy, &disbursedAt, &disbursementReference); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		item := map[string]any{
			"id": id, "budget_plan_id": budgetPlanID, "budget_revision_id": budgetRevisionID,
			"budget_line_id": budgetLineID, "purpose": purpose, "category_code": category,
			"requested_amount": strconv.FormatInt(amount,10), "evidence_status": evidence, "status": status,
			"created_by": creator, "created_at": created,
		}
		if disbursementReference.Valid {
			item["disbursement_reference"] = disbursementReference.String
		}
		for key, value := range map[string]sql.NullString{
			"submitted_by": submittedBy, "submitted_at": submittedAt, "reviewed_by": reviewedBy,
			"reviewed_at": reviewedAt, "decided_by": decidedBy, "decided_at": decidedAt,
			"verified_by": verifiedBy, "verified_at": verifiedAt, "disbursed_by": disbursedBy,
			"disbursed_at": disbursedAt,
		} {
			if value.Valid {
				item[key] = value.String
			}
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
		"items": items, "limit": limit, "offset": offset, "has_more": hasMore,
	})
}

func fundRequestListPagination(r *http.Request) (limit, offset int, ok bool) {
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

func (h *Handler) createFundRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	periodID, ok := fundRequestPeriod(r)
	if !ok {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var input fundRequestCreateInput
	if !decodeBudgetJSON(w, r, &input) {
		return
	}
	input.BudgetRevisionID = strings.TrimSpace(input.BudgetRevisionID)
	input.BudgetLineID = strings.TrimSpace(input.BudgetLineID)
	input.Purpose = strings.TrimSpace(input.Purpose)
	input.CategoryCode = strings.TrimSpace(input.CategoryCode)
	if !validOperationsUUID(input.BudgetRevisionID) || !validOperationsUUID(input.BudgetLineID) ||
		input.Purpose == "" || len(input.Purpose) > 4000 || input.CategoryCode == "" ||
		len(input.CategoryCode) > 48 || int64(input.RequestedAmount) <= 0 {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	actor, ok := fundRequestActor(r, "finance.fund_request.created")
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
	if err := lockWritablePeriod(r.Context(), tx, periodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}

	var planID string
	var plannedAmount int64
	err = tx.QueryRowContext(r.Context(), `
		SELECT br.budget_plan_id::text,bl.planned_amount
		FROM finance.budget_revisions br
		JOIN finance.budget_lines bl ON bl.budget_revision_id=br.id
		WHERE br.id=$1::uuid AND br.period_id=$2::uuid
		  AND br.status='approved' AND bl.id=$3::uuid`,
		input.BudgetRevisionID, periodID, input.BudgetLineID).Scan(&planID, &plannedAmount)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if int64(input.RequestedAmount) > plannedAmount {
		writeOperationsError(w, http.StatusConflict)
		return
	}

	var requestID string
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO finance.fund_requests
			(period_id,budget_plan_id,budget_revision_id,budget_line_id,purpose,category_code,requested_amount,created_by)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6,$7,$8::uuid)
		RETURNING id::text`,
		periodID, planID, input.BudgetRevisionID, input.BudgetLineID, input.Purpose,
		input.CategoryCode, int64(input.RequestedAmount), actor.ActorUserID).Scan(&requestID)
	if err != nil {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err = writeFundRequestEvent(r.Context(), tx, requestID, periodID, actor.ActorUserID,
		"created", nil, map[string]any{
			"budget_revision_id": input.BudgetRevisionID, "budget_line_id": input.BudgetLineID,
			"purpose": input.Purpose, "category_code": input.CategoryCode,
			"requested_amount": strconv.FormatInt(int64(input.RequestedAmount),10), "evidence_status": "waiting_for_evidence", "status": "draft",
		}, ""); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	actor.EntityType, actor.EntityID = "fund_request", requestID
	if err = auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err = tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusCreated, map[string]string{
		"id": requestID, "status": "draft", "evidence_status": "waiting_for_evidence",
	})
}

func (h *Handler) updateFundRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	periodID, ok := fundRequestPeriod(r)
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !ok || !validOperationsUUID(requestID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var input fundRequestUpdateInput
	if !decodeBudgetJSON(w, r, &input) {
		return
	}
	input.Purpose = strings.TrimSpace(input.Purpose)
	input.CategoryCode = strings.TrimSpace(input.CategoryCode)
	if input.Purpose == "" || len(input.Purpose) > 4000 || input.CategoryCode == "" ||
		len(input.CategoryCode) > 48 || int64(input.RequestedAmount) <= 0 {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	actor, ok := fundRequestActor(r, "finance.fund_request.updated")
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
	if err := lockWritablePeriod(r.Context(), tx, periodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var beforePurpose, beforeCategory, status string
	var beforeAmount int64
	err = tx.QueryRowContext(r.Context(), `
		SELECT purpose,category_code,requested_amount,status
		FROM finance.fund_requests
		WHERE id=$1::uuid AND period_id=$2::uuid AND created_by=$3::uuid
		FOR UPDATE`, requestID, periodID, actor.ActorUserID).Scan(&beforePurpose, &beforeCategory, &beforeAmount, &status)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if status != "draft" && status != "revision_required" {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
		UPDATE finance.fund_requests SET purpose=$2,category_code=$3,requested_amount=$4
		WHERE id=$1::uuid`, requestID, input.Purpose, input.CategoryCode, int64(input.RequestedAmount)); err != nil {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	before := map[string]any{"purpose": beforePurpose, "category_code": beforeCategory, "requested_amount": strconv.FormatInt(beforeAmount,10)}
	after := map[string]any{"purpose": input.Purpose, "category_code": input.CategoryCode, "requested_amount": strconv.FormatInt(int64(input.RequestedAmount),10)}
	if err = writeFundRequestEvent(r.Context(), tx, requestID, periodID, actor.ActorUserID, "updated", before, after, ""); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	actor.EntityType, actor.EntityID = "fund_request", requestID
	if err = auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err = tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]string{"id": requestID, "status": "updated"})
}

func (h *Handler) submitFundRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	periodID, ok := fundRequestPeriod(r)
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !ok || !validOperationsUUID(requestID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	actor, ok := fundRequestActor(r, "finance.fund_request.submitted")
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
	if err := lockWritablePeriod(r.Context(), tx, periodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var status, purpose, category string
	var amount int64
	err = tx.QueryRowContext(r.Context(), `
		SELECT status,purpose,category_code,requested_amount FROM finance.fund_requests
		WHERE id=$1::uuid AND period_id=$2::uuid AND created_by=$3::uuid FOR UPDATE`,
		requestID, periodID, actor.ActorUserID).Scan(&status, &purpose, &category, &amount)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if status != "draft" && status != "revision_required" {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	_, err = tx.ExecContext(r.Context(), `
		UPDATE finance.fund_requests SET status='submitted',submitted_by=$2::uuid,submitted_at=CURRENT_TIMESTAMP,
		  reviewed_by=NULL,reviewed_at=NULL,decided_by=NULL,decided_at=NULL
		WHERE id=$1::uuid`, requestID, actor.ActorUserID)
	if err != nil {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err = writeFundRequestEvent(r.Context(), tx, requestID, periodID, actor.ActorUserID, "submitted",
		map[string]any{"status": status}, map[string]any{"status": "submitted", "submitted_by": actor.ActorUserID}, ""); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	actor.EntityType, actor.EntityID = "fund_request", requestID
	if err = auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err = tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]string{"id": requestID, "status": "submitted"})
}

func (h *Handler) reviewFundRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	periodID, ok := fundRequestPeriod(r)
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !ok || !validOperationsUUID(requestID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var input fundRequestReviewInput
	if !decodeBudgetJSON(w, r, &input) {
		return
	}
	input.Action, input.Reason = strings.TrimSpace(input.Action), strings.TrimSpace(input.Reason)
	if (input.Action != "review" && input.Action != "request_changes") || len(input.Reason) > 4000 ||
		(input.Action == "request_changes" && input.Reason == "") {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	actor, ok := fundRequestActor(r, "finance.fund_request.reviewed")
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
	if err := lockWritablePeriod(r.Context(), tx, periodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var status, createdBy, submittedBy string
	err = tx.QueryRowContext(r.Context(), `
		SELECT status,created_by::text,submitted_by::text FROM finance.fund_requests
		WHERE id=$1::uuid AND period_id=$2::uuid FOR UPDATE`, requestID, periodID).Scan(&status, &createdBy, &submittedBy)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if status != "submitted" || actor.ActorUserID == createdBy || actor.ActorUserID == submittedBy {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	next, eventType := "submitted", "reviewed"
	if input.Action == "request_changes" {
		next, eventType = "revision_required", "revision_requested"
	}
	_, err = tx.ExecContext(r.Context(), `
		UPDATE finance.fund_requests SET status=$2,reviewed_by=$3::uuid,reviewed_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid`, requestID, next, actor.ActorUserID)
	if err != nil {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err = writeFundRequestEvent(r.Context(), tx, requestID, periodID, actor.ActorUserID, eventType,
		map[string]any{"status": "submitted"}, map[string]any{"status": next, "reviewed_by": actor.ActorUserID}, input.Reason); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	actor.EntityType, actor.EntityID = "fund_request", requestID
	if err = auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err = tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]string{"id": requestID, "status": next})
}

func (h *Handler) decideFundRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	periodID, ok := fundRequestPeriod(r)
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !ok || !validOperationsUUID(requestID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var input fundRequestDecisionInput
	if !decodeBudgetJSON(w, r, &input) {
		return
	}
	input.Decision, input.Reason = strings.TrimSpace(input.Decision), strings.TrimSpace(input.Reason)
	if (input.Decision != "approve" && input.Decision != "reject") || len(input.Reason) > 4000 ||
		(input.Decision == "reject" && input.Reason == "") {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	actor, ok := fundRequestActor(r, "finance.fund_request.decided")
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
	if err := lockWritablePeriod(r.Context(), tx, periodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var status, createdBy, submittedBy string
	var reviewer sql.NullString
	err = tx.QueryRowContext(r.Context(), `
		SELECT status,created_by::text,submitted_by::text,reviewed_by::text
		FROM finance.fund_requests WHERE id=$1::uuid AND period_id=$2::uuid FOR UPDATE`,
		requestID, periodID).Scan(&status, &createdBy, &submittedBy, &reviewer)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if status != "submitted" || !reviewer.Valid || actor.ActorUserID == createdBy ||
		actor.ActorUserID == submittedBy || actor.ActorUserID == reviewer.String {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	next, eventType := "approved", "approved"
	if input.Decision == "reject" {
		next, eventType = "rejected", "rejected"
	}
	_, err = tx.ExecContext(r.Context(), `
		UPDATE finance.fund_requests SET status=$2,decided_by=$3::uuid,decided_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid`, requestID, next, actor.ActorUserID)
	if err != nil {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err = writeFundRequestEvent(r.Context(), tx, requestID, periodID, actor.ActorUserID, eventType,
		map[string]any{"status": "submitted"}, map[string]any{"status": next, "decided_by": actor.ActorUserID}, input.Reason); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	actor.EntityType, actor.EntityID = "fund_request", requestID
	if err = auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err = tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]string{"id": requestID, "status": next})
}

func (h *Handler) verifyFundRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	periodID, ok := fundRequestPeriod(r)
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !ok || !validOperationsUUID(requestID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	actor, ok := fundRequestActor(r, "finance.fund_request.verified")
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
	if err := lockWritablePeriod(r.Context(), tx, periodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var status, createdBy, decidedBy string
	err = tx.QueryRowContext(r.Context(), `
		SELECT status,created_by::text,decided_by::text FROM finance.fund_requests
		WHERE id=$1::uuid AND period_id=$2::uuid FOR UPDATE`, requestID, periodID).Scan(&status, &createdBy, &decidedBy)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if status != "approved" || actor.ActorUserID == createdBy || actor.ActorUserID == decidedBy {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	_, err = tx.ExecContext(r.Context(), `
		UPDATE finance.fund_requests SET status='verified',verified_by=$2::uuid,verified_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid`, requestID, actor.ActorUserID)
	if err != nil {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err = writeFundRequestEvent(r.Context(), tx, requestID, periodID, actor.ActorUserID, "verified",
		map[string]any{"status": "approved"}, map[string]any{"status": "verified", "verified_by": actor.ActorUserID}, ""); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	actor.EntityType, actor.EntityID = "fund_request", requestID
	if err = auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err = tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]string{"id": requestID, "status": "verified"})
}

func (h *Handler) disburseFundRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	periodID, ok := fundRequestPeriod(r)
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !ok || !validOperationsUUID(requestID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var input fundRequestDisbursementInput
	if !decodeBudgetJSON(w, r, &input) {
		return
	}
	input.Reference = strings.TrimSpace(input.Reference)
	input.AccountCode = strings.TrimSpace(input.AccountCode)
	if input.Reference == "" || len(input.Reference) > 120 ||
		input.AccountCode == "" || len(input.AccountCode) > 48 {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	actor, ok := fundRequestActor(r, "finance.fund_request.disbursed")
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
	if err := lockWritablePeriod(r.Context(), tx, periodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var status, createdBy, decidedBy, verifiedBy, categoryCode, currencyCode string
	var amount int64
	err = tx.QueryRowContext(r.Context(), `
		SELECT fr.status,fr.created_by::text,fr.decided_by::text,fr.verified_by::text,
		       fr.requested_amount,fr.category_code,br.currency_code
		FROM finance.fund_requests fr
		INNER JOIN finance.budget_revisions br
		  ON br.id=fr.budget_revision_id AND br.period_id=fr.period_id
		WHERE fr.id=$1::uuid AND fr.period_id=$2::uuid FOR UPDATE OF fr`,
		requestID, periodID).Scan(&status, &createdBy, &decidedBy, &verifiedBy,
		&amount, &categoryCode, &currencyCode)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if status != "verified" || actor.ActorUserID == createdBy || actor.ActorUserID == decidedBy ||
		actor.ActorUserID == verifiedBy {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	_, err = tx.ExecContext(r.Context(), `
		UPDATE finance.fund_requests SET status='disbursed',disbursed_by=$2::uuid,
		  disbursed_at=CURRENT_TIMESTAMP,disbursement_reference=$3
		WHERE id=$1::uuid`, requestID, actor.ActorUserID, input.Reference)
	if err != nil {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	// The status transition and ledger posting deliberately share this serializable
	// transaction. The database trigger requires a disbursed request before it
	// accepts the linked append-only cashbook row; rollback therefore prevents
	// a request from becoming disbursed without its matching ledger entry.
	_, err = tx.ExecContext(r.Context(), `
		INSERT INTO finance.cashbook_transactions (
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,source_fund_request_id,created_by
		)
		VALUES (
			$1::uuid,'fund_disbursement','out',$2,$3,$4,$5,$6,CURRENT_TIMESTAMP,
			$7,$8::uuid,$9::uuid
		)`,
		periodID, amount, currencyCode, input.AccountCode, categoryCode, "Fund request "+requestID,
		"fund-request:"+requestID+":disbursement", requestID, actor.ActorUserID)
	if err != nil {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err = writeFundRequestEvent(r.Context(), tx, requestID, periodID, actor.ActorUserID, "disbursed",
		map[string]any{"status": "verified"}, map[string]any{"status": "disbursed", "reference": input.Reference}, ""); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	actor.EntityType, actor.EntityID = "fund_request", requestID
	if err = auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err = tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]string{"id": requestID, "status": "disbursed"})
}

func (h *Handler) listFundRequestEvents(w http.ResponseWriter, r *http.Request) {
	periodID, ok := fundRequestPeriod(r)
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !ok || !validOperationsUUID(requestID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	limit,offset,valid:=fundRequestListPagination(r)
	if !valid { writeOperationsError(w,http.StatusBadRequest); return }
	w.Header().Set("Cache-Control", "no-store")
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id::text,event_type,before_state,after_state,reason,actor_user_id::text,created_at::text
		FROM finance.fund_request_events
		WHERE fund_request_id=$1::uuid AND period_id=$2::uuid
		ORDER BY created_at DESC,id DESC LIMIT $3 OFFSET $4`, requestID, periodID,limit+1,offset)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0, limit+1)
	for rows.Next() {
		var id, eventType, reason, actorID, created string
		var beforeJSON, afterJSON []byte
		if err := rows.Scan(&id, &eventType, &beforeJSON, &afterJSON, &reason, &actorID, &created); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		item := map[string]any{"id": id, "event_type": eventType, "reason": reason, "actor_user_id": actorID, "created_at": created}
		if len(beforeJSON) > 0 {
			var before any
			if err := json.Unmarshal(beforeJSON, &before); err != nil {
				writeOperationsError(w, http.StatusServiceUnavailable)
				return
			}
			item["before_state"] = before
		}
		var after any
		if err := json.Unmarshal(afterJSON, &after); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		item["after_state"] = after
		items = append(items, item)
	}
	if rows.Err() != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	hasMore:=len(items)>limit
	if hasMore { items=items[:limit] }
	writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items,"limit":limit,"offset":offset,"has_more":hasMore})
}


type fundRequestCancelInput struct {
	Reason string `json:"reason"`
}

func (h *Handler) cancelFundRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	periodID, ok := fundRequestPeriod(r)
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !ok || !validOperationsUUID(requestID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var input fundRequestCancelInput
	if !decodeBudgetJSON(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Reason == "" || len(input.Reason) > 4000 {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	actor, ok := fundRequestActor(r, "finance.fund_request.cancelled")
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
	if err := lockWritablePeriod(r.Context(), tx, periodID); err != nil {
		writeWritablePeriodLockError(w, err)
		return
	}
	var status string
	err = tx.QueryRowContext(r.Context(), `
		SELECT status FROM finance.fund_requests
		WHERE id=$1::uuid AND period_id=$2::uuid AND created_by=$3::uuid
		FOR UPDATE`, requestID, periodID, actor.ActorUserID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if status != "draft" && status != "revision_required" {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if _, err = tx.ExecContext(r.Context(), "UPDATE finance.fund_requests SET status='cancelled' WHERE id=$1::uuid", requestID); err != nil {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	if err = writeFundRequestEvent(r.Context(), tx, requestID, periodID, actor.ActorUserID, "cancelled",
		map[string]any{"status": status}, map[string]any{"status": "cancelled"}, input.Reason); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	actor.EntityType, actor.EntityID = "fund_request", requestID
	if err = auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if err = tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]string{"id": requestID, "status": "cancelled"})
}
