package evidenceupload

import (
	"context"
	"database/sql"
	"fmt"
)

// archivePeriodFixtureTx mirrors the production state machine: only an active
// period can be archived. Test-only draft fixtures are promoted after freeing
// the unique active slot; the previous active fixture is left as draft.
func archivePeriodFixture(ctx context.Context, db *sql.DB, periodID string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin archived-period fixture: %w", err)
	}
	if err := archivePeriodFixtureTx(ctx, tx, periodID); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit archived-period fixture: %w", err)
	}
	return nil
}

func archivePeriodFixtureTx(ctx context.Context, tx *sql.Tx, periodID string) error {
	var status string
	if err := tx.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE
	`, periodID).Scan(&status); err != nil {
		return fmt.Errorf("lock test period before archival: %w", err)
	}
	if status == "archived" {
		return nil
	}
	var displacedActiveID sql.NullString
	if status == "draft" {
		// Some test suites share one dedicated database and retain a separate
		// active fixture period. Temporarily move that period to draft inside
		// this transaction, promote the target, then restore it after closure.
		if err := tx.QueryRowContext(ctx, `
			SELECT id::text FROM organization.periods
			WHERE status='active' AND id<>$1::uuid
			ORDER BY starts_on DESC,period_code DESC
			LIMIT 1 FOR UPDATE
		`, periodID).Scan(&displacedActiveID); err != nil && err != sql.ErrNoRows {
			return fmt.Errorf("resolve active period fixture: %w", err)
		}
		if displacedActiveID.Valid {
			if _, err := tx.ExecContext(ctx, `
				UPDATE organization.periods SET status='draft'
				WHERE id=$1::uuid AND status='active'
			`, displacedActiveID.String); err != nil {
				return fmt.Errorf("free active period slot for test fixture: %w", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE organization.periods SET status='active'
			WHERE id=$1::uuid AND status='draft'
		`, periodID); err != nil {
			return fmt.Errorf("activate test period before archival: %w", err)
		}
	} else if status != "active" {
		return fmt.Errorf("test period has unsupported state %q", status)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE organization.periods
		SET status='archived',
		    closed_at=COALESCE(closed_at, clock_timestamp()),
		    closed_by=COALESCE(closed_by, (SELECT id FROM identity.users ORDER BY id LIMIT 1))
		WHERE id=$1::uuid AND status='active'
	`, periodID); err != nil {
		return fmt.Errorf("archive test fixture period: %w", err)
	}
	if displacedActiveID.Valid {
		if _, err := tx.ExecContext(ctx, `
			UPDATE organization.periods SET status='active'
			WHERE id=$1::uuid AND status='draft'
		`, displacedActiveID.String); err != nil {
			return fmt.Errorf("restore active period fixture: %w", err)
		}
	}
	return nil
}
