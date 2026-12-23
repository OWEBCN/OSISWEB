package authz

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestArchivedOrganizationPeriodCannotBeReopened(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	periodCode := fmt.Sprintf("period_final_%d", time.Now().UnixNano())
	var periodID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.periods (period_code, name, starts_on, status)
		VALUES ($1, 'Finality integration test period', CURRENT_DATE, 'draft')
		RETURNING id::text
	`, periodCode).Scan(&periodID); err != nil {
		t.Fatalf("create draft period: %v", err)
	}

	if _, err := f.db.ExecContext(ctx, `
		UPDATE organization.periods
		SET status='archived'
		WHERE id=$1::uuid
	`, periodID); err != nil {
		t.Fatalf("archive test period: %v", err)
	}

	for _, nextStatus := range []string{"active", "draft"} {
		if _, err := f.db.ExecContext(ctx, `
			UPDATE organization.periods
			SET status=$2
			WHERE id=$1::uuid
		`, periodID, nextStatus); err == nil {
			t.Errorf("archived period must reject transition to %q", nextStatus)
		}
	}

	var status string
	if err := f.db.QueryRowContext(ctx, `
		SELECT status FROM organization.periods WHERE id=$1::uuid
	`, periodID).Scan(&status); err != nil {
		t.Fatalf("read archived period status: %v", err)
	}
	if status != "archived" {
		t.Fatalf("period status after rejected reopen attempts=%q, want archived", status)
	}
}
