package evidenceupload

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"unicode"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/evidencescan"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
)

const uploadSessionTTL = 10 * time.Minute
const uploadHeadTimeout = 20 * time.Second
const evidenceScanTimeout = 2 * time.Minute
const finalizationLease = 3 * time.Minute
const evidenceDownloadURLTTL = 2 * time.Minute
const maxConcurrentEvidenceUploads = 4
const evidenceUploadTimeout = 45 * time.Second

var errEvidenceUploadTooLarge = errors.New("evidence upload exceeds the approved size limit")
var errEvidenceUploadEmpty = errors.New("evidence upload is empty")

type Handler struct {
	db *sql.DB
	sessions authz.SessionAuthenticator
	authorization *authz.Service
	originWrap func(http.Handler) http.Handler
	presigner *objectstorage.R2Presigner
	scanner evidencescan.Scanner
	uploadSlots chan struct{}
}

func NewHandler(db *sql.DB, sessions authz.SessionAuthenticator, authorization *authz.Service, originWrap func(http.Handler) http.Handler, presigner *objectstorage.R2Presigner, scanner evidencescan.Scanner) (*Handler, error) {
	if db == nil || sessions == nil || authorization == nil || originWrap == nil {
		return nil, errors.New("evidence upload handler dependencies are required")
	}
	return &Handler{db: db, sessions: sessions, authorization: authorization, originWrap: originWrap, presigner: presigner, scanner: scanner, uploadSlots: make(chan struct{}, maxConcurrentEvidenceUploads)}, nil
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/evidence",
		authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.read", h.requestScope)(http.HandlerFunc(h.listEvidence)))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/evidence",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.create", h.requestScope)(http.HandlerFunc(h.createEvidence))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/evidence/{evidenceID}/upload-sessions",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.create", h.requestScope)(http.HandlerFunc(h.createUploadSession))))
	mux.Handle("PUT /api/v1/operations/evidence-upload-sessions/{sessionID}/content",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.create", h.uploadSessionScope)(http.HandlerFunc(h.uploadContent))))
	mux.Handle("POST /api/v1/operations/evidence-upload-sessions/{sessionID}/uploaded",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.create", h.uploadSessionScope)(http.HandlerFunc(h.confirmUploaded))))
	mux.Handle("POST /api/v1/operations/evidence-upload-sessions/{sessionID}/finalize",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.create", h.uploadSessionScope)(http.HandlerFunc(h.finalizeUpload))))
	mux.Handle("GET /api/v1/operations/evidence-upload-sessions/{sessionID}",
		authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.read", h.uploadSessionScope)(http.HandlerFunc(h.getUploadSession)))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/evidence/{evidenceID}/versions/{versionID}/download",
		authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.read", h.requestScope)(http.HandlerFunc(h.downloadEvidence)))
}

func (h *Handler) requestScope(r *http.Request) (authz.Scope, error) {
	periodID := strings.TrimSpace(r.PathValue("periodID"))
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !validUUID(periodID) || !validUUID(requestID) { return authz.Scope{}, errors.New("invalid fund request scope") }
	var authoritativePeriod string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT period_id::text FROM finance.fund_requests
		WHERE id=$1::uuid AND period_id=$2::uuid
	`, requestID, periodID).Scan(&authoritativePeriod)
	if err != nil { return authz.Scope{}, err }
	return authz.Scope{Type: authz.ScopePeriod, PeriodID: authoritativePeriod}, nil
}

func (h *Handler) uploadSessionScope(r *http.Request) (authz.Scope, error) {
	sessionID := strings.TrimSpace(r.PathValue("sessionID"))
	if !validUUID(sessionID) { return authz.Scope{}, errors.New("invalid upload session ID") }
	var periodID string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT period_id::text FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid
	`, sessionID).Scan(&periodID)
	if err != nil { return authz.Scope{}, err }
	return authz.Scope{Type: authz.ScopePeriod, PeriodID: periodID}, nil
}


var (
	errEvidencePeriodNotFound = errors.New("evidence period not found")
	errEvidencePeriodArchived = errors.New("evidence period is archived")
)

// lockWritableEvidencePeriod establishes the common lock order for evidence
// writes: authoritative period first, then request/evidence/session rows.
func lockEvidencePeriod(ctx context.Context, tx *sql.Tx, periodID string) (string, error) {
	var status string
	err := tx.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errEvidencePeriodNotFound
	}
	if err != nil {
		return "", err
	}
	return status, nil
}

func lockWritableEvidencePeriod(ctx context.Context, tx *sql.Tx, periodID string) error {
	status, err := lockEvidencePeriod(ctx, tx, periodID)
	if err != nil {
		return err
	}
	if status == "archived" {
		return errEvidencePeriodArchived
	}
	return nil
}

func isPeriodSerializationConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40001"
}

func writeEvidencePeriodLockError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errEvidencePeriodNotFound):
		writeError(w, http.StatusNotFound)
	case errors.Is(err, errEvidencePeriodArchived):
		writeError(w, http.StatusConflict)
	case isPeriodSerializationConflict(err):
		writeError(w, http.StatusConflict)
	default:
		writeError(w, http.StatusServiceUnavailable)
	}
}

type createEvidenceRequest struct { Label string `json:"label"` }
type createUploadSessionRequest struct { FileName string `json:"file_name"` }

func (h *Handler) createEvidence(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.presigner == nil { writeError(w, http.StatusServiceUnavailable); return }
	scope, ok := authz.ScopeFromContext(r.Context())
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) || !validUUID(requestID) {
		writeError(w, http.StatusBadRequest); return
	}
	var input createEvidenceRequest
	if !decodeJSON(w, r, &input) { return }
	input.Label = strings.TrimSpace(input.Label)
	if input.Label == "" || len(input.Label) > 240 { writeError(w, http.StatusBadRequest); return }
	event := auditlog.EventFromContext(r.Context(), "finance.evidence.created", auditlog.OutcomeSuccess)
	if event.ActorType != auditlog.ActorUser || !validUUID(event.ActorUserID) { writeError(w, http.StatusUnauthorized); return }

	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	if err := lockWritableEvidencePeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeEvidencePeriodLockError(w, err)
		return
	}
	var evidenceID string
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO finance.fund_request_evidence(fund_request_id,period_id,label,created_by)
		VALUES($1::uuid,$2::uuid,$3,$4::uuid) RETURNING id::text
	`, requestID, scope.PeriodID, input.Label, event.ActorUserID).Scan(&evidenceID)
	if err != nil { writeError(w, http.StatusConflict); return }
	event.EntityType, event.EntityID = "finance_evidence", evidenceID
	if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	writeJSON(w, http.StatusCreated, map[string]string{"id": evidenceID, "label": input.Label})
}

func (h *Handler) createUploadSession(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.presigner == nil { writeError(w, http.StatusServiceUnavailable); return }
	scope, ok := authz.ScopeFromContext(r.Context())
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	evidenceID := strings.TrimSpace(r.PathValue("evidenceID"))
	if !ok || scope.Type != authz.ScopePeriod || !validUUID(scope.PeriodID) || !validUUID(requestID) || !validUUID(evidenceID) {
		writeError(w, http.StatusBadRequest); return
	}
	var input createUploadSessionRequest
	if !decodeJSON(w, r, &input) { return }
	input.FileName = strings.TrimSpace(input.FileName)
	if !validFileName(input.FileName) { writeError(w, http.StatusBadRequest); return }
	event := auditlog.EventFromContext(r.Context(), "finance.evidence.upload_session.created", auditlog.OutcomeSuccess)
	if event.ActorType != auditlog.ActorUser || !validUUID(event.ActorUserID) { writeError(w, http.StatusUnauthorized); return }

	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	if err := lockWritableEvidencePeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeEvidencePeriodLockError(w, err)
		return
	}
	var sessionID, expiresAt string
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO finance.fund_request_evidence_upload_sessions(
			evidence_id,fund_request_id,period_id,storage_object_id,original_file_name,created_by,expires_at
		)
		SELECT e.id,e.fund_request_id,e.period_id,gen_random_uuid(),$4,$5::uuid,CURRENT_TIMESTAMP + INTERVAL '10 minutes'
		FROM finance.fund_request_evidence e
		WHERE e.id=$1::uuid AND e.fund_request_id=$2::uuid AND e.period_id=$3::uuid
		RETURNING id::text,to_char(expires_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`, evidenceID, requestID, scope.PeriodID, input.FileName, event.ActorUserID).Scan(&sessionID, &expiresAt)
	if err != nil { writeError(w, http.StatusConflict); return }

	event.EntityType, event.EntityID = "finance_evidence_upload_session", sessionID
	if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }

	writeJSON(w, http.StatusCreated, map[string]any{
		"id": sessionID, "method": http.MethodPut,
		"upload_path": "/api/v1/operations/evidence-upload-sessions/" + sessionID + "/content",
		"max_bytes": objectstorage.MaxEvidenceFileBytes, "expires_at": expiresAt,
	})
}

// uploadContent accepts the browser body through a hard byte limit, then
// writes it to R2 using server-held credentials. The signed storage URL never
// leaves this process. A session-row lock serializes retries; if storage
// succeeds but the DB commit fails, a retry reconciles the existing object
// by bounded GET and exact byte comparison; the object key is never overwritten.
func (h *Handler) uploadContent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.presigner == nil || h.uploadSlots == nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	sessionID := strings.TrimSpace(r.PathValue("sessionID"))
	event := auditlog.EventFromContext(r.Context(), "finance.evidence.upload.completed", auditlog.OutcomeSuccess)
	if !validUUID(sessionID) || event.ActorType != auditlog.ActorUser || !validUUID(event.ActorUserID) {
		writeError(w, http.StatusNotFound)
		return
	}

	select {
	case h.uploadSlots <- struct{}{}:
		defer func() { <-h.uploadSlots }()
	case <-r.Context().Done():
		writeError(w, http.StatusRequestTimeout)
		return
	}

	var preflightOwner, preflightState, preflightPeriodID string
	var preflightExpired bool
	if err := h.db.QueryRowContext(r.Context(), `
		SELECT created_by::text,state,expires_at<=clock_timestamp(),period_id::text
		FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid
	`, sessionID).Scan(&preflightOwner,&preflightState,&preflightExpired,&preflightPeriodID); err != nil || preflightOwner != event.ActorUserID || !validUUID(preflightPeriodID) {
		writeError(w, http.StatusNotFound)
		return
	}
	if preflightState != "created" {
		writeError(w, http.StatusConflict)
		return
	}
	if preflightExpired {
		event.Action, event.Outcome, event.ReasonCode = "finance.evidence.upload.expired", auditlog.OutcomeFailure, "upload_session_expired"
		if err := h.finishUploadSession(r.Context(), sessionID, event.ActorUserID, "expired", "upload_session_expired", event); err != nil {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		writeError(w, http.StatusGone)
		return
	}

	body, readErr := readEvidenceUploadBody(w, r)
	if readErr != nil {
		if errors.Is(readErr, errEvidenceUploadTooLarge) || errors.Is(readErr, errEvidenceUploadEmpty) {
			code := "empty_object"
			status := http.StatusUnprocessableEntity
			if errors.Is(readErr, errEvidenceUploadTooLarge) {
				code, status = "file_too_large", http.StatusRequestEntityTooLarge
			}
			event.Action, event.Outcome, event.ReasonCode = "finance.evidence.upload.rejected", auditlog.OutcomeFailure, code
			if err := h.finishUploadSession(r.Context(), sessionID, event.ActorUserID, "rejected", code, event); err != nil {
				writeError(w, http.StatusServiceUnavailable)
				return
			}
			writeError(w, status)
			return
		}
		writeError(w, http.StatusBadRequest)
		return
	}

	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	if err := lockWritableEvidencePeriod(r.Context(), tx, preflightPeriodID); err != nil {
		writeEvidencePeriodLockError(w, err)
		return
	}

	var evidenceID, requestID, periodID, objectID, ownerID, state, requestStatus, requestEvidenceStatus string
	var expired bool
	err = tx.QueryRowContext(r.Context(), `
		SELECT s.evidence_id::text,s.fund_request_id::text,s.period_id::text,
		       s.storage_object_id::text,s.created_by::text,s.state,
		       s.expires_at<=clock_timestamp(),r.status,r.evidence_status
		FROM finance.fund_request_evidence_upload_sessions s
		JOIN finance.fund_requests r ON r.id=s.fund_request_id AND r.period_id=s.period_id
		WHERE s.id=$1::uuid
		FOR UPDATE OF s,r
	`, sessionID).Scan(&evidenceID,&requestID,&periodID,&objectID,&ownerID,&state,&expired,&requestStatus,&requestEvidenceStatus)
	scope, scoped := authz.ScopeFromContext(r.Context())
	if err != nil || ownerID != event.ActorUserID || periodID != preflightPeriodID || !scoped || scope.Type != authz.ScopePeriod ||
		scope.PeriodID != periodID || !validUUID(evidenceID) || !validUUID(requestID) {
		writeError(w, http.StatusNotFound)
		return
	}
	event.EntityType, event.EntityID = "finance_evidence_upload_session", sessionID
	if state != "created" {
		writeError(w, http.StatusConflict)
		return
	}
	if expired {
		event.Action, event.Outcome, event.ReasonCode = "finance.evidence.upload.expired", auditlog.OutcomeFailure, "upload_session_expired"
		if err := tx.QueryRowContext(r.Context(), `UPDATE finance.fund_request_evidence_upload_sessions SET state='expired',failure_code='upload_session_expired' WHERE id=$1::uuid RETURNING id::text`, sessionID).Scan(new(string)); err != nil {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }
		writeError(w, http.StatusGone)
		return
	}
	if (requestStatus != "draft" && requestStatus != "revision_required") || requestEvidenceStatus != "waiting_for_evidence" {
		event.Action, event.Outcome, event.ReasonCode = "finance.evidence.upload.denied", auditlog.OutcomeFailure, "request_not_waiting_for_evidence"
		if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil { writeError(w, http.StatusServiceUnavailable); return }
		if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }
		writeError(w, http.StatusConflict)
		return
	}

	putCtx, cancel := context.WithTimeout(r.Context(), evidenceUploadTimeout)
	putErr := putEvidenceObjectWriteOnce(putCtx, h.presigner, http.DefaultClient, objectID, body)
	cancel()
	if putErr != nil {
		event.Action, event.Outcome, event.ReasonCode = "finance.evidence.upload.failed", auditlog.OutcomeFailure, "storage_unavailable"
		if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil { writeError(w, http.StatusServiceUnavailable); return }
		if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }
		writeError(w, http.StatusServiceUnavailable)
		return
	}

	result, err := tx.ExecContext(r.Context(), `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state='uploaded',uploaded_at=clock_timestamp()
		WHERE id=$1::uuid AND created_by=$2::uuid AND state='created' AND expires_at>clock_timestamp()
	`, sessionID, event.ActorUserID)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	affected, err := result.RowsAffected()
	if err != nil || affected != 1 { writeError(w, http.StatusConflict); return }
	if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	writeJSON(w, http.StatusOK, map[string]string{"id": sessionID, "state": "uploaded"})
}

func readEvidenceUploadBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	if r.ContentLength > objectstorage.MaxEvidenceFileBytes {
		return nil, errEvidenceUploadTooLarge
	}
	r.Body = http.MaxBytesReader(w, r.Body, objectstorage.MaxEvidenceFileBytes+1)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return nil, errEvidenceUploadTooLarge
		}
		return nil, err
	}
	if int64(len(body)) > objectstorage.MaxEvidenceFileBytes {
		return nil, errEvidenceUploadTooLarge
	}
	if len(body) == 0 {
		return nil, errEvidenceUploadEmpty
	}
	return body, nil
}

// confirmUploaded is retained only for server-side reconciliation of a session
// whose R2 write may have succeeded before a database commit failure. HEAD is
// only an existence/size preflight; finalization must still GET bounded bytes,
// derive MIME/SHA-256, and run the malware scanner.
func (h *Handler) confirmUploaded(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.presigner == nil { writeError(w, http.StatusServiceUnavailable); return }
	sessionID := strings.TrimSpace(r.PathValue("sessionID"))
	event := auditlog.EventFromContext(r.Context(), "finance.evidence.uploaded", auditlog.OutcomeSuccess)
	if !validUUID(sessionID) || event.ActorType != auditlog.ActorUser || !validUUID(event.ActorUserID) {
		writeError(w, http.StatusNotFound); return
	}

	var objectID, ownerID, state, periodID string
	var expired bool
	err := h.db.QueryRowContext(r.Context(), `
		SELECT storage_object_id::text,created_by::text,state,expires_at<=clock_timestamp(),period_id::text
		FROM finance.fund_request_evidence_upload_sessions
		WHERE id=$1::uuid
	`, sessionID).Scan(&objectID, &ownerID, &state, &expired, &periodID)
	if err != nil || ownerID != event.ActorUserID { writeError(w, http.StatusNotFound); return }
	if state == "uploaded" {
		writeJSON(w, http.StatusOK, map[string]string{"id":sessionID,"state":"uploaded"})
		return
	}
	if state != "created" { writeError(w, http.StatusConflict); return }

	if expired {
		event.Action, event.Outcome, event.ReasonCode = "finance.evidence.upload.expired", auditlog.OutcomeFailure, "upload_session_expired"
		if err := h.finishUploadSession(r.Context(), sessionID, event.ActorUserID, "expired", "upload_session_expired", event); err != nil {
			writeError(w, http.StatusServiceUnavailable); return
		}
		writeError(w, http.StatusGone); return
	}

	ctx, cancel := context.WithTimeout(r.Context(), uploadHeadTimeout)
	defer cancel()
	metadata, err := h.presigner.HeadObject(ctx, http.DefaultClient, objectID, time.Minute)
	if err != nil {
		if errors.Is(err, objectstorage.ErrObjectNotFound) { writeError(w, http.StatusConflict); return }
		writeError(w, http.StatusServiceUnavailable); return
	}
	if metadata.ContentLength == 0 {
		event.Action = "finance.evidence.upload.rejected"
		event.Outcome = auditlog.OutcomeFailure
		event.ReasonCode = "empty_object"
		if err := h.finishUploadSession(r.Context(), sessionID, event.ActorUserID, "rejected", "empty_object", event); err != nil {
			writeError(w, http.StatusServiceUnavailable); return
		}
		writeError(w, http.StatusUnprocessableEntity); return
	}
	if metadata.ContentLength > objectstorage.MaxEvidenceFileBytes {
		event.Action = "finance.evidence.upload.rejected"
		event.Outcome = auditlog.OutcomeFailure
		event.ReasonCode = "file_too_large"
		if err := h.finishUploadSession(r.Context(), sessionID, event.ActorUserID, "rejected", "file_too_large", event); err != nil {
			writeError(w, http.StatusServiceUnavailable); return
		}
		writeError(w, http.StatusRequestEntityTooLarge); return
	}

	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	if err := lockWritableEvidencePeriod(r.Context(), tx, periodID); err != nil {
		writeEvidencePeriodLockError(w, err)
		return
	}
	result, err := tx.ExecContext(r.Context(), `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state='uploaded',uploaded_at=clock_timestamp()
		WHERE id=$1::uuid AND created_by=$2::uuid AND state='created'
		  AND expires_at>clock_timestamp()
	`, sessionID, event.ActorUserID)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	affected, err := result.RowsAffected()
	if err != nil || affected != 1 { writeError(w, http.StatusConflict); return }
	event.EntityType, event.EntityID = "finance_evidence_upload_session", sessionID
	if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	writeJSON(w, http.StatusOK, map[string]string{"id":sessionID,"state":"uploaded"})
}

// finishUploadSession records a terminal pre-scan failure. Terminal session
// rows are immutable by database trigger and retain their opaque object key.
func (h *Handler) finishUploadSession(ctx context.Context, sessionID, actorID, state, failureCode string, event auditlog.Event) error {
	var periodID string
	if err := h.db.QueryRowContext(ctx, `
		SELECT period_id::text FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid
	`, sessionID).Scan(&periodID); err != nil {
		return fmt.Errorf("resolve upload session period: %w", err)
	}
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { return fmt.Errorf("begin upload session terminal transaction: %w", err) }
	defer tx.Rollback()
	if err := lockWritableEvidencePeriod(ctx, tx, periodID); err != nil {
		return fmt.Errorf("lock upload session period: %w", err)
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state=$3,uploaded_at=NULL,failure_code=$4
		WHERE id=$1::uuid AND created_by=$2::uuid AND state IN ('created','uploaded')
	`, sessionID, actorID, state, failureCode)
	if err != nil { return fmt.Errorf("record upload session terminal state: %w", err) }
	affected, err := result.RowsAffected()
	if err != nil || affected != 1 { return errors.New("upload session state changed concurrently") }
	event.EntityType, event.EntityID = "finance_evidence_upload_session", sessionID
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil { return fmt.Errorf("audit upload session terminal state: %w", err) }
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit upload session terminal state: %w", err) }
	return nil
}

// finalizeUpload verifies exact bytes from private R2, scans them, and atomically
// persists immutable version metadata, the system scanner verdict, and session
// completion. A missing scanner always fails closed.
func (h *Handler) finalizeUpload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.presigner == nil || h.scanner == nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	sessionID := strings.TrimSpace(r.PathValue("sessionID"))
	event := auditlog.EventFromContext(r.Context(), "finance.evidence.finalization.started", auditlog.OutcomeSuccess)
	if !validUUID(sessionID) || event.ActorType != auditlog.ActorUser || !validUUID(event.ActorUserID) {
		writeError(w, http.StatusNotFound)
		return
	}

	var evidenceID, requestID, periodID, objectID, fileName, ownerID, state string
	var expired, finalizationLeaseExpired bool
	var currentToken sql.NullString
	err := h.db.QueryRowContext(r.Context(), `
		SELECT evidence_id::text,fund_request_id::text,period_id::text,
		       storage_object_id::text,original_file_name,created_by::text,state,
		       expires_at<=clock_timestamp(),finalization_token::text,
	       COALESCE(finalization_lease_until<=clock_timestamp(),false)
		FROM finance.fund_request_evidence_upload_sessions
		WHERE id=$1::uuid
	`, sessionID).Scan(&evidenceID,&requestID,&periodID,&objectID,&fileName,&ownerID,&state,&expired,&currentToken,&finalizationLeaseExpired)
	if err != nil || ownerID != event.ActorUserID {
		writeError(w, http.StatusNotFound)
		return
	}
	if expired {
		event.Action, event.Outcome, event.ReasonCode = "finance.evidence.finalization.expired", auditlog.OutcomeFailure, "upload_session_expired"
		var expireErr error
		if state == "finalizing" {
			if !finalizationLeaseExpired || !currentToken.Valid { writeError(w, http.StatusConflict); return }
			expireErr = h.finishFinalization(r.Context(), sessionID, currentToken.String, event, func(tx *sql.Tx) error {
				result, err := tx.ExecContext(r.Context(), `UPDATE finance.fund_request_evidence_upload_sessions SET state='expired',failure_code='upload_session_expired',finalization_token=NULL,finalization_lease_until=NULL,finalization_started_at=NULL WHERE id=$1::uuid AND state='finalizing' AND finalization_token=$2::uuid`, sessionID, currentToken.String)
				if err != nil { return err }; affected, err := result.RowsAffected(); if err == nil && affected != 1 { return errors.New("finalization lease was lost") }; return err
			})
		} else {
			expireErr = h.finishUploadSession(r.Context(), sessionID, event.ActorUserID, "expired", "upload_session_expired", event)
		}
		if expireErr != nil { writeError(w, http.StatusServiceUnavailable); return }
		writeError(w, http.StatusGone)
		return
	}
	if state == "completed" {
		writeJSON(w, http.StatusOK, map[string]string{"id":sessionID,"state":"completed"})
		return
	}
	if state != "uploaded" && state != "finalizing" {
		writeError(w, http.StatusConflict)
		return
	}

	token, err := newUUID()
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	leaseTx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	defer leaseTx.Rollback()
	if err := lockWritableEvidencePeriod(r.Context(), leaseTx, periodID); err != nil {
		writeEvidencePeriodLockError(w, err)
		return
	}
	var lockedOwner string
	if err := leaseTx.QueryRowContext(r.Context(), `
		SELECT created_by::text FROM finance.fund_request_evidence_upload_sessions
		WHERE id=$1::uuid AND period_id=$2::uuid
		  AND (state='uploaded' OR (state='finalizing' AND finalization_lease_until<=clock_timestamp()))
		  AND expires_at>clock_timestamp()
		FOR UPDATE
	`, sessionID, periodID).Scan(&lockedOwner); err != nil || lockedOwner != event.ActorUserID {
		writeError(w, http.StatusConflict)
		return
	}
	result, err := leaseTx.ExecContext(r.Context(), `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state='finalizing',finalization_token=$2::uuid,
		    finalization_lease_until=clock_timestamp()+INTERVAL '3 minutes',
		    finalization_started_at=clock_timestamp()
		WHERE id=$1::uuid AND created_by=$3::uuid AND period_id=$4::uuid AND (
		  state='uploaded' OR (state='finalizing' AND finalization_lease_until<=clock_timestamp())
		) AND expires_at>clock_timestamp()
	`, sessionID, token, event.ActorUserID, periodID)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	affected, err := result.RowsAffected()
	if err != nil || affected != 1 { writeError(w, http.StatusConflict); return }
	if err := leaseTx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }

	scanCtx, cancel := context.WithTimeout(r.Context(), evidenceScanTimeout)
	verified, scanErr := evidencescan.HeadInspectApprovedEvidenceAndScan(
		scanCtx, h.presigner, http.DefaultClient, objectID, time.Minute, time.Minute, h.scanner,
	)
	cancel()
	if scanErr != nil {
		if isRejectedEvidenceContent(scanErr) {
			event.Action, event.Outcome, event.ReasonCode = "finance.evidence.finalization.rejected", auditlog.OutcomeFailure, evidenceFailureCode(scanErr)
			if err := h.finishFinalization(r.Context(), sessionID, token, event, func(tx *sql.Tx) error {
				result, err := tx.ExecContext(r.Context(), `
					UPDATE finance.fund_request_evidence_upload_sessions
					SET state='rejected',failure_code=$3,finalization_token=NULL,finalization_lease_until=NULL,finalization_started_at=NULL
					WHERE id=$1::uuid AND state='finalizing' AND finalization_token=$2::uuid
				`, sessionID, token, event.ReasonCode)
				if err != nil { return err }
				affected, err := result.RowsAffected()
				if err == nil && affected != 1 { return errors.New("finalization lease was lost") }
				return err
			}); err != nil { writeError(w, http.StatusServiceUnavailable); return }
			writeError(w, http.StatusUnprocessableEntity)
			return
		}
		// Scanner/network failures are retryable: release the lease but never
		// convert an unavailable or incomplete scan into a rejection or clean result.
		event.Action, event.Outcome, event.ReasonCode = "finance.evidence.finalization.failed", auditlog.OutcomeFailure, "verification_unavailable"
		if err := h.releaseFinalizationLease(r.Context(), sessionID, token, event); err != nil {
			writeError(w, http.StatusServiceUnavailable); return
		}
		writeError(w, http.StatusServiceUnavailable)
		return
	}

	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	periodStatus, err := lockEvidencePeriod(r.Context(), tx, periodID)
	if err != nil {
		writeEvidencePeriodLockError(w, err)
		return
	}
	var persistedToken, sessionState string
	var finalizationStartedAt sql.NullTime
	if err := tx.QueryRowContext(r.Context(), `
		SELECT finalization_token::text,state,finalization_started_at
		FROM finance.fund_request_evidence_upload_sessions
		WHERE id=$1::uuid AND period_id=$2::uuid
		FOR UPDATE
	`, sessionID, periodID).Scan(&persistedToken, &sessionState, &finalizationStartedAt); err != nil ||
		persistedToken != token || sessionState != "finalizing" ||
		(periodStatus == "archived" && !finalizationStartedAt.Valid) {
		writeError(w, http.StatusConflict)
		return
	}
	var requestStatus, requestEvidenceStatus string
	if err := tx.QueryRowContext(r.Context(), `
		SELECT status,evidence_status FROM finance.fund_requests
		WHERE id=$1::uuid AND period_id=$2::uuid FOR UPDATE
	`, requestID, periodID).Scan(&requestStatus, &requestEvidenceStatus); err != nil {
		writeError(w, http.StatusConflict); return
	}
	if (requestStatus != "draft" && requestStatus != "revision_required") || requestEvidenceStatus != "waiting_for_evidence" {
		_ = tx.Rollback()
		event.Action, event.Outcome, event.ReasonCode = "finance.evidence.finalization.denied", auditlog.OutcomeFailure, "request_not_waiting_for_evidence"
		if err := h.releaseFinalizationLease(r.Context(), sessionID, token, event); err != nil { writeError(w, http.StatusServiceUnavailable); return }
		writeError(w, http.StatusConflict); return
	}
	var lockedID string
	if err := tx.QueryRowContext(r.Context(), `
		SELECT id::text FROM finance.fund_request_evidence
		WHERE id=$1::uuid AND fund_request_id=$2::uuid AND period_id=$3::uuid FOR UPDATE
	`, evidenceID, requestID, periodID).Scan(&lockedID); err != nil {
		writeError(w, http.StatusConflict); return
	}
	var versionNumber int
	if err := tx.QueryRowContext(r.Context(), `
		SELECT COALESCE(MAX(version_number),0)+1
		FROM finance.fund_request_evidence_versions WHERE evidence_id=$1::uuid
	`, evidenceID).Scan(&versionNumber); err != nil {
		writeError(w, http.StatusServiceUnavailable); return
	}
	var versionID string
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO finance.fund_request_evidence_versions(
			evidence_id,fund_request_id,period_id,version_number,storage_object_id,
			original_file_name,media_type,byte_size,checksum_sha256,uploaded_by
		) VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5::uuid,$6,$7,$8,$9,$10::uuid)
		RETURNING id::text
	`, evidenceID,requestID,periodID,versionNumber,objectID,fileName,
		verified.Content.MediaType,verified.Content.Size,verified.Content.SHA256,event.ActorUserID).Scan(&versionID)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if err := evidencescan.RecordTerminalResult(r.Context(), tx, versionID, verified.Verdict); err != nil {
		writeError(w, http.StatusServiceUnavailable); return
	}

	event.EntityType, event.EntityID = "finance_evidence_version", versionID
	if verified.Verdict == evidencescan.VerdictClean {
		event.Action, event.Outcome, event.ReasonCode = "finance.evidence.finalization.completed", auditlog.OutcomeSuccess, ""
		var result sql.Result
		result, err = tx.ExecContext(r.Context(), `
			UPDATE finance.fund_request_evidence_upload_sessions
			SET state='completed',completed_version_id=$3::uuid,
			    finalization_token=NULL,finalization_lease_until=NULL,finalization_started_at=NULL
			WHERE id=$1::uuid AND state='finalizing' AND finalization_token=$2::uuid
		`, sessionID,token,versionID)
		if err == nil {
			var affected int64
			affected, err = result.RowsAffected()
			if err == nil && affected != 1 { err = errors.New("finalization lease was lost") }
		}
	} else {
		event.Action, event.Outcome, event.ReasonCode = "finance.evidence.finalization.rejected", auditlog.OutcomeFailure, "malware_detected"
		var result sql.Result
		result, err = tx.ExecContext(r.Context(), `
			UPDATE finance.fund_request_evidence_upload_sessions
			SET state='rejected',failure_code='malware_detected',
			    finalization_token=NULL,finalization_lease_until=NULL,finalization_started_at=NULL
			WHERE id=$1::uuid AND state='finalizing' AND finalization_token=$2::uuid
		`, sessionID,token)
		if err == nil {
			var affected int64
			affected, err = result.RowsAffected()
			if err == nil && affected != 1 { err = errors.New("finalization lease was lost") }
		}
	}
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil {
		writeError(w, http.StatusServiceUnavailable); return
	}
	if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if verified.Verdict == evidencescan.VerdictRejected {
		writeJSON(w, http.StatusOK, map[string]string{"id":sessionID,"state":"rejected"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id":sessionID,"state":"completed","version_id":versionID})
}

func lockFinalizationSession(ctx context.Context, tx *sql.Tx, sessionID, token string, allowInFlightAfterArchive bool) (string, error) {
	var periodID string
	if err := queryFinalizationPeriod(ctx, tx, sessionID, &periodID); err != nil {
		return "", err
	}
	periodStatus, err := lockEvidencePeriod(ctx, tx, periodID)
	if err != nil {
		return "", err
	}
	var persistedToken, state string
	var startedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `
		SELECT finalization_token::text,state,finalization_started_at
		FROM finance.fund_request_evidence_upload_sessions
		WHERE id=$1::uuid AND period_id=$2::uuid
		FOR UPDATE
	`, sessionID, periodID).Scan(&persistedToken, &state, &startedAt)
	if err != nil {
		return "", err
	}
	if state != "finalizing" || persistedToken != token {
		return "", errors.New("finalization lease is not valid")
	}
	// Only a terminal result from the exact lease started before archival may
	// finish after closure. Releasing a lease would make it retryable business
	// work, so release remains forbidden once the period is archived.
	if periodStatus == "archived" && (!allowInFlightAfterArchive || !startedAt.Valid) {
		return "", errEvidencePeriodArchived
	}
	if periodStatus != "archived" && periodStatus != "active" && periodStatus != "draft" {
		return "", errEvidencePeriodArchived
	}
	return periodID, nil
}

func queryFinalizationPeriod(ctx context.Context, tx *sql.Tx, sessionID string, periodID *string) error {
	return tx.QueryRowContext(ctx, `
		SELECT period_id::text FROM finance.fund_request_evidence_upload_sessions WHERE id=$1::uuid
	`, sessionID).Scan(periodID)
}

func (h *Handler) finishFinalization(ctx context.Context, sessionID, token string, event auditlog.Event, mutate func(*sql.Tx) error) error {
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { return err }
	defer tx.Rollback()
	if _, err := lockFinalizationSession(ctx, tx, sessionID, token, true); err != nil { return err }
	if err := mutate(tx); err != nil { return err }
	event.EntityType, event.EntityID = "finance_evidence_upload_session", sessionID
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil { return err }
	return tx.Commit()
}

func (h *Handler) releaseFinalizationLease(ctx context.Context, sessionID, token string, event auditlog.Event) error {
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { return err }
	defer tx.Rollback()
	if _, err := lockFinalizationSession(ctx, tx, sessionID, token, false); err != nil { return err }
	result, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state='uploaded',finalization_token=NULL,finalization_lease_until=NULL,finalization_started_at=NULL
		WHERE id=$1::uuid AND state='finalizing' AND finalization_token=$2::uuid
	`, sessionID, token)
	if err != nil { return err }
	if affected, err := result.RowsAffected(); err != nil || affected != 1 { return errors.New("finalization lease was lost") }
	event.EntityType, event.EntityID = "finance_evidence_upload_session", sessionID
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil { return err }
	return tx.Commit()
}

func isRejectedEvidenceContent(err error) bool {
	return errors.Is(err, objectstorage.ErrEmptyObject) ||
		errors.Is(err, objectstorage.ErrObjectTooLarge) ||
		errors.Is(err, objectstorage.ErrMediaTypeRejected)
}

func evidenceFailureCode(err error) string {
	switch {
	case errors.Is(err, objectstorage.ErrEmptyObject): return "empty_object"
	case errors.Is(err, objectstorage.ErrObjectTooLarge): return "file_too_large"
	default: return "unsupported_or_malformed_content"
	}
}

func newUUID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil { return "", err }
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(value[:])
	return encoded[:8]+"-"+encoded[8:12]+"-"+encoded[12:16]+"-"+encoded[16:20]+"-"+encoded[20:], nil
}

func (h *Handler) getUploadSession(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	sessionID := strings.TrimSpace(r.PathValue("sessionID"))
	event := auditlog.EventFromContext(r.Context(), "finance.evidence.upload_session.read", auditlog.OutcomeSuccess)
	if !validUUID(sessionID) || event.ActorType != auditlog.ActorUser || !validUUID(event.ActorUserID) {
		writeError(w, http.StatusNotFound); return
	}
	var state, expiresAt, createdAt string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT state,to_char(expires_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		       to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM finance.fund_request_evidence_upload_sessions
		WHERE id=$1::uuid AND created_by=$2::uuid
	`, sessionID, event.ActorUserID).Scan(&state, &expiresAt, &createdAt)
	if err != nil { writeError(w, http.StatusNotFound); return }
	writeJSON(w, http.StatusOK, map[string]string{"id": sessionID, "state": state, "expires_at": expiresAt, "created_at": createdAt})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	body, err := io.ReadAll(r.Body)
	if err != nil { writeError(w, http.StatusBadRequest); return false }
	if err := rejectDuplicateEvidenceJSONKeys(body); err != nil { writeError(w, http.StatusBadRequest); return false }
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil { writeError(w, http.StatusBadRequest); return false }
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) { writeError(w, http.StatusBadRequest); return false }
	return true
}

func rejectDuplicateEvidenceJSONKeys(body []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := consumeEvidenceJSONValue(decoder); err != nil { return err }
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil { return errors.New("request must contain one JSON value") }
		return err
	}
	return nil
}

func canonicalEvidenceJSONKey(key string) string {
	var builder strings.Builder
	for _, current := range key {
		canonical := current
		for folded := unicode.SimpleFold(current); folded != current; folded = unicode.SimpleFold(folded) {
			if folded < canonical { canonical = folded }
		}
		builder.WriteRune(canonical)
	}
	return builder.String()
}

func consumeEvidenceJSONValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil { return err }
	delimiter, ok := token.(json.Delim)
	if !ok { return nil }
	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil { return err }
			key, ok := keyToken.(string)
			if !ok { return errors.New("JSON object key must be a string") }
			foldedKey := canonicalEvidenceJSONKey(key)
			if _, exists := seen[foldedKey]; exists { return errors.New("duplicate JSON object key") }
			seen[foldedKey] = struct{}{}
			if err := consumeEvidenceJSONValue(decoder); err != nil { return err }
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim('}') { return errors.New("malformed JSON object") }
	case '[':
		for decoder.More() {
			if err := consumeEvidenceJSONValue(decoder); err != nil { return err }
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim(']') { return errors.New("malformed JSON array") }
	default:
		return errors.New("unexpected JSON delimiter")
	}
	return nil
}

func validFileName(value string) bool {
	if value == "" || len(value) > 255 || value == "." || value == ".." { return false }
	for _, r := range value {
		if r == '/' || r == '\\' || unicode.IsControl(r) { return false }
	}
	return true
}

func validUUID(value string) bool {
	if len(value) != 36 { return false }
	for i, c := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 { if c != '-' { return false }; continue }
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) { return false }
	}
	return true
}

func writeError(w http.ResponseWriter, status int) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "request could not be completed"})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
