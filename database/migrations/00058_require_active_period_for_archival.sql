-- +goose Up
-- The close API already rejects non-active periods. Enforce the same state
-- transition invariant at the database boundary, including direct SQL writers.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION organization.guard_period_closure_metadata()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $period_closure_metadata$
BEGIN
    IF OLD.status = 'archived' THEN
        IF NEW.status IS DISTINCT FROM OLD.status
           OR NEW.closed_at IS DISTINCT FROM OLD.closed_at
           OR NEW.closed_by IS DISTINCT FROM OLD.closed_by THEN
            RAISE EXCEPTION 'archived organization periods are final and closure metadata is immutable';
        END IF;
        RETURN NEW;
    END IF;

    IF NEW.status = 'archived' AND OLD.status IS DISTINCT FROM 'active' THEN
        RAISE EXCEPTION 'only an active organization period can be archived';
    END IF;

    IF NEW.status = 'archived' THEN
        IF NEW.closed_at IS NULL OR NEW.closed_by IS NULL THEN
            RAISE EXCEPTION 'period closure requires authenticated closure metadata';
        END IF;
    ELSIF NEW.closed_at IS NOT NULL OR NEW.closed_by IS NOT NULL THEN
        RAISE EXCEPTION 'closure metadata is only valid during active-to-archived transition';
    END IF;

    IF OLD.closed_at IS NOT NULL OR OLD.closed_by IS NOT NULL THEN
        IF NEW.closed_at IS DISTINCT FROM OLD.closed_at
           OR NEW.closed_by IS DISTINCT FROM OLD.closed_by THEN
            RAISE EXCEPTION 'period closure metadata cannot be changed';
        END IF;
    END IF;

    RETURN NEW;
END;
$period_closure_metadata$;
-- +goose StatementEnd

-- +goose Down
-- Restore the original 00057 guard semantics when rolling this migration back.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION organization.guard_period_closure_metadata()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $period_closure_metadata$
BEGIN
    IF OLD.status = 'archived' THEN
        IF NEW.status IS DISTINCT FROM OLD.status
           OR NEW.closed_at IS DISTINCT FROM OLD.closed_at
           OR NEW.closed_by IS DISTINCT FROM OLD.closed_by THEN
            RAISE EXCEPTION 'archived organization periods are final and closure metadata is immutable';
        END IF;
        RETURN NEW;
    END IF;

    IF NEW.status = 'archived' THEN
        IF NEW.closed_at IS NULL OR NEW.closed_by IS NULL THEN
            RAISE EXCEPTION 'period closure requires authenticated closure metadata';
        END IF;
    ELSIF NEW.closed_at IS NOT NULL OR NEW.closed_by IS NOT NULL THEN
        RAISE EXCEPTION 'closure metadata is only valid during active-to-archived transition';
    END IF;

    IF OLD.closed_at IS NOT NULL OR OLD.closed_by IS NOT NULL THEN
        IF NEW.closed_at IS DISTINCT FROM OLD.closed_at
           OR NEW.closed_by IS DISTINCT FROM OLD.closed_by THEN
            RAISE EXCEPTION 'period closure metadata cannot be changed';
        END IF;
    END IF;

    RETURN NEW;
END;
$period_closure_metadata$;
-- +goose StatementEnd
