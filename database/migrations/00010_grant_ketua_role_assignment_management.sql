-- +goose Up
-- Ketua OSIS alone receives scoped authority to manage ordinary organizational
-- role assignments. Admin remains technical-only; all other roles default-deny.
INSERT INTO access.role_permissions (role_id, permission_id)
SELECT role.id, permission.id
FROM access.roles AS role
CROSS JOIN access.permissions AS permission
WHERE role.role_code = 'ketua_osis'
  AND permission.permission_code = 'access.role_assignment.manage'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM access.role_permissions AS mapping
USING access.roles AS role, access.permissions AS permission
WHERE mapping.role_id = role.id
  AND mapping.permission_id = permission.id
  AND role.role_code = 'ketua_osis'
  AND permission.permission_code = 'access.role_assignment.manage';
