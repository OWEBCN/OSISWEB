# Delegation Data Model and Migration Design

**Status:** design proposal; not an executable migration  
**Baseline:** authorization schema migration `00003`, catalog seed migration `00007`, evaluator `apps/api/internal/authz/service.go`  
**Depends on:** approved delegation governance contract in `period-closure-route-inventory.md`

## 1. Purpose and safety boundary

This design prepares the database for the approved Ketua OSIS → Wakil Ketua delegation lifecycle: create, amend, revoke, authorize, inspect history, notify, and export. It does not enable the feature, add a role-permission grant, or change runtime behavior.

The feature remains default-deny until the schema, service, evaluator, immutable audit, history/export, notification delivery, and integration/security tests are all complete. No production database assumptions, hosting provider, notification provider, or deployment configuration are introduced here.

## 2. Verified current schema and code

Migration `00003_create_authorization_tables.sql` currently defines:

- `access.delegations`: `grantor_user_id`, `delegate_user_id`, `scope_type`, nullable resource `period_id`, `division_id`, `project_id`, required `starts_at` and `ends_at`, nullable `revoked_at`, `created_by`, required `reason`, and `created_at`.
- A scope check makes global scope have no resource period/division/project; period and division scopes use resource `period_id`; division scope also uses `division_id`.
- `access.delegation_permissions` stores permission membership and has a trigger rejecting permissions not marked `is_delegable`.
- There is no grant-period identity independent from resource scope, no amendment/event table, and no database-level immutable revision history.

Migration `00007_seed_authorization_catalog.sql` seeds `access.delegation.manage` as non-delegable and deliberately creates no `role_permissions` links. It also marks only `proposal.approve.stage` delegable among the currently approved delegation permissions; final Pembina and finance approvals remain non-delegable.

The inspected `authz.Service.authorizeDelegation` currently checks `ends_at > clock_timestamp()`, active period and current Ketua/Wakil appointments. For global scope it resolves an active period at authorization time. It does not have a persisted original grant-period identity to check. The registered assignment HTTP handler has no delegation CRUD/history/export routes, and the inspected production source has no delegation create/amend/revoke service.

These are repository baseline observations, not proof of production database state or unmanaged objects.

## 3. Core data-model decision: separate grant period from resource scope

Add `grant_period_id` to `access.delegations`. It represents the organizational period in which the grant was issued and is immutable for the life of the grant.

It is intentionally distinct from resource-scope `period_id`:

| Field | Meaning |
|---|---|
| `grant_period_id` | Mandatory lifecycle boundary for every delegation, including global-resource-scope delegations |
| `scope_type` | Resource scope kind: global, period, or division (project remains unsupported) |
| `period_id` | Resource period for period/division scope only; NULL for global |
| `division_id` | Resource division for division scope only |

Required invariants:

1. Every newly created delegation must have a non-null `grant_period_id` referencing `organization.periods(id)`.
2. `grant_period_id` must not change after creation.
3. `grant_period_id` must be active at create/amend/revoke transaction time and at every authorization decision.
4. A global resource scope remains bound to `grant_period_id`; global must never mean global lifetime.
5. For period/division resource scopes, `period_id = grant_period_id`. This avoids issuing a grant in one term that exercises authority in another term.
6. Division scope must continue to reference a division belonging to its resource period.
7. Empty or missing resource scope must never be interpreted as global.

### Legacy-row handling

The migration must add `grant_period_id` as nullable initially because the existing global-scope rows do not identify their grant period. Do not backfill from current appointments, current active period, migration time, `created_at`, resource `period_id`, or other guesses.

Rows with NULL `grant_period_id` are legacy-unreconciled and must fail closed in the evaluator. A row may be backfilled only when reliable contemporaneous evidence proves its original grant period. Do not force NOT NULL until all retained legacy rows have been reconciled or explicitly retired under an approved process. New inserts must be blocked unless `grant_period_id` is non-null.

## 4. Time-window representation

Keep `starts_at` as the required inclusive lower bound. Change `ends_at` to nullable and define it as the optional explicit expiry:

- non-null `ends_at`: delegation expires at that instant; evaluator requires `ends_at > clock_timestamp()`;
- NULL `ends_at`: no separately configured expiry; evaluator still requires the immutable `grant_period_id` to be active, so closure of that period ends authority;
- `revoked_at` remains an irreversible terminal timestamp.

The effective authorization interval is therefore bounded by start time, optional explicit expiry, revocation, and the active lifetime of `grant_period_id`. The period-closure condition is always enforced independently of `ends_at`; NULL must never mean cross-period or indefinite authority.

Do not derive a close timestamp from `ends_on`, `updated_at`, or a migration timestamp. The period lifecycle contract defines authoritative close metadata separately. At create/amend time, validate any explicit expiry against an authoritative period-boundary rule if one exists in the implemented period lifecycle. The current schema's planned `ends_on` is not itself proof of the actual close timestamp and must not be silently substituted for it. Regardless of the explicit expiry value, period closure wins immediately.

## 5. Immutable lifecycle history

Add an append-only table, proposed name `access.delegation_events`, with:

- `id UUID PRIMARY KEY`;
- `delegation_id UUID NOT NULL REFERENCES access.delegations(id) ON DELETE RESTRICT`;
- `event_type` constrained to `created`, `amended`, or `revoked`;
- `actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT`;
- `grant_period_id UUID NOT NULL REFERENCES organization.periods(id) ON DELETE RESTRICT`;
- `occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()`;
- `revision_number BIGINT NOT NULL`;
- `before_state JSONB NULL` (NULL only for creation);
- `after_state JSONB NOT NULL`;
- `reason TEXT NOT NULL`;
- unique `(delegation_id, revision_number)`.

Snapshots must include grantor/delegate identity, grant period, permission codes, resource scope fields, starts_at, optional ends_at, and the reason needed to understand the decision. Do not store credentials, session tokens, file contents, or unrelated personal data.

Database guards must reject UPDATE, DELETE, and TRUNCATE on the event table. Revoke remains a new event and a `revoked_at` update to the effective row, committed in the same transaction. Amendments append a new revision and update effective terms atomically. The original creation event and every prior revision remain unchanged.

Permission membership changes must be represented in before/after snapshots and committed in the same transaction as the `delegation_permissions` set update. The existing delegable-permission trigger remains in force; add transaction-safe enforcement that every permission in a new snapshot remains in the authoritative allowlist.

## 6. Database guards and transaction protocol

The create/amend/revoke service must use one PostgreSQL transaction with this lock order:

1. Resolve the authoritative `grant_period_id` from trusted server-side scope/context, never from an untrusted request field.
2. Lock the matching `organization.periods` row with `SELECT ... FOR UPDATE`.
3. Recheck `status = 'active'`.
4. Lock the target delegation row for amend/revoke, if applicable.
5. Verify authenticated actor equals `grantor_user_id` and `created_by`, and that the grantor still has the approved Ketua appointment in that same period.
6. Validate delegate is the intended Wakil recipient in the same active period; reject self-delegation.
7. Validate permission set and resource scope against the catalog and grantor authority.
8. Write/update the effective delegation, permission set, immutable event, and required audit event in the same transaction.
9. Commit. Only after commit may best-effort notification delivery be enqueued.

Every database-side guard that can mutate delegation authority must preserve the period-first lock/recheck invariant. Do not rely only on HTTP middleware or a prior non-transactional authorization check. Direct/manual writer privilege boundaries remain a separate production inspection gate.

Idempotency/conflict behavior:
- repeated create with the same idempotency key returns the original result without duplicate grant/events;
- concurrent amendment/revocation must serialize on period then delegation row;
- amendment after revocation, duplicate revoke, and mutation after period close return stable conflicts and do not change history;
- failed validation or failed audit/event insert rolls back all effective changes.

## 7. Management permission and actor identity

Keep `access.delegation.manage` marked non-delegable. Do not add it to any role during this design stage.

When implementation is ready, the only role-permission link may be for `ketua_osis`, and only alongside service-level checks that prove:

- authenticated actor is the same person as the original grantor;
- actor currently holds the Ketua appointment in the grant period;
- grant period is active and locked in the transaction;
- actor is not self-delegating and is not acting on another Ketua's grant.

A role-permission link alone is insufficient because it cannot express original-grantor ownership or period-specific appointment state. Wakil, Pembina, Admin, Secretary, Treasurer, and all other roles receive no management grant from this design. Wakil remains recipient/read-only for their own received delegations.

Derive `grantor_user_id`, `created_by`, and event `actor_user_id` from the authenticated server session. Never accept actor identity from request JSON. Enforce `created_by = grantor_user_id` for every new grant.

## 8. Evaluator changes required

Update delegated authorization to require all of the following:

- `grant_period_id IS NOT NULL` and its period row is currently active;
- `grant_period_id` equals resource `period_id` for period/division scopes;
- the delegate is the authenticated active account;
- the original grantor and delegate still satisfy the approved current Ketua/Wakil appointment and membership requirements in the grant period;
- the delegation has started, is not revoked, and has not passed its optional explicit expiry;
- exact requested permission remains in `delegation_permissions` and is still `is_delegable = true`;
- resource scope contains the requested resource scope;
- global resource scope is not treated as a bypass for grant-period lifetime.

Do not resolve a global delegation against whichever period happens to be active at request time. Always check the persisted `grant_period_id`. A closed old period must make the grant non-authorizing even if the same people are reappointed in a later period.

## 9. Migration sequence and rollout

The next migration number should be selected only after checking the actual migration directory at implementation time (the inspected baseline currently reaches `00040`). Proposed staged migration:

**Stage A — additive schema**
- Add nullable `grant_period_id` and index it.
- Add `access.delegation_events` and append-only guards.
- Add a database guard requiring non-null grant period for new/changed rows while preserving existing legacy rows for reconciliation.
- Do not grant `access.delegation.manage` to any role.

**Stage B — time and immutability constraints**
- Make `ends_at` nullable after application/evaluator compatibility is ready.
- Add immutable identity/period guards for `grantor_user_id`, `delegate_user_id`, `created_by`, and `grant_period_id`.
- Add revision sequencing and atomic permission-set snapshot consistency.

**Stage C — service and evaluator**
- Implement transactional create/amend/revoke with period-first locks.
- Implement period-bound authorization and legacy fail-closed behavior.
- Add the narrowly scoped Ketua-only management role-permission link only after all ownership and appointment checks are implemented and tested.

**Stage D — visibility and notifications**
- Add scoped history reads for original grantor and named delegate only.
- Add PDF export with period/status filters and audit.
- Add best-effort post-commit notifications; provider remains undecided and must use only existing selected infrastructure if available.

Feature flag remains off until all stages and tests pass. Do not deploy the migration or enable the feature against production before the production database privilege and backup/restore gates are independently satisfied.

## 10. Required tests

### Migration and compatibility
- clean database up/down behavior;
- migration from populated legacy delegations;
- global legacy rows remain non-authorizing until evidence-based backfill;
- new row with NULL grant period rejected;
- resource period mismatch with grant period rejected;
- division/period foreign-key mismatch rejected;
- nullable expiry semantics do not create cross-period authorization.

### Lifecycle and audit
- create writes exactly one created event and audit event;
- amend appends immutable revision with exact before/after snapshots;
- permission set changes appear in the same revision;
- revoke appends irreversible event and cannot be undone;
- event UPDATE/DELETE/TRUNCATE rejected;
- audit/event failure rolls back effective state;
- actor spoofing and non-original grantor operations denied.

### Concurrency and authorization
- close-vs-create/amend/revoke lock race;
- grant period closed before request, during competing transaction, and after grant creation;
- same people reappointed in next period do not revive old grant;
- global resource scope remains bounded to grant period;
- expiry exact-boundary behavior and revoked state;
- non-delegable permission and unknown scope rejected;
- self-delegation, unsupported project scope, and grantor scope escalation denied;
- Wakil cannot manage, Pembina/Admin cannot manage, Ketua cannot mutate another grantor's delegation.

### History, export, and notification
- grantor sees only own-issued records;
- delegate sees only records naming them;
- cross-period/division IDOR denied;
- export obeys same visibility and filter rules and writes audit;
- notification failure/retry cannot roll back or duplicate delegation events.

## 11. Explicit non-goals

This design does not:
- enable delegation management or add role-permission links;
- expand `proposal.approve.stage` as the only approved delegable permission;
- permit final Pembina or finance approval delegation;
- make delegation management itself delegable;
- grant management rights to Wakil, Pembina, Admin, or any other role;
- implement project-scoped delegations;
- create a notification provider, queue infrastructure, hosting deployment, R2/ClamAV configuration, or production credentials;
- infer historical grant periods or rewrite legacy authorization records;
- authorize production rollout, retention/deletion changes, or any new organization access.


## 12. Migration-level implementation details

The following details constrain the eventual SQL migration; they are not executable SQL in this design document.

### Indexes and constraints

- Add a partial lookup index on `(grant_period_id, delegate_user_id, starts_at)` for rows not revoked, plus a grantor lookup index on `(grant_period_id, grantor_user_id, starts_at)`. Query plans must be checked against realistic row counts before adding further indexes.
- Add a foreign key from `grant_period_id` to `organization.periods(id)` with `ON DELETE RESTRICT`.
- Add a check that `grant_period_id IS NOT NULL` for all newly inserted rows through a staged constraint/trigger that does not accidentally invalidate unresolved legacy rows.
- For period/division scope, enforce resource `period_id = grant_period_id`; for global scope, keep resource `period_id` NULL while requiring `grant_period_id` non-null.
- Project scope remains rejected until its authoritative resource relationship and explicit governance are designed.
- Preserve the existing division-to-period foreign key and the exact-permission allowlist trigger.

### Event immutability is a database boundary

Use separate database protections:
- row-level BEFORE UPDATE OR DELETE trigger that always raises on `access.delegation_events`;
- statement-level BEFORE TRUNCATE trigger that always raises (a row trigger cannot intercept TRUNCATE);
- production runtime role must not own the event table and must not have privileges that bypass the guards or alter/disable triggers;
- migration/owner credentials must be separately controlled and audited.

The source repository cannot prove production role ownership, grants, superuser access, or manual/external writers. These must be inspected against the actual production database after the hosting target is selected. A trigger alone is not proof against an owner or superuser.

### Effective-row and permission-set consistency

The effective `access.delegations` row remains the current-state projection; `access.delegation_events` is the historical record. A database trigger or tightly scoped stored routine must reject changes to grantor, delegate, creator, and grant period after insert. All other changes must be paired with exactly one new revision event in the same transaction.

The permission set requires special care because it is stored in a child table:
- prevent direct permission inserts/deletes/updates outside the lifecycle service boundary;
- keep the current `is_delegable` trigger;
- ensure the snapshot's permission-code set exactly equals the effective child rows at commit;
- do not rely on a JSON snapshot alone as the source of authorization truth.

If a reliable transaction-local mechanism cannot guarantee that every permission-set mutation is paired with the matching revision event, keep the feature disabled until the boundary is implemented and tested. Do not weaken the existing append-only audit model.

### Revision numbering and atomicity

Revision numbers begin at 1 for creation and increment by exactly 1 for each successful amendment and revocation. Allocate the next revision while holding the delegation row lock after the grant-period lock. Enforce uniqueness on `(delegation_id, revision_number)`; also ensure one creation event per delegation and at most one terminal revocation event. A failed operation must leave both the effective row and event sequence unchanged.

### Compatibility rollout

A staged NOT VALID check/constraint may be used to avoid an immediate table scan or reject all legacy rows during additive deployment, but it must still reject new invalid writes. Before validating a final NOT NULL constraint, produce a reconciliation report for every legacy delegation, with evidence references and a reviewed outcome. Unknown rows remain non-authorizing; do not delete them simply to make the constraint pass.

## Current-main reconciliation — persisted grant period and lifecycle service (23 December 2026)

The earlier statements in this design describing no persisted original grant-period identity and no production delegation mutation service are historical snapshots and are superseded by the current implementation:

- Migrations `00041`–`00046` persist immutable `grant_period_id`, enforce grant-period-bound event insertion, require a creation event, enforce canonical revision snapshots, and add bounded immutable export audit records.
- `apps/api/internal/authz/delegations.go` implements create/amend/revoke service operations using the original grant period and period-first lock ordering.
- The service and authenticated handler factories remain deliberately unregistered. `access.delegation.manage` has no role-permission grant. Do not treat internal service availability as authorization to enable production endpoints.
- The production DB trust-boundary and actor-provenance review remains blocking. No production role/grant assumptions are made by this update.

No runtime behavior or policy is changed by this documentation update.
