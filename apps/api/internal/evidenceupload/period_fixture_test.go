package evidenceupload

import (
	"context"
	"database/sql"
	"fmt"
)

// archivePeriodFixtureTx mirrors the production state machine: only an active
// period can be archived. Test-only draft fixtures are promoted after freeing
// the unique active slot; the previous active fixture is left as draft.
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
	if status == "draft" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE organization.periods SET status='draft'
			WHERE status='active' AND id<>$1::uuid
		`, periodID); err != nil {
			return fmt.Errorf("free active period slot for test fixture: %w", err)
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
	return nil
}
