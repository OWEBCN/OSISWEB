-- +goose Up
-- M2.3: immutable, period-scoped checklist template versions and safe Proker snapshots.
CREATE TABLE operations.proker_checklist_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_id UUID NOT NULL REFERENCES organization.periods(id) ON DELETE RESTRICT,
    template_key VARCHAR(64) NOT NULL,
    version_number INTEGER NOT NULL CHECK (version_number > 0),
    name VARCHAR(180) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'draft',
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    published_at TIMESTAMPTZ,
    CONSTRAINT checklist_template_key_nonempty CHECK (length(trim(template_key)) > 0),
    CONSTRAINT checklist_template_name_nonempty CHECK (length(trim(name)) > 0),
    CONSTRAINT checklist_template_status_check CHECK (status IN ('draft','published','retired')),
    CONSTRAINT checklist_template_published_timestamp CHECK (
      (status = 'draft' AND published_at IS NULL) OR
      (status IN ('published','retired') AND published_at IS NOT NULL)
    ),
    CONSTRAINT checklist_template_version_unique UNIQUE (period_id, template_key, version_number),
    CONSTRAINT checklist_template_id_period_unique UNIQUE (id, period_id),
    CONSTRAINT checklist_template_id_version_unique UNIQUE (id, period_id, version_number)
);
CREATE UNIQUE INDEX checklist_template_one_published_idx
  ON operations.proker_checklist_templates(period_id, template_key)
  WHERE status = 'published';
CREATE INDEX checklist_template_period_status_idx
  ON operations.proker_checklist_templates(period_id, status, template_key);

CREATE TABLE operations.proker_checklist_template_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    template_id UUID NOT NULL,
    period_id UUID NOT NULL,
    item_key VARCHAR(64) NOT NULL,
    title VARCHAR(180) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_required BOOLEAN NOT NULL DEFAULT TRUE,
    due_offset_days INTEGER,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT checklist_template_item_template_period_fk
      FOREIGN KEY (template_id, period_id)
      REFERENCES operations.proker_checklist_templates(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT checklist_template_item_key_nonempty CHECK (length(trim(item_key)) > 0),
    CONSTRAINT checklist_template_item_title_nonempty CHECK (length(trim(title)) > 0),
    CONSTRAINT checklist_template_item_due_offset_check CHECK (due_offset_days IS NULL OR due_offset_days BETWEEN 0 AND 3650),
    CONSTRAINT checklist_template_item_key_unique UNIQUE (template_id, item_key),
    CONSTRAINT checklist_template_item_id_template_unique UNIQUE (id, template_id)
);
CREATE INDEX checklist_template_items_order_idx
  ON operations.proker_checklist_template_items(template_id, sort_order, item_key);

-- A published/retired template version is immutable. Create a new version to change it.
-- +goose StatementBegin
CREATE FUNCTION operations.reject_published_checklist_template_mutation()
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

CREATE TRIGGER checklist_template_version_immutable
BEFORE UPDATE OR DELETE ON operations.proker_checklist_templates
FOR EACH ROW EXECUTE FUNCTION operations.reject_published_checklist_template_mutation();
CREATE TRIGGER checklist_template_items_immutable
BEFORE UPDATE OR DELETE ON operations.proker_checklist_template_items
FOR EACH ROW EXECUTE FUNCTION operations.reject_published_checklist_template_mutation();

ALTER TABLE operations.proker_checklist_items
  ADD COLUMN source_template_id UUID,
  ADD COLUMN source_template_version INTEGER,
  ADD COLUMN source_template_item_id UUID,
  ADD CONSTRAINT proker_checklist_source_template_fk
    FOREIGN KEY (source_template_id, period_id, source_template_version)
    REFERENCES operations.proker_checklist_templates(id, period_id, version_number) ON DELETE RESTRICT,
  ADD CONSTRAINT proker_checklist_source_template_item_fk
    FOREIGN KEY (source_template_item_id, source_template_id)
    REFERENCES operations.proker_checklist_template_items(id, template_id) ON DELETE RESTRICT,
  ADD CONSTRAINT proker_checklist_template_source_complete CHECK (
    (source_template_id IS NULL AND source_template_version IS NULL AND source_template_item_id IS NULL) OR
    (source_template_id IS NOT NULL AND source_template_version IS NOT NULL AND source_template_item_id IS NOT NULL)
  );

-- This transactional primitive snapshots only a published template into one Proker.
-- Authorization is deliberately enforced by the calling API, not inferred from a role name here.
-- +goose StatementBegin
CREATE FUNCTION operations.instantiate_proker_checklist_template(
  p_proker_id UUID,
  p_template_id UUID,
  p_actor_user_id UUID
) RETURNS INTEGER
LANGUAGE plpgsql
AS $$
DECLARE
  target_period UUID;
  template_version INTEGER;
  template_status VARCHAR(16);
  inserted_count INTEGER;
BEGIN
  SELECT period_id INTO target_period
  FROM operations.prokers
  WHERE id = p_proker_id
  FOR UPDATE;
  IF target_period IS NULL THEN
    RAISE EXCEPTION 'Proker not found';
  END IF;

  SELECT version_number, status INTO template_version, template_status
  FROM operations.proker_checklist_templates
  WHERE id = p_template_id AND period_id = target_period
  FOR SHARE;
  IF template_version IS NULL OR template_status <> 'published' THEN
    RAISE EXCEPTION 'published checklist template for the Proker period not found';
  END IF;

  WITH inserted AS (
    INSERT INTO operations.proker_checklist_items(
      proker_id, period_id, item_key, title, description, is_required, status,
      due_on, created_by, source_template_id, source_template_version, source_template_item_id
    )
    SELECT p_proker_id, target_period, item.item_key, item.title, item.description,
           item.is_required, 'not_started',
           CASE WHEN item.due_offset_days IS NULL THEN NULL
                ELSE CURRENT_DATE + item.due_offset_days END,
           p_actor_user_id, template.id, template.version_number, item.id
    FROM operations.proker_checklist_templates template
    JOIN operations.proker_checklist_template_items item
      ON item.template_id = template.id AND item.period_id = template.period_id
    WHERE template.id = p_template_id
    RETURNING id, item_key, title, description, is_required, status, due_on,
              owner_membership_id, updated_at
  ), logged AS (
    INSERT INTO operations.proker_checklist_events(
      checklist_item_id, actor_user_id, event_type, after_state
    )
    SELECT id, p_actor_user_id, 'created',
      jsonb_build_object(
        'id', id, 'proker_id', p_proker_id, 'period_id', target_period,
        'item_key', item_key, 'title', title, 'description', description,
        'is_required', is_required, 'status', status,
        'owner_membership_id', owner_membership_id, 'due_on', due_on,
        'updated_at', updated_at
      )
    FROM inserted
    RETURNING checklist_item_id
  )
  SELECT count(*) INTO inserted_count FROM logged;
  IF inserted_count = 0 THEN
    RAISE EXCEPTION 'checklist template has no items';
  END IF;
  RETURN inserted_count;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS operations.instantiate_proker_checklist_template(UUID, UUID, UUID);
ALTER TABLE operations.proker_checklist_items
  DROP CONSTRAINT IF EXISTS proker_checklist_template_source_complete,
  DROP CONSTRAINT IF EXISTS proker_checklist_source_template_item_fk,
  DROP CONSTRAINT IF EXISTS proker_checklist_source_template_fk,
  DROP COLUMN IF EXISTS source_template_item_id,
  DROP COLUMN IF EXISTS source_template_version,
  DROP COLUMN IF EXISTS source_template_id;
DROP TRIGGER IF EXISTS checklist_template_items_immutable ON operations.proker_checklist_template_items;
DROP TRIGGER IF EXISTS checklist_template_version_immutable ON operations.proker_checklist_templates;
DROP FUNCTION IF EXISTS operations.reject_published_checklist_template_mutation();
DROP TABLE IF EXISTS operations.proker_checklist_template_items;
DROP TABLE IF EXISTS operations.proker_checklist_templates;
