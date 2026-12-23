-- +goose Up
-- Role and permission catalog entries derived from the approved M2.1
-- member-mutation authority matrix. These are narrow capabilities; API services
-- must still enforce field allowlists, period/division scope, and approval rules.

INSERT INTO access.roles (role_code, name, description, is_system)
VALUES
    ('ketua_psdm', 'Ketua PSDM', 'PSDM chairperson; manages member administrative and coaching data within PSDM scope.', TRUE),
    ('sekretaris_bph', 'Sekretaris BPH', 'BPH secretary; administers member numbers and membership records within assigned scope.', TRUE)
ON CONFLICT (role_code) DO UPDATE
SET name = EXCLUDED.name,
    description = EXCLUDED.description,
    is_system = TRUE,
    updated_at = CURRENT_TIMESTAMP;

INSERT INTO access.permissions (permission_code, resource, action, description, is_delegable)
VALUES
    ('member.profile.manage', 'member', 'profile.manage', 'Manage approved non-contact administrative member profile fields within authorized scope.', FALSE),
    ('member.number.manage', 'member', 'number.manage', 'Manage member numbers within authorized scope.', FALSE),
    ('member.coaching.manage', 'member', 'coaching.manage', 'Manage member coaching and development information within PSDM scope.', FALSE),
    ('membership.administer', 'membership', 'administer', 'Administer membership records without deleting historical records.', FALSE),
    ('member.change.approve', 'member_change', 'approve', 'Review and decide designated member change requests as an authorized Pembina.', FALSE)
ON CONFLICT (permission_code) DO UPDATE
SET resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    description = EXCLUDED.description,
    is_delegable = EXCLUDED.is_delegable;

-- These grants implement the approved role matrix only. They do not grant
-- directory-wide read access or bypass server-side resource/scope validation.
INSERT INTO access.role_permissions (role_id, permission_id)
SELECT role.id, permission.id
FROM (VALUES
    ('ketua_osis', 'member.profile.manage'),
    ('ketua_osis', 'member.number.manage'),
    ('ketua_psdm', 'member.profile.manage'),
    ('ketua_psdm', 'member.coaching.manage'),
    ('sekretaris_bph', 'member.number.manage'),
    ('sekretaris_bph', 'membership.administer'),
    ('pembina', 'member.change.approve')
) AS approved(role_code, permission_code)
JOIN access.roles AS role ON role.role_code = approved.role_code
JOIN access.permissions AS permission ON permission.permission_code = approved.permission_code
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM access.role_permissions AS mapping
USING access.roles AS role, access.permissions AS permission
WHERE mapping.role_id = role.id
  AND mapping.permission_id = permission.id
  AND (role.role_code, permission.permission_code) IN (
      ('ketua_osis', 'member.profile.manage'),
      ('ketua_osis', 'member.number.manage'),
      ('ketua_psdm', 'member.profile.manage'),
      ('ketua_psdm', 'member.coaching.manage'),
      ('sekretaris_bph', 'member.number.manage'),
      ('sekretaris_bph', 'membership.administer'),
      ('pembina', 'member.change.approve')
  );

DELETE FROM access.permissions AS permission
WHERE permission.permission_code IN (
    'member.profile.manage',
    'member.number.manage',
    'member.coaching.manage',
    'membership.administer',
    'member.change.approve'
)
AND NOT EXISTS (
    SELECT 1 FROM access.role_permissions AS mapping
    WHERE mapping.permission_id = permission.id
)
AND NOT EXISTS (
    SELECT 1 FROM access.delegation_permissions AS mapping
    WHERE mapping.permission_id = permission.id
);

DELETE FROM access.roles AS role
WHERE role.role_code IN ('ketua_psdm', 'sekretaris_bph')
AND NOT EXISTS (
    SELECT 1 FROM access.role_permissions AS mapping
    WHERE mapping.role_id = role.id
)
AND NOT EXISTS (
    SELECT 1 FROM access.user_role_assignments AS assignment
    WHERE assignment.role_id = role.id
);
