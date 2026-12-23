-- +goose Up
CREATE TABLE operations.proker_role_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL REFERENCES operations.prokers(id) ON DELETE RESTRICT,
    proker_role_id UUID NOT NULL REFERENCES operations.proker_roles(id) ON DELETE RESTRICT,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    event_type VARCHAR(24) NOT NULL CHECK(event_type IN ('assigned','ended')),
    before_state JSONB,
    after_state JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX proker_role_events_proker_created_idx ON operations.proker_role_events(proker_id,created_at DESC);
CREATE TRIGGER proker_role_events_immutable
BEFORE UPDATE OR DELETE ON operations.proker_role_events
FOR EACH ROW EXECUTE FUNCTION operations.reject_immutable_history_mutation();

-- A role assignment is immutable except for its single end-of-assignment transition.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION operations.protect_proker_role_history()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='DELETE' THEN
    RAISE EXCEPTION 'Proker role assignment history cannot be deleted' USING ERRCODE='55000';
  END IF;
  IF OLD.proker_id IS DISTINCT FROM NEW.proker_id
     OR OLD.period_id IS DISTINCT FROM NEW.period_id
     OR OLD.membership_id IS DISTINCT FROM NEW.membership_id
     OR OLD.role_code IS DISTINCT FROM NEW.role_code
     OR OLD.starts_at IS DISTINCT FROM NEW.starts_at
     OR OLD.assigned_by IS DISTINCT FROM NEW.assigned_by
     OR OLD.created_at IS DISTINCT FROM NEW.created_at THEN
    RAISE EXCEPTION 'Proker role source fields are immutable' USING ERRCODE='55000';
  END IF;
  IF OLD.ends_at IS NOT NULL OR NEW.ends_at IS NULL OR NEW.ended_by IS NULL OR length(trim(COALESCE(NEW.ended_reason,'')))<10 THEN
    RAISE EXCEPTION 'Proker role can only be ended once with a reason' USING ERRCODE='55000';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER proker_roles_history_guard
BEFORE UPDATE OR DELETE ON operations.proker_roles
FOR EACH ROW EXECUTE FUNCTION operations.protect_proker_role_history();

-- +goose Down
DO $$
BEGIN
  IF EXISTS(SELECT 1 FROM operations.proker_role_events) THEN
    RAISE EXCEPTION 'cannot roll back Proker role history after events have been recorded';
  END IF;
END $$;
DROP TRIGGER IF EXISTS proker_roles_history_guard ON operations.proker_roles;
DROP FUNCTION IF EXISTS operations.protect_proker_role_history();
DROP TRIGGER IF EXISTS proker_role_events_immutable ON operations.proker_role_events;
DROP TABLE operations.proker_role_events;
