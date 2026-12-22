-- +goose Up

INSERT INTO access.permissions (permission_code, resource, action, description, is_delegable)
VALUES (
  'member.division_placement.execute',
  'member_division_placement',
  'execute',
  'Execute an already considered division-placement decision for all active appointments in the active period; positions and history remain protected.',
  FALSE
)
ON CONFLICT (permission_code) DO UPDATE
SET resource=EXCLUDED.resource, action=EXCLUDED.action,
    description=EXCLUDED.description, is_delegable=FALSE;

INSERT INTO access.role_permissions (role_id, permission_id)
SELECT role.id, permission.id
FROM access.roles role
JOIN access.permissions permission
  ON permission.permission_code='member.division_placement.execute'
WHERE role.role_code IN ('ketua_osis','sekretaris_bph')
ON CONFLICT (role_id,permission_id) DO NOTHING;

-- +goose Down
DELETE FROM access.role_permissions mapping
USING access.roles role, access.permissions permission
WHERE mapping.role_id=role.id AND mapping.permission_id=permission.id
  AND role.role_code IN ('ketua_osis','sekretaris_bph')
  AND permission.permission_code='member.division_placement.execute';

DELETE FROM access.permissions permission
WHERE permission.permission_code='member.division_placement.execute'
  AND NOT EXISTS (SELECT 1 FROM access.role_permissions mapping WHERE mapping.permission_id=permission.id)
  AND NOT EXISTS (SELECT 1 FROM access.delegation_permissions mapping WHERE mapping.permission_id=permission.id);
