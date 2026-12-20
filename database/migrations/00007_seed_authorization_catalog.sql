-- +goose Up
-- Seed only canonical role and permission catalog rows.
-- No role_permissions links are created: reviewed authorization grants are a
-- separate change and remain default-deny until explicitly assigned.

INSERT INTO access.roles (role_code, name, description, is_system)
VALUES
    ('admin', 'Admin', 'Technical account administration and operational support; not an organizational approver.', TRUE),
    ('pembina', 'Pembina', 'Organizational oversight and final approvals within the Pembina authority.', TRUE),
    ('ketua_osis', 'Ketua OSIS', 'OSIS chairperson with organizational leadership authority.', TRUE),
    ('wakil_ketua_osis', 'Wakil Ketua OSIS', 'Deputy chairperson; may exercise only explicit, active, delegated authority.', TRUE),
    ('sekretaris', 'Sekretaris', 'Secretary role shared by both Secretary accounts.', TRUE),
    ('bendahara', 'Bendahara', 'Treasurer role shared by both Treasurer accounts.', TRUE),
    ('anggota', 'Anggota', 'Active OSIS member account.', TRUE),
    ('calon_anggota', 'Calon Anggota', 'Recruitment applicant account before membership acceptance.', TRUE)
ON CONFLICT (role_code) DO UPDATE
SET name = EXCLUDED.name,
    description = EXCLUDED.description,
    is_system = TRUE,
    updated_at = CURRENT_TIMESTAMP;

INSERT INTO access.permissions (
    permission_code, resource, action, description, is_delegable
)
VALUES
    ('proposal.read', 'proposal', 'read', 'Read proposals within the assigned scope.', FALSE),
    ('proposal.create', 'proposal', 'create', 'Create a proposal.', FALSE),
    ('proposal.update', 'proposal', 'update', 'Update an editable proposal.', FALSE),
    ('proposal.submit', 'proposal', 'submit', 'Submit a proposal into the approval workflow.', FALSE),
    ('proposal.approve.stage', 'proposal', 'approve.stage', 'Approve the Ketua-stage proposal review; may be delegated explicitly to Wakil Ketua.', TRUE),
    ('proposal.reject.stage', 'proposal', 'reject.stage', 'Reject or return a proposal at the Ketua review stage.', FALSE),
    ('proposal.approve.final', 'proposal', 'approve.final', 'Final approval of a proposal by Pembina; never delegable.', FALSE),
    ('proposal.reject.final', 'proposal', 'reject.final', 'Final rejection of a proposal by Pembina.', FALSE),

    ('finance.read', 'finance', 'read', 'Read financial records within the assigned scope.', FALSE),
    ('finance.record', 'finance', 'record', 'Record a finance transaction or supporting evidence.', FALSE),
    ('finance.disburse', 'finance', 'disburse', 'Record or execute an authorized disbursement.', FALSE),
    ('finance.approve.final', 'finance', 'approve.final', 'Final approval of financial expenditure by Pembina; never delegable.', FALSE),

    ('member.read', 'member', 'read', 'Read member records within the assigned scope.', FALSE),
    ('member.manage', 'member', 'manage', 'Create and update member records and memberships.', FALSE),
    ('recruitment.apply', 'recruitment', 'apply', 'Submit a recruitment application.', FALSE),
    ('recruitment.manage', 'recruitment', 'manage', 'Review and administer recruitment applications.', FALSE),

    ('organization.period.manage', 'organization_period', 'manage', 'Manage OSIS organizational periods.', FALSE),
    ('organization.division.manage', 'organization_division', 'manage', 'Manage divisions within an organizational period.', FALSE),
    ('organization.position.manage', 'organization_position', 'manage', 'Manage organizational positions and appointments.', FALSE),

    ('audit.read', 'audit', 'read', 'Read audit events allowed by the audit access policy.', FALSE),
    ('audit.export', 'audit', 'export', 'Export audit events allowed by the audit access policy.', FALSE),

    ('access.role_assignment.manage', 'access_role_assignment', 'manage', 'Provision and revoke user role assignments through an approved workflow.', FALSE),
    ('access.delegation.manage', 'access_delegation', 'manage', 'Create and revoke explicit permission-limited delegations.', FALSE),

    ('account.recover', 'account', 'recover', 'Perform an authorized manual account recovery.', FALSE),
    ('account.mfa.reset.request', 'account_mfa', 'reset.request', 'Request a two-party MFA reset for another account.', FALSE),
    ('account.mfa.reset.approve', 'account_mfa', 'reset.approve', 'Approve a two-party MFA reset as a distinct Pembina.', FALSE)
ON CONFLICT (permission_code) DO UPDATE
SET resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    description = EXCLUDED.description,
    is_delegable = EXCLUDED.is_delegable;

-- +goose Down
-- Remove only catalog rows that have not become part of authorization history.
-- Referenced roles/permissions are intentionally retained rather than breaking
-- existing assignments or delegations during rollback.
DELETE FROM access.permissions AS permission
WHERE permission.permission_code IN (
    'proposal.read', 'proposal.create', 'proposal.update', 'proposal.submit',
    'proposal.approve.stage', 'proposal.reject.stage', 'proposal.approve.final',
    'proposal.reject.final', 'finance.read', 'finance.record', 'finance.disburse',
    'finance.approve.final', 'member.read', 'member.manage', 'recruitment.apply',
    'recruitment.manage', 'organization.period.manage', 'organization.division.manage',
    'organization.position.manage', 'audit.read', 'audit.export',
    'access.role_assignment.manage', 'access.delegation.manage', 'account.recover',
    'account.mfa.reset.request', 'account.mfa.reset.approve'
)
AND NOT EXISTS (
    SELECT 1 FROM access.role_permissions AS role_permission
    WHERE role_permission.permission_id = permission.id
)
AND NOT EXISTS (
    SELECT 1 FROM access.delegation_permissions AS delegation_permission
    WHERE delegation_permission.permission_id = permission.id
);

DELETE FROM access.roles AS role
WHERE role.role_code IN (
    'admin', 'pembina', 'ketua_osis', 'wakil_ketua_osis',
    'sekretaris', 'bendahara', 'anggota', 'calon_anggota'
)
AND NOT EXISTS (
    SELECT 1 FROM access.role_permissions AS role_permission
    WHERE role_permission.role_id = role.id
)
AND NOT EXISTS (
    SELECT 1 FROM access.user_role_assignments AS assignment
    WHERE assignment.role_id = role.id
);
