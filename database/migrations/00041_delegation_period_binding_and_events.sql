-- +goose Up
-- Delegation Stage A: additive, period-bound identity and immutable event ledger.
-- Legacy rows remain nullable and are not assigned a guessed grant period.
-- This migration does not add role grants or enable delegation management.

ALTER TABLE access.delegations
    ADD COLUMN grant_period_id UUID;

ALTER TABLE access.delegations
    ADD CONSTRAINT delegations_grant_period_fk
    FOREIGN KEY (grant_period_id)
    REFERENCES organization.periods (id)
    ON DELETE RESTRICT;

ALTER TABLE access.delegations
    ADD CONSTRAINT delegations_id_grant_period_unique
    UNIQUE (id, grant_period_id);

ALTER TABLE access.delegations
    ADD CONSTRAINT delegations_grant_period_scope_check
    CHECK (
        grant_period_id IS NULL
        OR (
            (scope_type = 'global'
                AND period_id IS NULL
                AND division_id IS NULL
                AND project_id IS NULL)
            OR (scope_type = 'period'
                AND period_id = grant_period_id
                AND division_id IS NULL
                AND project_id IS NULL)
            OR (scope_type = 'division'
                AND period_id = grant_period_id
                AND division_id IS NOT NULL
                AND project_id IS NULL)
        )
    );

CREATE INDEX delegations_grant_period_delegate_idx
    ON access.delegations (grant_period_id, delegate_user_id, starts_at)
    WHERE revoked_at IS NULL;

CREATE INDEX delegations_grant_period_grantor_idx
    ON access.delegations (grant_period_id, grantor_user_id, starts_at)
    WHERE revoked_at IS NULL;

-- New rows must be period-bound. Existing NULL rows remain readable for
-- reconciliation but cannot be modified until their origin period is proven.
-- A proven legacy row may transition NULL -> non-NULL exactly once.
-- +goose StatementBegin
CREATE FUNCTION access.guard_delegation_grant_period()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_grant_period_guard$
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.grant_period_id IS NULL THEN
            RAISE EXCEPTION 'new delegations require a grant period';
        END IF;

        IF NEW.created_by IS DISTINCT FROM NEW.grantor_user_id THEN
            RAISE EXCEPTION 'delegation creator must be the authenticated grantor';
        END IF;

        RETURN NEW;
    END IF;

    IF NEW.grant_period_id IS NULL THEN
        RAISE EXCEPTION 'delegation updates require a reconciled grant period';
    END IF;

    IF OLD.grant_period_id IS NOT NULL
       AND NEW.grant_period_id IS DISTINCT FROM OLD.grant_period_id THEN
        RAISE EXCEPTION 'delegation grant period is immutable';
    END IF;

    IF NEW.grantor_user_id IS DISTINCT FROM OLD.grantor_user_id
       OR NEW.delegate_user_id IS DISTINCT FROM OLD.delegate_user_id
       OR NEW.created_by IS DISTINCT FROM OLD.created_by THEN
        RAISE EXCEPTION 'delegation identities are immutable';
    END IF;

    IF NEW.created_by IS DISTINCT FROM NEW.grantor_user_id THEN
        RAISE EXCEPTION 'delegation creator must equal the original grantor';
    END IF;

    RETURN NEW;
END;
$delegation_grant_period_guard$;
-- +goose StatementEnd

CREATE TRIGGER delegations_grant_period_guard
BEFORE INSERT OR UPDATE ON access.delegations
FOR EACH ROW EXECUTE FUNCTION access.guard_delegation_grant_period();

CREATE TABLE access.delegation_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    delegation_id UUID NOT NULL,
    grant_period_id UUID NOT NULL,
    event_type VARCHAR(16) NOT NULL,
    actor_user_id UUID NOT NULL REFERENCES identity.users (id) ON DELETE RESTRICT,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    revision_number BIGINT NOT NULL,
    before_state JSONB,
    after_state JSONB NOT NULL,
    reason TEXT NOT NULL,
    CONSTRAINT delegation_events_delegation_period_fk
        FOREIGN KEY (delegation_id, grant_period_id)
        REFERENCES access.delegations (id, grant_period_id)
        ON DELETE RESTRICT,
    CONSTRAINT delegation_events_type_check
        CHECK (event_type IN ('created', 'amended', 'revoked')),
    CONSTRAINT delegation_events_revision_check
        CHECK (
            (event_type = 'created' AND revision_number = 1 AND before_state IS NULL)
            OR (event_type IN ('amended', 'revoked')
                AND revision_number > 1
                AND before_state IS NOT NULL)
        ),
    CONSTRAINT delegation_events_snapshot_check
        CHECK (
            jsonb_typeof(after_state) = 'object'
            AND (before_state IS NULL OR jsonb_typeof(before_state) = 'object')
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

-- Event inserts are serialized on the delegation row and must be authored by
-- the original grantor. Revision order and terminal revocation are enforced
-- independently of the future HTTP/service implementation.
-- +goose StatementBegin
CREATE FUNCTION access.guard_delegation_event_insert()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_event_insert_guard$
DECLARE
    original_grantor UUID;
    effective_revoked_at TIMESTAMPTZ;
    latest_revision BIGINT;
    has_revocation BOOLEAN;
BEGIN
    SELECT grantor_user_id, revoked_at
      INTO original_grantor, effective_revoked_at
      FROM access.delegations
     WHERE id = NEW.delegation_id
       AND grant_period_id = NEW.grant_period_id
     FOR UPDATE;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'delegation event must reference a period-bound delegation';
    END IF;

    IF NEW.actor_user_id IS DISTINCT FROM original_grantor THEN
        RAISE EXCEPTION 'delegation event actor must be the original grantor';
    END IF;

    SELECT COALESCE(MAX(revision_number), 0),
           COALESCE(BOOL_OR(event_type = 'revoked'), FALSE)
      INTO latest_revision, has_revocation
      FROM access.delegation_events
     WHERE delegation_id = NEW.delegation_id;

    IF NEW.revision_number <> latest_revision + 1 THEN
        RAISE EXCEPTION 'delegation event revision must increment by exactly one';
    END IF;

    IF has_revocation THEN
        RAISE EXCEPTION 'no delegation event may follow terminal revocation';
    END IF;

    IF latest_revision = 0 AND NEW.event_type <> 'created' THEN
        RAISE EXCEPTION 'first delegation event must be created';
    END IF;

    IF latest_revision > 0 AND NEW.event_type = 'created' THEN
        RAISE EXCEPTION 'delegation may have only one creation event';
    END IF;

    IF NEW.event_type = 'revoked' AND effective_revoked_at IS NULL THEN
        RAISE EXCEPTION 'revocation event requires the effective delegation to be revoked';
    END IF;

    IF NEW.event_type IN ('created', 'amended') AND effective_revoked_at IS NOT NULL THEN
        RAISE EXCEPTION 'active lifecycle event cannot follow effective revocation';
    END IF;

    RETURN NEW;
END;
$delegation_event_insert_guard$;

CREATE FUNCTION access.reject_delegation_event_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_event_immutable_guard$
BEGIN
    RAISE EXCEPTION 'delegation event history is append-only';
END;
$delegation_event_immutable_guard$;
-- +goose StatementEnd

CREATE TRIGGER delegation_events_insert_guard
BEFORE INSERT ON access.delegation_events
FOR EACH ROW EXECUTE FUNCTION access.guard_delegation_event_insert();

CREATE TRIGGER delegation_events_no_update_or_delete
BEFORE UPDATE OR DELETE ON access.delegation_events
FOR EACH ROW EXECUTE FUNCTION access.reject_delegation_event_mutation();

CREATE TRIGGER delegation_events_no_truncate
BEFORE TRUNCATE ON access.delegation_events
FOR EACH STATEMENT EXECUTE FUNCTION access.reject_delegation_event_mutation();

-- Delegation rows are retained as the effective projection of an auditable
-- grant. Revocation is a terminal state transition, never physical deletion.
-- +goose StatementBegin
CREATE FUNCTION access.reject_delegation_record_deletion()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_record_delete_guard$
BEGIN
    RAISE EXCEPTION 'delegation records are retained; revoke instead of deleting';
END;
$delegation_record_delete_guard$;
-- +goose StatementEnd

CREATE TRIGGER delegations_no_delete
BEFORE DELETE ON access.delegations
FOR EACH ROW EXECUTE FUNCTION access.reject_delegation_record_deletion();

CREATE TRIGGER delegations_no_truncate
BEFORE TRUNCATE ON access.delegations
FOR EACH STATEMENT EXECUTE FUNCTION access.reject_delegation_record_deletion();

-- +goose Down
DO $delegation_stage_a_rollback_guard$
BEGIN
    IF EXISTS (SELECT 1 FROM access.delegation_events)
       OR EXISTS (
            SELECT 1 FROM access.delegations
             WHERE grant_period_id IS NOT NULL
       ) THEN
        RAISE EXCEPTION 'cannot roll back delegation Stage A after period-bound history exists';
    END IF;
END;
$delegation_stage_a_rollback_guard$;

DROP TRIGGER IF EXISTS delegations_no_truncate ON access.delegations;
DROP TRIGGER IF EXISTS delegations_no_delete ON access.delegations;
DROP FUNCTION IF EXISTS access.reject_delegation_record_deletion();

DROP TRIGGER IF EXISTS delegation_events_no_truncate ON access.delegation_events;
DROP TRIGGER IF EXISTS delegation_events_no_update_or_delete ON access.delegation_events;
DROP TRIGGER IF EXISTS delegation_events_insert_guard ON access.delegation_events;
DROP FUNCTION IF EXISTS access.reject_delegation_event_mutation();
DROP FUNCTION IF EXISTS access.guard_delegation_event_insert();
DROP TABLE IF EXISTS access.delegation_events;

DROP TRIGGER IF EXISTS delegations_grant_period_guard ON access.delegations;
DROP FUNCTION IF EXISTS access.guard_delegation_grant_period();

DROP INDEX IF EXISTS access.delegations_grant_period_grantor_idx;
DROP INDEX IF EXISTS access.delegations_grant_period_delegate_idx;
ALTER TABLE access.delegations
    DROP CONSTRAINT IF EXISTS delegations_grant_period_scope_check;
ALTER TABLE access.delegations
    DROP CONSTRAINT IF EXISTS delegations_id_grant_period_unique;
ALTER TABLE access.delegations
    DROP CONSTRAINT IF EXISTS delegations_grant_period_fk;
ALTER TABLE access.delegations
    DROP COLUMN IF EXISTS grant_period_id;
