-- +goose Up
CREATE TABLE operations.issue_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    issue_id UUID NOT NULL REFERENCES operations.issues(id) ON DELETE RESTRICT,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    event_type VARCHAR(24) NOT NULL CHECK(event_type IN ('reported','updated','escalated','resolved','closed')),
    before_state JSONB,
    after_state JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX issue_events_issue_created_idx ON operations.issue_events(issue_id,created_at DESC);
CREATE TRIGGER issue_events_immutable
BEFORE UPDATE OR DELETE ON operations.issue_events
FOR EACH ROW EXECUTE FUNCTION operations.reject_immutable_history_mutation();

-- +goose Down
DO $$
BEGIN
  IF EXISTS(SELECT 1 FROM operations.issue_events) THEN
    RAISE EXCEPTION 'cannot roll back issue history after events have been recorded';
  END IF;
END $$;
DROP TRIGGER IF EXISTS issue_events_immutable ON operations.issue_events;
DROP TABLE operations.issue_events;
