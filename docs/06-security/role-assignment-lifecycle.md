# M1.6.5 — Role Assignment Lifecycle

## Purpose

This increment implements the application service for creating and revoking scoped user-role assignments. It does not expose a public HTTP endpoint yet; a later administrative UI/API must authenticate the actor and call this service.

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

The service is not yet wired to HTTP routes or a UI. Any future endpoint must:
1. Obtain the actor user ID from the authenticated server-side session, never from request JSON.
2. Validate CSRF/origin protections using the existing authentication middleware.
3. Derive the requested scope from trusted organization/resource context, not blindly trust a client-provided scope.
4. Map service errors to safe HTTP responses without leaking account existence.
5. Require explicit permission checks for listing or reading assignment history; this increment does not add a listing endpoint.

## Verification

PostgreSQL integration tests cover assignment creation, duplicate prevention, target membership/scope validation, executive appointment requirements, self-assignment and self-revocation denial, protected role restrictions, soft revocation metadata, and audit events.
