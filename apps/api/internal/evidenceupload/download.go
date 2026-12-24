package evidenceupload

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

func (h *Handler) downloadEvidence(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.presigner == nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	scope, ok := authz.ScopeFromContext(r.Context())
	periodID := strings.TrimSpace(r.PathValue("periodID"))
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	evidenceID := strings.TrimSpace(r.PathValue("evidenceID"))
	versionID := strings.TrimSpace(r.PathValue("versionID"))
	if !ok || scope.Type != authz.ScopePeriod || scope.PeriodID != periodID ||
		!validUUID(periodID) || !validUUID(requestID) || !validUUID(evidenceID) || !validUUID(versionID) {
		writeError(w, http.StatusNotFound)
		return
	}

	event := auditlog.EventFromContext(r.Context(), "finance.evidence.download_url.issued", auditlog.OutcomeSuccess)
	if event.ActorType != auditlog.ActorUser || !validUUID(event.ActorUserID) {
		writeError(w, http.StatusNotFound)
		return
	}

	var objectID, fileName, mediaType string
	var byteSize int64
	err := h.db.QueryRowContext(r.Context(), `
		SELECT v.storage_object_id::text,v.original_file_name,v.media_type,v.byte_size
		FROM finance.fund_request_evidence_versions v
		JOIN finance.fund_request_evidence e
		  ON e.id=v.evidence_id AND e.fund_request_id=v.fund_request_id AND e.period_id=v.period_id
		JOIN finance.fund_requests request
		  ON request.id=v.fund_request_id AND request.period_id=v.period_id
		WHERE v.id=$1::uuid AND v.evidence_id=$2::uuid
		  AND v.fund_request_id=$3::uuid AND v.period_id=$4::uuid
		  AND v.scan_status='clean'
	`, versionID, evidenceID, requestID, periodID).Scan(&objectID, &fileName, &mediaType, &byteSize)
	if err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound)
		} else {
			writeError(w, http.StatusServiceUnavailable)
		}
		return
	}

	signed, err := h.presigner.PresignDownload(objectID, evidenceDownloadURLTTL)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	event.EntityType, event.EntityID = "finance_evidence_version", versionID
	if err := auditlog.NewWriter(h.db).Write(r.Context(), event); err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	writeJSON(w, http.StatusOK, map[string]any{
		"download_url": signed.URL,
		"method": signed.Method,
		"expires_at": signed.ExpiresAt.UTC().Format(time.RFC3339),
		"file_name": fileName,
		"media_type": mediaType,
		"byte_size": byteSize,
	})
}
