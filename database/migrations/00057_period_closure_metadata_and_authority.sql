-- +goose Up
-- A closed period has an authoritative retention timestamp and authenticated closer.
-- Legacy archived periods remain NULL/NULL: never infer their close date.
ALTER TABLE organization.periods
    ADD COLUMN closed_at TIMESTAMPTZ,
    ADD COLUMN closed_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT;

ALTER TABLE organization.periods
    ADD CONSTRAINT periods_close_metadata_pair_check
        CHECK ((closed_at IS NULL) = (closed_by IS NULL)),
    ADD CONSTRAINT periods_close_metadata_archived_check
        CHECK (closed_at IS NULL OR status = 'archived');

-- +goose StatementBegin
CREATE FUNCTION organization.guard_period_closure_metadata()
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
        IF OLD.status <> 'active' OR NEW.closed_at IS NULL OR NEW.closed_by IS NULL THEN
            RAISE EXCEPTION 'only an active period may be closed with authenticated closure metadata';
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

CREATE TRIGGER periods_closure_metadata_guard
BEFORE UPDATE OF status, closed_at, closed_by ON organization.periods
FOR EACH ROW
EXECUTE FUNCTION organization.guard_period_closure_metadata();

INSERT INTO access.permissions (permission_code, resource, action, description, is_delegable)
VALUES (
    'organization.period.close',
    'organization_period',
    'close',
    'Close an active organizational period permanently as Ketua OSIS or Pembina.',
    FALSE
)
ON CONFLICT (permission_code) DO UPDATE
SET resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    description = EXCLUDED.description,
    is_delegable = FALSE;

-- These two grants implement the already-approved independent closure authority.
-- Admin, Wakil, and all other roles deliberately receive no closure grant.
INSERT INTO access.role_permissions (role_id, permission_id)
SELECT role.id, permission.id
FROM access.roles AS role
CROSS JOIN access.permissions AS permission
WHERE role.role_code IN ('ketua_osis', 'pembina')
  AND permission.permission_code = 'organization.period.close'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM access.role_permissions mapping
USING access.roles role, access.permissions permission
WHERE mapping.role_id = role.id
  AND mapping.permission_id = permission.id
  AND role.role_code IN ('ketua_osis', 'pembina')
  AND permission.permission_code = 'organization.period.close';

DELETE FROM access.permissions WHERE permission_code = 'organization.period.close';

DROP TRIGGER IF EXISTS periods_closure_metadata_guard ON organization.periods;
DROP FUNCTION IF EXISTS organization.guard_period_closure_metadata();

ALTER TABLE organization.periods
    DROP CONSTRAINT IF EXISTS periods_close_metadata_archived_check,
    DROP CONSTRAINT IF EXISTS periods_close_metadata_pair_check,
    DROP COLUMN IF EXISTS closed_by,
    DROP COLUMN IF EXISTS closed_at;
