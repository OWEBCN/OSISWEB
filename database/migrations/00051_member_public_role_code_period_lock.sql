-- +goose Up

-- Serialize public role-code configuration with period archival. The parent
-- period row is locked before its status is inspected so a concurrent archive
-- cannot commit between the guard check and the position update.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION organization.guard_position_public_role_code_change()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    period_status VARCHAR(16);
BEGIN
    IF NEW.public_role_code IS DISTINCT FROM OLD.public_role_code THEN
        IF OLD.public_role_code IS NOT NULL THEN
            RAISE EXCEPTION 'position public role code cannot be replaced or removed'
                USING ERRCODE = '23514';
        END IF;

        SELECT status
        INTO period_status
        FROM organization.periods
        WHERE id = OLD.period_id
        FOR UPDATE;

        IF NOT FOUND OR period_status = 'archived' THEN
            RAISE EXCEPTION 'cannot configure public role code for an archived or missing period'
                USING ERRCODE = '23514';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose Down

-- Restore the previous guard only when rolling back this migration. This is
-- intentionally the exact prior implementation from migration 00050.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION organization.guard_position_public_role_code_change()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    period_status VARCHAR(16);
BEGIN
    IF NEW.public_role_code IS DISTINCT FROM OLD.public_role_code THEN
        IF OLD.public_role_code IS NOT NULL THEN
            RAISE EXCEPTION 'position public role code cannot be replaced or removed'
                USING ERRCODE = '23514';
        END IF;

        SELECT status
        INTO period_status
        FROM organization.periods
        WHERE id = OLD.period_id;

        IF NOT FOUND OR period_status = 'archived' THEN
            RAISE EXCEPTION 'cannot configure public role code for an archived or missing period'
                USING ERRCODE = '23514';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;
-- +goose StatementEnd
