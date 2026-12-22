-- +goose Up
-- Delegation Stage B2b foundation: truthful canonical creation/revocation
-- snapshots and fail-closed protection against unversioned effective-state DML.
-- Amendments remain unavailable until a dedicated atomic routine is implemented.

-- One canonical representation is shared by event validation and deferred
-- permission-set checks. Permission codes are sorted for deterministic JSONB.
-- +goose StatementBegin
CREATE FUNCTION access.delegation_state_snapshot(
    p_delegation_id UUID,
    p_revoked_at TIMESTAMPTZ DEFAULT NULL,
    p_override_revoked_at BOOLEAN DEFAULT FALSE
)
RETURNS JSONB
LANGUAGE SQL
STABLE
AS $delegation_state_snapshot$
    SELECT jsonb_build_object(
        'schema_version', 1,
        'delegation_id', d.id,
        'grantor_user_id', d.grantor_user_id,
        'delegate_user_id', d.delegate_user_id,
        'created_by', d.created_by,
        'grant_period_id', d.grant_period_id,
        'scope_type', d.scope_type,
        'period_id', d.period_id,
        'division_id', d.division_id,
        'project_id', d.project_id,
        'starts_at', d.starts_at,
        'ends_at', d.ends_at,
        'revoked_at', CASE WHEN p_override_revoked_at THEN p_revoked_at ELSE d.revoked_at END,
        'reason', d.reason,
        'created_at', d.created_at,
        'permissions', COALESCE((
            SELECT jsonb_agg(permission.permission_code ORDER BY permission.permission_code)
            FROM access.delegation_permissions AS membership
            JOIN access.permissions AS permission ON permission.id = membership.permission_id
            WHERE membership.delegation_id = d.id
        ), '[]'::jsonb)
    )
    FROM access.delegations AS d
    WHERE d.id = p_delegation_id
$delegation_state_snapshot$;

CREATE FUNCTION access.guard_delegation_effective_update()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_effective_update$
BEGIN
    -- The existing revocation event trigger is the only supported effective
    -- update in this stage. It runs as a nested trigger and may only set the
    -- terminal marker from NULL to its database-authored event timestamp.
    IF pg_trigger_depth() >= 2
       AND OLD.revoked_at IS NULL
       AND NEW.revoked_at IS NOT NULL
       AND (to_jsonb(NEW) - 'revoked_at') = (to_jsonb(OLD) - 'revoked_at') THEN
        RETURN NEW;
    END IF;

    RAISE EXCEPTION 'delegation effective state is immutable outside an approved lifecycle routine';
END;
$delegation_effective_update$;

CREATE FUNCTION access.guard_delegation_permission_revision()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_permission_revision$
DECLARE
    target_delegation_id UUID;
    latest_state JSONB;
BEGIN
    target_delegation_id := CASE WHEN TG_OP = 'DELETE' THEN OLD.delegation_id ELSE NEW.delegation_id END;

    SELECT event.after_state
      INTO latest_state
      FROM access.delegation_events AS event
     WHERE event.delegation_id = target_delegation_id
     ORDER BY event.revision_number DESC
     LIMIT 1;

    IF latest_state IS DISTINCT FROM access.delegation_state_snapshot(target_delegation_id) THEN
        RAISE EXCEPTION 'delegation permission changes require a matching canonical lifecycle revision';
    END IF;

    RETURN NULL;
END;
$delegation_permission_revision$;

CREATE FUNCTION access.guard_delegation_event_snapshot()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_event_snapshot$
DECLARE
    actual_before JSONB;
    expected_after JSONB;
BEGIN
    -- Timestamp is authored by the database before snapshot validation.
    NEW.occurred_at := clock_timestamp();

    IF NEW.event_type = 'created' THEN
        IF NEW.before_state IS NOT NULL THEN
            RAISE EXCEPTION 'creation event before_state must be NULL';
        END IF;
        expected_after := access.delegation_state_snapshot(NEW.delegation_id);
    ELSIF NEW.event_type = 'revoked' THEN
        actual_before := access.delegation_state_snapshot(NEW.delegation_id);
        expected_after := access.delegation_state_snapshot(NEW.delegation_id, NEW.occurred_at, TRUE);
        IF NEW.before_state IS DISTINCT FROM actual_before THEN
            RAISE EXCEPTION 'revocation before_state does not match the locked effective state';
        END IF;
    ELSE
        RAISE EXCEPTION 'amendment events are unavailable until the atomic amendment routine is installed';
    END IF;

    IF NEW.after_state IS DISTINCT FROM expected_after THEN
        RAISE EXCEPTION 'delegation event after_state does not match the canonical effective state';
    END IF;

    RETURN NEW;
END;
$delegation_event_snapshot$;
-- +goose StatementEnd

CREATE TRIGGER delegations_effective_update_guard
BEFORE UPDATE ON access.delegations
FOR EACH ROW EXECUTE FUNCTION access.guard_delegation_effective_update();

-- A deferred check allows initial permission membership to be inserted before
-- the revision-1 created event, but rejects any committed permission mutation
-- that is not represented by the latest canonical event snapshot.
CREATE CONSTRAINT TRIGGER delegation_permissions_revision_required
AFTER INSERT OR UPDATE OR DELETE ON access.delegation_permissions
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION access.guard_delegation_permission_revision();

CREATE TRIGGER delegation_events_canonical_snapshot_guard
BEFORE INSERT ON access.delegation_events
FOR EACH ROW EXECUTE FUNCTION access.guard_delegation_event_snapshot();

-- Strengthen the existing deferred creation check: presence alone is not enough;
-- the creation event must truthfully describe the complete initial state.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.require_delegation_creation_event()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $delegation_creation_event_required$
BEGIN
    IF NOT EXISTS (
        SELECT 1
          FROM access.delegation_events AS event
         WHERE event.delegation_id = NEW.id
           AND event.event_type = 'created'
           AND event.revision_number = 1
           AND event.grant_period_id = NEW.grant_period_id
           AND event.actor_user_id = NEW.grantor_user_id
           AND event.before_state IS NULL
           AND event.after_state = access.delegation_state_snapshot(NEW.id)
    ) THEN
        RAISE EXCEPTION 'delegation creation requires a truthful canonical revision 1 event';
    END IF;

    RETURN NULL;
END;
$delegation_creation_event_required$;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER IF EXISTS delegation_events_canonical_snapshot_guard ON access.delegation_events;
DROP TRIGGER IF EXISTS delegation_permissions_revision_required ON access.delegation_permissions;
DROP TRIGGER IF EXISTS delegations_effective_update_guard ON access.delegations;
DROP FUNCTION IF EXISTS access.guard_delegation_event_snapshot();
DROP FUNCTION IF EXISTS access.guard_delegation_permission_revision();
DROP FUNCTION IF EXISTS access.guard_delegation_effective_update();
DROP FUNCTION IF EXISTS access.delegation_state_snapshot(UUID, TIMESTAMPTZ, BOOLEAN);
