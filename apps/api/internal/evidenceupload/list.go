package evidenceupload

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type evidenceVersionRead struct {
	ID             string  `json:"id"`
	VersionNumber  int     `json:"version_number"`
	FileName       string  `json:"original_file_name"`
	MediaType      string  `json:"media_type"`
	ByteSize       int64   `json:"byte_size"`
	ScanStatus     string  `json:"scan_status"`
	UploadedAt     string  `json:"uploaded_at"`
	ScannedAt      *string `json:"scanned_at,omitempty"`
}

type evidenceItemRead struct {
	ID        string                `json:"id"`
	Label     string                `json:"label"`
	CreatedAt string                `json:"created_at"`
	Versions  []evidenceVersionRead `json:"versions"`
}

// listEvidence returns only request-bound evidence metadata. Storage object IDs,
// checksums, presigned URLs, and file bytes are deliberately excluded.
func (h *Handler) listEvidence(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scope, ok := authz.ScopeFromContext(r.Context())
	periodID := strings.TrimSpace(r.PathValue("periodID"))
	requestID := strings.TrimSpace(r.PathValue("requestID"))
	if !ok || scope.Type != authz.ScopePeriod || scope.PeriodID != periodID ||
		!validUUID(periodID) || !validUUID(requestID) {
		writeError(w, http.StatusNotFound)
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT e.id::text,e.label,e.created_at::text,
		       v.id::text,v.version_number,v.original_file_name,v.media_type,
		       v.byte_size,v.scan_status,v.uploaded_at::text,v.scanned_at::text
		FROM finance.fund_request_evidence e
		LEFT JOIN finance.fund_request_evidence_versions v
		  ON v.evidence_id=e.id AND v.fund_request_id=e.fund_request_id AND v.period_id=e.period_id
		WHERE e.fund_request_id=$1::uuid AND e.period_id=$2::uuid
		ORDER BY e.created_at DESC,e.id,v.version_number DESC
		LIMIT 500
	`, requestID, periodID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()

	items := make([]evidenceItemRead, 0)
	for rows.Next() {
		var evidenceID, label, createdAt string
		var versionID, fileName, mediaType, scanStatus, uploadedAt, scannedAt sql.NullString
		var versionNumber sql.NullInt64
		var byteSize sql.NullInt64
		if err := rows.Scan(&evidenceID, &label, &createdAt, &versionID, &versionNumber,
			&fileName, &mediaType, &byteSize, &scanStatus, &uploadedAt, &scannedAt); err != nil {
			writeError(w, http.StatusServiceUnavailable)
			return
		}
		if len(items) == 0 || items[len(items)-1].ID != evidenceID {
			items = append(items, evidenceItemRead{ID: evidenceID, Label: label, CreatedAt: createdAt, Versions: make([]evidenceVersionRead, 0)})
		}
		if versionID.Valid {
			version := evidenceVersionRead{
				ID: versionID.String, VersionNumber: int(versionNumber.Int64),
				FileName: fileName.String, MediaType: mediaType.String,
				ByteSize: byteSize.Int64, ScanStatus: scanStatus.String, UploadedAt: uploadedAt.String,
			}
			if scannedAt.Valid {
				value := scannedAt.String
				version.ScannedAt = &value
			}
			items[len(items)-1].Versions = append(items[len(items)-1].Versions, version)
		}
	}
	if rows.Err() != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "limit": 500})
}
