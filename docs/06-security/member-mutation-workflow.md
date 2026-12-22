# M2.1 — Member Mutation Workflow

**Status:** Approved business rules; narrow role capabilities and direct administrative mutation API implemented; designated approval workflows remain a separate implementation slice.  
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
| `member.change.request` | Ketua OSIS, Ketua PSDM, Sekretaris BPH | Submit designated sensitive changes within assigned scope; each change type follows its own decision workflow |
| `member.change.approve` | Pembina | Designated approval decisions only |
| `member.division_placement.execute` | Ketua OSIS, Sekretaris BPH | Execute a considered division move for all active appointments in one active period; no position/history edits |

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
- `applied`

Rules:

1. Every mutation records its actor, target membership, active-period scope, requested field/value, reason, timestamps, and final status.
2. Routine administrative corrections to concrete fields already present in the schema (`full_name` and `member_number`) are directly executable by officers holding the matching field permission. They do not enter the Pembina review queue.
3. Membership-status changes remain pending until a distinct authorized Pembina approves them. Division placement follows the separate BPH/Kadiv consideration and execution policy in `division-placement-governance.md`; it does not enter the Pembina approval queue. Appointment/position changes remain a separately governed category and are not authorized by division-placement permissions. Ketua OSIS, Ketua PSDM, and Sekretaris BPH may submit only the designated change types within their assigned scope; this does not grant every role authority over every category. In particular, Sekretaris BPH may execute the final division-placement transition after BPH/Kadiv organizational consideration, within the period scope authorized by the server; this permission cannot change positions or independently rewrite appointment history. Ketua PSDM remains limited to PSDM scope; Ketua OSIS has the wider organizational scope.
4. Directly executable changes require server-side authority, active appointment/scope, and field-level validation at execution time.
5. A revision request must include a reason. Resubmission is revalidated for approval-required workflows.
6. The submitter may cancel only while an approval-required request is in a pre-decision state. Directly applied mutations and other final states cannot be reopened or rewritten.
7. Approval/rejection records the acting Pembina and decision reason. Every state transition is auditable.
8. The final mutation and its audit event are atomic. Failed writes must not leave a partially applied change.

## 5. Reason and audit requirements

- Every submitted change requires a reason of at least 10 characters.
- Reject reasons containing password, MFA, recovery-code, or personal-contact secrets.
- Preserve before/after values for applied or approved, allowlisted fields only; do not include contact data or authentication secrets.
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

Migration `00013_seed_member_mutation_roles.sql` adds the approved narrow role and permission catalog entries and their specific grants. Migration `00017_prevent_duplicate_pending_membership_status_requests.sql` enforces at most one unresolved membership-status request per membership. Migration `00015_allow_direct_member_mutations.sql` adds the final `applied` state for directly executed administrative corrections without recording a fictitious approval. Migration `00016_grant_membership_change_request_permission.sql` grants the separate request-submission permission to Ketua OSIS, Ketua PSDM, and Sekretaris BPH; it does not grant approval or direct-execution authority. Migration `00018_grant_division_placement_execution.sql` grants the dedicated division-placement execution permission to Ketua OSIS and Sekretaris BPH only. The direct endpoint records the move as an applied change with before/after appointment snapshots; it does not use Pembina approval.

The JSONB envelope is storage only, not an authorization boundary. The API must validate every key against the actor-specific allowlist and concrete domain model.

## 8. Remaining implementation sequence

1. Complete CI and fix any migration, API, integration-test, or browser-test failures.
2. Extend integration coverage for audit rollback/atomicity, inactive actors and memberships, and concurrent review/cancellation.
3. Run CI and database-backed integration tests for the implemented period-bound division-placement endpoint described in `division-placement-governance.md`. Then implement appointment/position changes as a separate authority decision for explicitly authorized roles only, with append-preserving history transitions. Sekretaris BPH remains excluded from appointment/position mutation routes.
4. Add concrete administrative and coaching domain fields only after their exact meaning and data types are grounded in the approved organization model; do not store arbitrary JSON.
5. Build the UI after the API contracts and integration tests are stable.

## 9. Implemented API slice (M2.1)

The current implementation exposes only the two concrete fields already present in `organization.members`:

| Method and route | Permission / ownership | Behavior |
|---|---|---|
| `POST /api/v1/organization/members/{memberID}/change-requests/profile` | `member.profile.manage` | Directly apply an authorized `full_name` correction |
| `POST /api/v1/organization/members/{memberID}/change-requests/number` | `member.number.manage` | Directly apply an authorized `member_number` correction |
| `GET /api/v1/organization/member-change-requests/mine` | Authenticated submitter | Read the caller's own mutation history |
| `POST /api/v1/organization/members/{memberID}/change-requests/membership` | `member.change.request` | Submit an active membership transition to `inactive` or `completed`; it remains pending until Pembina decides |
| `PUT /api/v1/organization/member-change-requests/{requestID}/changes/membership` | `member.change.request` + submitter ownership | Revise a returned membership-status request |
| `POST /api/v1/organization/member-change-requests/{requestID}/resubmit/membership` | `member.change.request` + submitter ownership | Resubmit a revised membership-status request |
| `GET /api/v1/organization/member-change-requests/review-queue` | `member.change.approve` | Read only requests explicitly awaiting Pembina approval |

The profile and number POST routes validate the actor's field-specific permission and active-period target on the server, then apply the value immediately. They record `requires_approval=false`, final status `applied`, immutable before/after snapshots, a transition event, and an audit record in the same database transaction. A failure in the mutation or audit write rolls back the entire operation. The endpoints return HTTP 200 with status `applied`; they do not create fictitious approval requests.

Request bodies are bounded, reject unknown fields, and require a 10–500 character reason. Obvious password/MFA/recovery/contact references, email addresses, and phone-number-like values are rejected in reasons. The decision endpoint refuses directly executable fields even if an invalid approval-required row is introduced outside the supported API. Pembina approval remains reserved for separately designated workflows.

The profile route accepts only `full_name`; the number route accepts only `member_number`. Client-supplied arbitrary JSON keys are never accepted. The membership-status endpoint is a separate approval-required workflow: it accepts only `inactive` or `completed` as the requested next state for a currently active membership. Only one request for a membership may be unresolved (`awaiting_approval` or `needs_revision`) at a time; competing requests receive a conflict response, with both a locked application-level check and a database unique index protecting the invariant. Submission records `requires_approval=true` and leaves the active membership unchanged. A distinct Pembina approval applies the status transition and records before/after snapshots; rejection leaves the membership active. The submitter may revise and resubmit a request returned for revision. Membership history is retained; no row is deleted. Reactivation and historical-period changes are outside this slice.

Division placement is governed separately and is explicitly not Pembina-approval-required. Appointment/position changes remain outside this implemented API slice and require a separate authority decision. Coaching fields, additional administrative fields, and UI screens remain separate slices.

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

Both views are paginated (maximum 100 records per page), return only the supported fields (`full_name`, `member_number`, and approval-required `membership_status`), and exclude inactive member records. Submitter history retains requests for memberships that have since become inactive or completed. The review queue does not grant directory access to Ketua PSDM or Sekretaris BPH. Historical request access across archived periods remains a separate policy decision.


The login screen checks `GET /api/v1/organization/members/capability` under `member.read` and displays the member-directory link only when the current user is authorized. The endpoint is a navigation hint only; the directory API independently enforces `member.read` on every request.
