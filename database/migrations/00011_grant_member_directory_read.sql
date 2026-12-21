-- +goose Up
-- Approved read-only active-period member directory access.
-- Resource scope remains enforced by RBAC + ABAC role assignments.
-- No mutation permission or grants for technical Admin, Secretary, or Treasurer.

INSERT INTO access.role_permissions (role_id, permission_id)
SELECT role.id, permission.id
FROM access.roles AS role
CROSS JOIN access.permissions AS permission
WHERE role.role_code IN ('ketua_osis', 'pembina')
  AND permission.permission_code = 'member.read'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM access.role_permissions AS mapping
USING access.roles AS role, access.permissions AS permission
WHERE mapping.role_id = role.id
  AND mapping.permission_id = permission.id
  AND role.role_code IN ('ketua_osis', 'pembina')
  AND permission.permission_code = 'member.read';
