-- +goose Up
-- Minimum role-permission links backed by already-approved OWEB decisions.
-- Unspecified role grants deliberately remain absent (default-deny).

INSERT INTO access.role_permissions (role_id, permission_id)
SELECT role.id, permission.id
FROM (VALUES
    ('pembina', 'proposal.read'),
    ('pembina', 'proposal.approve.final'),
    ('pembina', 'finance.read'),
    ('pembina', 'finance.approve.final'),

    ('ketua_osis', 'proposal.read'),
    ('ketua_osis', 'proposal.approve.stage'),

    -- Wakil may review/read proposals. Stage approval itself is deliberately
    -- not a direct role grant; M1.6.2 only permits it through Ketua delegation.
    ('wakil_ketua_osis', 'proposal.read'),

    ('bendahara', 'finance.read'),
    ('bendahara', 'finance.record'),
    ('bendahara', 'finance.disburse'),

    ('calon_anggota', 'recruitment.apply')
) AS approved(role_code, permission_code)
INNER JOIN access.roles AS role
    ON role.role_code = approved.role_code
INNER JOIN access.permissions AS permission
    ON permission.permission_code = approved.permission_code
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM access.role_permissions AS mapping
USING access.roles AS role, access.permissions AS permission
WHERE mapping.role_id = role.id
  AND mapping.permission_id = permission.id
  AND (role.role_code, permission.permission_code) IN (
      ('pembina', 'proposal.read'),
      ('pembina', 'proposal.approve.final'),
      ('pembina', 'finance.read'),
      ('pembina', 'finance.approve.final'),
      ('ketua_osis', 'proposal.read'),
      ('ketua_osis', 'proposal.approve.stage'),
      ('wakil_ketua_osis', 'proposal.read'),
      ('bendahara', 'finance.read'),
      ('bendahara', 'finance.record'),
      ('bendahara', 'finance.disburse'),
      ('calon_anggota', 'recruitment.apply')
  );
