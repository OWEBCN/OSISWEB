-- +goose Up
-- Published and retired checklist template versions, including their items,
-- must remain immutable even through direct SQL writes. Serialize item writes
-- with the parent template row so publication cannot race an item mutation.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION operations.reject_published_checklist_template_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  template_status VARCHAR(16);
BEGIN
  IF TG_TABLE_NAME = 'proker_checklist_templates' THEN
    IF OLD.status IN ('published','retired') THEN
      -- Retirement is the only permitted metadata transition for a published
      -- version; its identity, descriptive fields and publication timestamp stay fixed.
      IF TG_OP = 'UPDATE'
         AND OLD.status = 'published' AND NEW.status = 'retired'
         AND (NEW.id, NEW.period_id, NEW.template_key, NEW.version_number,
              NEW.name, NEW.description, NEW.created_by, NEW.created_at, NEW.published_at)
             IS NOT DISTINCT FROM
             (OLD.id, OLD.period_id, OLD.template_key, OLD.version_number,
              OLD.name, OLD.description, OLD.created_by, OLD.created_at, OLD.published_at)
      THEN
        RETURN NEW;
      END IF;
      RAISE EXCEPTION 'published checklist template versions are immutable except retirement';
    END IF;
  ELSE
    IF TG_OP = 'INSERT' THEN
      SELECT status INTO template_status
      FROM operations.proker_checklist_templates
      WHERE id = NEW.template_id
      FOR SHARE;
      IF template_status IS DISTINCT FROM 'draft' THEN
        RAISE EXCEPTION 'items can only be added to draft checklist template versions';
      END IF;
      RETURN NEW;
    END IF;

    IF TG_OP = 'UPDATE' AND NEW.template_id IS DISTINCT FROM OLD.template_id THEN
      RAISE EXCEPTION 'checklist template item ownership is immutable';
    END IF;

    SELECT status INTO template_status
    FROM operations.proker_checklist_templates
    WHERE id = OLD.template_id
    FOR SHARE;
    IF template_status IS NULL THEN
      RAISE EXCEPTION 'checklist template version not found';
    END IF;
    IF template_status IN ('published','retired') THEN
      RAISE EXCEPTION 'items of a published checklist template version are immutable';
    END IF;
  END IF;

  IF TG_OP = 'DELETE' THEN
    RETURN OLD;
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS checklist_template_items_immutable
  ON operations.proker_checklist_template_items;
CREATE TRIGGER checklist_template_items_immutable
BEFORE INSERT OR UPDATE OR DELETE ON operations.proker_checklist_template_items
FOR EACH ROW EXECUTE FUNCTION operations.reject_published_checklist_template_mutation();

-- +goose Down
DROP TRIGGER IF EXISTS checklist_template_items_immutable
  ON operations.proker_checklist_template_items;
CREATE TRIGGER checklist_template_items_immutable
BEFORE UPDATE OR DELETE ON operations.proker_checklist_template_items
FOR EACH ROW EXECUTE FUNCTION operations.reject_published_checklist_template_mutation();

-- Restore the original item branch. This is intentionally scoped to the
-- pre-00052 behavior; rolling back re-enables the previously documented gap.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION operations.reject_published_checklist_template_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  template_status VARCHAR(16);
BEGIN
  IF TG_TABLE_NAME = 'proker_checklist_templates' THEN
    IF OLD.status IN ('published','retired') THEN
      IF TG_OP = 'UPDATE'
         AND OLD.status = 'published' AND NEW.status = 'retired'
         AND (NEW.id, NEW.period_id, NEW.template_key, NEW.version_number,
              NEW.name, NEW.description, NEW.created_by, NEW.created_at, NEW.published_at)
             IS NOT DISTINCT FROM
             (OLD.id, OLD.period_id, OLD.template_key, OLD.version_number,
              OLD.name, OLD.description, OLD.created_by, OLD.created_at, OLD.published_at)
      THEN
        RETURN NEW;
      END IF;
      RAISE EXCEPTION 'published checklist template versions are immutable except retirement';
    END IF;
  ELSE
    SELECT status INTO template_status
    FROM operations.proker_checklist_templates
    WHERE id = OLD.template_id;
    IF template_status IN ('published','retired') THEN
      RAISE EXCEPTION 'items of a published checklist template version are immutable';
    END IF;
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
