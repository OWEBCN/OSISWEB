package authn

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"log/slog"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/password"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

const (
	minimumNewPasswordBytes = 12
	maximumPasswordBytes = 1024
	mfaResetRequestLifetime = 24 * time.Hour
)

var (
	errRecoveryForbidden = errors.New("recovery operator is not authorized")
	errRecoveryMFARequired = errors.New("recovery operator MFA is required")
)

type passwordChangeRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword string `json:"new_password"`
}

type adminPasswordRecoveryRequest struct {
	NewPassword string `json:"new_password"`
	Reason string `json:"reason"`
	VerificationMethod string `json:"verification_method"`
}

type mfaResetRequest struct {
	Reason string `json:"reason"`
	VerificationMethod string `json:"verification_method"`
}

type mfaResetDecisionRequest struct {
	ReviewReason string `json:"review_reason"`
}

type recoveryOperator struct {
	principal session.Principal
	ctx context.Context
}

func (h *Handler) registerRecoveryRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/admin/users", h.origins.Wrap(http.HandlerFunc(h.searchAdminRecoveryUsers)))
	mux.HandleFunc("GET /api/v1/pembina/mfa-reset-requests", h.listPendingMFAResets)
	mux.Handle("POST /api/v1/auth/password/change", h.origins.Wrap(http.HandlerFunc(h.changePassword)))
	mux.Handle("POST /api/v1/admin/users/{userID}/recover-password", h.origins.Wrap(http.HandlerFunc(h.adminRecoverPassword)))
	mux.Handle("POST /api/v1/admin/users/{userID}/mfa-reset-requests", h.origins.Wrap(http.HandlerFunc(h.requestMFAReset)))
	mux.Handle("POST /api/v1/pembina/mfa-reset-requests/{requestID}/approve", h.origins.Wrap(http.HandlerFunc(h.approveMFAReset)))
	mux.Handle("POST /api/v1/pembina/mfa-reset-requests/{requestID}/reject", h.origins.Wrap(http.HandlerFunc(h.rejectMFAReset)))
}

func (h *Handler) requireRecoveryOperator(r *http.Request, roleCode string) (recoveryOperator, error) {
	principal, ctx, err := h.authenticateRequest(r)
	if err != nil {
		return recoveryOperator{}, session.ErrUnauthenticated
	}
	hasRole, err := h.hasActiveRole(r.Context(), principal.UserID, roleCode)
	if err != nil {
		return recoveryOperator{}, fmt.Errorf("check operator role: %w", err)
	}
	if !hasRole {
		return recoveryOperator{}, errRecoveryForbidden
	}
	hasFactor, err := h.mfa.HasActiveFactor(r.Context(), principal.UserID)
	if err != nil {
		return recoveryOperator{}, fmt.Errorf("check operator MFA: %w", err)
	}
	if !hasFactor {
		return recoveryOperator{}, errRecoveryMFARequired
	}
	return recoveryOperator{principal: principal, ctx: ctx}, nil
}

func (h *Handler) hasActiveRole(ctx context.Context, userID, roleCode string) (bool, error) {
	var found bool
	err := h.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM access.user_role_assignments AS assignment
			INNER JOIN access.roles AS role ON role.id = assignment.role_id
			INNER JOIN identity.users AS account ON account.id = assignment.user_id
			WHERE assignment.user_id = $1::uuid
			  AND role.role_code = $2
			  AND assignment.scope_type = 'global'
			  AND assignment.revoked_at IS NULL
			  AND assignment.starts_at <= clock_timestamp()
			  AND (assignment.ends_at IS NULL OR assignment.ends_at > clock_timestamp())
			  AND account.status = 'active'
		)
	`, userID, roleCode).Scan(&found)
	return found, err
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var request passwordChangeRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if !validNewPassword(request.NewPassword) ||
		request.CurrentPassword == "" ||
		len([]byte(request.CurrentPassword)) > maximumPasswordBytes ||
		request.NewPassword == request.CurrentPassword {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "password does not meet the requirements"})
		return
	}

	principal, ctx, err := h.authenticateRequest(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	var currentHash string
	err = h.db.QueryRowContext(ctx, `
		SELECT password_hash
		FROM identity.users
		WHERE id = $1::uuid AND status = 'active'
	`, principal.UserID).Scan(&currentHash)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	verified, err := password.Verify(currentHash, request.CurrentPassword)
	if err != nil || !verified {
		if auditErr := h.writeAuthEvent(ctx, "auth.password.change.failed", auditlog.OutcomeFailure, "current_password_invalid"); auditErr != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "password change is temporarily unavailable"})
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "current password is incorrect"})
		return
	}
	newHash, err := password.Hash(request.NewPassword)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "password change is temporarily unavailable"})
		return
	}

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "password change is temporarily unavailable"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
		UPDATE identity.users
		SET password_hash = $2,
		    must_change_password = FALSE,
		    password_changed_at = clock_timestamp(),
		    updated_at = clock_timestamp()
		WHERE id = $1::uuid
		  AND password_hash = $3
		  AND status = 'active'
	`, principal.UserID, newHash, currentHash)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "password change is temporarily unavailable"})
		return
	}
	affected, err := result.RowsAffected()
	if err != nil || affected != 1 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "password changed concurrently; sign in again"})
		return
	}
	if _, err := revokeUserSessionsTx(ctx, tx, principal.UserID, "password_changed"); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "password change is temporarily unavailable"})
		return
	}
	if err := consumeUserChallengesTx(ctx, tx, principal.UserID, "password_changed"); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "password change is temporarily unavailable"})
		return
	}
	event := auditlog.EventFromContext(ctx, "auth.password.changed", auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "user", principal.UserID
	event.ReasonCode = "user_initiated_change"
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "password change is temporarily unavailable"})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "password change is temporarily unavailable"})
		return
	}
	// A successful 204 response must be as private as the JSON error paths.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	session.ClearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) adminRecoverPassword(w http.ResponseWriter, r *http.Request) {
	operator, err := h.requireRecoveryOperator(r, "admin")
	if err != nil {
		h.writeRecoveryOperatorError(w, err)
		return
	}
	targetUserID := strings.TrimSpace(r.PathValue("userID"))
	if targetUserID == "" || targetUserID == operator.principal.UserID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "administrator cannot recover their own account"})
		return
	}
	var request adminPasswordRecoveryRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if !validNewPassword(request.NewPassword) || !validRecoveryReason(request.Reason) || !validVerificationMethod(request.VerificationMethod) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "recovery details or password do not meet the requirements"})
		return
	}
	newHash, err := password.Hash(request.NewPassword)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account recovery is temporarily unavailable"})
		return
	}

	tx, err := h.db.BeginTx(operator.ctx, nil)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account recovery is temporarily unavailable"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(operator.ctx, `
		UPDATE identity.users
		SET password_hash = $2,
		    status = 'active',
		    must_change_password = TRUE,
		    password_changed_at = clock_timestamp(),
		    updated_at = clock_timestamp()
		WHERE id = $1::uuid
		  AND status IN ('active', 'locked')
	`, targetUserID, newHash)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account recovery is temporarily unavailable"})
		return
	}
	affected, err := result.RowsAffected()
	if err != nil || affected != 1 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "target account is not recoverable"})
		return
	}

	var recordID string
	err = tx.QueryRowContext(operator.ctx, `
		INSERT INTO identity.account_recovery_records (
			operator_user_id, target_user_id, recovery_type,
			verification_method, reason, status, completed_at
		)
		VALUES ($1::uuid, $2::uuid, 'password_reset', $3, $4, 'completed', clock_timestamp())
		RETURNING id::text
	`, operator.principal.UserID, targetUserID, strings.TrimSpace(request.VerificationMethod), strings.TrimSpace(request.Reason)).Scan(&recordID)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account recovery is temporarily unavailable"})
		return
	}
	if _, err := revokeUserSessionsTx(operator.ctx, tx, targetUserID, "administrative_password_recovery"); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account recovery is temporarily unavailable"})
		return
	}
	if err := consumeUserChallengesTx(operator.ctx, tx, targetUserID, "administrative_password_recovery"); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account recovery is temporarily unavailable"})
		return
	}

	writer := auditlog.NewWriter(tx)
	passwordEvent := auditlog.EventFromContext(operator.ctx, "auth.password.changed", auditlog.OutcomeSuccess)
	passwordEvent.EntityType, passwordEvent.EntityID = "user", targetUserID
	passwordEvent.ReasonCode = "administrative_recovery"
	if err := writer.Write(operator.ctx, passwordEvent); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account recovery is temporarily unavailable"})
		return
	}
	recoveryEvent := auditlog.EventFromContext(operator.ctx, "auth.account.recovered", auditlog.OutcomeSuccess)
	recoveryEvent.EntityType, recoveryEvent.EntityID = "account_recovery", recordID
	recoveryEvent.ReasonCode = "admin_password_reset"
	if err := writer.Write(operator.ctx, recoveryEvent); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account recovery is temporarily unavailable"})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account recovery is temporarily unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"recovered": true,
		"target_user_id": targetUserID,
		"recovery_record_id": recordID,
		"must_change_password": true,
	})
}

func (h *Handler) requestMFAReset(w http.ResponseWriter, r *http.Request) {
	operator, err := h.requireRecoveryOperator(r, "admin")
	if err != nil {
		h.writeRecoveryOperatorError(w, err)
		return
	}
	targetUserID := strings.TrimSpace(r.PathValue("userID"))
	if targetUserID == "" || targetUserID == operator.principal.UserID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "administrator cannot request MFA reset for their own account"})
		return
	}
	var request mfaResetRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if !validRecoveryReason(request.Reason) || !validVerificationMethod(request.VerificationMethod) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "recovery details do not meet the requirements"})
		return
	}

	tx, err := h.db.BeginTx(operator.ctx, nil)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset request is temporarily unavailable"})
		return
	}
	defer func() { _ = tx.Rollback() }()
	if err := expirePendingMFAResetTx(operator.ctx, tx, targetUserID); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset request is temporarily unavailable"})
		return
	}
	var targetExists bool
	if err := tx.QueryRowContext(operator.ctx, `
		SELECT EXISTS (
			SELECT 1 FROM identity.users
			WHERE id = $1::uuid AND status IN ('active', 'locked')
		)
	`, targetUserID).Scan(&targetExists); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset request is temporarily unavailable"})
		return
	}
	if !targetExists {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "target account is not recoverable"})
		return
	}

	var recordID string
	err = tx.QueryRowContext(operator.ctx, `
		INSERT INTO identity.account_recovery_records (
			operator_user_id, target_user_id, recovery_type,
			verification_method, reason, status, expires_at
		)
		VALUES (
			$1::uuid, $2::uuid, 'mfa_reset', $3, $4, 'pending',
			clock_timestamp() + ($5::double precision * INTERVAL '1 second')
		)
		RETURNING id::text
	`, operator.principal.UserID, targetUserID, strings.TrimSpace(request.VerificationMethod),
		strings.TrimSpace(request.Reason), int64(mfaResetRequestLifetime.Seconds())).Scan(&recordID)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "an MFA reset request may already be pending"})
		return
	}
	event := auditlog.EventFromContext(operator.ctx, "auth.mfa.reset.requested", auditlog.OutcomeSuccess)
	event.EntityType, event.EntityID = "account_recovery", recordID
	event.ReasonCode = "awaiting_pembina_approval"
	if err := auditlog.NewWriter(tx).Write(operator.ctx, event); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset request is temporarily unavailable"})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset request is temporarily unavailable"})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"request_id": recordID,
		"status": "pending",
		"expires_in_hours": 24,
	})
}

type pendingMFAResetItem struct {
	RequestID          string    `json:"request_id"`
	RequesterUsername  string    `json:"requester_username"`
	TargetUsername     string    `json:"target_username"`
	Reason             string    `json:"reason"`
	VerificationMethod string    `json:"verification_method"`
	CreatedAt          time.Time `json:"created_at"`
	ExpiresAt          time.Time `json:"expires_at"`
}

func (h *Handler) listPendingMFAResets(w http.ResponseWriter, r *http.Request) {
	operator, err := h.requireRecoveryOperator(r, "pembina")
	if err != nil {
		h.writeRecoveryOperatorError(w, err)
		return
	}

	rows, err := h.db.QueryContext(operator.ctx, `
		SELECT record.id::text,
		       requester.username,
		       target.username,
		       record.reason,
		       record.verification_method,
		       record.created_at,
		       record.expires_at
		FROM identity.account_recovery_records AS record
		INNER JOIN identity.users AS requester ON requester.id = record.operator_user_id
		INNER JOIN identity.users AS target ON target.id = record.target_user_id
		WHERE record.recovery_type = 'mfa_reset'
		  AND record.status = 'pending'
		  AND record.expires_at > clock_timestamp()
		ORDER BY record.created_at ASC, record.id ASC
		LIMIT 101
	`)
	if err != nil {
		slog.Error("account recovery failed", "operation", "list pending MFA reset requests", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset requests are temporarily unavailable"})
		return
	}
	defer rows.Close()

	requests := make([]pendingMFAResetItem, 0)
	for rows.Next() {
		var item pendingMFAResetItem
		if err := rows.Scan(&item.RequestID, &item.RequesterUsername, &item.TargetUsername,
			&item.Reason, &item.VerificationMethod, &item.CreatedAt, &item.ExpiresAt); err != nil {
			slog.Error("account recovery failed", "operation", "read pending MFA reset requests", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset requests are temporarily unavailable"})
			return
		}
		requests = append(requests, item)
	}
	if err := rows.Err(); err != nil {
		slog.Error("account recovery failed", "operation", "iterate pending MFA reset requests", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset requests are temporarily unavailable"})
		return
	}

	hasMore := len(requests) > 100
	if hasMore {
		requests = requests[:100]
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"requests": requests,
		"has_more": hasMore,
	})
}

func (h *Handler) approveMFAReset(w http.ResponseWriter, r *http.Request) {
	h.decideMFAReset(w, r, true)
}

func (h *Handler) rejectMFAReset(w http.ResponseWriter, r *http.Request) {
	h.decideMFAReset(w, r, false)
}

func (h *Handler) decideMFAReset(w http.ResponseWriter, r *http.Request, approve bool) {
	operator, err := h.requireRecoveryOperator(r, "pembina")
	if err != nil {
		h.writeRecoveryOperatorError(w, err)
		return
	}
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	var request mfaResetDecisionRequest
	if err := decodeJSON(w, r, &request); err != nil || !validRecoveryReason(request.ReviewReason) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "review reason is required"})
		return
	}

	tx, err := h.db.BeginTx(operator.ctx, nil)
	if err != nil {
		slog.Error("account recovery failed", "operation", "begin MFA reset decision", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset decision is temporarily unavailable"})
		return
	}
	defer func() { _ = tx.Rollback() }()
	var recordID, requesterID, targetUserID, status string
	var notExpired bool
	err = tx.QueryRowContext(operator.ctx, `
		SELECT id::text, operator_user_id::text, target_user_id::text, status, (expires_at > clock_timestamp())
		FROM identity.account_recovery_records
		WHERE id = $1::uuid AND recovery_type = 'mfa_reset'
		FOR UPDATE
	`, requestID).Scan(&recordID, &requesterID, &targetUserID, &status, &notExpired)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "MFA reset request was not found"})
		return
	}
	if err != nil {
		slog.Error("account recovery failed", "operation", "load MFA reset request", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset decision is temporarily unavailable"})
		return
	}
	if requesterID == operator.principal.UserID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "the requesting administrator cannot review their own MFA reset"})
		return
	}
	if status != "pending" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "MFA reset request is no longer pending"})
		return
	}
	if !notExpired {
		if _, err := tx.ExecContext(operator.ctx, `
			UPDATE identity.account_recovery_records
			SET status = 'expired'
			WHERE id = $1::uuid AND status = 'pending'
		`, recordID); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset decision is temporarily unavailable"})
			return
		}
		event := auditlog.EventFromContext(operator.ctx, "auth.mfa.reset.expired", auditlog.OutcomeFailure)
		event.EntityType, event.EntityID = "account_recovery", recordID
		event.ReasonCode = "approval_window_expired"
		if err := auditlog.NewWriter(tx).Write(operator.ctx, event); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset decision is temporarily unavailable"})
			return
		}
		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset decision is temporarily unavailable"})
			return
		}
		writeJSON(w, http.StatusGone, map[string]string{"error": "MFA reset request has expired"})
		return
	}

	reviewStatus := "rejected"
	action := "auth.mfa.reset.rejected"
	outcome := auditlog.OutcomeDenied
	if approve {
		reviewStatus = "completed"
		action = "auth.mfa.reset.completed"
		outcome = auditlog.OutcomeSuccess
		if _, err := tx.ExecContext(operator.ctx, `
			DELETE FROM identity.mfa_factors
			WHERE user_id = $1::uuid
		`, targetUserID); err != nil {
			slog.Error("account recovery failed", "operation", "delete target MFA factors", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset is temporarily unavailable"})
			return
		}
		if _, err := revokeUserSessionsTx(operator.ctx, tx, targetUserID, "mfa_reset"); err != nil {
			slog.Error("account recovery failed", "operation", "revoke target sessions", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset is temporarily unavailable"})
			return
		}
		if err := consumeUserChallengesTx(operator.ctx, tx, targetUserID, "mfa_reset"); err != nil {
			slog.Error("account recovery failed", "operation", "invalidate target authentication challenges", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset is temporarily unavailable"})
			return
		}
	}
	_, err = tx.ExecContext(operator.ctx, `
		UPDATE identity.account_recovery_records
		SET status = $2::varchar,
		    reviewed_by_user_id = $3::uuid,
		    reviewed_at = clock_timestamp(),
		    review_reason = $4,
		    completed_at = CASE WHEN $2::varchar = 'completed' THEN clock_timestamp() ELSE NULL END
		WHERE id = $1::uuid AND status = 'pending'
	`, recordID, reviewStatus, operator.principal.UserID, strings.TrimSpace(request.ReviewReason))
	if err != nil {
		slog.Error("account recovery failed", "operation", "update MFA reset decision record", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset decision is temporarily unavailable"})
		return
	}
	event := auditlog.EventFromContext(operator.ctx, action, outcome)
	event.EntityType, event.EntityID = "account_recovery", recordID
	event.ReasonCode = "pembina_review"
	if err := auditlog.NewWriter(tx).Write(operator.ctx, event); err != nil {
		slog.Error("account recovery failed", "operation", "audit MFA reset decision", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset decision is temporarily unavailable"})
		return
	}
	if approve {
		recovered := auditlog.EventFromContext(operator.ctx, "auth.account.recovered", auditlog.OutcomeSuccess)
		recovered.EntityType, recovered.EntityID = "account_recovery", recordID
		recovered.ReasonCode = "mfa_reset_approved"
		if err := auditlog.NewWriter(tx).Write(operator.ctx, recovered); err != nil {
			slog.Error("account recovery failed", "operation", "audit account recovery completion", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset decision is temporarily unavailable"})
			return
		}
	}
	if err := tx.Commit(); err != nil {
		slog.Error("account recovery failed", "operation", "commit MFA reset decision", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MFA reset decision is temporarily unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": reviewStatus})
}

func expirePendingMFAResetTx(ctx context.Context, tx *sql.Tx, targetUserID string) error {
	rows, err := tx.QueryContext(ctx, `
		UPDATE identity.account_recovery_records
		SET status = 'expired'
		WHERE target_user_id = $1::uuid
		  AND recovery_type = 'mfa_reset'
		  AND status = 'pending'
		  AND expires_at <= clock_timestamp()
		RETURNING id::text
	`, targetUserID)
	if err != nil {
		return fmt.Errorf("expire old MFA reset requests: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("read expired MFA reset request: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate expired MFA reset requests: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close expired MFA reset rows: %w", err)
	}
	writer := auditlog.NewWriter(tx)
	for _, id := range ids {
		event := auditlog.EventFromContext(ctx, "auth.mfa.reset.expired", auditlog.OutcomeFailure)
		event.EntityType, event.EntityID = "account_recovery", id
		event.ReasonCode = "approval_window_expired"
		if err := writer.Write(ctx, event); err != nil {
			return fmt.Errorf("audit expired MFA reset request: %w", err)
		}
	}
	return nil
}

func revokeUserSessionsTx(ctx context.Context, tx *sql.Tx, userID, reason string) (int64, error) {
	rows, err := tx.QueryContext(ctx, `
		UPDATE identity.sessions
		SET revoked_at = clock_timestamp()
		WHERE user_id = $1::uuid AND revoked_at IS NULL
		RETURNING id::text
	`, userID)
	if err != nil {
		return 0, fmt.Errorf("revoke account sessions: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return 0, fmt.Errorf("read revoked session: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate revoked sessions: %w", err)
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("close revoked session rows: %w", err)
	}
	writer := auditlog.NewWriter(tx)
	for _, id := range ids {
		event := auditlog.EventFromContext(ctx, "auth.session.revoked", auditlog.OutcomeSuccess)
		event.EntityType, event.EntityID = "session", id
		event.ReasonCode = reason
		if err := writer.Write(ctx, event); err != nil {
			return 0, fmt.Errorf("audit revoked session: %w", err)
		}
	}
	return int64(len(ids)), nil
}


func consumeUserChallengesTx(ctx context.Context, tx *sql.Tx, userID, reason string) error {
	rows, err := tx.QueryContext(ctx, `
		UPDATE identity.auth_challenges
		SET consumed_at = clock_timestamp()
		WHERE user_id = $1::uuid
		  AND consumed_at IS NULL
		RETURNING id::text
	`, userID)
	if err != nil {
		return fmt.Errorf("invalidate pending authentication challenges: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return fmt.Errorf("read invalidated challenge: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate invalidated challenges: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close invalidated challenges: %w", err)
	}
	writer := auditlog.NewWriter(tx)
	for _, id := range ids {
		event := auditlog.EventFromContext(ctx, "auth.mfa.challenge.revoked", auditlog.OutcomeSuccess)
		event.EntityType, event.EntityID = "auth_challenge", id
		event.ReasonCode = reason
		if err := writer.Write(ctx, event); err != nil {
			return fmt.Errorf("audit invalidated authentication challenge: %w", err)
		}
	}
	return nil
}

func validNewPassword(value string) bool {
	return len([]byte(value)) >= minimumNewPasswordBytes && len([]byte(value)) <= maximumPasswordBytes
}

func validRecoveryReason(reason string) bool {
	length := len([]byte(strings.TrimSpace(reason)))
	return length >= 10 && length <= 500
}

func validVerificationMethod(method string) bool {
	switch strings.TrimSpace(method) {
	case "in_person", "phone", "school_admin", "other":
		return true
	default:
		return false
	}
}

func (h *Handler) writeRecoveryOperatorError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, session.ErrUnauthenticated):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
	case errors.Is(err, errRecoveryForbidden), errors.Is(err, errRecoveryMFARequired):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "operator role and MFA are required"})
	default:
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "account recovery is temporarily unavailable"})
	}
}
