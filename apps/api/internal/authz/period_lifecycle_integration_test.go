package authz

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"
)


func TestArchivedOrganizationPeriodCannotBeInserted(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	for _, withMetadata := range []bool{false, true} {
		name := "without closure metadata"
		if withMetadata {
			name = "with forged closure metadata"
		}
		t.Run(name, func(t *testing.T) {
			code := fmt.Sprintf("pi_%t_%d", withMetadata, time.Now().UnixNano())
			var err error
			if withMetadata {
				_, err = f.db.ExecContext(ctx, `
					INSERT INTO organization.periods(
						period_code,name,starts_on,status,closed_at,closed_by
					) VALUES($1,'Directly inserted archived period',CURRENT_DATE,'archived',clock_timestamp(),$2::uuid)
				`, code, f.userID)
			} else {
				_, err = f.db.ExecContext(ctx, `
					INSERT INTO organization.periods(period_code,name,starts_on,status)
					VALUES($1,'Directly inserted archived period',CURRENT_DATE,'archived')
				`, code)
			}
			if err == nil {
				t.Fatal("database allowed a new period to be inserted directly as archived")
			}
			if !strings.Contains(err.Error(), "must be created without archived status") {
				t.Fatalf("archived INSERT failed for an unexpected reason, not the lifecycle guard: %v", err)
			}

			var count int
			if err := f.db.QueryRowContext(ctx,
				"SELECT COUNT(*) FROM organization.periods WHERE period_code=$1", code,
			).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatalf("rejected archived insert left %d persisted rows", count)
			}
		})
	}
}


func TestArchivedOrganizationPeriodCannotBeDeleted(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	if _, err := f.db.ExecContext(ctx, `
		UPDATE organization.periods
		SET status='archived', closed_at=clock_timestamp(), closed_by=$2::uuid
		WHERE id=$1::uuid AND status='active'
	`, f.periodID, f.userID); err != nil {
		t.Fatalf("archive active fixture period: %v", err)
	}

	if _, err := f.db.ExecContext(ctx, "DELETE FROM organization.periods WHERE id=$1::uuid", f.periodID); err == nil {
		t.Fatal("database allowed an archived period to be deleted")
	} else if !strings.Contains(err.Error(), "archived organization periods are final and cannot be deleted") {
		t.Fatalf("archived DELETE failed for an unexpected reason, not the lifecycle guard: %v", err)
	}

	var status string
	var closedAt sql.NullTime
	var closedBy sql.NullString
	if err := f.db.QueryRowContext(ctx, `
		SELECT status,closed_at,closed_by::text
		FROM organization.periods WHERE id=$1::uuid
	`, f.periodID).Scan(&status, &closedAt, &closedBy); err != nil {
		t.Fatalf("read archived period after rejected delete: %v", err)
	}
	if status != "archived" || !closedAt.Valid || !closedBy.Valid {
		t.Fatalf("archived period after rejected delete status=%q closed_at_valid=%v closed_by_valid=%v", status, closedAt.Valid, closedBy.Valid)
	}
}


func TestArchivedOrganizationPeriodsCannotBeTruncated(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	if _, err := f.db.ExecContext(ctx, `
		UPDATE organization.periods
		SET status='archived', closed_at=clock_timestamp(), closed_by=$2::uuid
		WHERE id=$1::uuid AND status='active'
	`, f.periodID, f.userID); err != nil {
		t.Fatalf("archive active fixture period: %v", err)
	}

	if _, err := f.db.ExecContext(ctx, "TRUNCATE TABLE organization.periods CASCADE"); err == nil {
		t.Fatal("database allowed archived period history to be truncated")
	} else if !strings.Contains(err.Error(), "periods containing archived rows cannot be truncated") {
		t.Fatalf("TRUNCATE failed for an unexpected reason, not the lifecycle guard: %v", err)
	}

	var status string
	var closedAt sql.NullTime
	var closedBy sql.NullString
	if err := f.db.QueryRowContext(ctx, `
		SELECT status,closed_at,closed_by::text
		FROM organization.periods WHERE id=$1::uuid
	`, f.periodID).Scan(&status, &closedAt, &closedBy); err != nil {
		t.Fatalf("read archived period after rejected TRUNCATE: %v", err)
	}
	if status != "archived" || !closedAt.Valid || !closedBy.Valid {
		t.Fatalf("archived period after rejected TRUNCATE status=%q closed_at_valid=%v closed_by_valid=%v", status, closedAt.Valid, closedBy.Valid)
	}
}

func TestArchivedOrganizationPeriodCannotBeReopened(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	draftCode := fmt.Sprintf("period_draft_%d", time.Now().UnixNano())
	var draftID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.periods (period_code, name, starts_on, status)
		VALUES ($1, 'Draft period must not close', CURRENT_DATE, 'draft')
		RETURNING id::text
	`, draftCode).Scan(&draftID); err != nil {
		t.Fatalf("create draft period: %v", err)
	}
	if _, err := f.db.ExecContext(ctx, "UPDATE organization.periods SET status='archived' WHERE id=$1::uuid", draftID); err == nil {
		t.Fatal("database allowed draft period to be closed")
	}

	// Supplying otherwise valid closure metadata must not let a direct SQL
	// writer bypass the active-only state transition enforced by the API.
	if _, err := f.db.ExecContext(ctx, `
		UPDATE organization.periods
		SET status='archived', closed_at=clock_timestamp(), closed_by=$2::uuid
		WHERE id=$1::uuid
	`, draftID, f.userID); err == nil {
		t.Fatal("database allowed draft period to be archived with forged closure metadata")
	}
	var draftStatus string
	if err := f.db.QueryRowContext(ctx, "SELECT status FROM organization.periods WHERE id=$1::uuid", draftID).Scan(&draftStatus); err != nil {
		t.Fatal(err)
	}
	if draftStatus != "draft" {
		t.Fatalf("rejected draft archival changed state to %q", draftStatus)
	}

	periodID := f.periodID
	if _, err := f.db.ExecContext(ctx, `
		UPDATE organization.periods
		SET status='archived', closed_at=clock_timestamp(), closed_by=$2::uuid
		WHERE id=$1::uuid AND status='active'
	`, periodID, f.userID); err != nil {
		t.Fatalf("archive active test period with closure metadata: %v", err)
	}

	for _, nextStatus := range []string{"active", "draft"} {
		if _, err := f.db.ExecContext(ctx, `
			UPDATE organization.periods SET status=$2 WHERE id=$1::uuid
		`, periodID, nextStatus); err == nil {
			t.Errorf("archived period must reject transition to %q", nextStatus)
		}
	}
	if _, err := f.db.ExecContext(ctx, `
		UPDATE organization.periods SET closed_at=clock_timestamp() WHERE id=$1::uuid
	`, periodID); err == nil {
		t.Error("archived period allowed closure metadata to change")
	}
	var status string
	if err := f.db.QueryRowContext(ctx, "SELECT status FROM organization.periods WHERE id=$1::uuid", periodID).Scan(&status); err != nil {
		t.Fatalf("read archived period status: %v", err)
	}
	if status != "archived" {
		t.Fatalf("period status after rejected reopen attempts=%q, want archived", status)
	}
}
