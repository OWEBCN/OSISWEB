-- +goose Up
-- An archived period is a permanent historical boundary. Child-row foreign
-- keys do not protect an otherwise empty period row from direct deletion.
-- Preserve the archived period and its closure identity even when no child
-- records currently reference it.
-- +goose StatementBegin
CREATE FUNCTION organization.reject_archived_period_delete()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $reject_archived_period_delete$
BEGIN
    IF OLD.status = 'archived' THEN
        RAISE EXCEPTION 'archived organization periods are final and cannot be deleted';
    END IF;
    RETURN OLD;
END;
$reject_archived_period_delete$;
-- +goose StatementEnd

CREATE TRIGGER periods_archived_delete_guard
BEFORE DELETE ON organization.periods
FOR EACH ROW
EXECUTE FUNCTION organization.reject_archived_period_delete();

-- TRUNCATE does not fire row-level DELETE triggers. Guard it separately so
-- TRUNCATE [CASCADE] cannot erase archived period history.
-- +goose StatementBegin
CREATE FUNCTION organization.reject_archived_period_truncate()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $reject_archived_period_truncate$
BEGIN
    IF EXISTS (SELECT 1 FROM organization.periods WHERE status = 'archived') THEN
        RAISE EXCEPTION 'organization periods containing archived rows cannot be truncated';
    END IF;
    RETURN NULL;
END;
$reject_archived_period_truncate$;
-- +goose StatementEnd

CREATE TRIGGER periods_archived_truncate_guard
BEFORE TRUNCATE ON organization.periods
FOR EACH STATEMENT
EXECUTE FUNCTION organization.reject_archived_period_truncate();

-- +goose Down
DROP TRIGGER IF EXISTS periods_archived_truncate_guard ON organization.periods;
DROP FUNCTION IF EXISTS organization.reject_archived_period_truncate();
DROP TRIGGER IF EXISTS periods_archived_delete_guard ON organization.periods;
DROP FUNCTION IF EXISTS organization.reject_archived_period_delete();
