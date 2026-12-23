package evidencescan

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

const ScannerActorLabel = "finance-evidence-scanner"

var ErrScanResultAlreadyRecorded = errors.New("evidence scan result is missing or already terminal")

// RecordTerminalResult changes one pending evidence version to clean or
// rejected. A PostgreSQL trigger appends the matching immutable system audit
// event in the same statement transaction, including for direct SQL updates.
// Callers MUST roll back if this function returns an error and MUST commit
// only after all surrounding work succeeds. It does not create a user, grant
// permissions, or authorize evidence access.
func RecordTerminalResult(ctx context.Context, tx *sql.Tx, versionID string, verdict Verdict) error {
	if ctx == nil {
		return ErrInvalidInput
	}
	if !validEvidenceUUID(versionID) {
		return errors.New("evidence version ID must be a UUID")
	}
	if verdict != VerdictClean && verdict != VerdictRejected {
		return ErrInvalidVerdict
	}
	if tx == nil {
		return errors.New("evidence scan database transaction is required")
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("evidence scan persistence context: %w", err)
	}

	var persistedID string
	err := tx.QueryRowContext(ctx, `
		UPDATE finance.fund_request_evidence_versions
		SET scan_status=$2,
		    scanned_by=NULL,
		    scanned_actor_type='system',
		    scanned_actor_label=$3,
		    scanned_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid AND scan_status='pending'
		RETURNING id::text
	`, versionID, string(verdict), ScannerActorLabel).Scan(&persistedID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrScanResultAlreadyRecorded
	}
	if err != nil {
		return fmt.Errorf("record terminal evidence scan result: %w", err)
	}
	return nil
}

func validEvidenceUUID(value string) bool {
	if strings.TrimSpace(value) != value || len(value) != 36 {
		return false
	}
	for i, c := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
