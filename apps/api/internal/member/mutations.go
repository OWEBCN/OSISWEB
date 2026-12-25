package member

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

const maxMutationBody = 4096

type profileChangeInput struct {
	FullName string `json:"full_name"`
	Reason string `json:"reason"`
}
type numberChangeInput struct {
	MemberNumber string `json:"member_number"`
	Reason string `json:"reason"`
}
type reviewChangeInput struct {
	Decision string `json:"decision"`
	Reason string `json:"reason"`
}
type divisionPlacementChangeInput struct {
	DivisionID string `json:"division_id"`
	Reason string `json:"reason"`
}
type membershipStatusChangeInput struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}
type changeRequestResponse struct {
	RequestID string `json:"request_id"`
	Status string `json:"status"`
}

var (
	errMemberWritablePeriodNotFound = errors.New("member mutation period not found")
	errMemberWritablePeriodArchived = errors.New("member mutation period is archived")
)

// lockWritableMemberPeriod serializes every period-bound member mutation with
// period archival. It must be called before locking membership, member,
// appointment, or change-request rows. Draft remains writable; archived does not.
func lockWritableMemberPeriod(ctx context.Context, tx *sql.Tx, periodID string) error {
	var status string
	err := tx.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return errMemberWritablePeriodNotFound
	}
	if err != nil {
		return err
	}
	if status == "archived" {
		return errMemberWritablePeriodArchived
	}
	return nil
}

// lockChangeRequestWritablePeriod resolves the request's authoritative period,
// then takes the period lock before the caller locks or mutates the request.
func lockChangeRequestWritablePeriod(ctx context.Context, tx *sql.Tx, requestID string) (string, error) {
	var periodID string
	err := tx.QueryRowContext(ctx, `
		SELECT period_id::text FROM organization.member_change_requests WHERE id=$1::uuid
	`, requestID).Scan(&periodID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errMemberWritablePeriodNotFound
	}
	if err != nil {
		return "", err
	}
	if err := lockWritableMemberPeriod(ctx, tx, periodID); err != nil {
		return "", err
	}
	return periodID, nil
}

func isMemberPeriodSerializationConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40001"
}

func writeMemberPeriodLockError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errMemberWritablePeriodNotFound):
		writeError(w, http.StatusNotFound)
	case errors.Is(err, errMemberWritablePeriodArchived):
		writeError(w, http.StatusConflict)
	case isMemberPeriodSerializationConflict(err):
		writeError(w, http.StatusConflict)
	default:
		writeError(w, http.StatusServiceUnavailable)
	}
}

func (h *Handler) registerMutationRoutes(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/organization/members/{memberID}/change-requests/division-placement",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "member.division_placement.execute", h.memberPeriodScope)(http.HandlerFunc(h.executeDivisionPlacementChange))))
	mux.Handle("POST /api/v1/organization/members/{memberID}/change-requests/profile",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "member.profile.manage", h.memberPeriodScope)(http.HandlerFunc(h.submitProfileChange))))
	mux.Handle("POST /api/v1/organization/members/{memberID}/change-requests/number",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "member.number.manage", h.memberPeriodScope)(http.HandlerFunc(h.submitNumberChange))))
	mux.Handle("POST /api/v1/organization/members/{memberID}/change-requests/membership",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "member.change.request", h.memberPeriodScope)(http.HandlerFunc(h.submitMembershipStatusChange))))
	mux.Handle("PUT /api/v1/organization/member-change-requests/{requestID}/changes/membership",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "member.change.request", h.changeRequestScope)(http.HandlerFunc(h.reviseMembershipStatusChange))))
	mux.Handle("POST /api/v1/organization/member-change-requests/{requestID}/resubmit/membership",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "member.change.request", h.changeRequestScope)(http.HandlerFunc(h.resubmitMembershipStatusChange))))
	mux.Handle("POST /api/v1/organization/member-change-requests/{requestID}/decision",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "member.change.approve", h.changeRequestScope)(http.HandlerFunc(h.decideChangeRequest))))
	mux.Handle("POST /api/v1/organization/member-change-requests/{requestID}/cancel",
		h.originWrap(http.HandlerFunc(h.cancelChangeRequest)))
	mux.Handle("POST /api/v1/organization/member-change-requests/{requestID}/resubmit/profile",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "member.profile.manage", h.changeRequestScope)(http.HandlerFunc(h.resubmitProfileChangeRequest))))
	mux.Handle("POST /api/v1/organization/member-change-requests/{requestID}/resubmit/number",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "member.number.manage", h.changeRequestScope)(http.HandlerFunc(h.resubmitNumberChangeRequest))))
	mux.Handle("PUT /api/v1/organization/member-change-requests/{requestID}/changes/profile",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "member.profile.manage", h.changeRequestScope)(http.HandlerFunc(h.reviseProfileChange))))
	mux.Handle("PUT /api/v1/organization/member-change-requests/{requestID}/changes/number",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "member.number.manage", h.changeRequestScope)(http.HandlerFunc(h.reviseNumberChange))))
}
func (h *Handler) changeRequestScope(r *http.Request) (authz.Scope, error) {
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !validUUID(requestID) { return authz.Scope{}, errors.New("invalid change request id") }
	var periodID string
	err := h.db.QueryRowContext(r.Context(),
		"SELECT p.id::text FROM organization.member_change_requests cr JOIN organization.memberships ms ON ms.id=cr.membership_id AND ms.period_id=cr.period_id JOIN organization.members m ON m.id=ms.member_id JOIN organization.periods p ON p.id=ms.period_id WHERE cr.id=$1::uuid AND m.status='active' AND p.status='active' AND ms.status='active' AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE) AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE)",
		requestID).Scan(&periodID)
	if err != nil { return authz.Scope{}, err }
	return authz.Scope{Type: authz.ScopePeriod, PeriodID: periodID}, nil
}

func (h *Handler) submitProfileChange(w http.ResponseWriter, r *http.Request) {
	var input profileChangeInput
	if err := decodeMutationBody(r, &input); err != nil { writeError(w, http.StatusBadRequest); return }
	value := strings.TrimSpace(input.FullName)
	if value == "" || len([]rune(value)) > 160 || !validMutationReason(input.Reason) { writeError(w, http.StatusBadRequest); return }
	h.createMemberChangeRequest(w, r, "full_name", value, strings.TrimSpace(input.Reason))
}

func (h *Handler) submitNumberChange(w http.ResponseWriter, r *http.Request) {
	var input numberChangeInput
	if err := decodeMutationBody(r, &input); err != nil { writeError(w, http.StatusBadRequest); return }
	value := strings.TrimSpace(input.MemberNumber)
	if value == "" || len([]rune(value)) > 50 || !validMutationReason(input.Reason) { writeError(w, http.StatusBadRequest); return }
	h.createMemberChangeRequest(w, r, "member_number", value, strings.TrimSpace(input.Reason))
}


func (h *Handler) executeDivisionPlacementChange(w http.ResponseWriter, r *http.Request) {
	var input divisionPlacementChangeInput
	if err := decodeMutationBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest); return
	}
	input.DivisionID, input.Reason = strings.TrimSpace(input.DivisionID), strings.TrimSpace(input.Reason)
	if !validUUID(input.DivisionID) || !validMutationReason(input.Reason) {
		writeError(w, http.StatusBadRequest); return
	}
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) {
		writeError(w, http.StatusServiceUnavailable); return
	}
	memberID := strings.TrimSpace(r.PathValue("memberID"))
	if !validUUID(memberID) { writeError(w, http.StatusNotFound); return }
	actor := auditlog.EventFromContext(r.Context(), "member.division_placement.executed", auditlog.OutcomeSuccess)
	if actor.ActorType != auditlog.ActorUser || !validUUID(actor.ActorUserID) {
		writeError(w, http.StatusUnauthorized); return
	}

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	defer func() { _ = tx.Rollback() }()
	if err := lockWritableMemberPeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeMemberPeriodLockError(w, err)
		return
	}

	var membershipID string
	err = tx.QueryRowContext(r.Context(), `
		SELECT ms.id::text
		FROM organization.memberships ms
		JOIN organization.members m ON m.id=ms.member_id
		JOIN organization.periods p ON p.id=ms.period_id
		WHERE m.id=$1::uuid AND ms.period_id=$2::uuid
		  AND m.status='active' AND ms.status='active' AND p.status='active'
		  AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE)
		  AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE)
		FOR UPDATE OF ms,m
	`, memberID, scope.PeriodID).Scan(&membershipID)
	if errors.Is(err, sql.ErrNoRows) { writeError(w, http.StatusNotFound); return }
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }

	var targetDivisionID string
	err = tx.QueryRowContext(r.Context(), `
		SELECT id::text FROM organization.divisions
		WHERE id=$1::uuid AND period_id=$2::uuid AND status='active'
		FOR SHARE
	`, input.DivisionID, scope.PeriodID).Scan(&targetDivisionID)
	if errors.Is(err, sql.ErrNoRows) { writeError(w, http.StatusBadRequest); return }
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }

	// Lock every current appointment before taking the snapshot. This keeps the
	// complete appointment set stable until the atomic transition commits.
	rows, err := tx.QueryContext(r.Context(), `
		SELECT id FROM organization.member_appointments
		WHERE membership_id=$1::uuid AND period_id=$2::uuid
		  AND status='active'
		  AND (starts_on IS NULL OR starts_on<=CURRENT_DATE)
		  AND (ends_on IS NULL OR ends_on>=CURRENT_DATE)
		FOR UPDATE
	`, membershipID, scope.PeriodID)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	for rows.Next() {
		var appointmentID string
		if err := rows.Scan(&appointmentID); err != nil {
			_ = rows.Close(); writeError(w, http.StatusServiceUnavailable); return
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close(); writeError(w, http.StatusServiceUnavailable); return
	}
	if err := rows.Close(); err != nil { writeError(w, http.StatusServiceUnavailable); return }

	var before []byte
	var appointmentCount int
	err = tx.QueryRowContext(r.Context(), `
		SELECT COUNT(*),
		       jsonb_build_object('appointments', COALESCE(jsonb_agg(jsonb_build_object(
		         'appointment_id', ap.id::text,
		         'division_id', ap.division_id::text,
		         'position_id', ap.position_id::text,
		         'starts_on', ap.starts_on,
		         'ends_on', ap.ends_on
		        ) ORDER BY ap.id), '[]'::jsonb))
		FROM organization.member_appointments ap
		WHERE ap.membership_id=$1::uuid AND ap.period_id=$2::uuid
		  AND ap.status='active'
		  AND (ap.starts_on IS NULL OR ap.starts_on<=CURRENT_DATE)
		  AND (ap.ends_on IS NULL OR ap.ends_on>=CURRENT_DATE)
	`, membershipID, scope.PeriodID).Scan(&appointmentCount, &before)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if appointmentCount == 0 { writeError(w, http.StatusConflict); return }

	var alreadyPlaced bool
	if err := tx.QueryRowContext(r.Context(), `
		SELECT NOT EXISTS (
		  SELECT 1 FROM organization.member_appointments ap
		  WHERE ap.membership_id=$1::uuid AND ap.period_id=$2::uuid
		    AND ap.status='active'
		    AND (ap.starts_on IS NULL OR ap.starts_on<=CURRENT_DATE)
		    AND (ap.ends_on IS NULL OR ap.ends_on>=CURRENT_DATE)
		    AND ap.division_id IS DISTINCT FROM $3::uuid
		)
	`, membershipID, scope.PeriodID, input.DivisionID).Scan(&alreadyPlaced); err != nil {
		writeError(w, http.StatusServiceUnavailable); return
	}
	if alreadyPlaced { writeError(w, http.StatusConflict); return }

	if _, err := tx.ExecContext(r.Context(), `
		WITH moved AS (
		  UPDATE organization.member_appointments
		  SET status='ended', ends_on=CURRENT_DATE, updated_at=CURRENT_TIMESTAMP
		  WHERE membership_id=$1::uuid AND period_id=$2::uuid
		    AND status='active'
		    AND (starts_on IS NULL OR starts_on<=CURRENT_DATE)
		    AND (ends_on IS NULL OR ends_on>=CURRENT_DATE)
		  RETURNING membership_id,period_id,position_id
		)
		INSERT INTO organization.member_appointments
		  (membership_id,period_id,division_id,position_id,status,starts_on)
		SELECT membership_id,period_id,$3::uuid,position_id,'active',CURRENT_DATE
		FROM moved
	`, membershipID, scope.PeriodID, input.DivisionID); err != nil {
		writeError(w, http.StatusServiceUnavailable); return
	}

	var after []byte
	if err := tx.QueryRowContext(r.Context(), `
		SELECT jsonb_build_object('appointments', COALESCE(jsonb_agg(jsonb_build_object(
		  'appointment_id', ap.id::text,
		  'division_id', ap.division_id::text,
		  'position_id', ap.position_id::text,
		  'starts_on', ap.starts_on,
		  'ends_on', ap.ends_on
		 ) ORDER BY ap.id), '[]'::jsonb))
		FROM organization.member_appointments ap
		WHERE ap.membership_id=$1::uuid AND ap.period_id=$2::uuid
		  AND ap.status='active'
		  AND (ap.starts_on IS NULL OR ap.starts_on<=CURRENT_DATE)
		  AND (ap.ends_on IS NULL OR ap.ends_on>=CURRENT_DATE)
	`, membershipID, scope.PeriodID).Scan(&after); err != nil {
		writeError(w, http.StatusServiceUnavailable); return
	}

	var requestID string
	if err := tx.QueryRowContext(r.Context(), `
		INSERT INTO organization.member_change_requests
		  (membership_id,period_id,submitted_by,requested_changes,reason,requires_approval,status,submitted_at,applied_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,jsonb_build_object('division_id',$4::text),$5,FALSE,'applied',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
		RETURNING id::text
	`, membershipID, scope.PeriodID, actor.ActorUserID, input.DivisionID, input.Reason).Scan(&requestID); err != nil {
		writeError(w, http.StatusServiceUnavailable); return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO organization.member_change_request_events
		  (request_id,actor_user_id,event_type,from_status,to_status,reason,before_values,after_values)
		VALUES ($1::uuid,$2::uuid,'applied',NULL,'applied',$3,$4::jsonb,$5::jsonb)
	`, requestID, actor.ActorUserID, input.Reason, string(before), string(after)); err != nil {
		writeError(w, http.StatusServiceUnavailable); return
	}
	actor.EntityType, actor.EntityID, actor.ReasonCode = "member_change_request", requestID, "division_placement_executed_no_pembina_approval"
	if err := auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil {
		writeError(w, http.StatusServiceUnavailable); return
	}
	if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	writeJSON(w, http.StatusOK, changeRequestResponse{RequestID: requestID, Status: "applied"})
}

func (h *Handler) submitMembershipStatusChange(w http.ResponseWriter, r *http.Request) {
	var input membershipStatusChangeInput
	if err := decodeMutationBody(r, &input); err != nil { writeError(w, http.StatusBadRequest); return }
	value := strings.TrimSpace(input.Status)
	if (value != "inactive" && value != "completed") || !validMutationReason(input.Reason) {
		writeError(w, http.StatusBadRequest); return
	}
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) { writeError(w, http.StatusServiceUnavailable); return }
	memberID := strings.TrimSpace(r.PathValue("memberID"))
	if !validUUID(memberID) { writeError(w, http.StatusNotFound); return }
	actor := auditlog.EventFromContext(r.Context(), "member.change_request.submitted", auditlog.OutcomeSuccess)
	if actor.ActorType != auditlog.ActorUser || !validUUID(actor.ActorUserID) { writeError(w, http.StatusUnauthorized); return }
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	defer func() { _ = tx.Rollback() }()
	if err := lockWritableMemberPeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeMemberPeriodLockError(w, err)
		return
	}
	var membershipID, currentStatus string
	err = tx.QueryRowContext(r.Context(),
		"SELECT ms.id::text,ms.status FROM organization.memberships ms JOIN organization.members m ON m.id=ms.member_id JOIN organization.periods p ON p.id=ms.period_id WHERE m.id=$1::uuid AND ms.period_id=$2::uuid AND m.status='active' AND ms.status='active' AND p.status='active' AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE) AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE) FOR UPDATE OF ms,m",
		memberID, scope.PeriodID).Scan(&membershipID, &currentStatus)
	if errors.Is(err, sql.ErrNoRows) { writeError(w, http.StatusNotFound); return }
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if currentStatus == value { writeError(w, http.StatusConflict); return }
	// A membership may have only one unresolved status transition at a time.
	// The membership row is already locked above; the partial unique index in
	// migration 00017 is the final race-condition guard.
	var pendingStatusRequest bool
	if err := tx.QueryRowContext(r.Context(),
		"SELECT EXISTS (SELECT 1 FROM organization.member_change_requests WHERE membership_id=$1::uuid AND period_id=$2::uuid AND requested_changes ? 'membership_status' AND status IN ('awaiting_approval','needs_revision'))",
		membershipID, scope.PeriodID).Scan(&pendingStatusRequest); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if pendingStatusRequest { writeError(w, http.StatusConflict); return }
	var requestID string
	err = tx.QueryRowContext(r.Context(),
		"INSERT INTO organization.member_change_requests (membership_id,period_id,submitted_by,requested_changes,reason,requires_approval,status,submitted_at) VALUES ($1::uuid,$2::uuid,$3::uuid,jsonb_build_object('membership_status',$4::text),$5,TRUE,'awaiting_approval',CURRENT_TIMESTAMP) RETURNING id::text",
		membershipID, scope.PeriodID, actor.ActorUserID, value, strings.TrimSpace(input.Reason)).Scan(&requestID)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if _, err := tx.ExecContext(r.Context(),
		"INSERT INTO organization.member_change_request_events (request_id,actor_user_id,event_type,from_status,to_status,reason) VALUES ($1::uuid,$2::uuid,'submitted',NULL,'awaiting_approval',$3)",
		requestID, actor.ActorUserID, strings.TrimSpace(input.Reason)); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	actor.EntityType, actor.EntityID, actor.ReasonCode = "member_change_request", requestID, "membership_status_requires_pembina_approval"
	if err := auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	writeJSON(w, http.StatusAccepted, changeRequestResponse{RequestID: requestID, Status: "awaiting_approval"})
}

func (h *Handler) createMemberChangeRequest(w http.ResponseWriter, r *http.Request, field, value, reason string) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) { writeError(w, http.StatusServiceUnavailable); return }
	memberID := strings.TrimSpace(r.PathValue("memberID"))
	if !validUUID(memberID) { writeError(w, http.StatusNotFound); return }
	actor := auditlog.EventFromContext(r.Context(), "member.change.applied", auditlog.OutcomeSuccess)
	if actor.ActorType != auditlog.ActorUser || !validUUID(actor.ActorUserID) { writeError(w, http.StatusUnauthorized); return }

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	defer func() { _ = tx.Rollback() }()
	if err := lockWritableMemberPeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeMemberPeriodLockError(w, err)
		return
	}

	var membershipID, before string
	err = tx.QueryRowContext(r.Context(),
		"SELECT ms.id::text, CASE WHEN $3='full_name' THEN m.full_name ELSE COALESCE(m.member_number,'') END FROM organization.memberships ms JOIN organization.members m ON m.id=ms.member_id JOIN organization.periods p ON p.id=ms.period_id WHERE m.id=$1::uuid AND ms.period_id=$2::uuid AND m.status='active' AND ms.status='active' AND p.status='active' AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE) AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE) FOR UPDATE OF ms,m",
		memberID, scope.PeriodID, field).Scan(&membershipID, &before)
	if errors.Is(err, sql.ErrNoRows) { writeError(w, http.StatusNotFound); return }
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }

	var requestID string
	err = tx.QueryRowContext(r.Context(),
		"INSERT INTO organization.member_change_requests (membership_id,period_id,submitted_by,requested_changes,reason,requires_approval,status,submitted_at,applied_at) VALUES ($1::uuid,$2::uuid,$3::uuid,jsonb_build_object($4::text,$5::text),$6,FALSE,'applied',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP) RETURNING id::text",
		membershipID, scope.PeriodID, actor.ActorUserID, field, value, reason).Scan(&requestID)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }

	switch field {
	case "full_name":
		_, err = tx.ExecContext(r.Context(), "UPDATE organization.members SET full_name=$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", memberID, value)
	case "member_number":
		_, err = tx.ExecContext(r.Context(), "UPDATE organization.members SET member_number=$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid", memberID, value)
	default:
		writeError(w, http.StatusBadRequest); return
	}
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }

	beforeValues, _ := json.Marshal(map[string]string{field: before})
	afterValues, _ := json.Marshal(map[string]string{field: value})
	if _, err := tx.ExecContext(r.Context(),
		"INSERT INTO organization.member_change_request_events (request_id,actor_user_id,event_type,from_status,to_status,reason,before_values,after_values) VALUES ($1::uuid,$2::uuid,'applied',NULL,'applied',$3,$4::jsonb,$5::jsonb)",
		requestID, actor.ActorUserID, reason, string(beforeValues), string(afterValues)); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	actor.EntityType, actor.EntityID, actor.ReasonCode = "member_change_request", requestID, "authorized_direct_mutation"
	if err := auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	writeJSON(w, http.StatusOK, changeRequestResponse{RequestID: requestID, Status: "applied"})
}

func (h *Handler) decideChangeRequest(w http.ResponseWriter, r *http.Request) {
	var input reviewChangeInput
	if err := decodeMutationBody(r, &input); err != nil { writeError(w, http.StatusBadRequest); return }
	input.Decision, input.Reason = strings.TrimSpace(input.Decision), strings.TrimSpace(input.Reason)
	if !validMutationReason(input.Reason) { writeError(w, http.StatusBadRequest); return }
	targetStatus, eventType, action := "", "", ""
	switch input.Decision {
	case "approve": targetStatus, eventType, action = "approved", "approved", "member.change_request.approved"
	case "reject": targetStatus, eventType, action = "rejected", "rejected", "member.change_request.rejected"
	case "needs_revision": targetStatus, eventType, action = "needs_revision", "revision_requested", "member.change_request.revision_requested"
	default: writeError(w, http.StatusBadRequest); return
	}
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !validUUID(requestID) { writeError(w, http.StatusNotFound); return }
	actor := auditlog.EventFromContext(r.Context(), action, auditlog.OutcomeSuccess)
	if actor.ActorType != auditlog.ActorUser || !validUUID(actor.ActorUserID) { writeError(w, http.StatusUnauthorized); return }

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	defer func() { _ = tx.Rollback() }()
	periodID, lockErr := lockChangeRequestWritablePeriod(r.Context(), tx, requestID)
	if lockErr != nil {
		writeMemberPeriodLockError(w, lockErr)
		return
	}
	var submitterID, memberID, currentStatus string
	var requiresApproval bool
	var requestedChanges []byte
	err = tx.QueryRowContext(r.Context(),
		"SELECT cr.submitted_by::text,ms.member_id::text,cr.status,cr.requires_approval,cr.requested_changes FROM organization.member_change_requests cr JOIN organization.memberships ms ON ms.id=cr.membership_id AND ms.period_id=cr.period_id JOIN organization.members m ON m.id=ms.member_id JOIN organization.periods p ON p.id=ms.period_id WHERE cr.id=$1::uuid AND cr.period_id=$2::uuid AND m.status='active' AND p.status='active' AND ms.status='active' AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE) AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE) FOR UPDATE OF cr,ms,m",
		requestID, periodID).Scan(&submitterID, &memberID, &currentStatus, &requiresApproval, &requestedChanges)
	if errors.Is(err, sql.ErrNoRows) { writeError(w, http.StatusNotFound); return }
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if submitterID == actor.ActorUserID || currentStatus != "awaiting_approval" || !requiresApproval { writeError(w, http.StatusConflict); return }

	var changes map[string]string
	decoder := json.NewDecoder(bytes.NewReader(requestedChanges))
	if err := decoder.Decode(&changes); err != nil || len(changes) != 1 { writeError(w, http.StatusConflict); return }
	// Only explicitly designated approval-required fields may be decided here.
	if _, ok := changes["membership_status"]; !ok || len(changes) != 1 {
		writeError(w, http.StatusConflict); return
	}
	var beforeValues, afterValues []byte
	if targetStatus == "approved" {
		value, exists := changes["membership_status"]
		if !exists || (value != "inactive" && value != "completed") {
			writeError(w, http.StatusConflict); return
		}
		var before string
		err = tx.QueryRowContext(r.Context(), "SELECT status FROM organization.memberships WHERE member_id=$1::uuid AND period_id=(SELECT period_id FROM organization.member_change_requests WHERE id=$2::uuid) FOR UPDATE", memberID, requestID).Scan(&before)
		if err == nil {
			_, err = tx.ExecContext(r.Context(), "UPDATE organization.memberships SET status=$2,updated_at=CURRENT_TIMESTAMP WHERE member_id=$1::uuid AND period_id=(SELECT period_id FROM organization.member_change_requests WHERE id=$3::uuid)", memberID, value, requestID)
		}
		if err != nil { writeError(w, http.StatusServiceUnavailable); return }
		field := "membership_status"
		beforeValues, _ = json.Marshal(map[string]string{field: before})
		afterValues, _ = json.Marshal(map[string]string{field: value})
	}
	if _, err := tx.ExecContext(r.Context(),
		"UPDATE organization.member_change_requests SET status=$2::varchar,decision_by=$3::uuid,decision_reason=$4,decided_at=CURRENT_TIMESTAMP,applied_at=CASE WHEN $2::varchar='approved' THEN CURRENT_TIMESTAMP ELSE NULL END,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		requestID, targetStatus, actor.ActorUserID, input.Reason); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if _, err := tx.ExecContext(r.Context(),
		"INSERT INTO organization.member_change_request_events (request_id,actor_user_id,event_type,from_status,to_status,reason) VALUES ($1::uuid,$2::uuid,$3,'awaiting_approval',$4,$5)",
		requestID, actor.ActorUserID, eventType, targetStatus, input.Reason); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if targetStatus == "approved" {
		if _, err := tx.ExecContext(r.Context(),
			"INSERT INTO organization.member_change_request_events (request_id,actor_user_id,event_type,from_status,to_status,before_values,after_values) VALUES ($1::uuid,$2::uuid,'applied','approved','approved',$3::jsonb,$4::jsonb)",
			requestID, actor.ActorUserID, string(beforeValues), string(afterValues)); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	}
	actor.EntityType, actor.EntityID, actor.ReasonCode = "member_change_request", requestID, "pembina_"+input.Decision
	if err := auditlog.NewWriter(tx).Write(r.Context(), actor); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	writeJSON(w, http.StatusOK, changeRequestResponse{RequestID: requestID, Status: targetStatus})
}


func (h *Handler) authenticateMutationActor(w http.ResponseWriter, r *http.Request) (*http.Request, string, bool) {
	cookie, err := r.Cookie(session.CookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		writeError(w, http.StatusUnauthorized)
		return r, "", false
	}
	principal, err := h.sessions.Authenticate(r.Context(), cookie.Value)
	if err != nil {
		if errors.Is(err, session.ErrUnauthenticated) || errors.Is(err, session.ErrInvalidToken) {
			writeError(w, http.StatusUnauthorized)
		} else {
			writeError(w, http.StatusServiceUnavailable)
		}
		return r, "", false
	}
	if !validUUID(principal.UserID) {
		writeError(w, http.StatusUnauthorized)
		return r, "", false
	}
	ctx := auditlog.WithActor(r.Context(), auditlog.Actor{UserID: principal.UserID, Type: auditlog.ActorUser})
	return r.WithContext(ctx), principal.UserID, true
}

 
func (h *Handler) reviseProfileChange(w http.ResponseWriter, r *http.Request) {
	var input profileChangeInput
	if err := decodeMutationBody(r, &input); err != nil { writeError(w,http.StatusBadRequest); return }
	value:=strings.TrimSpace(input.FullName)
	if value=="" || len([]rune(value))>160 || !validMutationReason(input.Reason) {writeError(w,http.StatusBadRequest);return}
	h.reviseMemberChangeRequest(w,r,"full_name",value,strings.TrimSpace(input.Reason))
}

func (h *Handler) reviseNumberChange(w http.ResponseWriter, r *http.Request) {
	var input numberChangeInput
	if err := decodeMutationBody(r, &input); err != nil { writeError(w,http.StatusBadRequest); return }
	value:=strings.TrimSpace(input.MemberNumber)
	if value=="" || len([]rune(value))>50 || !validMutationReason(input.Reason) {writeError(w,http.StatusBadRequest);return}
	h.reviseMemberChangeRequest(w,r,"member_number",value,strings.TrimSpace(input.Reason))
}

func (h *Handler) reviseMemberChangeRequest(w http.ResponseWriter,r *http.Request,field,value,reason string) {
	requestID:=strings.TrimSpace(r.PathValue("requestID"))
	if !validUUID(requestID) {writeError(w,http.StatusNotFound);return}
	actor:=auditlog.EventFromContext(r.Context(),"member.change_request.changes_updated",auditlog.OutcomeSuccess)
	if actor.ActorType!=auditlog.ActorUser || !validUUID(actor.ActorUserID) {writeError(w,http.StatusUnauthorized);return}
	tx,err:=h.db.BeginTx(r.Context(),nil)
	if err!=nil {writeError(w,http.StatusServiceUnavailable);return}
	defer func(){_ = tx.Rollback()}()
	periodID, lockErr := lockChangeRequestWritablePeriod(r.Context(), tx, requestID)
	if lockErr != nil { writeMemberPeriodLockError(w, lockErr); return }
	var submitterID,currentStatus string
	var requestedChanges []byte
	err=tx.QueryRowContext(r.Context(),
		"SELECT cr.submitted_by::text,cr.status,cr.requested_changes FROM organization.member_change_requests cr JOIN organization.memberships ms ON ms.id=cr.membership_id AND ms.period_id=cr.period_id JOIN organization.members m ON m.id=ms.member_id JOIN organization.periods p ON p.id=ms.period_id WHERE cr.id=$1::uuid AND cr.period_id=$2::uuid AND m.status='active' AND ms.status='active' AND p.status='active' AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE) AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE) FOR UPDATE OF cr,ms,m",
		requestID, periodID).Scan(&submitterID,&currentStatus,&requestedChanges)
	if errors.Is(err,sql.ErrNoRows) {writeError(w,http.StatusNotFound);return}
	if err!=nil {writeError(w,http.StatusServiceUnavailable);return}
	if submitterID!=actor.ActorUserID {writeError(w,http.StatusForbidden);return}
	if currentStatus!="needs_revision" {writeError(w,http.StatusConflict);return}
	var changes map[string]string
	if err:=json.Unmarshal(requestedChanges,&changes);err!=nil || len(changes)!=1 {writeError(w,http.StatusConflict);return}
	if _,ok:=changes[field];!ok {writeError(w,http.StatusConflict);return}
	if _,err:=tx.ExecContext(r.Context(),
		"UPDATE organization.member_change_requests SET requested_changes=jsonb_build_object($2::text,$3::text),reason=$4,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		requestID,field,value,reason);err!=nil {writeError(w,http.StatusServiceUnavailable);return}
	if _,err:=tx.ExecContext(r.Context(),
		"INSERT INTO organization.member_change_request_events (request_id,actor_user_id,event_type,from_status,to_status,reason) VALUES ($1::uuid,$2::uuid,'changes_updated','needs_revision','needs_revision',$3)",
		requestID,actor.ActorUserID,reason);err!=nil {writeError(w,http.StatusServiceUnavailable);return}
	actor.EntityType,actor.EntityID,actor.ReasonCode="member_change_request",requestID,"submitter_updated_revised_values"
	if err:=auditlog.NewWriter(tx).Write(r.Context(),actor);err!=nil {writeError(w,http.StatusServiceUnavailable);return}
	if err:=tx.Commit();err!=nil {writeError(w,http.StatusServiceUnavailable);return}
	writeJSON(w,http.StatusOK,changeRequestResponse{RequestID:requestID,Status:"needs_revision"})
}

func (h *Handler) cancelChangeRequest(w http.ResponseWriter, r *http.Request) {
	r, actorID, ok := h.authenticateMutationActor(w, r)
	if !ok { return }
	var input struct { Reason string `json:"reason"` }
	if err := decodeMutationBody(r, &input); err != nil || !validMutationReason(input.Reason) {
		writeError(w, http.StatusBadRequest); return
	}
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !validUUID(requestID) { writeError(w, http.StatusNotFound); return }
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	defer func() { _ = tx.Rollback() }()
	periodID, lockErr := lockChangeRequestWritablePeriod(r.Context(), tx, requestID)
	if lockErr != nil {
		writeMemberPeriodLockError(w, lockErr)
		return
	}
	var submitterID, currentStatus string
	err = tx.QueryRowContext(r.Context(),
		"SELECT cr.submitted_by::text,cr.status FROM organization.member_change_requests cr JOIN organization.memberships ms ON ms.id=cr.membership_id AND ms.period_id=cr.period_id JOIN organization.members m ON m.id=ms.member_id JOIN organization.periods p ON p.id=ms.period_id WHERE cr.id=$1::uuid AND cr.period_id=$2::uuid AND m.status='active' AND p.status='active' AND ms.status='active' AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE) AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE) FOR UPDATE OF cr,ms",
		requestID, periodID).Scan(&submitterID,&currentStatus)
	if errors.Is(err,sql.ErrNoRows) { writeError(w,http.StatusNotFound); return }
	if err != nil { writeError(w,http.StatusServiceUnavailable); return }
	if submitterID != actorID { writeError(w,http.StatusForbidden); return }
	switch currentStatus {
	case "draft","submitted","needs_revision","awaiting_approval":
	default: writeError(w,http.StatusConflict); return
	}
	if _,err:=tx.ExecContext(r.Context(),
		"UPDATE organization.member_change_requests SET status='cancelled',cancelled_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		requestID); err!=nil { writeError(w,http.StatusServiceUnavailable); return }
	if _,err:=tx.ExecContext(r.Context(),
		"INSERT INTO organization.member_change_request_events (request_id,actor_user_id,event_type,from_status,to_status,reason) VALUES ($1::uuid,$2::uuid,'cancelled',$3,'cancelled',$4)",
		requestID,actorID,currentStatus,strings.TrimSpace(input.Reason)); err!=nil { writeError(w,http.StatusServiceUnavailable); return }
	event:=auditlog.EventFromContext(r.Context(),"member.change_request.cancelled",auditlog.OutcomeSuccess)
	event.EntityType,event.EntityID,event.ReasonCode="member_change_request",requestID,"submitter_cancelled"
	if err:=auditlog.NewWriter(tx).Write(r.Context(),event);err!=nil { writeError(w,http.StatusServiceUnavailable); return }
	if err:=tx.Commit();err!=nil { writeError(w,http.StatusServiceUnavailable); return }
	writeJSON(w,http.StatusOK,changeRequestResponse{RequestID:requestID,Status:"cancelled"})
}

func (h *Handler) resubmitProfileChangeRequest(w http.ResponseWriter,r *http.Request) {
	h.resubmitChangeRequest(w,r,"full_name")
}

func (h *Handler) resubmitNumberChangeRequest(w http.ResponseWriter,r *http.Request) {
	h.resubmitChangeRequest(w,r,"member_number")
}
func (h *Handler) reviseMembershipStatusChange(w http.ResponseWriter, r *http.Request) {
	var input membershipStatusChangeInput
	if err := decodeMutationBody(r, &input); err != nil { writeError(w, http.StatusBadRequest); return }
	value := strings.TrimSpace(input.Status)
	if (value != "inactive" && value != "completed") || !validMutationReason(input.Reason) { writeError(w, http.StatusBadRequest); return }
	h.reviseMemberChangeRequest(w, r, "membership_status", value, strings.TrimSpace(input.Reason))
}
func (h *Handler) resubmitMembershipStatusChange(w http.ResponseWriter, r *http.Request) {
	h.resubmitChangeRequest(w, r, "membership_status")
}

func (h *Handler) resubmitChangeRequest(w http.ResponseWriter, r *http.Request, expectedField string) {
	actor := auditlog.EventFromContext(r.Context(),"member.change_request.resubmitted",auditlog.OutcomeSuccess)
	actorID := actor.ActorUserID
	if actor.ActorType != auditlog.ActorUser || !validUUID(actorID) {
		writeError(w,http.StatusUnauthorized)
		return
	}
	var input struct { Reason string `json:"reason"` }
	if err:=decodeMutationBody(r,&input);err!=nil || !validMutationReason(input.Reason) {
		writeError(w,http.StatusBadRequest);return
	}
	requestID:=strings.TrimSpace(r.PathValue("requestID"))
	if !validUUID(requestID) { writeError(w,http.StatusNotFound);return }
	tx,err:=h.db.BeginTx(r.Context(),nil)
	if err!=nil { writeError(w,http.StatusServiceUnavailable);return }
	defer func(){_ = tx.Rollback()}()
	periodID, lockErr := lockChangeRequestWritablePeriod(r.Context(), tx, requestID)
	if lockErr != nil { writeMemberPeriodLockError(w, lockErr); return }
	var submitterID,currentStatus string
	err=tx.QueryRowContext(r.Context(),
		"SELECT cr.submitted_by::text,cr.status FROM organization.member_change_requests cr JOIN organization.memberships ms ON ms.id=cr.membership_id AND ms.period_id=cr.period_id JOIN organization.members m ON m.id=ms.member_id JOIN organization.periods p ON p.id=ms.period_id WHERE cr.id=$1::uuid AND cr.period_id=$2::uuid AND m.status='active' AND ms.status='active' AND p.status='active' AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE) AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE) FOR UPDATE OF cr,ms,m",
		requestID, periodID).Scan(&submitterID,&currentStatus)
	if errors.Is(err,sql.ErrNoRows) {writeError(w,http.StatusNotFound);return}
	if err!=nil {writeError(w,http.StatusServiceUnavailable);return}
	if submitterID!=actorID {writeError(w,http.StatusForbidden);return}
	if currentStatus!="needs_revision" {writeError(w,http.StatusConflict);return}
	var requestedChanges []byte
	if err:=tx.QueryRowContext(r.Context(),"SELECT requested_changes FROM organization.member_change_requests WHERE id=$1::uuid",requestID).Scan(&requestedChanges);err!=nil {writeError(w,http.StatusServiceUnavailable);return}
	var changes map[string]string
	if err:=json.Unmarshal(requestedChanges,&changes);err!=nil || len(changes)!=1 {writeError(w,http.StatusConflict);return}
	if _,ok:=changes[expectedField];!ok {writeError(w,http.StatusConflict);return}
	reason:=strings.TrimSpace(input.Reason)
	if _,err:=tx.ExecContext(r.Context(),
		"UPDATE organization.member_change_requests SET status='awaiting_approval',reason=$2,submitted_at=CURRENT_TIMESTAMP,decision_by=NULL,decision_reason=NULL,decided_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid",
		requestID,reason);err!=nil {writeError(w,http.StatusServiceUnavailable);return}
	if _,err:=tx.ExecContext(r.Context(),
		"INSERT INTO organization.member_change_request_events (request_id,actor_user_id,event_type,from_status,to_status,reason) VALUES ($1::uuid,$2::uuid,'resubmitted','needs_revision','awaiting_approval',$3)",
		requestID,actorID,reason);err!=nil {writeError(w,http.StatusServiceUnavailable);return}
	event:=auditlog.EventFromContext(r.Context(),"member.change_request.resubmitted",auditlog.OutcomeSuccess)
	event.EntityType,event.EntityID,event.ReasonCode="member_change_request",requestID,"submitter_resubmitted"
	if err:=auditlog.NewWriter(tx).Write(r.Context(),event);err!=nil {writeError(w,http.StatusServiceUnavailable);return}
	if err:=tx.Commit();err!=nil {writeError(w,http.StatusServiceUnavailable);return}
	writeJSON(w,http.StatusAccepted,changeRequestResponse{RequestID:requestID,Status:"awaiting_approval"})
}

func decodeMutationBody(r *http.Request, target any) error {
	if r.Body == nil { return errors.New("request body is required") }
	body, err := io.ReadAll(io.LimitReader(r.Body, maxMutationBody+1))
	if err != nil || len(body) == 0 || len(body) > maxMutationBody { return errors.New("request body is invalid") }
	if err := rejectDuplicateMemberJSONKeys(body); err != nil { return err }
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil { return err }
	if decoder.Decode(new(any)) != io.EOF { return errors.New("request body must contain one JSON object") }
	return nil
}

var mutationEmailPattern = regexp.MustCompile(`(?i)[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}`)
var mutationPhonePattern = regexp.MustCompile(`(\+?\d[\d\s().-]{7,}\d)`)

func validMutationReason(reason string) bool {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 10 || len([]rune(reason)) > 500 { return false }
	lower := strings.ToLower(reason)
	if mutationEmailPattern.MatchString(reason) || mutationPhonePattern.MatchString(reason) { return false }
	for _, forbidden := range []string{"password","kata sandi","mfa","recovery code","kode pemulihan","nomor telepon","no. hp","email","alamat"} {
		if strings.Contains(lower, forbidden) { return false }
	}
	return true
}
