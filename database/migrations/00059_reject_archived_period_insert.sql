-- +goose Up
-- An archived period must be created only through the authenticated,
-- audited active -> archived transition. The legacy NULL/NULL metadata
-- allowance is for rows that already existed before closure metadata shipped;
-- it must not permit a new archived row to bypass the close command.
-- +goose StatementBegin
CREATE FUNCTION organization.reject_archived_period_insert()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $reject_archived_period_insert$
BEGIN
    IF NEW.status = 'archived' OR NEW.closed_at IS NOT NULL OR NEW.closed_by IS NOT NULL THEN
        RAISE EXCEPTION 'organization periods must be created without archived status or closure metadata; use the active-to-archived transition';
    END IF;
    RETURN NEW;
END;
$reject_archived_period_insert$;
-- +goose StatementEnd

CREATE TRIGGER periods_archived_insert_guard
BEFORE INSERT ON organization.periods
FOR EACH ROW
EXECUTE FUNCTION organization.reject_archived_period_insert();

-- +goose Down
DROP TRIGGER IF EXISTS periods_archived_insert_guard ON organization.periods;
DROP FUNCTION IF EXISTS organization.reject_archived_period_insert();
