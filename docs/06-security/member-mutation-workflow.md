# M2.1 — Member Mutation Workflow

**Status:** Approved business rules; implementation contract for the next API slice  
**Base:** `main` after PR #54  
**Scope:** Member profile and period-membership administration. This document does not grant permissions by itself.

## 1. Existing baseline

- The read-only member directory is implemented by PR #54.
- `organization.members`, `organization.memberships`, `organization.member_appointments`, and period-bound `organization.positions` are the existing source of truth.
- `member.read` is granted only to Ketua OSIS and Pembina for the validated active-period scope.
- `member.manage` exists in the permission catalog but has no operational grants.
- The existing audit writer supports writing through a SQL transaction. Business mutations and their audit events must commit or roll back together.
- Do not modify historical migrations. Add forward-only migrations.

## 2. Authority rules already approved

| Actor / appointment | Permitted mutation domain |
|---|---|
| Ketua OSIS | Full name, member number, and approved non-contact administrative profile fields within authority scope |
| Ketua PSDM | Administrative profile fields and member coaching/development information within PSDM authority scope |
| Sekretaris BPH | Member number and membership-administration records within authority scope |
| Pembina | Review, approve/reject designated requests, or request revisions; no automatic direct-edit authority |
| Bendahara | No member mutation authority from this policy |
| Technical Admin | No organizational mutation authority by virtue of technical administration |

The exact physical fields for “administrative profile” and “coaching information” must map to approved domain fields before implementation. Do not invent fields or store arbitrary user-supplied JSON as a substitute for a domain model.

Personal contact information is excluded pending a separate access policy. No role may delete membership or appointment history.

## 3. Request lifecycle

Supported states:

- `draft`
- `submitted`
- `needs_revision`
- `awaiting_approval`
- `approved`
- `rejected`
- `cancelled`

Rules:

1. A request records its submitter, target member, active-period scope, requested change, reason, timestamps, and current status.
2. The submitter cannot approve their own request.
3. Requests requiring Pembina approval remain unapplied until a distinct authorized Pembina approves them.
4. Directly executable requests may be applied only after server-side authority and field-level validation at execution time.
5. A revision request must include a reason. Resubmission is revalidated.
6. The submitter may cancel only while the request is draft, submitted, needs revision, or awaiting approval. Final states cannot be reopened or rewritten.
7. Approval/rejection records the acting Pembina and decision reason. Every state transition is auditable.
8. The final mutation and its audit event are atomic. Failed writes must not leave a partially applied change.

## 4. Reason and audit requirements

- Every submitted change requires a reason of at least 10 characters.
- Reject reasons containing password, MFA, recovery-code, or personal-contact secrets.
- Preserve before/after values for approved, allowlisted fields only; do not include contact data or authentication secrets.
- Audit submitter, executor, approver (when applicable), timestamps, reason, entity, outcome, and request context.
- Audit history is append-only and cannot be edited or deleted through the application.

## 5. Scope and authorization

- Resolve the active period and target membership from PostgreSQL; never trust a client-supplied period or division identifier as authorization proof.
- Load the target resource and its actual period/division scope before calling `authz.RequirePermission` / authorization service.
- Validate every requested field against the actor's current appointment and scope, not merely a role label supplied by the client.
- Recheck account status, active period, membership, appointment, scope, and authority when executing an approval or applying a mutation.
- Default deny. No grants are implied by this document.
- No cross-period mutation, no IDOR, and no privilege escalation through request IDs.

## 6. API implementation sequence

1. Reconcile the concrete field model against existing schema and approved field categories.
2. Add a forward-only migration for request records and immutable transition/decision history, with constraints and indexes.
3. Add service methods that accept a transaction handle, enforce state transitions, field allowlists, and current authorization, and write audit events in the same transaction.
4. Add authenticated endpoints for create/submit, read own or authorized-scope requests, request revision, approve/reject, and cancel. Endpoint names and payloads must follow the repository's existing API conventions.
5. Add PostgreSQL integration tests for each authorized actor, out-of-scope and cross-period targets, inactive accounts/periods/appointments, self-approval, unauthorized roles, invalid fields, invalid state transitions, reason validation, audit atomicity, and historical preservation.
6. Build the UI only after the API contract and integration tests are stable.

## 7. Database foundation now present

Migration `00012_create_member_change_requests.sql` adds:

- `organization.member_change_requests`, scoped by the composite membership/period foreign key, with bounded JSONB change-set envelope, required reason, request status, approval metadata, and lifecycle timestamps.
- `organization.member_change_request_events`, an append-only transition history with actor, event type, previous/next status, optional reason, and timestamp. Database triggers reject update, delete, and truncate.
- Indexes for membership history, period/status queues, submitter history, and request event chronology.

The JSONB envelope is storage only, not an authorization boundary. The API must validate every key against the actor-specific allowlist and the approved concrete field model. The migration grants no new permission and does not itself expose mutation endpoints.

## 8. Explicit non-goals

- No contact-data changes.
- No deletion of memberships, appointments, or audit history.
- No automatic grant of `member.manage`.
- No assumption that all requests require Pembina approval; use the already-approved designated approval rules.
- No use of AI or mascot chat as an authorization or approval channel.
- No UI implementation before the API is stable.

## 9. Acceptance gates

- All authority and field checks execute server-side.
- Every mutation is scoped to the actual active-period resource.
- Submitter and approver are distinct where approval is required.
- Mutation and audit event are atomic.
- State history is preserved and final states are immutable.
- PostgreSQL integration tests, Go tests/vet, web checks, production build, and relevant browser E2E pass.
- All changes are delivered through a pull request; do not commit directly to `main`.
