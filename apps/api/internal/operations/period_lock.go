package operations

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
)

var (
	errWritablePeriodNotFound = errors.New("period not found")
	errWritablePeriodArchived = errors.New("checklist period is archived")
)

// lockWritablePeriod serializes period-bound business writes with period
// archival. Draft periods remain writable to preserve existing preparation
// workflows; only archived periods are immutable.
func lockWritablePeriod(ctx context.Context, tx *sql.Tx, periodID string) error {
	var status string
	err := tx.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return errWritablePeriodNotFound
	}
	if err != nil {
		return err
	}
	if status == "archived" {
		return errWritablePeriodArchived
	}
	return nil
}

func lockWritableProject(ctx context.Context, tx *sql.Tx, projectID string) (string, bool, error) {
	var periodID string
	if err := tx.QueryRowContext(ctx, `SELECT period_id::text FROM operations.prokers WHERE id=$1::uuid`, projectID).Scan(&periodID); err != nil { return "", false, err }
	if err := lockWritablePeriod(ctx, tx, periodID); err != nil { return "", false, err }
	var lockedPeriodID string
	var approved bool
	if err := tx.QueryRowContext(ctx, `SELECT period_id::text, workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`, projectID).Scan(&lockedPeriodID, &approved); err != nil { return "", false, err }
	if lockedPeriodID != periodID { return "", false, errors.New("proker period changed while acquiring period lock") }
	return periodID, approved, nil
}

func writeWritablePeriodLockError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, errWritablePeriodNotFound):
		writeOperationsError(w, http.StatusNotFound)
	case errors.Is(err, errWritablePeriodArchived):
		writeOperationsError(w, http.StatusConflict)
	default:
		writeOperationsError(w, http.StatusServiceUnavailable)
	}
	return true
}
