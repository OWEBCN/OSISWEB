# M1.6.5 — Role Assignment Lifecycle

## Purpose

This increment implements the application service for creating and revoking scoped user-role assignments. M1.6.6 exposes authenticated HTTP create/revoke endpoints; an administrative UI is still pending.

## Assignment rules

- Only period- and division-scoped assignments can be created through this service. Global assignments and the protected `admin`/`pembina` roles require a separate provisioning procedure.
- The actor must have `authz.role_assignment.manage` in the exact requested scope. The decision is evaluated inside a SERIALIZABLE transaction with the write and audit event.
- A target account must be active, linked to an active organization member, and have an active membership in the requested period. Division-scoped grants additionally require an active appointment in that exact division and an active position in the same period.
- `ketua_osis` and `wakil_ketua_osis` assignments are period-scoped and require a matching active organization-wide appointment in the same active period.
- An actor cannot assign or revoke their own role.
- An overlapping active assignment with the same role and scope is rejected. Time-bounded assignments are supported.
- Revocation is a soft state transition. The historical row is retained and records `revoked_at`, `revoked_by`, and a separate `revocation_reason`.
- The service does not grant role-permission links and does not infer or assign a role from an organization position.

## Audit

Successful creation and revocation write audit events in the same transaction as the assignment change. Denied authorization, protected-role, self-assignment, self-revocation, target-scope mismatch, and executive-appointment failures are audited with reason codes. The original assignment reason is preserved separately from the revocation reason.

## API integration boundary

M1.6.6 exposes the following authenticated HTTP operations:
- POST /api/v1/admin/role-assignments
- POST /api/v1/admin/role-assignments/{assignmentID}/revoke

The actor ID is derived from the authenticated server-side session, and the existing exact-origin guard is applied. Requests use strict JSON parsing and the API blocks accounts that must change their password. The service validates scope, target membership/appointment, management permission, and audit behavior transactionally.

The administrative UI remains pending. The permission `authz.role_assignment.manage` is not granted to any role in the current baseline, so the endpoints remain default-deny until an explicit role-permission grant is reviewed and approved. No listing endpoint exists; read access to assignment history requires a separately reviewed permission.

## Verification

PostgreSQL integration tests cover assignment creation, duplicate prevention, target membership/scope validation, executive appointment requirements, self-assignment and self-revocation denial, protected role restrictions, soft revocation metadata, and audit events.
