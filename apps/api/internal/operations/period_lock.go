package operations

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
)

var (
	errChecklistPeriodNotFound = errors.New("checklist period not found")
	errChecklistPeriodArchived = errors.New("checklist period is archived")
)

// lockChecklistPeriod serializes period-bound checklist writes with period
// archival. Draft periods remain writable to preserve existing preparation
// workflows; only archived periods are immutable.
func lockChecklistPeriod(ctx context.Context, tx *sql.Tx, periodID string) error {
	var status string
	err := tx.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return errChecklistPeriodNotFound
	}
	if err != nil {
		return err
	}
	if status == "archived" {
		return errChecklistPeriodArchived
	}
	return nil
}

func writeChecklistPeriodLockError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, errChecklistPeriodNotFound):
		writeOperationsError(w, http.StatusNotFound)
	case errors.Is(err, errChecklistPeriodArchived):
		writeOperationsError(w, http.StatusConflict)
	default:
		writeOperationsError(w, http.StatusServiceUnavailable)
	}
	return true
}
