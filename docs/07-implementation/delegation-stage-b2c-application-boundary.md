# Delegation Stage B2c — Authenticated Application Mutation Boundary

**Status:** Implementation contract for the application layer. No delegation routes, UI, permission grants, or production database privilege changes are enabled by this document.

## Goal

Implement one application service for create, amend, and revoke. The HTTP boundary must obtain the actor only from the authenticated server session. Request JSON must never carry `grantor_user_id`, `created_by`, or event actor identity.

The service must not be registered as a public route until the database runtime principal and trusted actor channel have been verified against the deployed privilege model. A service method accepting a UUID is not, by itself, proof that the UUID came from an authenticated session.

## Service contract

Use a dedicated `DelegationService`, separate from role-assignment management. Its operations accept a context, an actor identity supplied by the authenticated handler, and a typed request:

- Create: delegate user, grant-period ID, resource scope, start time, optional expiry, the exact approved permission set, and reason.
- Amend: delegation ID, editable resource scope, start time, optional expiry, permission set, and reason.
- Revoke: delegation ID and reason.

The service must reject unknown fields at the HTTP decoder, malformed UUIDs, empty/oversized reasons, self-delegation, project scope, empty permission sets, unsupported permission codes, and scope/period mismatches. The only currently approved permission is `proposal.approve.stage`. Missing scope is invalid, never global.

Grantor, delegate, creator, and original grant period are immutable. Amendments cannot replace either person or the original grant period. An identity change requires a new grant after a separately valid revocation; a closed-period grant cannot be revoked by the ordinary workflow.

## Authorization and locking

Every operation uses one PostgreSQL transaction and the same lock order as period closure:

1. Lock `organization.periods` for the original grant period with `FOR UPDATE`; require `status = 'active'`.
2. For amend/revoke, lock the delegation row with `FOR UPDATE`; require the immutable `grant_period_id` to match the locked period and the original grantor to equal the authenticated actor.
3. Recheck the actor's active Ketua OSIS appointment and the delegate's active Wakil Ketua appointment in that same period.
4. Validate the delegate account, non-self-delegation, exact permission allowlist, resource scope, and dates while locks remain held.
5. Apply the effective state, permission membership, exactly one sequential lifecycle event, and one immutable audit record in the same transaction.
6. Commit. Any error rolls back all writes.

Create writes the delegation, initial permission membership, and revision-1 `created` event atomically. Amend captures the canonical before snapshot, appends the next `amended` revision, applies the complete term and permission changes, and relies on the deferred canonical snapshot constraint to compare the final stored state. No-op amendments are conflicts. Revoke appends one terminal `revoked` event; the existing trigger owns the timestamp and terminal effective-state update.

The database trigger's period-first lock and immutable-event checks remain mandatory. Application-level checks do not replace them.

## Audit and notifications

Audit events must identify the authenticated Ketua actor, delegation entity, operation, period, and outcome. Do not put secrets or unnecessary personal data in audit payloads. Audit failure aborts the mutation.

Notifications are informational and occur only after commit: Wakil on successful creation; issuing Ketua on successful create, amend, or revoke. Delivery failure must not roll back a committed grant. Do not introduce a notification vendor or infrastructure assumption. Until an existing supported delivery mechanism is verified, record notification delivery as a separate integration gate rather than claiming it is implemented.

## Database trust boundary — blocking gate

The current migration triggers validate lifecycle shape, canonical snapshots, and period locks, but an event actor UUID supplied by a broad-DML database principal is not cryptographically tied to the authenticated HTTP session. Do not solve this with a caller-settable custom GUC or a request-provided actor ID.

Before exposing any route, inspect the real deployed database principal, ownership, inherited memberships, default privileges, grants, SECURITY DEFINER ownership, and external/manual writers. The trusted actor channel must be unforgeable by the runtime principal. If the deployment cannot establish that channel and deny direct effective-table/event-ledger DML, stop for an explicit security/infrastructure decision. Do not invent role names, grants, credentials, or production setup.

## Required tests

- Handler derives actor from the session; body-supplied actor fields are rejected.
- Non-Ketua, inactive account, ended appointment, wrong grantor, self-delegation, and non-Wakil recipient are denied.
- Only `proposal.approve.stage` is accepted; project/empty/mismatched scopes fail closed.
- Create commits delegation, permission membership, revision 1, and audit together; injected failure at each write rolls everything back.
- Amend records exact before/after snapshots and one revision; no-op, stale, concurrent, immutable-identity, and post-revocation amendments fail.
- Revoke is terminal, idempotency/conflict behavior is stable, and post-close revoke fails without altering history.
- Concurrent close/create, close/amend, close/revoke, amend/amend, amend/revoke, and revoke/revoke serialize with period-first locking.
- Tests exercise the least-privilege runtime principal. If CI cannot provision a verified equivalent safely, label those cases as production gates, not passed tests.

## Enablement remains blocked

Do not grant `access.delegation.manage`, register CRUD routes, expose UI, or claim production readiness until the trusted actor channel, direct-DML denial, least-privilege runtime role, full lifecycle tests, and production ownership/grant review all pass. The policy approval for Ketua-only management does not waive these technical gates.
