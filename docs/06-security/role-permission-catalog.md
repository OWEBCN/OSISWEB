# OWEB Role & Permission Catalog — M1.6.3

**Status:** initial catalog seed  
**Migration:** `00007_seed_authorization_catalog.sql`

## Purpose and safety model

This migration creates canonical system role names and a catalog of permission codes. It deliberately does **not** insert any `access.role_permissions` rows and does not assign roles to users.

The result is a discoverable vocabulary for the authorization system, not an approval of a complete role-permission matrix. Because the authorization service follows default-deny, no account gains new permission merely because a catalog row exists.

Role assignments and role-permission links must be added only after the role matrix is reviewed and approved. A future migration or controlled provisioning workflow must make those grants explicit.

## Seeded roles

| Role code | Display name | Intended account use |
|---|---|---|
| `admin` | Admin | Technical account administration and operational support |
| `pembina` | Pembina | Organizational oversight and final approvals within authority |
| `ketua_osis` | Ketua OSIS | Chairperson |
| `wakil_ketua_osis` | Wakil Ketua OSIS | Deputy chairperson |
| `sekretaris` | Sekretaris | Shared role for both Secretary accounts |
| `bendahara` | Bendahara | Shared role for both Treasurer accounts |
| `anggota` | Anggota | Active member accounts |
| `calon_anggota` | Calon Anggota | Recruitment applicant accounts before acceptance |

The two Secretary accounts and two Treasurer accounts retain separate user IDs and audit identities while sharing their respective role code.

These application roles are separate from `organization.positions`. In particular, the actual Ketua and Wakil position codes must be established in organization data and provided through `AUTHZ_KETUA_POSITION_CODE` and `AUTHZ_WAKIL_POSITION_CODE`. The application does not guess or seed active office holders.

## Seeded permission families

The migration seeds permission definitions for:
- Proposal reading, creation, editing, submission, stage review, and final decisions.
- Finance reading, recording, disbursement, and final approval.
- Member management and recruitment.
- Organization period, division, and position management.
- Audit reading and export.
- Role-assignment and delegation administration.
- Manual account recovery and MFA reset request/approval.

The seed describes the capability vocabulary only. It does not grant those capabilities to a role.

## Delegability rules

Only `proposal.approve.stage` is marked `is_delegable = true` in the initial catalog. This is the Ketua-stage proposal permission that may be explicitly delegated to Wakil Ketua, subject to a valid active delegation, exact scope, time window, active Ketua/Wakil appointments, and current active organization period.

The following remain non-delegable:
- `proposal.approve.final` — final proposal approval by Pembina.
- `finance.approve.final` — final finance approval by Pembina.
- All other seeded permissions default to `is_delegable = false`.

Changing a permission's delegability must be reviewed as a security-sensitive policy change. The database trigger and authorization service both enforce the current catalog flag.

The Wakil role must not receive a direct `proposal.approve.stage` role-permission link if the intended authority requires Ketua delegation. Otherwise direct RBAC would bypass the delegation conditions.

## Catalog maintenance

Migration 00007 is idempotent by canonical role/permission code and updates descriptions and security flags for those codes. It does not alter role assignments or user identities.

The Down migration deletes only unreferenced catalog rows. A role or permission already referenced by assignments or delegations is retained to protect authorization history.

## Next approval step

Before creating role-permission mappings, review a complete matrix with organizational stakeholders. It should identify, for each permission:
- the role(s) that receive it directly,
- whether a scope or active organizational appointment is required,
- whether it may be delegated,
- which final approvals remain exclusive to Pembina,
- any separation-of-duties rule between preparation, review, approval, and disbursement.

Admin remains a technical role and must not receive organizational approval permissions by default. Two Secretaries and two Treasurers share permissions but do not share accounts.
