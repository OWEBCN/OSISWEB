# Authorization Database Schema

**Status:** M1.3 implementation baseline
**Migration:** `00003_create_authorization_tables.sql`

## Scope

This migration adds the RBAC catalog, scoped user-role assignments, and explicit permission-limited delegations. It builds on `identity.users`, `organization.periods`, and `organization.divisions`.

## Tables

- `access.roles`: application roles. These are deliberately separate from organization positions.
- `access.permissions`: resource/action permissions. `is_delegable` is an explicit allowlist flag and defaults to false.
- `access.role_permissions`: many-to-many role/permission mapping.
- `access.user_role_assignments`: assigns a role to a user with global, period, division, or project scope and an effective time window. Revocation is recorded rather than deleting the assignment.
- `access.delegations`: records grantor, delegate, scope, time window, revocation, creator, and reason.
- `access.delegation_permissions`: exact permissions granted by a delegation. A database trigger rejects permissions not explicitly marked delegable.

## Security and enforcement boundaries

- Authorization follows RBAC + ABAC and default-deny. An assignment alone is not sufficient: the application must verify active time bounds, revocation, resource attributes, and requested scope on every authorization decision.
- A delegation is explicit, time-bounded, scope-bounded, and permission-bounded. It cannot include a permission unless `is_delegable = true`.
- Final Pembina approval and finance approval permissions must be seeded with `is_delegable = false`. They must never be granted through delegation.
- The application service must verify that the grantor currently holds the Ketua authority and the delegate currently holds the Wakil Ketua authority in the matching organizational scope. The database schema does not infer those organization positions from application role codes.
- Admin is a technical role and must not receive organization approval permissions by default.
- The project scope column is reserved for the project domain. Its foreign key will be added when the project table is introduced; until then the application must reject project-scoped assignments/delegations.
- This migration intentionally does not seed roles or permissions. Seed data must be reviewed against the approved role-permission matrix before use.

## Operational notes

- UUID primary keys; timestamps use `TIMESTAMPTZ`.
- Assignments and delegations are revoked with `revoked_at`; do not hard-delete authorization history.
- Do not edit this migration after it has been applied in a shared environment. Add a new migration for corrections.
- Apply locally with `go run ./apps/api/cmd/migrate up` and inspect with `go run ./apps/api/cmd/migrate status`.

## Follow-up hardening

Before production, add the project-scope foreign key, seed reviewed role/permission catalogs, and test authorization service behavior including default-deny, expiry, revocation, scope mismatch, and non-delegable permission rejection.
