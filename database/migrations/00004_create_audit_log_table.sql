-- +goose Up

CREATE SCHEMA IF NOT EXISTS audit;

CREATE TABLE audit.events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    actor_user_id UUID REFERENCES identity.users (id) ON DELETE RESTRICT,
    actor_type VARCHAR(16) NOT NULL,
    actor_label VARCHAR(160),

    action VARCHAR(120) NOT NULL,
    entity_type VARCHAR(80),
    entity_id UUID,
    outcome VARCHAR(16) NOT NULL,
    reason_code VARCHAR(120),

    request_id VARCHAR(128),
    ip_address INET,
    user_agent TEXT,

    before_data JSONB,
    after_data JSONB,
    metadata JSONB,

    CONSTRAINT audit_events_actor_type_check
        CHECK (actor_type IN ('user', 'system', 'anonymous')),
    CONSTRAINT audit_events_actor_identity_check
        CHECK (
            (actor_type = 'user' AND actor_user_id IS NOT NULL)
            OR (actor_type IN ('system', 'anonymous') AND actor_user_id IS NULL)
        ),
    CONSTRAINT audit_events_action_nonempty
        CHECK (length(trim(action)) > 0),
    CONSTRAINT audit_events_outcome_check
        CHECK (outcome IN ('success', 'failure', 'denied')),
    CONSTRAINT audit_events_entity_pair_check
        CHECK (
            (entity_type IS NULL AND entity_id IS NULL)
            OR (entity_type IS NOT NULL AND entity_id IS NOT NULL AND length(trim(entity_type)) > 0)
        )
);

CREATE INDEX audit_events_occurred_at_idx
    ON audit.events (occurred_at DESC);
CREATE INDEX audit_events_actor_time_idx
    ON audit.events (actor_user_id, occurred_at DESC)
    WHERE actor_user_id IS NOT NULL;
CREATE INDEX audit_events_entity_time_idx
    ON audit.events (entity_type, entity_id, occurred_at DESC)
    WHERE entity_type IS NOT NULL;
CREATE INDEX audit_events_action_outcome_time_idx
    ON audit.events (action, outcome, occurred_at DESC);
CREATE INDEX audit_events_request_id_idx
    ON audit.events (request_id)
    WHERE request_id IS NOT NULL;

-- Defense in depth: reject row-level mutation and table truncation.
-- +goose StatementBegin
CREATE FUNCTION audit.reject_event_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'audit events are append-only';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER audit_events_no_update_delete
BEFORE UPDATE OR DELETE ON audit.events
FOR EACH ROW EXECUTE FUNCTION audit.reject_event_mutation();

CREATE TRIGGER audit_events_no_truncate
BEFORE TRUNCATE ON audit.events
FOR EACH STATEMENT EXECUTE FUNCTION audit.reject_event_mutation();

-- PUBLIC is not an application role. Runtime roles must also be explicitly
-- granted INSERT/SELECT only by deployment configuration; never grant ownership.
REVOKE UPDATE, DELETE, TRUNCATE ON TABLE audit.events FROM PUBLIC;

-- +goose Down
DROP TRIGGER IF EXISTS audit_events_no_truncate ON audit.events;
DROP TRIGGER IF EXISTS audit_events_no_update_delete ON audit.events;
DROP FUNCTION IF EXISTS audit.reject_event_mutation();
DROP TABLE IF EXISTS audit.events;
DROP SCHEMA IF EXISTS audit;
