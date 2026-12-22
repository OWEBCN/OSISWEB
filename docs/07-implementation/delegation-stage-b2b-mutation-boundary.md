# Delegation Stage B2b — Atomic Mutation Boundary

**Status:** Contract plus partial database enforcement landed in Stage B2b foundation. Canonical creation/revocation snapshots and unversioned effective-state mutation guards are implemented; atomic amendment routines and production-role verification remain outstanding.

## Purpose

Stage B2a makes the initial `created` event mandatory and makes the evaluator fail closed when it is absent. It does not yet make every effective-state change correspond to exactly one truthful immutable revision. This contract defines the next database boundary before management endpoints or permissions may be enabled.

## Effective state and immutable identity

The effective delegation state is the complete tuple:

- original `grantor_user_id`, `delegate_user_id`, `created_by`, and `grant_period_id` (immutable);
- resource scope: `scope_type`, `period_id`, `division_id`, and `project_id`;
- effective window: `starts_at`, nullable explicit `ends_at`;
- current `revoked_at` terminal marker;
- exact permission membership in `access.delegation_permissions`;
- reason and creation provenance needed to explain the grant.

Grantor/delegate identity and original grant period never change. Changing either party requires a separately authorized revoke and a new grant. Scope, dates, reason, and permission membership are amendable only as one atomic revision. Revocation is terminal and cannot be reversed.

## Canonical snapshots

Define one versioned canonical JSON representation before writing database routines. It must include all effective terms and the sorted exact permission-code set, plus a schema version. It must not include credentials, session tokens, file contents, unrelated personal data, or caller-controlled actor/timestamp fields.

For each event:

- `created`: revision 1, `before_state IS NULL`, `after_state` equals the committed effective row and exact permission set.
- `amended`: next sequential revision; `before_state` equals the locked pre-mutation state; `after_state` equals the resulting state; immutable identity fields are unchanged; at least one allowed term or permission changes.
- `revoked`: next sequential revision; `before_state` equals the active state; `after_state` is the same terms and permission set with a terminal revoked state. The event timestamp and `revoked_at` are database-authored and equal.

Snapshots must be checked against actual database state, not accepted as caller-supplied assertions. Event actor must be derived from the authenticated server context and equal the original grantor. Reasons must be nonempty and bounded. Events remain append-only.

## Required database write boundary

Do not rely on application conventions, a caller-provided `set_config` flag, or direct mutable-table DML as proof of authorization.

Before changing privileges, inspect the actual deployed database roles, table/function ownership, inherited memberships, default privileges, grants, SECURITY DEFINER ownership, and external writers. No production role, grant, owner, or credential may be assumed or created by this repository change.

Preferred end state:

1. Narrow SECURITY DEFINER routines own create, amend, and revoke transactions. Each routine has a fixed safe `search_path`, schema-qualified object references, a non-login owner with only required rights, strict input validation, and no dynamic SQL from user input.
2. Runtime roles receive EXECUTE only on the approved routines and required read access; direct INSERT/UPDATE/DELETE/TRUNCATE on delegation effective tables, permission membership, and event ledger are denied to runtime principals.
3. The database remains authoritative for period status, grantor identity, delegation allowlist, scope, and immutable lifecycle history. API authorization remains necessary; database routines are not a substitute for session authentication.
4. No broad owner, superuser, migration, or administrative role is used by the application at runtime. Production role verification is a release gate.

If the deployed privilege model cannot support this boundary safely, keep management disabled and stop for an explicit infrastructure/security decision.

## Locking and transaction protocol

All mutating routines must follow one order:

1. Authenticate the actor in the API and pass a trusted, validated actor identity to the routine through an interface that the runtime role cannot forge independently.
2. Lock the original grant-period row `FOR UPDATE`; verify it exists and is active.
3. Lock the delegation row `FOR UPDATE` for amend/revoke; verify its immutable grant-period identity and original grantor.
4. Recheck current Ketua OSIS appointment, own-issued ownership, active-period scope, allowed permission catalog, and all input invariants while locks are held.
5. Read the complete before snapshot, apply the complete terms/permission mutation, derive the after snapshot from stored rows, append exactly one sequential event, and append the corresponding immutable audit record.
6. Commit all effective-state and history changes atomically. Any error rolls back all changes. No partial permission-set update or event-only success is permitted.

Creation locks and rechecks the period before inserting the delegation; it inserts the initial permission set and revision 1 creation event in the same transaction. The deferred creation-event constraint remains mandatory.

Period closure uses the same period-first lock order. If closure wins, create/amend/revoke must fail. If a mutation wins, it commits fully before closure. A closed grant period never authorizes a new revision or revocation through the ordinary workflow. Delegations already stop authorizing at closure.

## Enforcement requirements

- Direct INSERT without revision 1 event cannot commit (Stage B2a).
- Direct UPDATE of mutable terms or `revoked_at` cannot bypass routines.
- Direct INSERT/UPDATE/DELETE of permission membership cannot bypass a revision.
- Direct event insertion cannot forge snapshots, actor, time, revision, or effective state.
- Duplicate, skipped, stale, or out-of-order revisions fail.
- Every successful create/amend/revoke has exactly one corresponding event and audit entry.
- Failed mutation leaves both effective state and history unchanged.
- Permission set remains restricted to the authoritative delegable allowlist; only `proposal.approve.stage` is currently approved.
- Global resource scope remains bound to its immutable original grant period.
- Legacy rows without reliable grant-period and valid creation-event provenance remain non-authorizing; no guessed backfill.
- No event or routine can mutate grantor, delegate, creator, or original grant period.
- No revocation after close, no reactivation, no delegation carry-forward.

## Required regression tests

1. Create with and without a creation event; event and effective row must commit or roll back together.
2. Direct term update, scope update, expiry update, reason update, and direct `revoked_at` update as runtime role.
3. Direct permission insert, delete, and permission-ID update as runtime role.
4. Forged before/after snapshots, actor, revision, timestamp, and cross-delegation event.
5. Amend with unchanged state, changed immutable identity, non-delegable permission, empty scope, or mismatched resource/grant period.
6. Atomic rollback after each intermediate write failure.
7. Concurrent amend/amend, amend/revoke, revoke/revoke, and close/create, close/amend, close/revoke.
8. Global-scope grant after original grant period closes.
9. Legacy row with no grant period or no valid creation event.
10. Runtime role cannot disable triggers, alter tables/functions, truncate history, or assume owner privileges.

Tests must exercise the actual least-privilege runtime role, not only the migration owner or test superuser. Where local CI cannot provision an equivalent role safely, mark that coverage as a production verification gate rather than claiming it passed.

## Enablement gate

Delegation management remains disabled. Do not grant `access.delegation.manage`, add CRUD routes, or expose UI until canonical snapshots, routines, direct-DML denial, lifecycle tests, and production role/ownership verification are complete. The existing approval of Ketua-only management and immutable revisions is a policy boundary, not evidence that the implementation is ready.

## Current implementation boundary (Stage B2b foundation)

Migration `00044_delegation_canonical_revision_snapshots.sql` adds a versioned canonical JSON snapshot containing delegation identity, original grant period, resource scope, effective dates, revocation marker, reason, creation timestamp, and the sorted permission-code set.

- Creation and revocation snapshots are derived and checked by database triggers; caller-supplied snapshots are not trusted for those event types. The database-authored revocation timestamp must match the terminal `revoked_at`.
- The deferred creation constraint requires revision 1 and the canonical after-state to match the committed delegation and initial permission set.
- Term changes and permission-set changes require a same-transaction `amended` event. The event before-state must match the stored pre-mutation state; the deferred constraint checks its after-state against the final committed state.
- Direct term or permission-set DML without a matching lifecycle event is rejected. Atomic amendment is supported at the database transaction boundary; an application mutation API and narrowly scoped production runtime grants are not yet implemented.
- Initial permission membership is permitted in the creation transaction and is still checked against the revision-1 snapshot at commit.
- The existing revocation event path remains terminal and database-timestamped. Revoked grants cannot receive later revisions.
- These triggers do not prove that an event actor ID was sourced from an authenticated server session. A principal with broad DML rights could attempt to insert a forged same-transaction event. Production role ownership, grants, inherited memberships, default privileges, and external writers must be inspected and narrowed before management can be enabled. No runtime DB role or grant is assumed or created.

Required next work: add the authenticated application mutation boundary, verify exact role/ownership constraints in the actual deployment context, and expand rollback/concurrency/period-close race tests (including the real least-privilege runtime role). Keep delegation management disabled until those gates pass.

## Explicitly out of scope

- Selecting or provisioning a production hosting provider or database.
- Creating production roles, grants, credentials, or secrets without verified deployment context.
- Enabling delegation-management permissions or endpoints.
- Changing the approved delegable permission allowlist.
- Adding a revocation exception after period closure.
