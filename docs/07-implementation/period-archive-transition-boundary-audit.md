# Period Archive Transition Boundary Audit

**Date:** 23 December 2026  
**Scope:** checked-in period schema, archive-finality migration, API route registration, and existing closure authorization policy.  
**Status:** bounded source audit; documentation only. No runtime behavior or authority changes.

## Verified source facts

1. `database/migrations/00002_create_identity_organization_tables.sql` defines `organization.periods.status` with the values `draft`, `active`, and `archived`, plus a partial unique index allowing at most one active period. The table does not define `closed_at` or `closed_by`.
2. `database/migrations/00047_period_archive_is_final.sql` installs `periods_archived_final_guard`. Its trigger rejects a transition *out of* `archived`; it does not restrict who may transition an active period to archived, require a closure actor, create a close timestamp, or write a closure audit event.
3. The trigger's own migration comment explicitly says it does not authorize or implement closure and does not replace period-first locking on child writes.
4. The inspected `apps/api/internal/operations/http.go` route registration has no dedicated period create/activate/close route. Repository search for production application writes to `organization.periods.status` found no period-management handler; observed direct status updates were in test/concurrency fixtures. This is a bounded repository search, not proof about external operators, DBA access, or uninspected processes.
5. `apps/api/internal/authz/service.go` has canonical configured position-code support only for Ketua OSIS and Wakil Ketua OSIS. It does not establish a period-bound Pembina closure authorization path.
6. `docs/06-security/role-assignment-authority-policy.md` explicitly keeps Pembina provisioning protected: Technical Admin cannot grant it unilaterally, and the bootstrap/change procedure must be separately documented and approved by the competent school authority. The ordinary role-assignment service rejects protected `pembina` assignments.

## Security interpretation

- The database currently enforces **no reopening after archive**, but does not yet enforce the complete approved **closure command**.
- An `active -> archived` status update performed by a sufficiently privileged database identity could satisfy the current archive-finality trigger without authoritative `closed_at`/`closed_by` metadata or an atomic closure audit event. Whether any production identity can perform such a write is **not established**; production database privileges and ownership have not been selected or verified.
- Do not treat the absence of an API route as proof that direct database access is impossible. Conversely, do not claim a production exploit without evidence of a reachable privileged writer.
- Existing test fixtures that directly archive periods are not production closure workflows and must not be used as evidence of actor authorization.

## Required gates before implementation

1. Establish the approved, trusted persisted identity and period-binding representation for Pembina, and the separately approved bootstrap/change authority. Do not infer it from display labels, public IDs, generic role names, or technical Admin.
2. Implement one authenticated close command that derives the actor from the server session and authorizes exactly Ketua OSIS **or** Pembina for the target period, independently.
3. In one transaction, lock the authoritative period row, require `active`, transition to `archived`, set immutable server-generated `closed_at` and `closed_by`, and append the immutable closure audit event. Audit failure must roll back the transition.
4. Add database enforcement for immutable closure metadata and the one-way transition while preserving legitimate `draft -> active` lifecycle. The guard must not silently accept archive transitions without required metadata.
5. Verify the production runtime database identity, ownership, effective privileges, and direct-DML boundary after a hosting/database provider is selected. Do not assume the CI or local Compose identity represents production.
6. Add PostgreSQL tests for authorized Ketua/Pembina independently, unrelated-role denial, actor spoofing, direct status-update rejection without valid closure context, duplicate/concurrent close, immutable metadata, atomic audit rollback, and close-versus-writer serialization.

## Explicit non-changes

This audit does not implement or activate period closure, add a permission, grant/provision Pembina, add a route/UI, change existing archive behavior, alter retention, or configure production infrastructure. Closed periods remain final; no reopening or automatic emergency exception is introduced.
