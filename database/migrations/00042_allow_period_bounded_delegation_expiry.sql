-- +goose Up
-- Delegation Stage B1: allow a delegation to remain valid until its
-- immutable grant period closes, without requiring an artificial expiry.
ALTER TABLE access.delegations
    ALTER COLUMN ends_at DROP NOT NULL;

ALTER TABLE access.delegations
    DROP CONSTRAINT delegations_time_check;

ALTER TABLE access.delegations
    ADD CONSTRAINT delegations_time_check
    CHECK (ends_at IS NULL OR ends_at > starts_at);

-- +goose Down
-- Refuse rollback while any delegation relies on period-bounded expiry.
DO $delegation_expiry_rollback_guard$
BEGIN
    IF EXISTS (SELECT 1 FROM access.delegations WHERE ends_at IS NULL) THEN
        RAISE EXCEPTION 'cannot restore required delegation expiry while NULL ends_at rows exist';
    END IF;
END;
$delegation_expiry_rollback_guard$;

ALTER TABLE access.delegations
    DROP CONSTRAINT delegations_time_check;

ALTER TABLE access.delegations
    ADD CONSTRAINT delegations_time_check CHECK (ends_at > starts_at);

ALTER TABLE access.delegations
    ALTER COLUMN ends_at SET NOT NULL;
