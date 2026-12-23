package authz

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestChecklistTemplateInstantiationRespectsPeriodLifecycle(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	createFixture := func(label string) (periodID, prokerID, templateID string) {
		t.Helper()
		suffix := fmt.Sprintf("cl_%d", time.Now().UnixNano())
		if err := f.db.QueryRowContext(ctx, `
			INSERT INTO organization.periods (period_code, name, starts_on, status)
			VALUES ($1, $1, CURRENT_DATE, 'draft')
			RETURNING id::text
		`, suffix).Scan(&periodID); err != nil {
			t.Fatalf("create %s period: %v", label, err)
		}
		if err := f.db.QueryRowContext(ctx, `
			INSERT INTO operations.prokers (period_id, code, title, created_by)
			VALUES ($1::uuid, $2, 'Checklist lock test Proker', $3::uuid)
			RETURNING id::text
		`, periodID, suffix, f.userID).Scan(&prokerID); err != nil {
			t.Fatalf("create %s Proker: %v", label, err)
		}
		if err := f.db.QueryRowContext(ctx, `
			INSERT INTO operations.proker_checklist_templates
				(period_id, template_key, version_number, name, status, created_by)
			VALUES ($1::uuid, $2, 1, 'Checklist lock test template', 'draft', $3::uuid)
			RETURNING id::text
		`, periodID, suffix, f.userID).Scan(&templateID); err != nil {
			t.Fatalf("create %s published template: %v", label, err)
		}
		if _, err := f.db.ExecContext(ctx, `
			INSERT INTO operations.proker_checklist_template_items
				(template_id, period_id, item_key, title)
			VALUES ($1::uuid, $2::uuid, 'one', 'First checklist item')
		`, templateID, periodID); err != nil {
			t.Fatalf("create %s template item: %v", label, err)
		}
		if _, err := f.db.ExecContext(ctx, `
			UPDATE operations.proker_checklist_templates
			SET status='published', published_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid
		`, templateID); err != nil {
			t.Fatalf("publish %s template: %v", label, err)
		}
		return periodID, prokerID, templateID
	}

	_, writableProkerID, writableTemplateID := createFixture("checklist_writable")
	var created int
	if err := f.db.QueryRowContext(ctx, `
		SELECT operations.instantiate_proker_checklist_template($1::uuid, $2::uuid, $3::uuid)
	`, writableProkerID, writableTemplateID, f.userID).Scan(&created); err != nil {
		t.Fatalf("instantiate template in draft period: %v", err)
	}
	if created != 1 {
		t.Fatalf("created checklist item count=%d, want 1", created)
	}

	closedPeriodID, closedProkerID, closedTemplateID := createFixture("checklist_archived")
	if _, err := f.db.ExecContext(ctx, `
		UPDATE organization.periods SET status='archived' WHERE id=$1::uuid
	`, closedPeriodID); err != nil {
		t.Fatalf("archive checklist period: %v", err)
	}
	if err := f.db.QueryRowContext(ctx, `
		SELECT operations.instantiate_proker_checklist_template($1::uuid, $2::uuid, $3::uuid)
	`, closedProkerID, closedTemplateID, f.userID).Scan(&created); err == nil {
		t.Fatal("expected checklist instantiation in archived period to fail")
	}

	var itemCount int
	if err := f.db.QueryRowContext(ctx, `
		SELECT count(*) FROM operations.proker_checklist_items WHERE proker_id=$1::uuid
	`, closedProkerID).Scan(&itemCount); err != nil {
		t.Fatalf("count checklist items after denied instantiation: %v", err)
	}
	if itemCount != 0 {
		t.Fatalf("archived Proker checklist item count=%d, want 0", itemCount)
	}
}

func TestPublishedChecklistTemplateItemsAreImmutableAtDatabaseBoundary(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("immut_%d", time.Now().UnixNano())

	var periodID, draftTemplateID, publishedTemplateID, draftItemID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.periods (period_code, name, starts_on, status)
		VALUES ($1, $1, CURRENT_DATE, 'draft')
		RETURNING id::text
	`, suffix).Scan(&periodID); err != nil {
		t.Fatalf("create period: %v", err)
	}
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO operations.proker_checklist_templates
			(period_id, template_key, version_number, name, status, created_by)
		VALUES ($1::uuid, $2, 1, 'Draft template', 'draft', $3::uuid)
		RETURNING id::text
	`, periodID, suffix+"_draft", f.userID).Scan(&draftTemplateID); err != nil {
		t.Fatalf("create draft template: %v", err)
	}
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO operations.proker_checklist_templates
			(period_id, template_key, version_number, name, status, created_by, published_at)
		VALUES ($1::uuid, $2, 1, 'Published template', 'published', $3::uuid, CURRENT_TIMESTAMP)
		RETURNING id::text
	`, periodID, suffix+"_published", f.userID).Scan(&publishedTemplateID); err != nil {
		t.Fatalf("create published template: %v", err)
	}
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO operations.proker_checklist_template_items
			(template_id, period_id, item_key, title)
		VALUES ($1::uuid, $2::uuid, 'draft_item', 'Draft item')
		RETURNING id::text
	`, draftTemplateID, periodID).Scan(&draftItemID); err != nil {
		t.Fatalf("create draft template item: %v", err)
	}

	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO operations.proker_checklist_template_items
			(template_id, period_id, item_key, title)
		VALUES ($1::uuid, $2::uuid, 'late_insert', 'Must be rejected')
	`, publishedTemplateID, periodID); err == nil {
		t.Fatal("expected direct insert into published template to be rejected")
	}

	if _, err := f.db.ExecContext(ctx, `
		UPDATE operations.proker_checklist_template_items
		SET template_id=$1::uuid
		WHERE id=$2::uuid
	`, publishedTemplateID, draftItemID); err == nil {
		t.Fatal("expected moving a draft item into a published template to be rejected")
	}

	var retainedTemplateID string
	if err := f.db.QueryRowContext(ctx, `
		SELECT template_id::text FROM operations.proker_checklist_template_items WHERE id=$1::uuid
	`, draftItemID).Scan(&retainedTemplateID); err != nil {
		t.Fatalf("read retained draft item: %v", err)
	}
	if retainedTemplateID != draftTemplateID {
		t.Fatalf("draft item template_id=%s, want original %s", retainedTemplateID, draftTemplateID)
	}

	if _, err := f.db.ExecContext(ctx, `
		UPDATE operations.proker_checklist_templates
		SET status='published', published_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid
	`, draftTemplateID); err != nil {
		t.Fatalf("publish draft template: %v", err)
	}

	if _, err := f.db.ExecContext(ctx, `
		UPDATE operations.proker_checklist_template_items
		SET title='Tampered published item'
		WHERE id=$1::uuid
	`, draftItemID); err == nil {
		t.Fatal("expected update of published template item to be rejected")
	}
	if _, err := f.db.ExecContext(ctx, `
		DELETE FROM operations.proker_checklist_template_items WHERE id=$1::uuid
	`, draftItemID); err == nil {
		t.Fatal("expected delete of published template item to be rejected")
	}
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO operations.proker_checklist_template_items
			(template_id, period_id, item_key, title)
		VALUES ($1::uuid, $2::uuid, 'late_insert_after_publish', 'Must be rejected')
	`, draftTemplateID, periodID); err == nil {
		t.Fatal("expected insert into newly published template to be rejected")
	}

	if _, err := f.db.ExecContext(ctx, `
		UPDATE operations.proker_checklist_templates
		SET status='retired'
		WHERE id=$1::uuid
	`, draftTemplateID); err != nil {
		t.Fatalf("retire published template: %v", err)
	}
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO operations.proker_checklist_template_items
			(template_id, period_id, item_key, title)
		VALUES ($1::uuid, $2::uuid, 'late_insert_after_retirement', 'Must be rejected')
	`, draftTemplateID, periodID); err == nil {
		t.Fatal("expected insert into retired template to be rejected")
	}
}
