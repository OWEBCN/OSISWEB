-- +goose Up
-- Committee assignment history is period-bound and append-only after ending.
ALTER TABLE operations.committee_members
    ADD COLUMN ended_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT;
ALTER TABLE operations.committee_members
    ADD CONSTRAINT committee_members_end_actor_check
    CHECK ((ends_at IS NULL AND ended_by IS NULL) OR (ends_at IS NOT NULL AND ended_by IS NOT NULL));

CREATE UNIQUE INDEX committee_members_one_active_assignment_idx ON operations.committee_members(proker_id,membership_id) WHERE ends_at IS NULL;
CREATE UNIQUE INDEX committee_members_one_pic_per_section_idx ON operations.committee_members(proker_id,section_id) WHERE ends_at IS NULL AND is_person_in_charge AND section_id IS NOT NULL;

CREATE TABLE operations.committee_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL REFERENCES operations.prokers(id) ON DELETE RESTRICT,
    committee_member_id UUID REFERENCES operations.committee_members(id) ON DELETE RESTRICT,
    section_id UUID REFERENCES operations.committee_sections(id) ON DELETE RESTRICT,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    event_type VARCHAR(32) NOT NULL,
    before_state JSONB,
    after_state JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT committee_events_type_check CHECK (event_type IN ('section_created','member_assigned','member_ended')),
    CONSTRAINT committee_events_target_check CHECK (
      (event_type='section_created' AND section_id IS NOT NULL AND committee_member_id IS NULL)
      OR (event_type IN ('member_assigned','member_ended') AND committee_member_id IS NOT NULL AND section_id IS NULL)
    )
);
CREATE INDEX committee_events_proker_created_idx ON operations.committee_events(proker_id,created_at DESC);
CREATE TRIGGER committee_events_immutable
BEFORE UPDATE OR DELETE ON operations.committee_events
FOR EACH ROW EXECUTE FUNCTION operations.reject_immutable_history_mutation();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION operations.protect_committee_member_history()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='DELETE' THEN
    RAISE EXCEPTION 'committee assignment history cannot be deleted' USING ERRCODE='55000';
  END IF;
  IF OLD.proker_id IS DISTINCT FROM NEW.proker_id
     OR OLD.period_id IS DISTINCT FROM NEW.period_id
     OR OLD.membership_id IS DISTINCT FROM NEW.membership_id
     OR OLD.section_id IS DISTINCT FROM NEW.section_id
     OR OLD.role_label IS DISTINCT FROM NEW.role_label
     OR OLD.is_person_in_charge IS DISTINCT FROM NEW.is_person_in_charge
     OR OLD.starts_at IS DISTINCT FROM NEW.starts_at
     OR OLD.assigned_by IS DISTINCT FROM NEW.assigned_by
     OR OLD.created_at IS DISTINCT FROM NEW.created_at THEN
    RAISE EXCEPTION 'committee assignment source fields are immutable' USING ERRCODE='55000';
  END IF;
  IF OLD.ends_at IS NOT NULL OR NEW.ends_at IS NULL OR NEW.ended_by IS NULL THEN
    RAISE EXCEPTION 'committee assignment can only be ended once' USING ERRCODE='55000';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER committee_members_history_guard
BEFORE UPDATE OR DELETE ON operations.committee_members
FOR EACH ROW EXECUTE FUNCTION operations.protect_committee_member_history();

-- +goose Down
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM operations.committee_events) THEN
    RAISE EXCEPTION 'cannot roll back committee history after events have been recorded';
  END IF;
END $$;
DROP INDEX IF EXISTS operations.committee_members_one_pic_per_section_idx;
DROP INDEX IF EXISTS operations.committee_members_one_active_assignment_idx;
DROP TRIGGER IF EXISTS committee_members_history_guard ON operations.committee_members;
DROP FUNCTION IF EXISTS operations.protect_committee_member_history();
DROP TRIGGER IF EXISTS committee_events_immutable ON operations.committee_events;
DROP TABLE operations.committee_events;
ALTER TABLE operations.committee_members DROP CONSTRAINT IF EXISTS committee_members_end_actor_check;
ALTER TABLE operations.committee_members DROP COLUMN IF EXISTS ended_by;
