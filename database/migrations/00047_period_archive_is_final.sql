-- +goose Up
-- Archived organization periods are final: never permit reopening them.
-- This is a narrow lifecycle invariant; it does not authorize or implement
-- period closure, nor does it replace period-first locking on child writes.
-- +goose StatementBegin
CREATE FUNCTION organization.reject_archived_period_reopen()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $period_archive_finality$
BEGIN
    IF OLD.status = 'archived' AND NEW.status IS DISTINCT FROM 'archived' THEN
        RAISE EXCEPTION 'archived organization periods are final and cannot be reopened';
    END IF;

    RETURN NEW;
END;
$period_archive_finality$;
-- +goose StatementEnd

CREATE TRIGGER periods_archived_final_guard
BEFORE UPDATE OF status ON organization.periods
FOR EACH ROW
EXECUTE FUNCTION organization.reject_archived_period_reopen();

-- +goose Down
DROP TRIGGER IF EXISTS periods_archived_final_guard ON organization.periods;
DROP FUNCTION IF EXISTS organization.reject_archived_period_reopen();
