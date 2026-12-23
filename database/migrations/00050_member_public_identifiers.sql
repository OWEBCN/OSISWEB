-- +goose Up

-- Public identifiers are display/reference codes only. UUID primary keys remain
-- authoritative and these codes never participate in authorization decisions.

CREATE SEQUENCE organization.member_public_id_seq
    AS BIGINT
    MINVALUE 1
    NO MAXVALUE
    START WITH 1
    INCREMENT BY 1
    NO CYCLE;

ALTER TABLE organization.members
    ADD COLUMN public_id VARCHAR(32);

WITH numbered AS (
    SELECT id, ROW_NUMBER() OVER (ORDER BY created_at, id) AS ordinal
    FROM organization.members
)
UPDATE organization.members AS member
SET public_id = 'OID.' || LPAD(numbered.ordinal::text, 6, '0')
FROM numbered
WHERE numbered.id = member.id;

SELECT SETVAL(
    'organization.member_public_id_seq',
    COALESCE(MAX(SUBSTRING(public_id FROM 5)::BIGINT), 0) + 1,
    FALSE
)
FROM organization.members;

ALTER TABLE organization.members
    ALTER COLUMN public_id SET NOT NULL,
    ADD CONSTRAINT members_public_id_format_check
        CHECK (public_id ~ '^OID\.[0-9]{6,}$'),
    ADD CONSTRAINT members_public_id_unique UNIQUE (public_id);

-- +goose StatementBegin
CREATE FUNCTION organization.assign_member_public_id()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.public_id IS DISTINCT FROM OLD.public_id THEN
            RAISE EXCEPTION 'member public ID is immutable'
                USING ERRCODE = '23514';
        END IF;
        RETURN NEW;
    END IF;

    NEW.public_id := 'OID.' || LPAD(
        NEXTVAL('organization.member_public_id_seq')::text, 6, '0'
    );
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER members_public_id_immutable
BEFORE INSERT OR UPDATE OF public_id ON organization.members
FOR EACH ROW
EXECUTE FUNCTION organization.assign_member_public_id();

-- A person's number is allocated once per membership/period, not once per
-- appointment. Reappointments and division transfers therefore retain it.
ALTER TABLE organization.memberships
    ADD COLUMN period_person_number BIGINT;

WITH numbered AS (
    SELECT id,
           ROW_NUMBER() OVER (
               PARTITION BY period_id
               ORDER BY created_at, id
           ) AS ordinal
    FROM organization.memberships
)
UPDATE organization.memberships AS membership
SET period_person_number = numbered.ordinal
FROM numbered
WHERE numbered.id = membership.id;

ALTER TABLE organization.memberships
    ALTER COLUMN period_person_number SET NOT NULL,
    ADD CONSTRAINT memberships_period_person_number_positive
        CHECK (period_person_number > 0),
    ADD CONSTRAINT memberships_period_person_number_unique
        UNIQUE (period_id, period_person_number);

CREATE TABLE organization.period_membership_counters (
    period_id UUID PRIMARY KEY
        REFERENCES organization.periods(id) ON DELETE RESTRICT,
    last_number BIGINT NOT NULL CHECK (last_number >= 0)
);

INSERT INTO organization.period_membership_counters(period_id, last_number)
SELECT period_id, MAX(period_person_number)
FROM organization.memberships
GROUP BY period_id;

-- Counter state is append-only: allocator transactions may advance it by one,
-- but nobody may reset/delete it and make an issued number available again.
-- +goose StatementBegin
CREATE FUNCTION organization.guard_period_membership_counter()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.last_number <> 1 THEN
            RAISE EXCEPTION 'period membership counter must start at one'
                USING ERRCODE = '23514';
        END IF;
        -- INSERT .. ON CONFLICT uses this path for every allocation after the
        -- first; an existing counter row is then advanced by the guarded UPDATE.
        IF EXISTS (
            SELECT 1 FROM organization.period_membership_counters
            WHERE period_id = NEW.period_id
        ) THEN
            RETURN NEW;
        END IF;
        IF EXISTS (
            SELECT 1 FROM organization.memberships
            WHERE period_id = NEW.period_id
        ) THEN
            RAISE EXCEPTION 'period membership counter cannot be initialized over existing history'
                USING ERRCODE = '23514';
        END IF;
        RETURN NEW;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF NEW.period_id IS DISTINCT FROM OLD.period_id
           OR NEW.last_number <> OLD.last_number + 1 THEN
            RAISE EXCEPTION 'period membership counter may only advance by one'
                USING ERRCODE = '23514';
        END IF;
        RETURN NEW;
    END IF;

    RAISE EXCEPTION 'period membership counters are retained and cannot be deleted or truncated'
        USING ERRCODE = '23514';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER period_membership_counters_guard_rows
BEFORE INSERT OR UPDATE OR DELETE ON organization.period_membership_counters
FOR EACH ROW
EXECUTE FUNCTION organization.guard_period_membership_counter();

CREATE TRIGGER period_membership_counters_guard_truncate
BEFORE TRUNCATE ON organization.period_membership_counters
FOR EACH STATEMENT
EXECUTE FUNCTION organization.guard_period_membership_counter();

-- +goose StatementBegin
CREATE FUNCTION organization.allocate_period_person_number()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    period_status VARCHAR(16);
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.member_id IS DISTINCT FROM OLD.member_id
           OR NEW.period_id IS DISTINCT FROM OLD.period_id
           OR NEW.period_person_number IS DISTINCT FROM OLD.period_person_number THEN
            RAISE EXCEPTION 'membership period identity is immutable'
                USING ERRCODE = '23514';
        END IF;
        RETURN NEW;
    END IF;

    -- Parent period first: serialize allocation with period archival and all
    -- other period-scoped writers.
    SELECT status
    INTO period_status
    FROM organization.periods
    WHERE id = NEW.period_id
    FOR UPDATE;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'membership period does not exist'
            USING ERRCODE = '23503';
    END IF;
    IF period_status = 'archived' THEN
        RAISE EXCEPTION 'cannot create membership in an archived period'
            USING ERRCODE = '23514';
    END IF;

    INSERT INTO organization.period_membership_counters(period_id, last_number)
    VALUES (NEW.period_id, 1)
    ON CONFLICT (period_id)
    DO UPDATE SET last_number = organization.period_membership_counters.last_number + 1
    RETURNING last_number INTO NEW.period_person_number;

    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER memberships_allocate_period_person_number
BEFORE INSERT OR UPDATE OF member_id, period_id, period_person_number
ON organization.memberships
FOR EACH ROW
EXECUTE FUNCTION organization.allocate_period_person_number();

-- Membership rows are the durable person/period identity. Leaving and
-- rejoining is represented by lifecycle state, never delete-and-recreate.
-- +goose StatementBegin
CREATE FUNCTION organization.reject_membership_history_deletion()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'period memberships are retained as permanent history'
        USING ERRCODE = '23514';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER memberships_reject_delete
BEFORE DELETE ON organization.memberships
FOR EACH ROW
EXECUTE FUNCTION organization.reject_membership_history_deletion();

CREATE TRIGGER memberships_reject_truncate
BEFORE TRUNCATE ON organization.memberships
FOR EACH STATEMENT
EXECUTE FUNCTION organization.reject_membership_history_deletion();

-- These mappings must be explicitly populated from the approved organization
-- catalog. We intentionally do not infer them from free-form period/position
-- names or codes.
ALTER TABLE organization.periods
    ADD COLUMN public_period_code VARCHAR(3),
    ADD CONSTRAINT periods_public_period_code_format_check
        CHECK (public_period_code IS NULL OR public_period_code ~ '^[0-9]{3}$'),
    ADD CONSTRAINT periods_public_period_code_unique
        UNIQUE (public_period_code);

ALTER TABLE organization.positions
    ADD COLUMN public_role_code VARCHAR(2),
    ADD CONSTRAINT positions_public_role_code_check
        CHECK (
            public_role_code IS NULL OR public_role_code IN (
                'PB', 'KO', 'WO', 'BB', 'SB',
                'KP', 'WP', 'AP', 'KM', 'WM', 'AM',
                'KH', 'WH', 'AH', 'KK', 'WK', 'AK',
                'KB', 'WB', 'AB'
            )
        );

CREATE UNIQUE INDEX positions_period_public_role_code_unique
    ON organization.positions(period_id, public_role_code)
    WHERE public_role_code IS NOT NULL;

CREATE TABLE organization.membership_role_identifiers (
    membership_id UUID NOT NULL,
    period_id UUID NOT NULL,
    role_code VARCHAR(2) NOT NULL CHECK (
        role_code IN (
            'PB', 'KO', 'WO', 'BB', 'SB',
            'KP', 'WP', 'AP', 'KM', 'WM', 'AM',
            'KH', 'WH', 'AH', 'KK', 'WK', 'AK',
            'KB', 'WB', 'AB'
        )
    ),
    public_code VARCHAR(48) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT membership_role_identifiers_pk
        PRIMARY KEY (membership_id, period_id, role_code),
    CONSTRAINT membership_role_identifiers_code_unique
        UNIQUE (period_id, public_code),
    CONSTRAINT membership_role_identifiers_membership_code_unique
        UNIQUE (membership_id, period_id, public_code),
    CONSTRAINT membership_role_identifiers_membership_fk
        FOREIGN KEY (membership_id, period_id)
        REFERENCES organization.memberships(id, period_id)
        ON DELETE RESTRICT,
    CONSTRAINT membership_role_identifiers_format_check
        CHECK (public_code ~ '^O(PB|KO|WO|BB|SB|KP|WP|AP|KM|WM|AM|KH|WH|AH|KK|WK|AK|KB|WB|AB)\.[0-9]{3}\.[0-9]{2,}$')
);


-- A structural role identifier is historical identity, not a mutable label.
-- Retain it even if all related appointment rows later end or are corrected.
-- +goose StatementBegin
CREATE FUNCTION organization.reject_membership_role_identifier_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'membership role identifiers are immutable and retained'
        USING ERRCODE = '23514';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER membership_role_identifiers_immutable
BEFORE UPDATE OR DELETE ON organization.membership_role_identifiers
FOR EACH ROW
EXECUTE FUNCTION organization.reject_membership_role_identifier_mutation();

CREATE TRIGGER membership_role_identifiers_no_truncate
BEFORE TRUNCATE ON organization.membership_role_identifiers
FOR EACH STATEMENT
EXECUTE FUNCTION organization.reject_membership_role_identifier_mutation();

ALTER TABLE organization.member_appointments
    ADD COLUMN public_code VARCHAR(48),
    ADD CONSTRAINT member_appointments_public_code_fk
        FOREIGN KEY (membership_id, period_id, public_code)
        REFERENCES organization.membership_role_identifiers(
            membership_id, period_id, public_code
        )
        ON DELETE RESTRICT;

-- +goose StatementBegin
CREATE FUNCTION organization.refresh_member_appointment_public_codes(target_period_id UUID)
RETURNS VOID
LANGUAGE plpgsql
AS $$
DECLARE
    period_status VARCHAR(16);
BEGIN
    -- Backfill follows the same parent-period-first lock order as ordinary
    -- appointment mutations and is never permitted after archival.
    SELECT status INTO period_status
    FROM organization.periods
    WHERE id = target_period_id
    FOR UPDATE;

    IF NOT FOUND OR period_status = 'archived' THEN
        RAISE EXCEPTION 'cannot backfill appointment identifiers for an archived or missing period'
            USING ERRCODE = '23514';
    END IF;

    UPDATE organization.member_appointments AS appointment
    SET public_code = NULL
    WHERE appointment.period_id = target_period_id
      AND appointment.public_code IS NULL
      AND EXISTS (
          SELECT 1
          FROM organization.memberships AS membership
          JOIN organization.periods AS period
            ON period.id = membership.period_id
          JOIN organization.positions AS position
            ON position.id = appointment.position_id
           AND position.period_id = appointment.period_id
          WHERE membership.id = appointment.membership_id
            AND membership.period_id = appointment.period_id
            AND membership.period_person_number IS NOT NULL
            AND period.public_period_code IS NOT NULL
            AND position.public_role_code IS NOT NULL
      );
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION organization.assign_member_appointment_public_code()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    period_status VARCHAR(16);
    period_code VARCHAR(3);
    resolved_role_code VARCHAR(2);
    person_number BIGINT;
    resolved_code VARCHAR(48);
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.membership_id IS DISTINCT FROM OLD.membership_id
           OR NEW.period_id IS DISTINCT FROM OLD.period_id
           OR NEW.position_id IS DISTINCT FROM OLD.position_id THEN
            RAISE EXCEPTION 'appointment structural identity is immutable'
                USING ERRCODE = '23514';
        END IF;
        IF OLD.public_code IS NOT NULL
           AND NEW.public_code IS DISTINCT FROM OLD.public_code THEN
            RAISE EXCEPTION 'appointment public code is immutable'
                USING ERRCODE = '23514';
        END IF;
    END IF;

    SELECT status, public_period_code
    INTO period_status, period_code
    FROM organization.periods
    WHERE id = NEW.period_id
    FOR UPDATE;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'appointment period does not exist'
            USING ERRCODE = '23503';
    END IF;
    IF TG_OP = 'INSERT' AND period_status = 'archived' THEN
        RAISE EXCEPTION 'cannot create appointment in an archived period'
            USING ERRCODE = '23514';
    END IF;

    SELECT position.public_role_code, membership.period_person_number
    INTO resolved_role_code, person_number
    FROM organization.positions AS position
    JOIN organization.memberships AS membership
      ON membership.id = NEW.membership_id
     AND membership.period_id = NEW.period_id
    WHERE position.id = NEW.position_id
      AND position.period_id = NEW.period_id;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'appointment position or membership does not match period'
            USING ERRCODE = '23503';
    END IF;

    IF period_code IS NULL OR resolved_role_code IS NULL THEN
        NEW.public_code := NULL;
        RETURN NEW;
    END IF;

    resolved_code := 'O' || resolved_role_code || '.' || period_code || '.' ||
        LPAD(person_number::text, 2, '0');

    INSERT INTO organization.membership_role_identifiers(
        membership_id, period_id, role_code, public_code
    )
    VALUES (NEW.membership_id, NEW.period_id, resolved_role_code, resolved_code)
    ON CONFLICT (membership_id, period_id, role_code) DO NOTHING;

    SELECT public_code
    INTO NEW.public_code
    FROM organization.membership_role_identifiers
    WHERE membership_id = NEW.membership_id
      AND period_id = NEW.period_id
      AND role_code = resolved_role_code;

    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER member_appointments_assign_public_code
BEFORE INSERT OR UPDATE OF membership_id, period_id, position_id, public_code
ON organization.member_appointments
FOR EACH ROW
EXECUTE FUNCTION organization.assign_member_appointment_public_code();

-- +goose StatementBegin
CREATE FUNCTION organization.guard_period_public_code_change()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.public_period_code IS DISTINCT FROM OLD.public_period_code THEN
        IF OLD.public_period_code IS NOT NULL THEN
            RAISE EXCEPTION 'period public code cannot be replaced or removed'
                USING ERRCODE = '23514';
        END IF;
        IF OLD.status = 'archived' THEN
            RAISE EXCEPTION 'cannot configure public code for an archived period'
                USING ERRCODE = '23514';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER periods_public_code_immutable
BEFORE UPDATE OF public_period_code ON organization.periods
FOR EACH ROW
EXECUTE FUNCTION organization.guard_period_public_code_change();

-- +goose StatementBegin
CREATE FUNCTION organization.guard_position_public_role_code_change()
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
        SELECT status INTO period_status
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

CREATE TRIGGER positions_public_role_code_immutable
BEFORE UPDATE OF public_role_code ON organization.positions
FOR EACH ROW
EXECUTE FUNCTION organization.guard_position_public_role_code_change();

-- +goose StatementBegin
CREATE FUNCTION organization.refresh_appointments_after_period_code()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF OLD.public_period_code IS NULL AND NEW.public_period_code IS NOT NULL THEN
        PERFORM organization.refresh_member_appointment_public_codes(NEW.id);
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER periods_refresh_appointment_codes
AFTER UPDATE OF public_period_code ON organization.periods
FOR EACH ROW
EXECUTE FUNCTION organization.refresh_appointments_after_period_code();

-- +goose Down

DROP TRIGGER IF EXISTS periods_refresh_appointment_codes ON organization.periods;
DROP FUNCTION IF EXISTS organization.refresh_appointments_after_period_code();
DROP TRIGGER IF EXISTS positions_public_role_code_immutable ON organization.positions;
DROP FUNCTION IF EXISTS organization.guard_position_public_role_code_change();
DROP TRIGGER IF EXISTS periods_public_code_immutable ON organization.periods;
DROP FUNCTION IF EXISTS organization.guard_period_public_code_change();
DROP TRIGGER IF EXISTS member_appointments_assign_public_code ON organization.member_appointments;
DROP FUNCTION IF EXISTS organization.assign_member_appointment_public_code();
DROP FUNCTION IF EXISTS organization.refresh_member_appointment_public_codes(UUID);
ALTER TABLE organization.member_appointments
    DROP CONSTRAINT IF EXISTS member_appointments_public_code_fk,
    DROP COLUMN IF EXISTS public_code;
DROP TRIGGER IF EXISTS membership_role_identifiers_no_truncate ON organization.membership_role_identifiers;
DROP TRIGGER IF EXISTS membership_role_identifiers_immutable ON organization.membership_role_identifiers;
DROP FUNCTION IF EXISTS organization.reject_membership_role_identifier_mutation();
DROP TABLE IF EXISTS organization.membership_role_identifiers;
DROP INDEX IF EXISTS organization.positions_period_public_role_code_unique;
ALTER TABLE organization.positions
    DROP CONSTRAINT IF EXISTS positions_public_role_code_check,
    DROP COLUMN IF EXISTS public_role_code;
ALTER TABLE organization.periods
    DROP CONSTRAINT IF EXISTS periods_public_period_code_unique,
    DROP CONSTRAINT IF EXISTS periods_public_period_code_format_check,
    DROP COLUMN IF EXISTS public_period_code;
DROP TRIGGER IF EXISTS memberships_reject_truncate ON organization.memberships;
DROP TRIGGER IF EXISTS memberships_reject_delete ON organization.memberships;
DROP FUNCTION IF EXISTS organization.reject_membership_history_deletion();
DROP TRIGGER IF EXISTS memberships_allocate_period_person_number ON organization.memberships;
DROP FUNCTION IF EXISTS organization.allocate_period_person_number();
DROP TRIGGER IF EXISTS period_membership_counters_guard_truncate ON organization.period_membership_counters;
DROP TRIGGER IF EXISTS period_membership_counters_guard_rows ON organization.period_membership_counters;
DROP FUNCTION IF EXISTS organization.guard_period_membership_counter();
DROP TABLE IF EXISTS organization.period_membership_counters;
ALTER TABLE organization.memberships
    DROP CONSTRAINT IF EXISTS memberships_period_person_number_unique,
    DROP CONSTRAINT IF EXISTS memberships_period_person_number_positive,
    DROP COLUMN IF EXISTS period_person_number;
DROP TRIGGER IF EXISTS members_public_id_immutable ON organization.members;
DROP FUNCTION IF EXISTS organization.assign_member_public_id();
ALTER TABLE organization.members
    DROP CONSTRAINT IF EXISTS members_public_id_unique,
    DROP CONSTRAINT IF EXISTS members_public_id_format_check,
    DROP COLUMN IF EXISTS public_id;
DROP SEQUENCE IF EXISTS organization.member_public_id_seq;
