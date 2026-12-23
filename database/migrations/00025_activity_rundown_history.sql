-- +goose Up
CREATE TABLE operations.activity_rundown_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    activity_id UUID NOT NULL REFERENCES operations.activities(id) ON DELETE RESTRICT,
    title VARCHAR(180) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    starts_at TIMESTAMPTZ,
    ends_at TIMESTAMPTZ,
    location TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT activity_rundown_title_nonempty CHECK(length(trim(title))>0),
    CONSTRAINT activity_rundown_time_check CHECK(ends_at IS NULL OR starts_at IS NULL OR ends_at>=starts_at),
    CONSTRAINT activity_rundown_activity_order_unique UNIQUE(activity_id,sort_order)
);
CREATE INDEX activity_rundown_activity_order_idx ON operations.activity_rundown_items(activity_id,sort_order);

CREATE TABLE operations.activity_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    activity_id UUID NOT NULL REFERENCES operations.activities(id) ON DELETE RESTRICT,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    event_type VARCHAR(40) NOT NULL,
    before_state JSONB,
    after_state JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT activity_events_type_check CHECK(event_type IN ('activity_created','activity_updated','need_created','need_updated','rundown_created','rundown_updated'))
);
CREATE INDEX activity_events_activity_created_idx ON operations.activity_events(activity_id,created_at DESC);
CREATE TRIGGER activity_events_immutable
BEFORE UPDATE OR DELETE ON operations.activity_events
FOR EACH ROW EXECUTE FUNCTION operations.reject_immutable_history_mutation();

INSERT INTO access.permissions(permission_code,resource,action,description,is_delegable)
VALUES ('activity.read','activity','read','Read activities, rundown and needs within a Proker.',FALSE)
ON CONFLICT(permission_code) DO UPDATE SET resource=EXCLUDED.resource,action=EXCLUDED.action,description=EXCLUDED.description,is_delegable=FALSE;

-- +goose Down
DO $$
BEGIN
  IF EXISTS(SELECT 1 FROM operations.activity_events) THEN
    RAISE EXCEPTION 'cannot roll back activity history after events have been recorded';
  END IF;
END $$;
DROP TRIGGER IF EXISTS activity_events_immutable ON operations.activity_events;
DROP TABLE operations.activity_events;
DROP TABLE operations.activity_rundown_items;
DELETE FROM access.permissions p WHERE p.permission_code='activity.read'
AND NOT EXISTS(SELECT 1 FROM access.role_permissions rp WHERE rp.permission_id=p.id)
AND NOT EXISTS(SELECT 1 FROM access.delegation_permissions dp WHERE dp.permission_id=p.id);
