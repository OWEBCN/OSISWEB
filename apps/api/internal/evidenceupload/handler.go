package evidenceupload

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
)

const uploadSessionTTL = 10 * time.Minute
const uploadHeadTimeout = 20 * time.Second

type Handler struct {
	db *sql.DB
	sessions authz.SessionAuthenticator
	authorization *authz.Service
	originWrap func(http.Handler) http.Handler
	presigner *objectstorage.R2Presigner
}

func NewHandler(db *sql.DB, sessions authz.SessionAuthenticator, authorization *authz.Service, originWrap func(http.Handler) http.Handler, presigner *objectstorage.R2Presigner) (*Handler, error) {
	if db == nil || sessions == nil || authorization == nil || originWrap == nil {
		return nil, errors.New("evidence upload handler dependencies are required")
	}
	return &Handler{db: db, sessions: sessions, authorization: authorization, originWrap: originWrap, presigner: presigner}, nil
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/evidence",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.create", h.requestScope)(http.HandlerFunc(h.createEvidence))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/evidence/{evidenceID}/upload-sessions",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.create", h.requestScope)(http.HandlerFunc(h.createUploadSession))))
	mux.Handle("POST /api/v1/operations/evidence-upload-sessions/{sessionID}/uploaded",
		h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.create", h.uploadSessionScope)(http.HandlerFunc(h.confirmUploaded))))
	mux.Handle("GET /api/v1/operations/evidence-upload-sessions/{sessionID}",
		authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.read", h.uploadSessionScope)(http.HandlerFunc(h.getUploadSession)))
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

type createEvidenceRequest struct { Label string `json:"label"` }
type createUploadSessionRequest struct { FileName string `json:"file_name"` }

func (h *Handler) createEvidence(w http.ResponseWriter, r *http.Request) {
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
	var sessionID, objectID, expiresAt string
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO finance.fund_request_evidence_upload_sessions(
			evidence_id,fund_request_id,period_id,storage_object_id,original_file_name,created_by,expires_at
		)
		SELECT e.id,e.fund_request_id,e.period_id,gen_random_uuid(),$4,$5::uuid,CURRENT_TIMESTAMP + INTERVAL '10 minutes'
		FROM finance.fund_request_evidence e
		WHERE e.id=$1::uuid AND e.fund_request_id=$2::uuid AND e.period_id=$3::uuid
		RETURNING id::text,storage_object_id::text,to_char(expires_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`, evidenceID, requestID, scope.PeriodID, input.FileName, event.ActorUserID).Scan(&sessionID, &objectID, &expiresAt)
	if err != nil { writeError(w, http.StatusConflict); return }

	signed, err := h.presigner.PresignUpload(objectID, uploadSessionTTL)
	if err != nil { writeError(w, http.StatusServiceUnavailable); return }
	event.EntityType, event.EntityID = "finance_evidence_upload_session", sessionID
	if err := auditlog.NewWriter(tx).Write(r.Context(), event); err != nil { writeError(w, http.StatusServiceUnavailable); return }
	if err := tx.Commit(); err != nil { writeError(w, http.StatusServiceUnavailable); return }

	writeJSON(w, http.StatusCreated, map[string]any{
		"id": sessionID, "method": signed.Method, "upload_url": signed.URL,
		"required_headers": signed.RequiredHeaders, "expires_at": expiresAt,
		"url_expires_at": signed.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

// confirmUploaded confirms that the browser's write-once PUT reached the private
// bucket. HEAD metadata is only an existence/size preflight; finalization must
// still GET bounded bytes, derive MIME/SHA-256, and run the malware scanner.
func (h *Handler) confirmUploaded(w http.ResponseWriter, r *http.Request) {
	if h.presigner == nil { writeError(w, http.StatusServiceUnavailable); return }
	sessionID := strings.TrimSpace(r.PathValue("sessionID"))
	event := auditlog.EventFromContext(r.Context(), "finance.evidence.uploaded", auditlog.OutcomeSuccess)
	if !validUUID(sessionID) || event.ActorType != auditlog.ActorUser || !validUUID(event.ActorUserID) {
		writeError(w, http.StatusNotFound); return
	}

	var objectID, ownerID, state string
	var expired bool
	err := h.db.QueryRowContext(r.Context(), `
		SELECT storage_object_id::text,created_by::text,state,expires_at<=clock_timestamp()
		FROM finance.fund_request_evidence_upload_sessions
		WHERE id=$1::uuid
	`, sessionID).Scan(&objectID, &ownerID, &state, &expired)
	if err != nil || ownerID != event.ActorUserID { writeError(w, http.StatusNotFound); return }
	if state == "uploaded" {
		writeJSON(w, http.StatusOK, map[string]string{"id":sessionID,"state":"uploaded"})
		return
	}
	if state != "created" { writeError(w, http.StatusConflict); return }

	if expired {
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
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { return fmt.Errorf("begin upload session terminal transaction: %w", err) }
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `
		UPDATE finance.fund_request_evidence_upload_sessions
		SET state=$3,uploaded_at=clock_timestamp(),failure_code=$4
		WHERE id=$1::uuid AND created_by=$2::uuid AND state='created'
	`, sessionID, actorID, state, failureCode)
	if err != nil { return fmt.Errorf("record upload session terminal state: %w", err) }
	affected, err := result.RowsAffected()
	if err != nil || affected != 1 { return errors.New("upload session state changed concurrently") }
	event.EntityType, event.EntityID = "finance_evidence_upload_session", sessionID
	if err := auditlog.NewWriter(tx).Write(ctx, event); err != nil { return fmt.Errorf("audit upload session terminal state: %w", err) }
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit upload session terminal state: %w", err) }
	return nil
}

func (h *Handler) getUploadSession(w http.ResponseWriter, r *http.Request) {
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
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil { writeError(w, http.StatusBadRequest); return false }
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) { writeError(w, http.StatusBadRequest); return false }
	return true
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
