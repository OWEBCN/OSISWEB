-- +goose Up
-- Delegation Stage A: persist the period in which each grant was issued and
-- create an append-only lifecycle event ledger. This migration does not grant
-- delegation-management permissions or add CRUD endpoints.

ALTER TABLE access.delegations
    ADD COLUMN grant_period_id UUID;

ALTER TABLE access.delegations
    ADD CONSTRAINT delegations_grant_period_fk
    FOREIGN KEY (grant_period_id)
    REFERENCES organization.periods(id)
    ON DELETE RESTRICT;

CREATE INDEX delegations_grant_period_delegate_idx
    ON access.delegations (grant_period_id, delegate_user_id, starts_at)
    WHERE revoked_at IS NULL;

CREATE INDEX delegations_grant_period_grantor_idx
    ON access.delegations (grant_period_id, grantor_user_id, starts_at)
    WHERE revoked_at IS NULL;

-- Legacy rows intentionally remain NULL until their original period is
-- established from reliable contemporaneous evidence. They are non-authorizing
-- in the updated evaluator. New rows must always carry an active grant period.
-- +goose StatementBegin
CREATE FUNCTION access.guard_delegation_grant_period_insert()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_grant_period_insert$
DECLARE
    period_status VARCHAR(16);
BEGIN
    IF NEW.grant_period_id IS NULL THEN
        RAISE EXCEPTION 'new delegations require an explicit grant period';
    END IF;

    IF NEW.created_by IS DISTINCT FROM NEW.grantor_user_id THEN
        RAISE EXCEPTION 'delegation creator must be the authenticated grantor';
    END IF;

    SELECT status
      INTO period_status
      FROM organization.periods
     WHERE id = NEW.grant_period_id
     FOR UPDATE;

    IF NOT FOUND OR period_status <> 'active' THEN
        RAISE EXCEPTION 'delegation grant period must exist and be active';
    END IF;

    IF NEW.scope_type = 'project' THEN
        RAISE EXCEPTION 'project-scoped delegations are not supported';
    END IF;

    IF NEW.scope_type IN ('period', 'division')
       AND NEW.period_id IS DISTINCT FROM NEW.grant_period_id THEN
        RAISE EXCEPTION 'resource period must equal the delegation grant period';
    END IF;

    RETURN NEW;
END;
$delegation_grant_period_insert$;

CREATE FUNCTION access.guard_delegation_identity_update()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_identity_update$
BEGIN
    IF OLD.grant_period_id IS NULL THEN
        RAISE EXCEPTION 'legacy delegation must be reconciled before modification';
    END IF;

    IF NEW.grantor_user_id IS DISTINCT FROM OLD.grantor_user_id
       OR NEW.delegate_user_id IS DISTINCT FROM OLD.delegate_user_id
       OR NEW.created_by IS DISTINCT FROM OLD.created_by
       OR NEW.grant_period_id IS DISTINCT FROM OLD.grant_period_id THEN
        RAISE EXCEPTION 'delegation grantor, delegate, creator, and grant period are immutable';
    END IF;

    RETURN NEW;
END;
$delegation_identity_update$;
-- +goose StatementEnd

CREATE TRIGGER delegations_grant_period_insert_guard
BEFORE INSERT ON access.delegations
FOR EACH ROW EXECUTE FUNCTION access.guard_delegation_grant_period_insert();

CREATE TRIGGER delegations_identity_update_guard
BEFORE UPDATE ON access.delegations
FOR EACH ROW EXECUTE FUNCTION access.guard_delegation_identity_update();

CREATE TABLE access.delegation_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    delegation_id UUID NOT NULL
        REFERENCES access.delegations(id) ON DELETE RESTRICT,
    event_type VARCHAR(16) NOT NULL,
    actor_user_id UUID NOT NULL
        REFERENCES identity.users(id) ON DELETE RESTRICT,
    grant_period_id UUID NOT NULL
        REFERENCES organization.periods(id) ON DELETE RESTRICT,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    revision_number BIGINT NOT NULL,
    before_state JSONB,
    after_state JSONB NOT NULL,
    reason TEXT NOT NULL,
    CONSTRAINT delegation_events_type_check
        CHECK (event_type IN ('created', 'amended', 'revoked')),
    CONSTRAINT delegation_events_revision_check
        CHECK (
            (event_type = 'created' AND revision_number = 1 AND before_state IS NULL)
            OR
            (event_type IN ('amended', 'revoked') AND revision_number > 1 AND before_state IS NOT NULL)
        ),
    CONSTRAINT delegation_events_reason_nonempty
        CHECK (length(trim(reason)) > 0),
    CONSTRAINT delegation_events_revision_unique
        UNIQUE (delegation_id, revision_number)
);

CREATE UNIQUE INDEX delegation_events_one_created_idx
    ON access.delegation_events (delegation_id)
    WHERE event_type = 'created';

CREATE UNIQUE INDEX delegation_events_one_revoked_idx
    ON access.delegation_events (delegation_id)
    WHERE event_type = 'revoked';

CREATE INDEX delegation_events_period_time_idx
    ON access.delegation_events (grant_period_id, occurred_at DESC);

CREATE INDEX delegation_events_actor_time_idx
    ON access.delegation_events (actor_user_id, occurred_at DESC);

-- Event rows are an immutable audit history. Row triggers reject UPDATE/DELETE;
-- a separate statement trigger is required to reject TRUNCATE.
-- +goose StatementBegin
CREATE FUNCTION access.reject_delegation_event_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_event_immutable$
BEGIN
    RAISE EXCEPTION 'delegation events are append-only';
END;
$delegation_event_immutable$;

CREATE FUNCTION access.guard_delegation_event_insert()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_event_insert$
DECLARE
    period_status VARCHAR(16);
    effective_grant_period UUID;
    effective_grantor UUID;
    effective_creator UUID;
    effective_revoked_at TIMESTAMPTZ;
    previous_revision BIGINT;
BEGIN
    -- Lock the period before the delegation row, matching the lifecycle lock order.
    SELECT status
      INTO period_status
      FROM organization.periods
     WHERE id = NEW.grant_period_id
     FOR UPDATE;

    IF NOT FOUND OR period_status <> 'active' THEN
        RAISE EXCEPTION 'delegation lifecycle events require an active grant period';
    END IF;

    SELECT grant_period_id, grantor_user_id, created_by, revoked_at
      INTO effective_grant_period, effective_grantor, effective_creator, effective_revoked_at
      FROM access.delegations
     WHERE id = NEW.delegation_id
     FOR UPDATE;

    IF NOT FOUND OR effective_grant_period IS NULL
       OR effective_grant_period IS DISTINCT FROM NEW.grant_period_id THEN
        RAISE EXCEPTION 'delegation event grant period must match its delegation';
    END IF;

    IF effective_creator IS DISTINCT FROM effective_grantor
       OR NEW.actor_user_id IS DISTINCT FROM effective_grantor THEN
        RAISE EXCEPTION 'delegation lifecycle actor must be the original grantor';
    END IF;

    -- Event timestamps are database-authored, never caller supplied.
    NEW.occurred_at := clock_timestamp();

    SELECT COALESCE(MAX(revision_number), 0)
      INTO previous_revision
      FROM access.delegation_events
     WHERE delegation_id = NEW.delegation_id;

    IF NEW.revision_number <> previous_revision + 1 THEN
        RAISE EXCEPTION 'delegation event revision must increment by exactly one';
    END IF;

    IF NEW.event_type = 'created' AND previous_revision <> 0 THEN
        RAISE EXCEPTION 'delegation creation event already exists';
    END IF;

    IF NEW.event_type <> 'created' AND previous_revision = 0 THEN
        RAISE EXCEPTION 'delegation lifecycle must begin with a creation event';
    END IF;

    IF effective_revoked_at IS NOT NULL THEN
        RAISE EXCEPTION 'revoked delegation cannot receive further lifecycle events';
    END IF;

    IF NEW.event_type = 'revoked' THEN
        UPDATE access.delegations
           SET revoked_at = NEW.occurred_at
         WHERE id = NEW.delegation_id
           AND revoked_at IS NULL;

        IF NOT FOUND THEN
            RAISE EXCEPTION 'delegation is already revoked';
        END IF;
    END IF;

    RETURN NEW;
END;
$delegation_event_insert$;
-- +goose StatementEnd

CREATE TRIGGER delegation_events_insert_guard
BEFORE INSERT ON access.delegation_events
FOR EACH ROW EXECUTE FUNCTION access.guard_delegation_event_insert();

CREATE TRIGGER delegation_events_no_update_delete
BEFORE UPDATE OR DELETE ON access.delegation_events
FOR EACH ROW EXECUTE FUNCTION access.reject_delegation_event_mutation();

CREATE TRIGGER delegation_events_no_truncate
BEFORE TRUNCATE ON access.delegation_events
FOR EACH STATEMENT EXECUTE FUNCTION access.reject_delegation_event_mutation();

REVOKE UPDATE, DELETE, TRUNCATE ON TABLE access.delegation_events FROM PUBLIC;

-- +goose Down
-- +goose StatementBegin
DO $delegation_stage_a_rollback_guard$
BEGIN
    IF EXISTS (SELECT 1 FROM access.delegation_events)
       OR EXISTS (SELECT 1 FROM access.delegations WHERE grant_period_id IS NOT NULL) THEN
        RAISE EXCEPTION 'cannot roll back delegation grant-period history after it has been written';
    END IF;
END;
$delegation_stage_a_rollback_guard$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS delegation_events_no_truncate ON access.delegation_events;
DROP TRIGGER IF EXISTS delegation_events_no_update_delete ON access.delegation_events;
DROP TRIGGER IF EXISTS delegation_events_insert_guard ON access.delegation_events;
DROP FUNCTION IF EXISTS access.reject_delegation_event_mutation();
DROP FUNCTION IF EXISTS access.guard_delegation_event_insert();
DROP TABLE IF EXISTS access.delegation_events;

DROP TRIGGER IF EXISTS delegations_identity_update_guard ON access.delegations;
DROP TRIGGER IF EXISTS delegations_grant_period_insert_guard ON access.delegations;
DROP FUNCTION IF EXISTS access.guard_delegation_identity_update();
DROP FUNCTION IF EXISTS access.guard_delegation_grant_period_insert();

DROP INDEX IF EXISTS access.delegations_grant_period_grantor_idx;
DROP INDEX IF EXISTS access.delegations_grant_period_delegate_idx;
ALTER TABLE access.delegations DROP CONSTRAINT IF EXISTS delegations_grant_period_fk;
ALTER TABLE access.delegations DROP COLUMN IF EXISTS grant_period_id;
