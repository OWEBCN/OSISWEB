# Delegation Stage B2 — Atomic Effective State and Immutable Revisions

**Status:** implementation contract / design gate; not a runtime change  
**Depends on:** Stage A migration `00041`; Stage B1 nullable-expiry migration `00042` (currently proposed in PR #115)  
**Feature state:** delegation management remains disabled; no management role-permission link is authorized by this document.

## 1. Audit findings

The current Stage A schema provides an append-only `access.delegation_events` ledger and serializes event insertion by locking the grant period and delegation row. It does **not** yet prove that every effective-state mutation has exactly one matching event in the same transaction.

Specifically, the inspected migrations permit:
- direct updates to mutable effective terms (scope, starts/ends, reason) without a revision event;
- direct insert/delete of `access.delegation_permissions` rows without a revision event (the current trigger only checks that inserted permissions are delegable);
- direct insertion of a syntactically valid event whose `before_state` / `after_state` are not compared to the actual effective row and permission set;
- direct creation of a delegation row without a corresponding creation event;
- direct setting of `revoked_at` without a revocation event (the event trigger's own revoke path is atomic, but it is not the only current write path).

The current event trigger enforces event actor, grant period, sequential revision number, append-only history, and revocation transition. Those are useful safeguards but do not close the state/event consistency gap. Repository search found no production delegation create/update/revoke handler or service; current direct writes are in integration tests. More importantly, migration 00041 does not require a `created` event when a delegation row is inserted, and the authorization evaluator does not require a matching creation event. Therefore a direct SQL insert that satisfies the grant-period trigger and has a delegable permission can become effective without any lifecycle event. This is a concrete event-ledger bypass, not merely a future hardening concern. Stage B2 must make the creation event and effective grant atomic and mandatory, and existing rows without a valid creation event must fail closed. One existing integration test directly updates `access.delegations.revoked_at` to simulate revocation, so it must be replaced with a lifecycle-event-backed revocation fixture when B2 enforcement lands. Repository search found no production `INSERT INTO access.delegation_permissions` or direct permission-set mutation path; the table currently has only the delegable-permission insert/update trigger. These search results are scoped to the inspected repository source and are not proof about production grants, external jobs, manual SQL, or unmanaged database objects.

## 2. Required invariant

For every new delegation, the effective row, complete permission set, immutable lifecycle event, and required audit record must commit or roll back together.

After creation:
1. Every accepted amendment changes the effective terms and/or permission set and appends exactly one `amended` event.
2. Every `amended` event describes the exact previous and resulting effective state, including the full sorted permission-code set.
3. No effective mutable field or permission membership may change without the matching event.
4. No event may be appended unless the effective state transition it describes is performed in the same transaction.
5. Revocation is one-way and represented by exactly one `revoked` event; it cannot be amended or reactivated.
6. Grantor, delegate, creator, and original grant period remain immutable.
7. The active grant period is locked and rechecked before the delegation row; period closure wins every race.

A transaction that fails at any stage leaves the effective delegation, permission set, event ledger, and audit log unchanged.

## 3. Authoritative state snapshot

Use one canonical snapshot representation for all event comparisons. It must contain:
- delegation ID;
- grantor user ID, delegate user ID, creator user ID, and immutable grant period ID;
- scope type, resource period ID, division ID;
- starts_at, nullable ends_at, reason;
- sorted, duplicate-free permission codes (not only permission IDs);
- lifecycle state, including revoked_at when terminal.

Use stable JSON keys and canonical UTC timestamp serialization. Permission codes must be sorted deterministically. Never include session tokens, credentials, uploaded content, or unrelated personal data.

Creation event:
- `before_state = NULL`;
- `after_state` exactly equals the effective delegation row plus its complete permission set after creation;
- revision number is 1.

Amendment event:
- `before_state` exactly equals the locked pre-change effective snapshot;
- `after_state` exactly equals the post-change effective snapshot;
- revision number is previous revision + 1;
- immutable identity fields in both snapshots are identical.

Revocation event:
- `before_state` exactly equals the pre-revocation snapshot;
- `after_state` differs only by the database-authored terminal revocation timestamp and lifecycle state;
- revision number is previous revision + 1.

## 4. Preferred write boundary

Do not attempt to make caller-controlled transaction-local flags (for example, arbitrary `set_config` values) the sole proof that an event exists. The application database role could set such values itself; they are not an authorization boundary.

The preferred implementation is a narrow set of database write routines (or an equivalently constrained database boundary) for create, amend, and revoke:
- routines own the complete mutation sequence;
- direct runtime-role INSERT/UPDATE/DELETE on `access.delegations`, `access.delegation_permissions`, and INSERT on `access.delegation_events` are denied except through the approved routine boundary;
- event table UPDATE/DELETE/TRUNCATE remain denied;
- routines use a fixed, reviewed search_path and fully qualified objects if SECURITY DEFINER is used;
- routine ownership is separate from the runtime role; PUBLIC execute is revoked and only the intended runtime role receives EXECUTE;
- no superuser/owner bypass is treated as covered by triggers.

Before changing grants or creating SECURITY DEFINER routines, inspect actual role ownership, grants, default privileges, and runtime connection identity in the selected production database. The hosting target and production DB role are not yet selected, so this stage must not invent role names or production grants.

If a stored-routine boundary cannot be adopted safely, stop and produce a separately reviewed alternative. Do not silently rely on a trigger protocol that the runtime role can forge.

## 5. Transaction protocol

Each routine follows the same lock order:

1. Derive the grant-period ID from the existing delegation for amend/revoke; for create, derive it from trusted server-side authority context. Never trust a caller-supplied actor or grant period without application validation.
2. Lock `organization.periods` first using `SELECT ... FOR UPDATE`.
3. Recheck `status = 'active'`; reject if closed.
4. For amend/revoke, lock the delegation row second using `SELECT ... FOR UPDATE`.
5. Verify authenticated actor is the original grantor and currently holds the approved Ketua appointment in the same period; reject self-delegation and any cross-grantor operation.
6. Validate recipient's current Wakil appointment, scope, and exact permission allowlist. Only `proposal.approve.stage` is currently approved as delegable.
7. Capture the canonical before snapshot while holding the locks.
8. Apply the complete effective-row and permission-set mutation.
9. Capture the canonical after snapshot from the database, not from caller-supplied JSON.
10. Insert exactly one immutable event with database-authored timestamp and sequential revision.
11. Write the corresponding audit record in the same transaction.
12. Commit. Notifications may be attempted only after commit and must never roll back the grant.

All paths must use period-before-delegation lock order to avoid close/write races and deadlocks. A duplicate or stale revision must return a stable conflict without partial writes.

## 6. Database enforcement

Implementation must enforce the following, not merely document them:

- New delegation creation cannot commit without exactly one creation event.
- Mutable effective fields cannot change outside the approved amendment/revocation routine.
- Permission membership cannot be inserted, deleted, or replaced outside the approved routine.
- A permission-set revision and its event snapshot are atomic.
- Event actor and grant period match the immutable delegation identity.
- Revision numbers are contiguous and unique per delegation.
- Event snapshots are database-derived and equal to the actual before/after state.
- Revocation timestamp is database-authored, immutable once set, and paired with exactly one terminal event.
- Event UPDATE, DELETE, and TRUNCATE remain rejected.
- Legacy rows with NULL `grant_period_id` remain non-authorizing and cannot be amended or revoked through ordinary delegation management until evidence-based reconciliation is approved.

The exact SQL design must be tested for trigger ordering, deferred checks, transaction rollback, and concurrency. A deferred constraint trigger may be used only if it can reliably prove the full transaction-level state/event relationship and cannot be bypassed by the runtime role. Do not assume a simple row trigger can observe future statements in the transaction.

## 7. Required integration tests

### Bypass prevention
- insert delegation without creation event fails at commit;
- direct mutable-field update without event fails;
- direct permission insert/delete/update without event fails;
- direct event insert without matching state transition fails;
- direct revoke timestamp update without event fails;
- caller-supplied forged snapshots are rejected;
- event update/delete/truncate remain rejected;
- runtime role cannot bypass the approved write boundary.

### Atomicity
- failure writing event rolls back effective row and permission set;
- failure writing audit record rolls back effective row, permission set, and event;
- failure applying any permission change leaves prior permission set and revision unchanged;
- successful multi-permission amendment emits one revision with the exact full permission set;
- duplicate/stale revision creates no partial mutation.

### Concurrency and period lifecycle
- two concurrent amendments serialize; no lost update or duplicate revision;
- amend versus revoke serializes and only one valid terminal outcome commits;
- create/amend/revoke versus period close follows period-first lock order;
- a transaction waiting behind period close observes archived status and fails;
- no operation mutates a closed period;
- no old grant revives after reappointment in a later period.

### Identity and scope
- only original grantor can amend/revoke own grant;
- grantor/delegate/creator/grant-period identity cannot change;
- self-delegation and acting for another grantor fail;
- unsupported project scope and unapproved permission fail;
- global resource scope remains bounded by original grant period;
- optional expiry is respected when present and period closure bounds it when absent.

## 8. Rollout gates

Do not add the `access.delegation.manage` role-permission link or enable management endpoints until:
- the write boundary and runtime DB privileges are reviewed;
- migrations pass clean install, upgrade, and rollback-guard tests;
- all B2 bypass, atomicity, concurrency, and identity tests pass;
- evaluator tests pass with the approved grant-period and optional-expiry rules;
- audit and immutable event coupling is verified;
- the existing feature-disabled/default-deny behavior remains intact.

Production role grants, ownership, backup/restore, hosting, and notification provider remain separate gates. This document does not authorize production provisioning or new organizational permissions.

## Current-main reconciliation — lifecycle service and database invariants (23 December 2026)

This section supersedes the earlier baseline statements in this document that no production delegation create/amend/revoke service exists and that creation events are not mandatory.

- `apps/api/internal/authz/delegations.go` now implements `DelegationService.Create`, `Amend`, and `Revoke`. The service uses one PostgreSQL transaction, locks the authoritative grant period before delegation/resource rows, enforces original grantor ownership, validates the approved delegable permission set and scope, and writes lifecycle/revision events plus audit atomically.
- Migration `00043_require_delegation_creation_event.sql` requires the revision-1 `created` event for every new delegation at transaction commit. Migration `00044_delegation_canonical_revision_snapshots.sql` binds effective state and permission-set changes to canonical revision snapshots and lifecycle events. The former direct-insert-without-created-event bypass described in the original baseline is closed by these migrations for the guarded database path.
- `apps/api/internal/authz/delegation_http.go` and `delegation_read_http.go` provide handler factories, but they are intentionally not registered in the production router. The service and factories are not evidence that management/read/export routes are live.
- The production database trust boundary is still unverified: effective runtime identity, ownership, grants, inherited memberships, direct DML, trigger-alter privileges, and any SECURITY DEFINER paths require inspection against the selected production database. Until then, keep `access.delegation.manage` without role grants and do not register routes or expose UI.
- Existing tests exercise the service and the mandatory event/snapshot constraints against the isolated integration database. They do not establish production database privilege isolation or operational enablement.

This reconciliation changes documentation only. It does not grant permissions, register routes, alter migrations, or change delegation policy.
