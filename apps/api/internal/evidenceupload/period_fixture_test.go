package evidenceupload

import (
	"context"
	"database/sql"
	"fmt"
)

func archivePeriodFixture(ctx context.Context, db *sql.DB, periodID string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil { return fmt.Errorf("begin archived-period fixture: %w", err) }
	if err := archivePeriodFixtureTx(ctx, tx, periodID); err != nil { _ = tx.Rollback(); return err }
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit archived-period fixture: %w", err) }
	return nil
}

func archivePeriodFixtureTx(ctx context.Context, tx *sql.Tx, periodID string) error {
	if _, err := tx.ExecContext(ctx, "ALTER TABLE organization.periods DISABLE TRIGGER periods_closure_metadata_guard"); err != nil {
		return fmt.Errorf("disable closeout guard for legacy test fixture: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE organization.periods
		SET status='archived',
		    closed_at=COALESCE(closed_at, clock_timestamp()),
		    closed_by=COALESCE(closed_by, (SELECT id FROM identity.users ORDER BY id LIMIT 1))
		WHERE id=$1::uuid
	`, periodID); err != nil {
		_, _ = tx.ExecContext(ctx, "ALTER TABLE organization.periods ENABLE TRIGGER periods_closure_metadata_guard")
		return fmt.Errorf("archive test fixture period: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "ALTER TABLE organization.periods ENABLE TRIGGER periods_closure_metadata_guard"); err != nil {
		return fmt.Errorf("re-enable closeout guard after test fixture: %w", err)
	}
	return nil
}
