-- +goose Up
-- Delegation Stage B2b foundation: canonical snapshots and same-transaction
-- effective-state enforcement. Management remains disabled; no runtime grants.

ALTER TABLE access.delegation_events
    ADD COLUMN mutation_txid BIGINT NOT NULL DEFAULT txid_current();

-- Canonical state deliberately excludes revoked_at: terminal revocation is
-- represented by the immutable event type, while terms and permissions remain
-- available for audit. The permission codes are sorted for stable JSONB equality.
-- +goose StatementBegin
CREATE FUNCTION access.delegation_state_snapshot(p_delegation_id UUID)
RETURNS JSONB
LANGUAGE SQL
STABLE
AS $delegation_state_snapshot$
    SELECT jsonb_build_object(
        'version', 1,
        'delegation_id', delegation.id,
        'grantor_user_id', delegation.grantor_user_id,
        'delegate_user_id', delegation.delegate_user_id,
        'created_by', delegation.created_by,
        'grant_period_id', delegation.grant_period_id,
        'scope_type', delegation.scope_type,
        'period_id', delegation.period_id,
        'division_id', delegation.division_id,
        'project_id', delegation.project_id,
        'starts_at', delegation.starts_at,
        'ends_at', delegation.ends_at,
        'revoked_at', delegation.revoked_at,
        'reason', delegation.reason,
        'created_at', delegation.created_at,
        'permissions', COALESCE((
            SELECT jsonb_agg(permission.permission_code ORDER BY permission.permission_code)
              FROM access.delegation_permissions AS delegated_permission
              JOIN access.permissions AS permission
                ON permission.id = delegated_permission.permission_id
             WHERE delegated_permission.delegation_id = delegation.id
        ), '[]'::jsonb)
    )
      FROM access.delegations AS delegation
     WHERE delegation.id = p_delegation_id;
$delegation_state_snapshot$;

CREATE FUNCTION access.guard_delegation_event_snapshot()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_event_snapshot_guard$
DECLARE
    current_state JSONB;
BEGIN
    NEW.mutation_txid := txid_current();
    current_state := access.delegation_state_snapshot(NEW.delegation_id);

    IF current_state IS NULL THEN
        RAISE EXCEPTION 'delegation snapshot requires an existing delegation';
    END IF;

    IF NEW.event_type = 'created' THEN
        IF NEW.before_state IS NOT NULL THEN
            RAISE EXCEPTION 'creation event before_state must be NULL';
        END IF;
        -- Derive the complete initial state after the initial permission set
        -- has been written in this transaction.
        NEW.after_state := current_state;
    ELSIF NEW.event_type = 'revoked' THEN
        IF NEW.occurred_at IS DISTINCT FROM (current_state->>'revoked_at')::timestamptz THEN
            RAISE EXCEPTION 'revocation event timestamp must match the database-authored terminal state';
        END IF;
        NEW.before_state := jsonb_set(current_state, '{revoked_at}', 'null'::jsonb, TRUE);
        NEW.after_state := current_state;
    ELSE
        IF NEW.before_state IS DISTINCT FROM current_state THEN
            RAISE EXCEPTION 'delegation event before_state must match the locked current state';
        END IF;
        IF NEW.event_type = 'amended' AND NEW.after_state IS NOT DISTINCT FROM NEW.before_state THEN
            RAISE EXCEPTION 'amendment event must describe an effective state change';
        END IF;
    END IF;

    RETURN NEW;
END;
$delegation_event_snapshot_guard$;

CREATE FUNCTION access.guard_delegation_effective_update()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_effective_update_guard$
DECLARE
    has_matching_event BOOLEAN;
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id
       OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
        RAISE EXCEPTION 'delegation primary identity and creation timestamp are immutable';
    END IF;

    -- The existing event-insert trigger performs this nested terminal update
    -- before its event row is inserted. No caller-issued UPDATE has this depth.
    IF pg_trigger_depth() >= 2
       AND OLD.revoked_at IS NULL
       AND NEW.revoked_at IS NOT NULL
       AND (to_jsonb(NEW) - 'revoked_at') = (to_jsonb(OLD) - 'revoked_at') THEN
        RETURN NEW;
    END IF;

    IF NEW.scope_type = 'project' THEN
        RAISE EXCEPTION 'project-scoped delegations are not supported';
    END IF;
    IF NEW.scope_type IN ('period', 'division')
       AND NEW.period_id IS DISTINCT FROM NEW.grant_period_id THEN
        RAISE EXCEPTION 'delegation resource period must remain its original grant period';
    END IF;

    IF NEW.scope_type IS DISTINCT FROM OLD.scope_type
       OR NEW.period_id IS DISTINCT FROM OLD.period_id
       OR NEW.division_id IS DISTINCT FROM OLD.division_id
       OR NEW.project_id IS DISTINCT FROM OLD.project_id
       OR NEW.starts_at IS DISTINCT FROM OLD.starts_at
       OR NEW.ends_at IS DISTINCT FROM OLD.ends_at
       OR NEW.reason IS DISTINCT FROM OLD.reason THEN
        SELECT EXISTS (
            SELECT 1
              FROM access.delegation_events AS event
             WHERE event.delegation_id = OLD.id
               AND event.event_type = 'amended'
               AND event.mutation_txid = txid_current()
               AND event.before_state = access.delegation_state_snapshot(OLD.id)
        ) INTO has_matching_event;
        IF NOT has_matching_event THEN
            RAISE EXCEPTION 'delegation term changes require a same-transaction amendment event';
        END IF;
    END IF;

    IF NEW.revoked_at IS DISTINCT FROM OLD.revoked_at THEN
        SELECT EXISTS (
            SELECT 1
              FROM access.delegation_events AS event
             WHERE event.delegation_id = OLD.id
               AND event.event_type = 'revoked'
               AND event.mutation_txid = txid_current()
        ) INTO has_matching_event;
        IF NOT has_matching_event THEN
            RAISE EXCEPTION 'delegation revocation requires a same-transaction revocation event';
        END IF;
    END IF;

    RETURN NEW;
END;
$delegation_effective_update_guard$;

CREATE FUNCTION access.guard_delegation_permission_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_permission_mutation_guard$
DECLARE
    target_delegation_id UUID;
    has_matching_event BOOLEAN;
BEGIN
    IF TG_OP = 'UPDATE'
       AND (NEW.delegation_id IS DISTINCT FROM OLD.delegation_id
            OR NEW.created_at IS DISTINCT FROM OLD.created_at) THEN
        RAISE EXCEPTION 'delegation permission membership identity and creation timestamp are immutable';
    END IF;

    target_delegation_id := CASE WHEN TG_OP = 'DELETE' THEN OLD.delegation_id ELSE NEW.delegation_id END;

    SELECT EXISTS (
        SELECT 1
          FROM access.delegation_events AS event
         WHERE event.delegation_id = target_delegation_id
           AND event.event_type = 'amended'
           AND event.mutation_txid = txid_current()
    ) INTO has_matching_event;

    -- Initial permission membership is part of the same transaction that
    -- creates the delegation. The deferred snapshot constraint below requires
    -- its revision-1 created event before commit.
    IF NOT has_matching_event
       AND TG_OP = 'INSERT'
       AND EXISTS (
           SELECT 1
             FROM access.delegations AS delegation
            WHERE delegation.id = target_delegation_id
              AND delegation.created_at = transaction_timestamp()
       )
       AND NOT EXISTS (
           SELECT 1 FROM access.delegation_events AS event
            WHERE event.delegation_id = target_delegation_id
       ) THEN
        RETURN NEW;
    END IF;

    IF NOT has_matching_event THEN
        RAISE EXCEPTION 'delegation permission changes require a same-transaction lifecycle event';
    END IF;

    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$delegation_permission_mutation_guard$;

CREATE FUNCTION access.require_latest_delegation_snapshot()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_snapshot_constraint$
DECLARE
    target_delegation_id UUID;
    expected_state JSONB;
    latest_txid BIGINT;
    actual_state JSONB;
BEGIN
    IF TG_TABLE_NAME = 'delegation_events' THEN
        target_delegation_id := NEW.delegation_id;
    ELSIF TG_TABLE_NAME = 'delegation_permissions' THEN
        target_delegation_id := CASE WHEN TG_OP = 'DELETE' THEN OLD.delegation_id ELSE NEW.delegation_id END;
    ELSIF TG_OP = 'DELETE' THEN
        target_delegation_id := OLD.id;
    ELSE
        target_delegation_id := NEW.id;
    END IF;

    SELECT event.after_state, event.mutation_txid
      INTO expected_state, latest_txid
      FROM access.delegation_events AS event
     WHERE event.delegation_id = target_delegation_id
     ORDER BY event.revision_number DESC
     LIMIT 1;

    IF NOT FOUND OR latest_txid <> txid_current() THEN
        RAISE EXCEPTION 'delegation effective-state mutation requires a lifecycle event in the same transaction';
    END IF;

    actual_state := access.delegation_state_snapshot(target_delegation_id);
    IF expected_state IS DISTINCT FROM actual_state THEN
        RAISE EXCEPTION 'delegation lifecycle after_state does not match the final effective state';
    END IF;

    RETURN NULL;
END;
$delegation_snapshot_constraint$;
-- +goose StatementEnd

CREATE TRIGGER delegation_events_snapshot_guard
BEFORE INSERT ON access.delegation_events
FOR EACH ROW EXECUTE FUNCTION access.guard_delegation_event_snapshot();

CREATE TRIGGER delegations_effective_update_guard
BEFORE UPDATE ON access.delegations
FOR EACH ROW EXECUTE FUNCTION access.guard_delegation_effective_update();

CREATE TRIGGER delegation_permissions_revision_guard
BEFORE INSERT OR UPDATE OR DELETE ON access.delegation_permissions
FOR EACH ROW EXECUTE FUNCTION access.guard_delegation_permission_mutation();

CREATE CONSTRAINT TRIGGER delegation_events_snapshot_consistency
AFTER INSERT ON access.delegation_events
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION access.require_latest_delegation_snapshot();

CREATE CONSTRAINT TRIGGER delegations_snapshot_consistency
AFTER UPDATE ON access.delegations
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION access.require_latest_delegation_snapshot();

CREATE CONSTRAINT TRIGGER delegation_permissions_snapshot_consistency
AFTER INSERT OR UPDATE OR DELETE ON access.delegation_permissions
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION access.require_latest_delegation_snapshot();

-- +goose Down
-- Refuse rollback once canonical lifecycle events have been written.
-- +goose StatementBegin
DO $delegation_snapshot_rollback_guard$
BEGIN
    IF EXISTS (SELECT 1 FROM access.delegation_events WHERE mutation_txid IS NOT NULL) THEN
        RAISE EXCEPTION 'cannot roll back canonical delegation snapshot enforcement after lifecycle history exists';
    END IF;
END;
$delegation_snapshot_rollback_guard$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS delegation_permissions_snapshot_consistency ON access.delegation_permissions;
DROP TRIGGER IF EXISTS delegations_snapshot_consistency ON access.delegations;
DROP TRIGGER IF EXISTS delegation_events_snapshot_consistency ON access.delegation_events;
DROP TRIGGER IF EXISTS delegation_permissions_revision_guard ON access.delegation_permissions;
DROP TRIGGER IF EXISTS delegations_effective_update_guard ON access.delegations;
DROP TRIGGER IF EXISTS delegation_events_snapshot_guard ON access.delegation_events;

DROP FUNCTION IF EXISTS access.require_latest_delegation_snapshot();
DROP FUNCTION IF EXISTS access.guard_delegation_permission_mutation();
DROP FUNCTION IF EXISTS access.guard_delegation_effective_update();
DROP FUNCTION IF EXISTS access.guard_delegation_event_snapshot();
DROP FUNCTION IF EXISTS access.delegation_state_snapshot(UUID);

ALTER TABLE access.delegation_events DROP COLUMN IF EXISTS mutation_txid;
