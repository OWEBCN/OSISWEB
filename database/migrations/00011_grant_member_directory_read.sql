-- +goose Up
-- Approved read-only active-period member directory access.
-- Resource scope remains enforced by RBAC + ABAC role assignments.
-- No mutation permission or grants for technical Admin, Secretary, or Treasurer.
--
-- Track only grants actually inserted by this migration so Down never removes
-- a pre-existing role_permissions mapping.

CREATE TABLE access.migration_00011_member_read_grants (
    role_id uuid NOT NULL,
    permission_id uuid NOT NULL,
    PRIMARY KEY (role_id, permission_id)
);

WITH inserted_grants AS (
    INSERT INTO access.role_permissions (role_id, permission_id)
    SELECT role.id, permission.id
    FROM access.roles AS role
    CROSS JOIN access.permissions AS permission
    WHERE role.role_code IN ('ketua_osis', 'pembina')
      AND permission.permission_code = 'member.read'
    ON CONFLICT (role_id, permission_id) DO NOTHING
    RETURNING role_id, permission_id
)
INSERT INTO access.migration_00011_member_read_grants (role_id, permission_id)
SELECT role_id, permission_id
FROM inserted_grants;

-- +goose Down
DELETE FROM access.role_permissions AS mapping
USING access.migration_00011_member_read_grants AS owned
WHERE mapping.role_id = owned.role_id
  AND mapping.permission_id = owned.permission_id;

DROP TABLE access.migration_00011_member_read_grants;
