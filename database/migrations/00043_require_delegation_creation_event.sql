-- +goose Up
-- Delegation Stage B2a: a delegation row cannot commit without its immutable
-- creation event. This is a fail-closed foundation; management remains disabled.

-- The constraint trigger is deferred so a transaction can insert the grant,
-- attach its initial permission set, and append revision 1 before commit.
-- Direct SQL inserts without the event are rejected at transaction end.
-- +goose StatementBegin
CREATE FUNCTION access.require_delegation_creation_event()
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
    ) THEN
        RAISE EXCEPTION 'delegation creation requires an immutable revision 1 event';
    END IF;

    RETURN NULL;
END;
$delegation_creation_event_required$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER delegations_creation_event_required
AFTER INSERT ON access.delegations
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW
EXECUTE FUNCTION access.require_delegation_creation_event();

-- +goose Down
DROP TRIGGER IF EXISTS delegations_creation_event_required ON access.delegations;
DROP FUNCTION IF EXISTS access.require_delegation_creation_event();
