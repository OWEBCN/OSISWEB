-- +goose Up
-- Serialize checklist-template instantiation with period archival. The period
-- row is always locked before the Proker or template rows.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION operations.instantiate_proker_checklist_template(
  p_proker_id UUID,
  p_template_id UUID,
  p_actor_user_id UUID
) RETURNS INTEGER
LANGUAGE plpgsql
AS $$
DECLARE
  target_period UUID;
  locked_period UUID;
  period_status VARCHAR(16);
  template_version INTEGER;
  template_status VARCHAR(16);
  inserted_count INTEGER;
BEGIN
  SELECT period_id INTO target_period
  FROM operations.prokers
  WHERE id = p_proker_id;
  IF target_period IS NULL THEN
    RAISE EXCEPTION 'Proker not found';
  END IF;

  SELECT status INTO period_status
  FROM organization.periods
  WHERE id = target_period
  FOR UPDATE;
  IF period_status IS NULL THEN
    RAISE EXCEPTION 'Proker period not found';
  END IF;
  IF period_status = 'archived' THEN
    RAISE EXCEPTION 'archived period does not allow checklist mutation';
  END IF;

  SELECT period_id INTO locked_period
  FROM operations.prokers
  WHERE id = p_proker_id
  FOR UPDATE;
  IF locked_period IS DISTINCT FROM target_period THEN
    RAISE EXCEPTION 'Proker period changed during checklist instantiation';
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
-- Restore the original M2.3 implementation. The period-first guard is
-- intentionally reverted only when this migration itself is rolled back.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION operations.instantiate_proker_checklist_template(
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
