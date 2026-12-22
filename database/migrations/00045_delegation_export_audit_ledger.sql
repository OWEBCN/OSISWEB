-- +goose Up

-- Dedicated, structured audit ledger for delegation-history PDF export attempts.
-- It deliberately stores filters and outcome metadata only, never rendered
-- documents, delegation reasons, names, or canonical before/after snapshots.
CREATE TABLE audit.delegation_export_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    actor_user_id UUID NOT NULL REFERENCES identity.users (id) ON DELETE RESTRICT,
    grant_period_id UUID NOT NULL REFERENCES organization.periods (id) ON DELETE RESTRICT,
    status_filter VARCHAR(24) NOT NULL,
    created_from TIMESTAMPTZ,
    created_until TIMESTAMPTZ,
    outcome VARCHAR(16) NOT NULL,
    result_count INTEGER NOT NULL DEFAULT 0,
    request_id VARCHAR(128),

    CONSTRAINT delegation_export_status_check
        CHECK (status_filter IN ('all', 'active', 'scheduled', 'expired', 'revoked', 'period_closed')),
    CONSTRAINT delegation_export_date_range_check
        CHECK (created_from IS NULL OR created_until IS NULL OR created_until > created_from),
    CONSTRAINT delegation_export_outcome_check
        CHECK (outcome IN ('success', 'failure', 'denied')),
    CONSTRAINT delegation_export_result_count_check
        CHECK (result_count >= 0),
    CONSTRAINT delegation_export_failed_count_check
        CHECK (outcome = 'success' OR result_count = 0)
);

CREATE INDEX delegation_export_actor_time_idx
    ON audit.delegation_export_events (actor_user_id, occurred_at DESC);
CREATE INDEX delegation_export_period_time_idx
    ON audit.delegation_export_events (grant_period_id, occurred_at DESC);

CREATE TRIGGER delegation_export_events_no_update_delete
BEFORE UPDATE OR DELETE ON audit.delegation_export_events
FOR EACH ROW EXECUTE FUNCTION audit.reject_event_mutation();

CREATE TRIGGER delegation_export_events_no_truncate
BEFORE TRUNCATE ON audit.delegation_export_events
FOR EACH STATEMENT EXECUTE FUNCTION audit.reject_event_mutation();

REVOKE UPDATE, DELETE, TRUNCATE ON TABLE audit.delegation_export_events FROM PUBLIC;

-- +goose Down
DROP TRIGGER IF EXISTS delegation_export_events_no_truncate ON audit.delegation_export_events;
DROP TRIGGER IF EXISTS delegation_export_events_no_update_delete ON audit.delegation_export_events;
DROP TABLE IF EXISTS audit.delegation_export_events;
