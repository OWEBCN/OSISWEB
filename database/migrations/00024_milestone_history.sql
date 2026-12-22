-- +goose Up
ALTER TABLE operations.milestone_dependencies
    ADD COLUMN created_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    ADD COLUMN removed_at TIMESTAMPTZ,
    ADD COLUMN removed_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT;
ALTER TABLE operations.milestone_dependencies
    ADD CONSTRAINT milestone_dependencies_remove_actor_check
    CHECK ((removed_at IS NULL AND removed_by IS NULL) OR (removed_at IS NOT NULL AND removed_by IS NOT NULL));
CREATE INDEX milestone_dependencies_active_idx ON operations.milestone_dependencies(milestone_id,depends_on_milestone_id) WHERE removed_at IS NULL;

CREATE TABLE operations.milestone_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    milestone_id UUID NOT NULL REFERENCES operations.proker_milestones(id) ON DELETE RESTRICT,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    event_type VARCHAR(32) NOT NULL,
    before_state JSONB,
    after_state JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT milestone_events_type_check CHECK (event_type IN ('created','updated','dependency_added','dependency_removed'))
);
CREATE INDEX milestone_events_milestone_created_idx ON operations.milestone_events(milestone_id,created_at DESC);
CREATE TRIGGER milestone_events_immutable
BEFORE UPDATE OR DELETE ON operations.milestone_events
FOR EACH ROW EXECUTE FUNCTION operations.reject_immutable_history_mutation();

-- A dependency may only be retired once. Its original endpoints and creator are immutable.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION operations.protect_milestone_dependency_history()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='DELETE' THEN
    RAISE EXCEPTION 'milestone dependency history cannot be deleted' USING ERRCODE='55000';
  END IF;
  IF OLD.milestone_id IS DISTINCT FROM NEW.milestone_id
     OR OLD.depends_on_milestone_id IS DISTINCT FROM NEW.depends_on_milestone_id
     OR OLD.created_at IS DISTINCT FROM NEW.created_at
     OR OLD.created_by IS DISTINCT FROM NEW.created_by THEN
    RAISE EXCEPTION 'milestone dependency source fields are immutable' USING ERRCODE='55000';
  END IF;
  IF OLD.removed_at IS NOT NULL OR NEW.removed_at IS NULL OR NEW.removed_by IS NULL THEN
    RAISE EXCEPTION 'milestone dependency can only be removed once' USING ERRCODE='55000';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER milestone_dependencies_history_guard
BEFORE UPDATE OR DELETE ON operations.milestone_dependencies
FOR EACH ROW EXECUTE FUNCTION operations.protect_milestone_dependency_history();

INSERT INTO access.permissions(permission_code,resource,action,description,is_delegable)
VALUES
 ('milestone.read','milestone','read','Read milestones and dependencies within parent Proker scope.',FALSE),
 ('milestone.manage','milestone','manage','Create and update milestones and dependency graph within parent Proker scope.',FALSE)
ON CONFLICT(permission_code) DO UPDATE SET resource=EXCLUDED.resource,action=EXCLUDED.action,description=EXCLUDED.description,is_delegable=FALSE;

-- +goose Down
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM operations.milestone_events) THEN
    RAISE EXCEPTION 'cannot roll back milestone history after events have been recorded';
  END IF;
END $$;
DROP TRIGGER IF EXISTS milestone_dependencies_history_guard ON operations.milestone_dependencies;
DROP FUNCTION IF EXISTS operations.protect_milestone_dependency_history();
DROP TRIGGER IF EXISTS milestone_events_immutable ON operations.milestone_events;
DROP TABLE operations.milestone_events;
DROP INDEX IF EXISTS operations.milestone_dependencies_active_idx;
ALTER TABLE operations.milestone_dependencies DROP CONSTRAINT IF EXISTS milestone_dependencies_remove_actor_check;
ALTER TABLE operations.milestone_dependencies DROP COLUMN IF EXISTS created_by;
ALTER TABLE operations.milestone_dependencies DROP COLUMN IF EXISTS removed_at;
ALTER TABLE operations.milestone_dependencies DROP COLUMN IF EXISTS removed_by;
DELETE FROM access.permissions p WHERE p.permission_code IN ('milestone.read','milestone.manage')
AND NOT EXISTS (SELECT 1 FROM access.role_permissions rp WHERE rp.permission_id=p.id)
AND NOT EXISTS (SELECT 1 FROM access.delegation_permissions dp WHERE dp.permission_id=p.id);
