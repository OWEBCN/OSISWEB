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


## Initial direct role-permission baseline — M1.6.4

Migration `00008_seed_confirmed_role_permissions.sql` adds only these direct links:

| Role | Direct permissions | Explicit boundary |
|---|---|---|
| Pembina | `proposal.read`, `proposal.approve.final`, `finance.read`, `finance.approve.final` | Final approval remains Pembina-only and non-delegable. |
| Ketua OSIS | `proposal.read`, `proposal.approve.stage` | May delegate the stage-approval permission subject to M1.6.2 rules. |
| Wakil Ketua OSIS | `proposal.read` | No direct stage-approval grant. Stage approval requires a matching, active Ketua delegation. |
| Bendahara | `finance.read`, `finance.record`, `finance.disburse` | May record/disburse only within their scope and after the separate Pembina final-approval workflow. |
| Calon Anggota | `recruitment.apply` | Authenticated applicant may submit a recruitment application. |

The following roles receive no direct role-permission links in this increment:
- **Admin:** technical account support only. No organizational approval permissions are granted.
- **Sekretaris:** both Secretary accounts will share the same `sekretaris` role, but the exact operational permission list has not yet been approved.
- **Anggota:** no member directory permission is introduced; the default public/member directory remains hidden.

The Secretary pair's equal-access decision is implemented by assigning both accounts the same role, not by sharing a user account. When their role-permission list is approved, one mapping set will apply identically to both.

### Scope and workflow boundaries

A role-permission link does not grant global access by itself. The user's `access.user_role_assignments` row must also be active and scoped to the requested global/period/division resource. Future handlers must derive resource scope from persisted records.

The Treasurer `finance.disburse` permission does not replace or bypass Pembina's final finance approval. The finance workflow must separately verify that the transaction has a valid Pembina approval before disbursement.

### Finance Core permission generations — default-deny boundary

The legacy permission `finance.disburse` granted to `bendahara` by migration
`00008_seed_confirmed_role_permissions.sql` is **not** the same permission as
`finance.fund_request.disburse` introduced by migration
`00033_finance_fund_requests.sql`. The legacy grant does not confer the newer
fund-request action. Likewise, the newer catalog entries
`finance.fund_request.create`, `read`, `review`, `decide`, `verify`,
and `disburse` do not grant themselves to any role.

Migration `00034_finance_cashbook.sql` also introduces
`finance.cashbook.read`, `finance.cashbook.post`, and
`finance.cashbook.adjust` as catalog entries only. In particular, neither
cashbook write permission is granted to Bendahara or another role by inference.

Until a separately reviewed Finance Core role/action matrix is approved and
implemented, all new `finance.fund_request.*` and cashbook write permissions
remain default-deny for every seeded role. The authorization integration test
must preserve this boundary. This does not revoke or reinterpret the legacy
`finance.disburse` mapping; it prevents that older permission from being
mistaken for approval of the newer workflow.

The permission catalog still marks `proposal.approve.stage` as delegable, but the Wakil role is not directly linked to it. The authorization service accepts this permission for Wakil only through an active delegation that validates the grantor/delegate appointments, exact permission, scope, and time window.

The migration adds the explicit baseline links only; it does not assign roles to any user. Account provisioning and period-specific role assignments remain separate and auditable operations.

## M1.6.7 — Role assignment management grant

Migration `00010_grant_ketua_role_assignment_management.sql` grants
`access.role_assignment.manage` directly to `ketua_osis` only.

The grant is still bounded by the actor's active role assignment scope and the
requested resource scope. The ordinary assignment service accepts period and
division scopes only; it rejects global assignments and protected
`admin`/`pembina` roles. Ketua cannot assign or revoke their own role.

No grant is made to `admin`, `wakil_ketua_osis`, `pembina`, `sekretaris`,
`bendahara`, or `anggota`. Wakil does not inherit role-assignment authority
through Ketua delegation. Technical Admin provisioning remains a separate,
not-yet-implemented workflow and must not use this organizational permission.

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
