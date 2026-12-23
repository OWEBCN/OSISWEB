package operations

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
)

var (
	errWritablePeriodNotFound = errors.New("checklist period not found")
	errWritablePeriodArchived = errors.New("checklist period is archived")
)

// lockWritablePeriod serializes period-bound checklist writes with period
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
