-- +goose Up

-- The approved authority policy allows Ketua OSIS, Ketua PSDM, and
-- Sekretaris BPH to submit in-scope sensitive membership changes.
-- Submission is not execution: these requests remain pending Pembina approval.
INSERT INTO access.permissions (permission_code, resource, action, description, is_delegable)
VALUES (
    'member.change.request',
    'member_change',
    'request',
    'Submit designated membership and organizational changes for Pembina review within assigned scope.',
    FALSE
)
ON CONFLICT (permission_code) DO UPDATE
SET resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    description = EXCLUDED.description,
    is_delegable = EXCLUDED.is_delegable;

INSERT INTO access.role_permissions (role_id, permission_id)
SELECT role.id, permission.id
FROM access.roles AS role
JOIN access.permissions AS permission ON permission.permission_code = 'member.change.request'
WHERE role.role_code IN ('ketua_osis', 'ketua_psdm', 'sekretaris_bph')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM access.role_permissions AS mapping
USING access.roles AS role, access.permissions AS permission
WHERE mapping.role_id = role.id
  AND mapping.permission_id = permission.id
  AND role.role_code IN ('ketua_osis', 'ketua_psdm', 'sekretaris_bph')
  AND permission.permission_code = 'member.change.request';

DELETE FROM access.permissions AS permission
WHERE permission.permission_code = 'member.change.request'
  AND NOT EXISTS (
      SELECT 1 FROM access.role_permissions AS mapping
      WHERE mapping.permission_id = permission.id
  )
  AND NOT EXISTS (
      SELECT 1 FROM access.delegation_permissions AS mapping
      WHERE mapping.permission_id = permission.id
  );
