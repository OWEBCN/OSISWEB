# M2.1 — Member Mutation Workflow

**Status:** Approved business rules; database request foundation and narrow role capabilities implemented; mutation API remains in progress.  
**Base:** `main` after PR #54  
**Scope:** Member profile and period-membership administration.

## 1. Existing baseline

- The read-only member directory is implemented by PR #54.
- `organization.members`, `memberships`, `divisions`, `positions`, and `member_appointments` are the source of truth.
- `member.read` remains granted only to Ketua OSIS and Pembina for validated active-period scope.
- The legacy broad `member.manage` permission remains ungranted. M2.1 uses narrower capabilities described below.
- The audit writer accepts a SQL transaction handle. Business mutations and audit events must commit or roll back atomically.
- Historical migrations are immutable; schema changes use forward-only migrations.

## 2. Approved authority matrix

| Actor / appointment | Permitted mutation domain |
|---|---|
| Ketua OSIS | Full name, member number, and approved non-contact administrative profile fields within authority scope |
| Ketua PSDM | Administrative profile fields and member coaching/development information within PSDM authority scope |
| Sekretaris BPH | Member number and membership-administration records within authority scope |
| Pembina | Review, approve/reject designated requests, or request revisions; no automatic direct-edit authority |
| Bendahara | No member mutation authority from this policy |
| Technical Admin | No organizational mutation authority by virtue of technical administration |

Personal contact information is excluded pending a separate access policy. No role may delete membership or appointment history.

The approved policy defines the business categories. It does not authorize inventing arbitrary profile fields. The initial API slice must operate only on concrete fields already present in the schema (`full_name` and `member_number`). Additional administrative and coaching fields require explicit domain definitions and a forward-only schema migration before they can be exposed.

## 3. Narrow role and permission catalog

Migration `00013_seed_member_mutation_roles.sql` adds role catalog entries `ketua_psdm` and `sekretaris_bph`, and these narrowly scoped permissions:

| Permission | Role grant | API field/domain restriction |
|---|---|---|
| `member.profile.manage` | Ketua OSIS, Ketua PSDM | Concrete approved administrative profile fields only |
| `member.number.manage` | Ketua OSIS, Sekretaris BPH | `member_number` only |
| `member.coaching.manage` | Ketua PSDM | Concrete coaching fields only, once modeled |
| `membership.administer` | Sekretaris BPH | Membership administration without history deletion |
| `member.change.approve` | Pembina | Designated approval decisions only |

These grants do not grant directory-wide read access, global scope, or authority beyond the assigned period/division. API services must validate the actual target resource, active appointment, scope, and field allowlist. No broad `member.manage` grant is introduced.

## 4. Request lifecycle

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

## 5. Reason and audit requirements

- Every submitted change requires a reason of at least 10 characters.
- Reject reasons containing password, MFA, recovery-code, or personal-contact secrets.
- Preserve before/after values for approved, allowlisted fields only; do not include contact data or authentication secrets.
- Audit submitter, executor, approver (when applicable), timestamps, reason, entity, outcome, and request context.
- Audit history is append-only and cannot be edited or deleted through the application.

## 6. Scope and authorization

- Resolve the active period and target membership from PostgreSQL; never trust a client-supplied period or division identifier as authorization proof.
- Load the target resource and its actual period/division scope before authorization.
- Validate every requested field against the actor's current role assignment, appointment, and scope, not merely a role label supplied by the client.
- Recheck account status, active period, membership, appointment, scope, and authority when executing an approval or applying a mutation.
- Default deny. Narrow grants above do not imply other capabilities.
- No cross-period mutation, no IDOR, and no privilege escalation through request IDs.

## 7. Database foundation

Migration `00012_create_member_change_requests.sql` adds:

- `organization.member_change_requests`, scoped by the composite membership/period foreign key, with bounded JSONB change-set envelope, required reason, request status, approval metadata, and lifecycle timestamps.
- `organization.member_change_request_events`, append-only transition history with actor, event type, previous/next status, optional reason, and timestamp. Database triggers reject update, delete, and truncate.
- Indexes for membership history, period/status queues, submitter history, and request event chronology.

Migration `00013_seed_member_mutation_roles.sql` adds the approved narrow role and permission catalog entries and their specific grants.

The JSONB envelope is storage only, not an authorization boundary. The API must validate every key against the actor-specific allowlist and concrete domain model.

## 8. Remaining implementation sequence

1. Complete CI and fix any migration, API, integration-test, or browser-test failures.
2. Extend integration coverage for audit rollback/atomicity, inactive actors and memberships, and concurrent review/cancellation.
3. Add concrete administrative and coaching domain fields only after their exact meaning and data types are grounded in the approved organization model; do not store arbitrary JSON.
4. Implement appointment/division and membership-administration workflows with historical preservation and role-specific scope.
5. Build the UI after the API contracts and integration tests are stable.

## 9. Implemented API slice (M2.1)

The current implementation exposes only the two concrete fields already present in `organization.members`:

| Method and route | Permission / ownership | Behavior |
|---|---|---|
| `POST /api/v1/organization/members/{memberID}/change-requests/profile` | `member.profile.manage` | Submit a `full_name` change request |
| `POST /api/v1/organization/members/{memberID}/change-requests/number` | `member.number.manage` | Submit a `member_number` change request |
| `POST /api/v1/organization/member-change-requests/{requestID}/decision` | `member.change.approve` | Pembina approves, rejects, or requests revision |
| `PUT /api/v1/organization/member-change-requests/{requestID}/changes/profile` | `member.profile.manage` + submitter ownership | Revise a returned `full_name` change |
| `PUT /api/v1/organization/member-change-requests/{requestID}/changes/number` | `member.number.manage` + submitter ownership | Revise a returned `member_number` change |
| `POST /api/v1/organization/member-change-requests/{requestID}/resubmit/profile` | `member.profile.manage` + submitter ownership | Resubmit a revised profile request |
| `POST /api/v1/organization/member-change-requests/{requestID}/resubmit/number` | `member.number.manage` + submitter ownership | Resubmit a revised number request |
| `POST /api/v1/organization/member-change-requests/{requestID}/cancel` | Authenticated submitter only | Cancel a request before final decision |

Request bodies are bounded, reject unknown fields, and require a 10–500 character reason. Obvious password/MFA/recovery/contact references, email addresses, and phone-number-like values are rejected in reasons. Each new change request enters `awaiting_approval`; the member record is not changed until a distinct authorized Pembina approves it. Approval, member update, request status, immutable before/after snapshots, transition events, and audit record commit in one database transaction. A Pembina revision can be edited only by the original submitter, through the matching field-specific permission route, before resubmission.

The route-level permission is field-specific. The profile route accepts only `full_name`; the number route accepts only `member_number`. Client-supplied arbitrary JSON keys are never accepted. The submitter cannot approve their own request. Cancellation is limited to the submitter and pre-decision states; resubmission is limited to the submitter after `needs_revision`, with active-period/member checks.

These endpoints do not yet implement coaching fields, other administrative fields, membership status changes, appointment/division changes, or UI screens. Those remain separate implementation slices and require concrete domain fields and dedicated tests.

## 10. Explicit non-goals

- No contact-data changes.
- No deletion of memberships, appointments, or audit history.
- No broad `member.manage` grant.
- No assumption that all requests require Pembina approval; use the approved designated approval rules.
- No use of AI or mascot chat as an authorization or approval channel.
- No UI implementation before the API is stable.

## 11. Acceptance gates

- All authority and field checks execute server-side.
- Every mutation is scoped to the actual active-period resource.
- Submitter and approver are distinct where approval is required.
- Mutation and audit event are atomic.
- State history is preserved and final states are immutable.
- PostgreSQL integration tests, Go tests/vet, web checks, production build, and relevant browser E2E pass.
- All changes are delivered through a pull request; do not commit directly to `main`.

### Read views for the request workflow

The API also exposes two deliberately separate read views:

| Method and route | Access | Returned records |
|---|---|---|
| `GET /api/v1/organization/member-change-requests/mine` | Authenticated submitter | Only the caller's own requests in the active period |
| `GET /api/v1/organization/member-change-requests/review-queue` | `member.change.approve` in active-period scope | Requests awaiting Pembina review in the active period |

Both views are paginated (maximum 100 records per page), return only the two currently supported change fields, and exclude inactive memberships or members. The review queue does not grant directory access to Ketua PSDM or Sekretaris BPH. Historical request access across archived periods remains a separate policy decision.
