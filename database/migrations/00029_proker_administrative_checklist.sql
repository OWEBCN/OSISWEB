-- +goose Up
-- M2.3 first slice: Proker administrative checklist with immutable item history.
CREATE TABLE operations.proker_checklist_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL,
    period_id UUID NOT NULL,
    item_key VARCHAR(64) NOT NULL,
    title VARCHAR(180) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_required BOOLEAN NOT NULL DEFAULT TRUE,
    status VARCHAR(20) NOT NULL DEFAULT 'not_started',
    owner_membership_id UUID,
    due_on DATE,
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT proker_checklist_proker_period_fk FOREIGN KEY (proker_id, period_id)
      REFERENCES operations.prokers(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT proker_checklist_owner_period_fk FOREIGN KEY (owner_membership_id, period_id)
      REFERENCES organization.memberships(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT proker_checklist_key_nonempty CHECK (length(trim(item_key)) > 0),
    CONSTRAINT proker_checklist_title_nonempty CHECK (length(trim(title)) > 0),
    CONSTRAINT proker_checklist_status_check CHECK (status IN ('not_started','in_progress','submitted','accepted','needs_revision')),
    CONSTRAINT proker_checklist_proker_key_unique UNIQUE (proker_id, item_key),
    CONSTRAINT proker_checklist_id_proker_unique UNIQUE (id, proker_id)
);
CREATE INDEX proker_checklist_proker_status_idx
  ON operations.proker_checklist_items(proker_id, status, due_on, created_at);

CREATE TABLE operations.proker_checklist_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    checklist_item_id UUID NOT NULL REFERENCES operations.proker_checklist_items(id) ON DELETE RESTRICT,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    event_type VARCHAR(24) NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    before_state JSONB,
    after_state JSONB NOT NULL CHECK (jsonb_typeof(after_state) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT proker_checklist_event_type_check CHECK (event_type IN ('created','updated'))
);
CREATE INDEX proker_checklist_events_history_idx
  ON operations.proker_checklist_events(checklist_item_id, created_at, id);

CREATE TRIGGER proker_checklist_events_immutable
BEFORE UPDATE OR DELETE ON operations.proker_checklist_events
FOR EACH ROW EXECUTE FUNCTION operations.reject_immutable_history_mutation();

INSERT INTO access.permissions(permission_code, resource, action, description, is_delegable)
VALUES
 ('proker.checklist.read','proker_checklist','read','Read administrative checklist items within the parent Proker scope.',FALSE),
 ('proker.checklist.manage','proker_checklist','manage','Manage administrative checklist items within the parent Proker scope.',FALSE)
ON CONFLICT (permission_code) DO UPDATE SET
 resource=EXCLUDED.resource, action=EXCLUDED.action,
 description=EXCLUDED.description, is_delegable=FALSE;

-- +goose Down
DELETE FROM access.permissions p
WHERE p.permission_code IN ('proker.checklist.read','proker.checklist.manage')
AND NOT EXISTS (SELECT 1 FROM access.role_permissions rp WHERE rp.permission_id=p.id)
AND NOT EXISTS (SELECT 1 FROM access.delegation_permissions dp WHERE dp.permission_id=p.id);
DROP TRIGGER IF EXISTS proker_checklist_events_immutable ON operations.proker_checklist_events;
DROP TABLE IF EXISTS operations.proker_checklist_events;
DROP TABLE IF EXISTS operations.proker_checklist_items;
