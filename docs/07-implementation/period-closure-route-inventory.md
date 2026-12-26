# Period Closure Route and Mutation Inventory

> **Current implementation status — 26 December 2026:** PRs #657–#670 are merged. In addition to Proker/activity/need/rundown/issue/secretariat creation and issue update, selected close-wins tests now cover milestone update/dependency/reorder (#666), task update (#667), task creation (#668), activity update (#669), and committee section creation (#670). Exact-head CI for #668 (`51933478171`), #669 (`51933618094`), and #670 (`51933702982`) passed 3/3. These are route-specific proofs, not complete writer-family or production-privilege proof. Finance book close/handover, balanced journals, reconciliation, evidence retention/hold/destruction, external object reconciliation, external workers/direct SQL, and production least-privilege remain open.

**Status:** route/write-family audit inventory; initial closeout endpoint merged to `main` by PR #616; repository-wide writer coverage remains incomplete  
**Scope:** Go API operations routes inspected on `main` after the closed-period behavior contract.  
**Purpose:** provide an auditable route-family checklist before implementing the one-way period closure lifecycle. This inventory records the route/write-family audit; the initial runtime schema, closeout API, and narrowly scoped permission are implemented on PR #616. Remaining route-family enforcement is not yet complete.

## Approved behavior carried forward

- A period transitions once from `active` to `archived`; closure is final and cannot be reopened.
- Ketua OSIS or Pembina may close the period independently. Actor identity comes from the authenticated server session and is audited.
- Closure is not blocked by incomplete transactions, proposals, tasks, or other operational work.
- Pending work remains traceable. Corrections after closure must preserve history and must not reactivate the period.
- Ordinary mutations against a closed period are denied by default. Authorized historical reads remain available.
- The initial closeout slice adds only `organization.period.close`, granted to `ketua_osis` and `pembina` as explicitly approved. No other organization permissions or role grants are implied.

## Authorization boundary finding

`authz.RequirePermission` authenticates the session, resolves a server-side resource scope, and evaluates the requested permission. It does not itself lock the period row or guarantee that the period remains active until a mutation commits. Scope resolution and permission checks therefore cannot be the sole closed-period enforcement boundary.

For every period-bound write, implementation must validate the authoritative parent period inside the same database transaction as the mutation. The period row must be locked with a consistent lock order shared by closure and all period-bound writers, so a close operation cannot race a mutation. The exact lock mode and retry/error behavior must be tested under PostgreSQL concurrency; do not rely on an earlier middleware check.

## Operations route families

The following families are registered in `apps/api/internal/operations/http.go`. The table groups routes by their handler family; it is not a claim that every handler has already been fully audited line by line.

| Route family | Read paths | Mutation paths | Parent period source / implementation focus |
|---|---|---|---|
| Proker root and workflow | Proker list/detail/history | Create, update, submit, administrative review, request changes, decision, reject, cancel | Resolve period from Proker row; creation resolves the target period. Check period in the same transaction. |
| Proker amendments | List/detail | Create, administrative review, request changes, approve, reject | Resolve and lock Proker, then authoritative period. |
| Checklist templates | Template list | Create, add/update item, publish, create version | Period comes from route and must be loaded/locked from database. |
| Proker checklist | Checklist and item history | Create item, apply template, update item | Resolve Proker period; preserve append-only checklist events. |
| Activities, rundown, needs | Activity/rundown/needs lists | Create/update activity, create/update rundown, create/update needs | Resolve Proker/activity parent period; do not infer from request payload. |
| Milestones and dependencies | Milestone list | Create/update/reorder milestone, add/remove dependency | Resolve Proker period and lock relevant parent before mutation. |
| Issues | Issue list/history and eligible-member lookup | Create/update issue | Resolve Proker period; preserve issue event history. |
| Proker roles | Role list and eligible-member lookup | Assign/end role | Resolve Proker period; keep role scope and appointment rules unchanged. |
| Committee | Committee list and eligible-member lookup | Create section, assign/end committee member | Resolve Proker period; keep membership eligibility checks. |
| Tasks | Task list/history and eligible-member lookup | Create/update task | Resolve Proker period; current task handler locks the Proker but period status must also be checked in the transaction. |
| Finance budget | Budget, revisions, lines, event history | Create plan/revision/line, update/delete line, submit/review/decide revision | Period comes from route; budget document state triggers do not substitute for period state. |
| Finance fund requests | Request list/history | Create/update/submit/cancel/review/decide/verify/disburse | Period comes from route; lock and validate period before changing request. |
| Cashbook | Transaction list/history | Append-only income posting, one-sided adjustment posting, and exact income reversal; Fund Request disbursement posts through its own workflow | `postCashbookIncome`, `postCashbookAdjustment`, `postCashbookReversal`, and `disburseFundRequest` must acquire the authoritative period lock before ledger/source-row locks. No ordinary update/delete route exists; database triggers preserve append-only semantics. |
| Secretariat correspondence | Correspondence list/history | Create correspondence | Period comes from route and database scope resolver. |
| Secretariat documents | Document list and versions | Create document and document version | Period comes from route; preserve document/version history. |
| Division and secretariat overview | Division list and overview | No write route in this family | Historical access policy must be considered separately; active-period-only overview may remain current-period-specific. |

## Specific source observations

- `apps/api/internal/authz/middleware.go`: permission middleware resolves scope and calls authorization service; no period-row lock or status recheck is performed there.
- `apps/api/internal/operations/tasks.go`: task create/update now resolve the Proker period, lock the period row first, then lock/revalidate the Proker before task/event/audit writes. The existing approved-workflow and assignee checks remain in place; archived periods are rejected.
- `apps/api/internal/operations/workflow.go`: workflow transitions now resolve and lock the parent period before locking/revalidating the Proker; existing workflow-state validation and atomic version/event/audit writes remain in place. Archived periods are rejected.
- `apps/api/internal/operations/finance_budget.go`: `budgetPeriodScope` resolves a period scope from the route parameter. Finance revision/line state guards protect document lifecycle, not the parent period lifecycle.
- `apps/api/internal/operations/finance_fund_request.go`: fund-request transitions are protected by document-state and audit rules; those rules are not a substitute for checking the parent period.
- `database/migrations/00032_finance_budget_foundation.sql`: budget triggers enforce identity, editable revision states, and immutable events.
- `database/migrations/00033_finance_fund_requests.sql`: fund-request trigger enforces workflow and actor separation.
- `database/migrations/00034_finance_cashbook.sql`: cashbook trigger enforces append-only transaction semantics and source consistency.

These observations identify enforcement work; they do not by themselves prove that every endpoint is currently exploitable. Some handlers may have additional checks in helpers, SQL predicates, or database functions that must be included in the final per-handler audit.

## Required implementation inventory before declaring closeout complete

For each mutating route and any background worker that can change period-bound data:

1. Identify the authoritative period through the database parent chain, never from a caller-supplied period alone.
2. Identify every transaction boundary and lock order.
3. Recheck period state under the transaction lock before any insert/update/delete or state transition.
4. Ensure period closure acquires the same period lock before changing `active` to `archived`.
5. Keep permission checks and role scopes unchanged; do not grant new permissions to make implementation easier.
6. Preserve append-only events and audit actor identity.
7. Verify that historical reads remain available where the existing permission policy allows them; do not widen access.
8. Add integration tests for closed-period denial, active-period success, stale/mismatched parent IDs, and concurrent close-versus-write outcomes.
9. Review all member, authorization-assignment, division-placement, and background-job mutation paths separately; this operations route inventory does not claim to cover those packages.
10. Treat legacy archived periods without an evidence-backed `closed_at` as ineligible for automatic evidence destruction until an approved backfill exists.

## PostgreSQL concurrency test matrix

| Scenario | Expected result |
|---|---|
| Write starts and commits before close obtains the period lock | Write may commit; close then archives the period. |
| Close commits before a new write obtains the period lock | Write is rejected as closed. |
| Write and close contend for the same period | One serial outcome only; no write may commit after closure commits. |
| Write targets a Proker/document whose parent belongs to a different period than the route | Reject; no cross-period mutation. |
| Closed period contains pending task, request, or proposal | Closure succeeds; pending item remains visible in authorized history and cannot be ordinarily mutated. |
| Historical read for closed period with valid existing permission | Read remains available, subject to existing resource scope and privacy controls. |
| Generic update attempts to change archived period back to active | Reject at the database/application boundary; no reopen path. |

## Explicitly out of scope

- Production hosting or deployment configuration; the hosting provider remains unselected.
- R2 provisioning, credentials, bucket policy, or scanner deployment.
- Backup/RPO/RTO targets, which have not been approved.
- Retention destruction execution; the approved retention/legal-hold design remains a separate implementation track.
- Any new permission or organizational authority.


## Additional member and authorization assignment audit

A second pass inspected the member HTTP routes and mutation SQL. These are separate from the Operations route families above and must be included in the implementation plan.

| Area | Observed behavior | Closure enforcement requirement |
|---|---|---|
| Member listing/detail | `member/http.go` resolves or filters against the active period. Appointment and membership history endpoints are routed through a member-period scope. | Preserve existing authorized historical reads; do not assume current active-period list endpoints are the historical archive interface. |
| Division placement and member mutations | `member/mutations.go` checks `organization.periods.status='active'` in several membership/appointment and change-request queries. Some statements use `FOR UPDATE OF ms,m`, not a lock on the period row. | A status predicate without locking the period row does not serialize the write against closure. Acquire the period lock first in the transaction, then lock membership/member/request rows. |
| Member change-request decision and application | Decision/application paths lock request, membership, and member rows and append change-request events. Their selected parent period must be locked and checked before changing membership or member data. | Closed-period pending requests remain visible in permitted history but must not be ordinarily approved/applied/cancelled/edited after closure. Any exceptional correction requires a separately approved workflow. |
| Role assignment creation | `authz/assignments.go` includes `authority_period.status='active'` in the role-assignment validation query. | This is a useful status check, but verify it is performed inside the write transaction and lock the period row consistently before inserting the assignment. |
| Role assignment revocation | The inspected revoke path locks the assignment row. It must resolve and lock its period before revoking a period-scoped assignment. | Approved rule: a role assignment in a closed period cannot be revoked through the normal mechanism; no emergency exception is implied. The revoke transaction must lock/check the authoritative period first and reject if it is closed. |

## Additional concurrency and lock-order findings

- Several Operations handlers lock a Proker row with `FOR UPDATE` and then mutate children (committee, project roles, activities, tasks, checklist, rundown, milestones, and similar resources). The Proker lock alone does not block a concurrent update to the parent `organization.periods` row.
- Member mutation queries that filter on `p.status='active'` but lock only membership/member/request rows can still race with period closure.
- The implementation must establish one lock order across the whole codebase. Recommended order for a period-bound write: resolve parent IDs without locking; begin transaction; lock the authoritative `organization.periods` row and verify `status='active'`; then lock parent document/Proker, membership, and child rows in a consistent order; perform mutation and append audit event; commit. The close command locks the same period row before archiving. This serializes close versus writes.
- Before adopting this order, inspect and adjust existing code paths that currently lock child rows before checking the period; otherwise introducing period-first locks in only some handlers may create deadlock cycles. Include lock-order review for all multi-row workflows and database triggers.
- A status check executed outside the mutation transaction, in middleware, or in a separate query before acquiring the period lock is insufficient.

## Remaining audit boundary

This inventory now covers the registered Operations route families and the inspected member/role-assignment code paths. It is still not a proof of complete repository-wide coverage. Before runtime implementation, search for every write to period-bound tables outside these handlers, including:
- member, appointment, division placement, and membership-change workflows;
- access role assignment/revocation;
- finance evidence lifecycle, cashbook insertion, and evidence destruction worker;
- scheduled/background jobs and maintenance tasks;
- database functions/triggers that mutate related rows indirectly.

Record each writer, authoritative parent-period lookup, transaction boundary, lock order, audit behavior, and post-close policy in the final implementation checklist. No production deployment assumptions or new permissions are introduced by this document.


## Period schema invariant finding

Migration `00002_create_identity_organization_tables.sql` defines period status as `draft`, `active`, or `archived`, and has a partial unique index allowing at most one active period. The status CHECK constraint validates the allowed values only; it does not enforce one-way transitions. The inspected migration does not add a trigger that prevents `archived -> active` or otherwise makes closure immutable. Therefore, the final lifecycle implementation must enforce no-reopen behavior at the database boundary as well as in the API, while preserving any legitimate draft/activation lifecycle. The unique-active index is not a substitute for a one-way transition guard.

The current table also lacks the approved closure metadata fields `closed_at` and `closed_by`; those remain part of the separately approved lifecycle schema proposal. Do not infer a closure timestamp from `ends_on`, `updated_at`, or migration time.


## Finance evidence upload lifecycle audit

Registered evidence routes in `apps/api/internal/evidenceupload/handler.go` are part of the period-bound mutation inventory, not merely storage plumbing:

- `POST .../fund-requests/{requestID}/evidence` creates the evidence metadata row and audit event in a transaction. The inspected insert is scoped by request/period but does not lock and validate the authoritative period as active.
- `POST .../evidence/{evidenceID}/upload-sessions` creates an upload session and audit event in a transaction. Its `INSERT ... SELECT` ties the evidence/request/period identities together but does not check or lock the period row.
- Content upload and uploaded confirmation mutate upload-session state and external object storage. They must be treated as period-bound work and coordinated with closure, including cleanup/reconciliation of an object uploaded just as closure wins.
- Finalization locks the upload session/request and creates an evidence version. The inspected finalization transaction locks request/session/evidence rows but does not first lock and validate the period row.
- Private evidence download is a read and should remain governed by existing `finance.fund_request.read` scope and clean-only download rules. Do not weaken those rules for archived periods.
- The scanner's terminal `pending -> clean/rejected` verdict and immutable audit event are security-processing completion for an already-created evidence version. They should be distinguished from user-initiated business mutations: closure must not silently leave a scan permanently pending, and the narrowly scoped system scanner may need to finish terminal processing after closure. This exception must not permit new evidence/session creation, replacement, or ordinary fund-request edits.

Before implementation, define the exact close-vs-upload semantics: if closure commits first, new evidence and upload-session creation/finalization must be denied; if a user upload has already written bytes externally but the DB transition loses to closure, preserve traceability and safely reconcile/delete the orphaned object without marking it trusted. A scanner already processing an existing version may complete its terminal verdict as a system security operation, with the existing immutable scanner audit actor. Add deterministic integration tests for each race.

## Historical-read scope finding

The member-history implementation has since added explicit archived-period routes. `appointment_history_reads.go` and `membership_change_history_reads.go` support both the existing active-period convenience routes and period-addressed archived routes; the archived resolver binds the requested period to the exact member's persisted membership, and the readers include ended/inactive historical membership facts only for the archived path. `change_request_reads.go` also adds `/periods/{periodID}/member-change-requests/mine`, which is authenticated submitter-only; the review queue and ordinary `/mine` route remain active-period operations. PostgreSQL HTTP coverage in `member/http_integration_test.go` verifies archived reads, ended membership/appointment facts, stable pagination, no-store headers, submitter isolation, malformed/active/draft period denial, cross-period permission denial, and mismatched member/period denial. These are narrow history readers, not a general archive directory. The current member directory/detail, organization-structure reads, and division-placement candidate/lookup routes remain operational/current-period views; Proker, finance, and evidence history retain their separately scoped contracts.

## Background processing boundary

Repository searches did not surface a dedicated cron/worker package for period-bound business mutations. The evidence scanner is an externally configured service adapter and its terminal DB persistence is invoked by the evidence finalization flow. This is a search result, not proof that no background writers exist. Before coding, enumerate process entrypoints and all database writers, including operational scripts, seed tools, and maintenance commands; exclude test-only seed code from production policy but record it clearly.


## Additional database-writer audit

### Membership and appointment mutations

The inspected member mutation handlers in `apps/api/internal/member/mutations.go` use transactions and often filter `organization.periods.status='active'`, but lock only membership/member/request rows (for example `FOR UPDATE OF ms,m` or `FOR UPDATE OF cr,ms,m`). They do not lock the parent period row first. The division-move path updates/inserts appointment rows after those locks. These are concrete period-close race candidates; the implementation must acquire the period row lock before any child lock, then re-check active status within that transaction.

### Role assignment creation and revocation

`apps/api/internal/authz/assignments.go` creates period-scoped assignments in a serializable transaction after authorization and target-membership checks. The insert is scoped to the requested period, but the inspected path does not explicitly lock the period row and confirm it remains active. A close can therefore race unless the period row is part of the common lock protocol.

Revocation currently locks only the assignment row, evaluates `authz.role_assignment.manage`, then updates `revoked_at`. Approved policy: an assignment scoped to a closed period cannot be revoked after closure through the normal mechanism; no emergency/security-containment exception is created by implication. The runtime design must lock the authoritative period first and reject revocation when that period is closed. A future exception requires a separate explicit governance decision, including scope, authorized actor, and audit model. This does not grant any new role or permission.

### Finance cashbook and fund-request lifecycle

Migration `00034_finance_cashbook.sql` makes cashbook transactions append-only and its insert trigger locks the source fund request (or reversal source) to validate source state and same-period linkage. The inspected trigger does not lock/check `organization.periods`; a cashbook insert can race with period closure unless the writer and trigger share the period-first lock protocol. Cashbook corrections remain append-only reversal/adjustment records; period closure must not make historical rows mutable.

Finance budget/fund-request triggers protect document workflow state and audit/event integrity, but the inspected trigger paths do not establish a universal parent-period lifecycle guard. These document-state guards are complementary, not substitutes for the period-close guard.

### Period lifecycle writes and seed paths

Repository search did not surface an application handler that directly updates `organization.periods.status` or a database trigger enforcing one-way archived status. This is not proof of absence; complete source-level search and migration review remain required before implementation. `apps/api/cmd/e2e-seed/main.go` can create an active period for E2E setup and is test tooling, not an operational period-management interface. Keep such seed behavior isolated from production lifecycle policy.

## Current audit coverage and unresolved policy

The audit has now identified concrete writer families in member appointments/membership changes, role assignments, Proker/operations, finance evidence, and cashbook. It has not yet established a complete table-by-table writer map for every operations and secretariat table, nor confirmed whether external scheduled jobs or operator scripts write period-bound rows. No runtime change should begin until that inventory is closed.

Post-close role-assignment revocation is no longer unresolved: it is prohibited through the normal mechanism, with no implied emergency exception. All other previously approved closure rules remain unchanged: only Ketua OSIS or Pembina can close independently; closure is final and not blocked by pending work; ordinary business writes stop; existing evidence scanning can finish security processing; audit/history is preserved; no extra organizational permissions are introduced.


## Operations and secretariat writer-family coverage

A repository-wide source search for direct SQL write statements found these additional production writer files. Each is period-bound through its Proker, template, correspondence, or explicit period identifier and must be included in the implementation's period-first lock inventory:

| Writer file | Write family / lifecycle | Closure requirement |
|---|---|---|
| `operations/create.go`, `update.go` | Proker create and draft edits | Implemented period-first lock before insert/update; create accepts writable non-archived periods, while draft edits retain their existing active-period predicate. |
| `operations/workflow.go`, `amendments.go` | Submit/review/approve/reject/cancel and amendment decisions | Workflow transitions now lock period before Proker; amendment paths remain outstanding. Preserve pending workflow history after close. |
| `operations/tasks.go`, `checklist.go`, `checklist_templates_admin.go` | Tasks, administrative checklist, template/item maintenance | Tasks and checklist/template writes now use period-first locking; deny ordinary post-close edits. Other Operations writer families remain outstanding. |
| `operations/activities.go`, `milestones.go`, `issues.go` | Activities/rundown/needs, milestones/dependencies, issues | Resolve authoritative Proker period, lock it first, revalidate active, then lock parent/child rows. |
| `operations/committee.go`, `project_roles.go` | Committee and Proker role assignment/history | Same period-first protocol; preserve append-only history. |
| `operations/documents.go`, `correspondence.go` | Secretariat documents, versions, correspondence registry/events | Lock period before document/correspondence parent and child rows; preserve immutable versions/events. |
| `operations/finance_budget.go`, `finance_fund_request.go` | Budget plans/revisions/lines and fund-request workflows | Period-first lock must complement existing finance document-state and event guards. |
| `evidenceupload/handler.go`, `evidencescan/record.go` | Evidence/session/version lifecycle and scanner terminal verdict | Apply the distinct user-write vs security-scanner completion boundary documented above. |

This table is a file-family inventory from SQL-write searches, not a line-by-line proof that every handler in each file is covered. The runtime implementation must still enumerate every handler and any shared helper it calls, including multiple mutation routes in a single file. Existing authorization middleware resolves scope and permissions but is not a transactional period lock.

## Background and operational entrypoints

Searches for `time.NewTicker` and `cron.New` returned no repository matches. A search for `go func()` found concurrent routines in API/authentication, evidence upload, and test code, but did not identify a scheduled period-bound business writer. This supports (but does not prove) that there is no in-repository cron scheduler. The scanner is invoked as part of evidence finalization; it is not a generic period-mutating background worker. Continue to inspect command entrypoints and deployment/runtime scripts before claiming the production writer inventory is exhaustive.

## CI trigger clarification

The current `.github/workflows/ci.yml` declares a `pull_request` trigger targeting `main` (as well as selected feature branches). PR #110 targets `main`, so the absent workflow-run/status records cannot be explained by the target branch filter. No CI run or commit status was returned for the latest PR head during this audit. Do not treat missing checks as success; investigate GitHub Actions availability/permissions or wait for a reported run before merge.


## Period lifecycle API and database enforcement audit

A focused inspection of `apps/api/internal/operations/http.go` and repository-wide searches for period status writes found:

- `operations.Handler.Register` registers period-scoped Proker, finance, checklist-template, correspondence, and document routes, but no dedicated period create/activate/close route is registered in this handler.
- Search for direct `UPDATE organization.periods` found no production application handler that updates period status. The matching application snippets were unrelated updates guarded by `EXISTS (... periods.status='active')`; E2E seed code can create an active period for test setup.
- Search for `INSERT INTO organization.periods` found E2E seed setup and integration-test fixtures, but no operational period-management endpoint in the inspected results. This is a search finding, not proof that no alternate admin package or external operator path exists.
- Migration `00002_create_identity_organization_tables.sql` defines the status CHECK constraint (`draft`, `active`, `archived`) and a partial unique index for one active period. It does not define `closed_at` or `closed_by`, and the inspected migration contains no trigger preventing `archived -> active`.
- Repository code search for `closed_at closed_by periods` returned no matches on the default branch. The lifecycle metadata remains a proposed schema change, not implemented schema.
- Consequently, the approved final/no-reopen behavior is currently a design contract only. Implementation needs both an authenticated close command with the approved independent Ketua OSIS/Pembina authority and a database-enforced one-way state transition. The database guard must allow legitimate `draft -> active` activation while rejecting any transition out of `archived`; it must not rely solely on API validation.
- The close command must write server-generated `closed_at` and session-derived `closed_by` atomically with `active -> archived` and the immutable audit event. Duplicate close must be a stable conflict, not a second close event. Do not infer legacy close timestamps from `ends_on`, `updated_at`, or migration time.

### Role assignment details

The registered role-assignment routes are in `apps/api/internal/authz/assignment_http.go` (`GET/POST /api/v1/admin/role-assignments` and `POST /api/v1/admin/role-assignments/{assignmentID}/revoke`). The inspected `AssignmentService.RevokeRoleAssignment` starts a serializable transaction, locks the assignment row, resolves its persisted period scope, evaluates the existing `access.role_assignment.manage` permission in that transaction, then updates `revoked_at` and writes an audit event. It does not lock the authoritative period row before the assignment row. Creation likewise checks active authority-period state in its validation query but needs the same explicit period-first lock before insert.

Post-close revocation policy remains intentionally unresolved. The audit confirms the existing revocation path is permission-gated and audited; it does not establish that post-close revocation should be allowed or denied. Any security exception must be narrowly scoped, preserve the current permission catalog/grants, and be explicitly approved before implementation.

### Audit confidence

These findings come from route registration, schema migration, and source searches described above. Search indexes and selected file inspections are not a substitute for a complete handler-by-handler review. Before the implementation PR, finish enumerating all routes and SQL writers, inspect the period lifecycle across every API package and command entrypoint, and test the DB guard directly (including attempts to reopen through raw SQL under the runtime database role).


## Per-handler transaction and lock-order audit (first source pass)

The following source files were inspected for transaction starts, parent-row locks, child-row locks, writes, and audit/event inserts. This is a first concrete handler pass; shared helpers and every branch still need review before implementation.

| Handler file / route family | Transaction and lock observed | Period-lock result |
|---|---|---|
| operations/create.go — create Proker | Serializable transaction; locks the target period before inserting Proker and audit/event data. | Period-first locking implemented; archived periods are rejected, while existing non-archived preparation semantics are preserved. |
| operations/update.go — update Proker | Serializable transaction; resolves and locks the parent period before the conditional draft update and audit. | Period-first locking implemented; existing active-period and optimistic-concurrency predicates remain. |
| operations/workflow.go — Proker workflow | Serializable transaction; locks the parent period first, then Proker, then writes version/workflow/audit events. | Period-first locking implemented; archived periods are rejected and workflow-state rules remain unchanged. |
| operations/tasks.go — task create/update | Serializable transaction; resolves and locks the parent period first, then Proker and task rows; writes task events and audit atomically. | Period-first locking implemented; approved-workflow and assignee checks remain unchanged. |
| operations/activities.go — activities, needs, rundown | Serializable transactions; resolves and locks the authoritative period first, then Proker, activity, and child rows; event history and audit remain in the same transaction. | Period-first locking implemented for activity create/update and need/rundown create/update; list/history reads remain available after closure. |
| operations/milestones.go — milestones/dependencies | Resolves and locks parent period first, then Proker and milestone/dependency rows; writes event history. | Period-first locking implemented for create/update/reorder and dependency add/remove; approved-workflow checks remain. |
| operations/issues.go — issue create/update | Resolves and locks parent period first, then Proker and issue row; issue history and audit remain atomic. | Period-first locking implemented; approved-workflow, membership eligibility, status-transition, and optimistic-concurrency checks remain. |
| operations/committee.go — committee sections/members | Resolves and locks parent period first, then Proker and committee child rows; writes committee events and audit atomically. | Period-first locking implemented for section create and member assign/end; membership eligibility and approved-workflow checks remain. |
| operations/project_roles.go — Proker roles | Resolves and locks parent period first, then Proker and role rows; writes role events and audit atomically. | Period-first locking implemented for assign/end; role codes, membership eligibility, and approved-workflow checks remain unchanged. |
| operations/finance_budget.go — plans/revisions/lines | Serializable transactions; locks revisions and lines; writes budget rows/events. Plan creation inserts plan and initial revision directly in transaction. | No period row lock observed in inspected write paths. Route scope alone is not enough. |
| operations/finance_fund_request.go — fund requests | Serializable transactions; locks fund-request rows for edits/transitions and writes fund-request events. | Locks request rows but no parent period row first in inspected handlers. |
| operations/correspondence.go — correspondence | Serializable transaction; locks the route-scoped period before inserting correspondence record/event and audit. | Create is serialized against archival; list and immutable history reads remain available under existing period scope. |
| operations/documents.go — document/version | Serializable transactions; both document creation and version creation lock the route-scoped period before document/version rows and audit. | Create/version writes are serialized against archival; list/version reads remain available under existing period scope. |
| authz/assignments.go — role assignments | Serializable transactions; creation checks active authority period in validation; revocation locks assignment row and audits update. | Neither inspected path explicitly locks period before assignment row/write. Revocation's post-close policy remains unresolved. |

### Implications for the shared implementation

- The common pattern across most Operations handlers is a serializable transaction that locks a Proker/document/request/child row, mutates it, then appends event/audit data. Serializable isolation and parent-document locks do not replace an explicit shared period-row lock; the closure command must contend on the same authoritative row.
- Inserting the period lock after an existing Proker/request/document lock would create inconsistent lock order. Refactor each transaction to resolve parent IDs first, lock the period row, verify active status, then lock the existing parent and child rows.
- For a route with an explicit periodID, verify that the resource's persisted period equals the route period while resolving the authoritative parent. Never trust the path parameter alone.
- For Proker-scoped routes, first resolve proker.period_id without locking, then begin/continue the transaction, lock that period, re-read/lock the Proker, and confirm its period did not change.
- Preserve all current workflow/document guards and append-only event behavior. This audit does not authorize weakening triggers, granting permissions, or bypassing finance state machines.
- Before coding, inspect omitted write paths in checklist.go, checklist_templates_admin.go, amendments.go, and all helpers called by the files above, then add table/handler-level integration coverage for each route family.


## Checklist, amendment, issue, and evidence-upload handler audit

### Checklist items
- `createProkerChecklistItem` opens a serializable transaction and locks the Proker row before inserting the period-scoped checklist item and its checklist event/audit row. It does not lock the parent period first.
- `updateProkerChecklistItem` opens a serializable transaction and locks the checklist item, then updates it and appends checklist/audit events. It does not lock the parent period first.
- Existing accepted/terminal-state and transition guards must remain intact when adding period lifecycle checks.

### Checklist templates
- Template creation inserts directly using the route-scoped period ID; its audit writer is called separately using the DB handle rather than the same transaction. No period lock is present.
- Template item create/update use period-scoped SQL predicates and template draft-state checks, but no transaction or period-row lock is visible in the inspected handlers; audit is written separately.
- Publishing and version creation use serializable transactions and lock the template row, but do not lock the period row first.
- Template item updates and publication state transitions must remain consistent with their existing draft/published/retired/version rules. Period lifecycle protection must not replace these document lifecycle rules.
- The non-transactional separation between some template writes and their audit writes is an existing atomicity concern discovered during this review. Track it for a narrowly scoped remediation; do not silently broaden this period-closure PR into unrelated refactoring without tests.

### Amendments and issues
- Amendment creation and review/approval paths use serializable transactions and lock the Proker and/or amendment rows before updating the Proker, creating versions, and appending workflow events. They do not lock the period row first.
- Issue creation writes a period-scoped issue row and event/audit information; issue update locks the issue row and updates event history. The compact source file uses transaction logic, but no period-first lock was found.
- Keep amendment workflow decisions, version snapshots, issue history, and all current authorization checks unchanged when adding a shared period guard.

### Evidence upload lifecycle
- Evidence metadata creation and upload-session creation each start transactions and insert records scoped to a fund request and period. The inspected insert paths do not first lock and verify the authoritative period row as active.
- Content upload and confirmation mutate upload-session state and external private object storage. These are period-bound user operations and need explicit coordination with closure. If closure wins after bytes reach object storage but before the DB transition, preserve traceability and reconcile the untrusted/orphaned object safely; never mark it clean or trusted.
- Finalization locks the upload session, fund request, and evidence record before inserting the evidence version. The inspected path does not first lock the parent period row. This is a closure race.
- Expiration/lease cleanup and terminal scanner verdict processing are system lifecycle/security operations, not equivalent to a user starting a new evidence upload. They need an explicit, narrow post-close policy so closure does not strand pending security processing. Preserve the immutable scanner actor and terminal audit event; do not give the scanner authority to create new evidence, upload sessions, or user-authored changes.
- Private download remains a read operation governed by existing `finance.fund_request.read` scope and clean-only rules. Do not block authorized historical reads merely because the period is archived.

### Period lifecycle protection coverage status
- No production period close route or period status writer was found in the inspected Operations route registration/source search.
- The Operations route table includes explicit period-scoped checklist-template, correspondence, document, budget, and fund-request endpoints plus Proker-scoped write families. The route inventory must be treated as a route-to-handler map, not just a package list.
- All findings above are source-inspection results on the current main branch. They do not establish production database grants, external workers, or deployed runtime behavior.


## Membership, authorization, and migration-trigger audit

### Membership mutation routes
The registered member route family is in `apps/api/internal/member/http.go`; it includes division-placement execution and member change-request submission, direct profile/number changes, approval/rejection/revision, cancellation, and resubmission (registered through `registerMutationRoutes`).

Source inspection of `apps/api/internal/member/mutations.go` confirms:
- Division placement starts a transaction and selects the membership joined to its period with `p.status='active'`, but locks only `FOR UPDATE OF ms,m`. It then locks appointments and writes appointment history, change-request records/events, and audit. The period row is not locked first.
- Membership status-change submission and direct profile/number changes similarly validate `p.status='active'` in the transaction but lock only membership/member rows, not the period.
- Approval/rejection/revision/cancel/resubmit paths lock the change request, membership, and/or member rows. They resolve the period through the request/membership relationship and check active status in their SQL predicates, but no period-first row lock was found in the inspected paths.
- Division-placement authority remains the already approved Ketua OSIS / Sekretaris BPH scope. This audit does not alter who may execute it.
- The authorization middleware resolves scope before handler execution; it is not a substitute for locking and revalidating the period inside the mutation transaction.

### Role assignment routes
- `GET/POST /api/v1/admin/role-assignments` and `POST /api/v1/admin/role-assignments/{assignmentID}/revoke` are registered in `authz/assignment_http.go`.
- Creation uses a serializable transaction, evaluates the existing `access.role_assignment.manage` permission and target membership/appointment scope, then inserts the assignment and audit event. The authority-period check is part of the authorization query, but the period row is not explicitly locked before the insert.
- Revocation uses a serializable transaction and locks the assignment row `FOR UPDATE OF assignment`, then evaluates the existing scoped permission and writes revocation/audit. It does not lock the associated period row first.
- Post-close revocation is prohibited through the normal mechanism; no emergency exception is implied. Do not silently expand or remove the current role-assignment permission; no new permission grant is approved.

### Migration-level guard review
The inspected migrations confirm the following:
- `00002_create_identity_organization_tables.sql` defines only the allowed-status CHECK and a partial unique index allowing at most one active period. No period lifecycle trigger or close metadata exists in this migration.
- `00032_finance_budget_foundation.sql` triggers guard budget identity, revision state, line mutability, and immutable events; they do not guard the parent period's lifecycle.
- `00033_finance_fund_requests.sql` triggers guard revision insertion, fund-request workflow state, and immutable request events; they do not lock/check `organization.periods`.
- `00034_finance_cashbook.sql` guards cashbook transaction source consistency and append-only behavior; its inspected source locks the source request/reversal source, not the owning period.
- `00035_finance_cashbook_events.sql` records immutable cashbook events and rejects event mutation; it does not guard period status.
- This is a targeted review of the period and finance migrations, not yet an exhaustive scan of every migration function/trigger across the repository. No database-level period close/no-reopen guard was found in the inspected definitions or repository searches.

### Historical read boundary
Member list and current-organization structure routes resolve the active period. Several history endpoints also currently join/filter `periods.status='active'`, so authorized historical reads are not yet consistently available for archived periods. The closure implementation must explicitly identify which existing reads should remain available and add narrowly scoped period-specific historical reads where needed; it must not bypass `member.read` or grant new access.

### Consolidated blocker
A period-close runtime implementation cannot safely be a single endpoint-only change. It needs a common transaction helper/protocol used by every period-bound writer, a DB-level one-way lifecycle guard, and explicit treatment of read paths and system security processing. All writes must acquire the authoritative period row first, verify active status, then lock parent/child rows and append audit/events in the same transaction. The close command must acquire the same row lock before archiving. This serializes close-vs-write and prevents a mutation from committing after closure wins.


## Evidence lifecycle triggers and historical-read detail (follow-up)

### Evidence trigger distinction
A closer read of migrations 00036–00040 refines the earlier trigger assessment:
- Migration 00038 locks the owning `finance.fund_requests` row before inserting evidence metadata or an evidence version, and permits insertion only while the request is editable and waiting for evidence. This serializes against fund-request state changes, but it does **not** lock/check the owning `organization.periods` row.
- Migration 00040 similarly locks the owning fund request before creating an upload session and enforces immutable session identity, valid state transitions, and terminal-session immutability. It does **not** lock/check the owning period. Its update guard does not itself prohibit every in-flight session transition merely because the period closes.
- Migration 00036 enforces append-only evidence metadata and versions, allows only the one-way pending-to-terminal scan result, and prevents a request from being marked evidence-provided unless its latest versions are clean. These are evidence integrity guards, not period lifecycle guards.
- Migration 00037 constrains scan-result provenance and one-way terminal processing; migration 00039 records the scanner terminal result as an immutable audit event in the same transaction. Preserve these controls. They are the basis for allowing already-existing pending scans to finish after closure as a narrow security-processing operation.
- Consequently, period closure needs its own parent-period synchronization rule for new evidence/session creation and user-driven finalization, while preserving the narrowly scoped terminal scanner path. Do not add a blanket period-active condition to the scanner terminal trigger, or already-uploaded pending evidence could be stranded.

### Historical read endpoints inspected
The following member reads currently depend on an active period:
- `appointment_history_reads.go`: appointment history joins the membership period with `p.status='active'`.
- `division_placement_reads.go`: member/placement candidate and current-placement reads use active-period joins/filters. These are operational selection/read paths, not an archive browser.
- `change_request_reads.go`: the personal change-request list resolves the current active period; shared list query filters `p.status='active'`.
- `membership_change_history_reads.go`: the timeline requires both active membership and `p.status='active'`.
- `organization_structure_reads.go` (identified in the prior route search): organization structure read is explicitly active-period scoped.
These findings mean existing route names containing “history” do not guarantee archived-period visibility. A future archive read must take an explicit period identifier, authorize the existing member-read scope against that period, and preserve the existing field allowlist/pagination. It must not resolve the active period implicitly or grant access to a caller merely because they can see another period.

### Additional implementation acceptance tests
At minimum, the runtime change should include:
1. **Close-vs-write serialization:** race period close against every writer family; exactly one ordering wins, and no ordinary write commits after close.
2. **One-way status enforcement:** direct SQL `archived -> active`, `archived -> draft`, and changes to `closed_at/closed_by` are rejected; duplicate close returns the documented stable conflict.
3. **Close atomicity:** period status, close timestamp, actor, and audit event commit or roll back together.
4. **No pending-work blocker:** close succeeds with pending Prokers/tasks/proposals/finance requests; those rows remain visible and traceable.
5. **Post-close denial:** ordinary create/edit/submit/approve/reject/cancel/reassign actions fail closed across member, operations, finance, correspondence, document, and upload-session families.
6. **Scanner continuity:** an already-pending evidence version can still receive exactly one terminal clean/rejected result and immutable scanner audit after closure; scanner cannot create evidence, versions, or sessions.
7. **External object reconciliation:** if storage upload succeeds but the DB finalization loses to closure, the object remains untrusted and is safely reconciled without losing audit trace.
8. **Historical reads:** authorized explicit-period reads remain possible for archived periods; unauthorized callers remain denied; active-period operational pickers do not silently become archive access.
9. **Role revocation policy:** test only after an explicit decision on whether a narrowly scoped security-administration revocation is permitted after closure.
10. **Deadlock/lock-order tests:** all period-bound writers acquire the period row before resource/child locks, and concurrent operations follow one documented order.


## Broader migration-trigger pass: organization, operations, and authorization

A further source pass inspected the trigger/function migrations returned by repository search, including migrations 00003, 00004, 00012, and 00020–00031. This is a repository-search-driven review of the returned migration files, not a claim that every SQL object in every migration has been formally enumerated.

### Findings
- `00003_create_authorization_tables.sql`: the database trigger ensures delegation permissions are explicitly marked delegable. It does not check whether a delegation's period is active or closed. Period-scoped delegation lifecycle must be considered alongside role assignments when the full delegation service/routes are inventoried.
- `00004_create_audit_log_table.sql`: audit events are append-only and PUBLIC cannot update/delete/truncate them. This does not establish the effective privileges or ownership of the actual production runtime role; production read-only verification remains a deployment gate.
- `00012_create_member_change_requests.sql`: member change-request events are append-only. The trigger protects event history, not the request's parent-period lifecycle.
- `00020–00029`: operational triggers primarily protect immutable workflow/version/event history, approved amendment content, committee/member history, milestone dependency history, Proker role history, task/activity/issue/checklist events. The inspected trigger functions do not enforce the owning period's active/closed state.
- `00030_proker_checklist_templates.sql` originally locked the Proker row first. Migration `00048_checklist_period_first_lock.sql` replaces the function with period-first locking, with the integration test in `authz/checklist_period_lock_integration_test.go`; direct SQL invocation is therefore covered by the database function, not only HTTP handlers.
- `00031_secretariat_correspondence_registry.sql`: correspondence events and document versions are immutable, but these triggers do not guard the parent period. Period-first checks must cover correspondence and document record/version writes.
- The finance and evidence trigger findings from migrations 00032–00040 remain as documented above.

### Additional lifecycle inventory items
1. Inventory delegation create/revoke/update routes and period-bound scope checks. Do not assume that role-assignment audit covers delegations.
2. Include database functions (not only Go HTTP handlers) in the period-first locking migration, especially `operations.instantiate_proker_checklist_template`.
3. Preserve append-only history triggers. Period lifecycle enforcement must be additive and must not weaken immutability or scanner terminal-audit controls.
4. Keep production audit-table ownership/privilege verification separate from source-code review.

### Revised implementation coverage requirement
The shared period lifecycle protocol must be enforced at all mutation entry points: HTTP handlers, database functions, background/system workers where applicable, and external-object finalization paths. A middleware-only check or a Go helper that callers can bypass is insufficient. For each path, tests must demonstrate that the period row is the first authoritative lock, and that the operation either commits before closure or fails after closure has won.


## Delegation lifecycle audit

### Source findings
- Repository search for `INSERT INTO access.delegations` found the creation statement only in `apps/api/internal/authz/delegation_integration_test.go`; no production delegation create/update/revoke handler or service was found in the searched source.
- `apps/api/internal/authz/assignment_http.go` registers only role-assignment list/create/revoke and catalog routes. These are not delegation-management routes.
- `apps/api/internal/authz/service.go` evaluates delegations at authorization time. It requires an unrevoked time-valid delegation, the exact permission to be marked delegable, authenticated delegate, creator equal to grantor, and currently active Ketua/Wakil appointments, memberships, members, positions, and an active authority period.
- Therefore, the authorization evaluator already denies delegated authority when its relevant authority period is archived. This is an authorization-time gate, not a transactional close/write synchronization mechanism.
- The schema has a database trigger to reject non-delegable permissions, but the inspected migration does not add period lifecycle constraints, immutability for delegation identity/scope/permission membership, or a close-time revocation event.
- The repository search did not find production SQL inserting or updating `access.delegations`; this is a search result, not proof that no external/manual database writer exists.

### Closure implications
1. The delegation-management product and authority contract has since been explicitly approved in the governance decisions below. That approval does not mean production CRUD exists or is safe to enable; implementation remains gated on the full contract, narrow permission grant, schema/audit design, and tests.
2. Any create/amend/revoke workflow must lock and recheck the authoritative grant period first, validate the authenticated Ketua OSIS as the original/current authorized grantor, enforce the grantor-ownership boundary, and append immutable audit/revision history atomically.
3. All delegations, including global-resource-scope grants, are bound to their original grant period and cease authorizing when that period closes. Reappointment does not revive them.
4. Preserve fail-closed behavior: expired, revoked, or period-closed delegations must not authorize. Preserve historical records; do not auto-rewrite or delete delegation records at closure.

### Remaining authorization decisions (not silently assumed)
- Whether global delegations are intended to survive across organizational periods when the same people are reappointed, or must be explicitly period-bound.
- Whether OWEB needs a production delegation create/revoke workflow at all; if yes, its authorized actors, scope, audit requirements, and period-close behavior must be approved first.


## Archived-period read-path inventory

This pass inspected the current member-history readers and representative Operations, Secretariat, and Finance readers on `main`. It is a source inventory, not a claim that every route in every package has been enumerated.

### Member and organization readers
| Reader | Current period behavior | Closure impact / required treatment |
|---|---|---|
| `member/appointment_history_reads.go` | Active convenience route resolves the current member period; explicit `/periods/{periodID}/members/{memberID}/appointment-history` route accepts only an archived period containing that member and includes ended/inactive historical membership facts | Archived appointment history is implemented under existing `member.read`; PostgreSQL HTTP integration covers exact member/period binding, pagination, no-store, and cross-period denial. |
| `member/membership_change_history_reads.go` | Active convenience route uses current membership; explicit `/periods/{periodID}/members/{memberID}/membership-change-history` route accepts archived membership and preserves ended/inactive history | Archived membership-change history is implemented under existing `member.read`; PostgreSQL HTTP integration covers exact binding, event history, pagination, no-store, and denial boundaries. |
| `member/change_request_reads.go` | Review queue and ordinary `/member-change-requests/mine` are active-period only; `/periods/{periodID}/member-change-requests/mine` is an explicit archived-period route filtered to the authenticated submitter | Archived personal history is implemented without exposing another submitter's requests or creating an archived review/decision queue. PostgreSQL HTTP integration covers submitter isolation, active/draft/malformed-period denial, and private no-store headers. |
| `member/division_placement_reads.go` | Candidate/current placement reads join active period; active placement filters remain | These are operational placement views, not complete historical placement records. Use the dedicated history reader for archive visibility and preserve appointment/placement events. |
| `member/organization_structure_reads.go` | Explicit period ID is accepted by scope, but parent period lookup requires active status | Archived divisions/positions cannot be inspected through this route. A period-addressed read may allow authorized history without making archived entities eligible for new assignments. |
| `member/http.go` | Member directory/detail/count queries require active period and active membership/member | Treat as operational member directory. Do not silently turn it into a historical archive reader. |

### Operations, Secretariat, and Finance readers
- `operations/http.go`: active-period resolver and division picker are explicitly operational. Proker list/detail queries are period-scoped and do not consistently filter the parent period's status. Therefore, an archived Proker may remain readable through a route that was not designed as an archive reader.
- `operations/activities.go`: list activities, needs, and rundown queries resolve from a scoped Proker and do not themselves check parent period status. These may expose archived-period records if the caller's existing scope authorization allows them.
- `operations/documents.go`: document and version readers use explicit period/document scope and do not check parent period status. This is useful for preservation, but currently is not distinguished as a formal archive-read contract.
- `operations/correspondence.go`: correspondence and event-history readers use period scope and do not check parent period status. Keep these records readable under existing scope where permitted; do not infer new roles.
- `operations/finance_budget.go`: budget plan, revision, line, and event readers use period-scoped IDs and do not check parent period status. Preserve authorized financial history; all write handlers still need independent period-first close synchronization.
- `operations/finance_fund_request.go`: fund request and event readers use period-scoped IDs and do not check parent period status. Private evidence download remains separately governed by existing finance permission and clean-only constraints.

### Authorization behavior that affects archived reads
- `authz.Service.evaluate` checks assignment validity, exact permission, and resource scope. For ordinary roles it does not globally reject a scope merely because its parent period is archived.
- The active-period requirement in direct authorization is specifically applied to configured executive role codes (Ketua/Wakil) and delegated authority checks. Other period-scoped role assignments may still authorize a permission in an archived period while their assignment time window remains valid.
- Consequently, the current repository has a mixed and implicit archive-read behavior: some member routes hard-filter active periods, while many Operations/Secretariat/Finance reads do not. This must be made explicit before adding archive routes or changing authorization semantics.

### Safe target contract (no permission expansion)
1. Keep active-period pickers, current member directory, current placement candidates, and current operational inboxes active-only.
2. Preserve existing authorized read access to historical Proker, correspondence, document versions, budgets, fund requests, immutable events, and clean evidence; do not broaden permission codes or role grants.
3. Preserve the implemented period-addressed archived appointment, membership-change, and submitter-only change-request history routes under existing permissions and exact period/member/actor binding. Do not turn the current member directory, organization structure, division-placement candidates, or review queue into an archive browser. Any separate historical organization-structure or division-placement view requires its own explicit requirement and scoped tests.
4. Separate read from mutation: the existing narrow archive-history routes are read-only and submitter-scoped where applicable; they must never imply permission to edit, submit, approve, cancel, assign, or create records in that period.
5. Do not change the authorization service to globally deny archived scopes until the read/mutation route matrix and any necessary archive-read behavior are implemented and tested. Conversely, do not assume all currently readable archived data is intentionally an archive feature; add explicit tests and documentation.
6. Private finance evidence remains available only through the existing `finance.fund_request.read` scope and clean-only download path. Period closure must not make pending scan records downloadable or weaken storage privacy.

### Required archive-read acceptance tests
- Existing permission holder can read explicitly addressed archived-period historical records within their assigned scope.
- Same actor cannot read another period/division by changing a path or query identifier.
- Current-period pickers and operational inboxes do not return archived periods.
- Historical member/appointment/change-request reads preserve ended/inactive historical facts without presenting them as currently eligible.
- Authorized Finance history remains readable after close; unclean evidence remains unavailable.
- Read access never enables a mutation; all archived-period writes fail at the transaction/database lifecycle boundary.
- No new role, permission code, or scope grant is introduced by archive-read implementation.


## Registered HTTP route matrix (source-verified)

The following route families were extracted from the actual Go `ServeMux` registrations in `operations/http.go`, `member/http.go`, `evidenceupload/handler.go`, and `authz/assignment_http.go`. This list is a route-family matrix; handlers still require line-by-line transaction review before implementation.

### Member and organization
| Route | Method | Permission / scope | Classification |
|---|---|---|---|
| `/api/v1/organization/structure` | GET | `member.read`, active period | Operational structure read; currently rejects archived period. |
| `/api/v1/organization/members` | GET | `member.read`, active period | Current member directory. |
| `/api/v1/organization/members/{memberID}` | GET | `member.read`, member period scope | Detail read; resolver and archived behavior must be verified. |
| `/api/v1/organization/members/{memberID}/appointment-history` | GET | `member.read`, member period scope | Historical read, currently active-period filtered in SQL. |
| `/api/v1/organization/members/{memberID}/membership-change-history` | GET | `member.read`, member period scope | Historical read, currently active-period filtered in SQL. |
| `/api/v1/organization/members/{memberID}/division-placement` | GET | `member.division_placement.execute`, member period scope | Operational placement options; not archive history. |
| `/api/v1/organization/division-placement/*` | GET | `member.division_placement.execute`, active period | Operational capability/search; active-only. |

### Operations and Proker
- Active-period operational selectors: `GET /api/v1/operations/divisions`, `GET /api/v1/operations/prokers`, `GET /api/v1/operations/secretariat/overview`.
- Proker reads: `GET /api/v1/operations/prokers/{prokerID}`, `/history`, `/checklist`, `/checklist/{itemID}/history`, `/amendments`, `/amendments/{amendmentID}`, `/activities`, activity `/rundown`, activity `/needs`, `/milestones`, `/issues`, issue `/history`, `/roles`, `/committee`, `/tasks`, task `/history`. All use existing resource permission and `projectScope`; archive read semantics should be explicit and tested.
- Proker/operational writes: create/update, submit, administrative review, decision, request changes, reject, cancel, checklist/template create/update/publish/version/apply, amendment create/review/approve/reject, activities/rundown/needs, milestones/dependencies, issues, roles, committee, and tasks. Every one must synchronize against the authoritative period row in its write transaction; middleware-only checks are insufficient.

### Finance
| Route family | Read permission | Write permissions / methods |
|---|---|---|
| `/periods/{periodID}/budgets`, revisions, lines, revision history | `finance.budget.read` | create/manage via `finance.budget.manage`; submit/review/decision via their respective permissions |
| `/periods/{periodID}/fund-requests`, request history | `finance.fund_request.read` | create/edit/submit/cancel, review, decision, verify, disburse via existing distinct permissions |
| `/periods/{periodID}/cashbook`, transaction history | `finance.cashbook.read` | ledger writes are separate source-driven workflows; keep append-only controls |
| Evidence metadata/session/content/finalize | existing `finance.fund_request.create` | user-driven evidence/session creation and finalization must be period-synchronized |
| Private evidence version download | `finance.fund_request.read` | read-only; preserve clean-only and exact request/period/version binding |

### Secretariat
- Reads: `GET /periods/{periodID}/correspondence`, correspondence `/history`, `/documents`, document `/versions` with existing `secretariat.correspondence.read` or `secretariat.documents.read`.
- Writes: correspondence create, document create, document-version create with existing manage permissions. These require period-first transaction locking and atomic audit where the operation writes audit events.

### Authorization administration
- `GET /api/v1/admin/role-assignments`, `POST /api/v1/admin/role-assignments`, and `POST /api/v1/admin/role-assignments/{assignmentID}/revoke` are registered separately. Creation already validates active authority period but needs transactionally synchronized period locking. Post-close revocation is prohibited through the normal mechanism; no emergency exception is implied.

### Important route-level gaps
1. Member history routes currently use `memberPeriodScope`, while the corresponding SQL requires active parent period. A future archive reader must accept an explicit period/member identity and validate the existing permission scope against that exact period without requiring current membership status.
2. Proker detail/history and several nested read routes use project scope and currently do not uniformly require parent period active. Treat this as existing authorized resource reads to preserve; make archive semantics explicit rather than accidentally changing them.
3. Finance and Secretariat use explicit period scope and many GETs intentionally remain queryable after closure. Keep those reads; period lifecycle checks belong on writes, not indiscriminately in shared scope middleware.
4. Do not apply one global archived-period denial to all routes. It would break required historical reads. Conversely, do not rely on current accidental read availability as a substitute for a documented archive contract.
5. All registered write route families must be included in the final test matrix, including less obvious nested writes (rundown, needs, dependencies, committee end, role end, template versions, upload-session transitions).


## Database-level lifecycle and direct-writer audit

This pass inspected migrations `00019`, `00020–00035`, and evidence lifecycle migrations `00036–00040`, plus representative application write paths. It is a targeted audit of known period-bound families, not a claim that every database object in the repository has been exhaustively reviewed.

### Database constraints and trigger findings
| Database object | Existing protection | Period-close gap |
|---|---|---|
| `organization.periods` (migration `00002`) | Status CHECK and partial unique index allowing at most one active period | No dedicated `closed_at`/`closed_by`, one-way transition trigger, or universal guard against archiving/reopening. |
| Proker operational history (migrations `00019–00029`) | Workflow state, version/event immutability, child-period consistency, role/committee/task/checklist history protections | Inspected triggers primarily protect document workflow/history. They do not consistently lock and validate the owning `organization.periods` row before child writes. |
| Checklist template instantiation (migration `00030`) | SQL function locks template and Proker, inserts checklist items/events atomically | It does not lock/check the parent period first. Direct SQL invocation can bypass any handler-only period guard. |
| Secretariat registry (migration `00031`) | Immutable correspondence events and document versions | No parent-period lifecycle guard was found in the inspected triggers. |
| Finance budget (migration `00032`) | Budget identity, revision-state and line-editability guards; immutable event history | Guards document state, not parent period status or a common period lock. |
| Fund requests (migration `00033`) | Request workflow, revision, actor-separation, immutable events | Guards fund-request state and related rows, not parent period lifecycle. |
| Cashbook (migration `00034`) | Append-only ledger insert; validates/locks source fund request and reversal source | Does not lock/check parent period. A direct insert may satisfy source consistency while period is archived. |
| Cashbook events (migration `00035`) | Automatic immutable event capture | Event immutability is not a period lifecycle guard. |
| Evidence metadata (migration `00038`) | Locks owning fund request and checks request editability before evidence/version insert | Does not lock/check `organization.periods`; period closure can race with insert unless both paths share the period-row lock. |
| Evidence upload sessions (migration `00040`) | Locks owning fund request for session creation; constrains identity/state and prohibits delete/truncate | Does not lock/check parent period. Some in-flight session transitions must be reconciled against closure. |

### Application write-path examples
- `operations/committee.go` and `milestones.go` now use the shared period -> Proker -> child lock order. `operations/activities.go` still has nested activity/rundown/need write paths to migrate; this is not complete Operations coverage.
- `operations/checklist_templates_admin.go` has a particularly important exception: template creation and some item create/update paths execute writes using the pool/database handle, while audit is written separately. These paths are not one atomic period-lock + data + audit transaction. They must be refactored to a single transaction and period-first lock before closure can be considered race-safe.
- `operations/create.go` creates a Proker within the request transaction, but its lifecycle synchronization must lock the selected parent period before inserting.
- `operations/project_roles.go` now locks the authoritative period before Proker and role rows for assign/end transitions. Organization-wide role-assignment revocation is a separate `authz` writer and remains outstanding.
- `operations/finance_budget.go` and `finance_fund_request.go` rely on document-state guards and period-scoped authorization; transaction-level parent period locking is still required.
- `authz/assignments.go` role assignment creation validates an active authority period but must lock it in the write transaction. Post-close revocation is prohibited through the normal mechanism; no emergency exception is implied.

### Important exclusions and system operations
- `apps/api/cmd/e2e-seed/main.go` inserts synthetic periods and operational fixtures for E2E test setup. It is test infrastructure, not a production business writer; it must remain isolated from production credentials and deployment.
- Evidence scanner terminal processing (`pending -> clean/rejected`) is an approved narrow system-security completion after closure. Do not add a blanket active-period constraint that strands pending scans. Keep the dedicated scanner actor and immutable audit event.
- Evidence object upload, uploaded confirmation, finalization, and session expiration/reconciliation are distinct transitions. User-initiated creation/finalization must be period synchronized; a storage object written before closure wins but whose DB transition loses must remain untrusted and be safely reconciled. Scanner terminal completion remains the explicit exception.
- Append-only audit/history tables must remain append-only. Do not weaken their triggers to implement retention or period closure.

### Required database enforcement architecture
1. Closure transaction locks the authoritative `organization.periods` row, verifies `active`, records server-generated `closed_at` and authenticated `closed_by`, changes status to `archived`, appends immutable audit, and commits atomically.
2. Every period-bound user mutation locks the same period row first and verifies `active` before locking its Proker/request/membership/child rows. The common lock order is period -> parent resource -> child rows -> event/audit append.
3. All direct database functions/triggers that can create or mutate period-bound business records must either participate in this protocol or be reachable only through a narrowly controlled transaction that has already acquired the period lock. Handler checks alone are not sufficient.
4. System-owned post-close exceptions must be explicit, narrowly scoped, and actor-attributed (for example scanner terminal verdict). They must not reopen the period or permit new user work.
5. Keep historical SELECT paths available under existing resource permissions. Do not add active-period predicates to read scopes globally.
6. Test close-vs-write races with two real PostgreSQL transactions, including direct invocation of SQL functions and direct DML for each guarded table family. Verify exactly one outcome wins, with no partial data/event/audit and no deadlock caused by inconsistent lock order.
7. Production DB role privileges and object ownership remain unverified from repository source. A source-level trigger audit cannot prove that the runtime role cannot disable triggers, alter tables, or bypass controls. Require read-only production inspection before release.

### Newly identified implementation blockers
- No period lifecycle trigger/guard currently provides a universal database-level backstop.
- The SQL checklist-template instantiation function lacks parent-period synchronization.
- Checklist template create/item mutations have non-atomic write/audit paths and must be repaired before period closure implementation.
- Several handlers lock Proker or request rows before parent period; they must be refactored together to a consistent period-first order to avoid close/write races and deadlocks.
- The exact list of all database routines, external writers, and production runtime privileges remains open; do not label this audit exhaustive.


## Runtime database privilege and bypass audit

### Source-level findings
- Migration `00004_create_audit_log_table.sql` creates row UPDATE/DELETE and statement TRUNCATE rejection triggers, then revokes UPDATE/DELETE/TRUNCATE from `PUBLIC`. Its own comment explicitly expects deployment configuration to grant runtime roles only INSERT/SELECT and never ownership.
- No reviewed migration provisions a dedicated least-privilege API runtime role, separate migration-owner role, or scanner-only database role. Repository search for role creation, grants, and default privileges did not locate a complete production role bootstrap. This is a bounded source search, not proof that external deployment automation does not exist.
- `apps/api/internal/database/postgres.go` opens the API pool from a single `DATABASE_URL`; `apps/api/cmd/migrate/main.go` also reads `DATABASE_URL`. Source code does not establish that deployed API and migration processes receive different credentials.
- `database/migrations/00039_finance_evidence_terminal_scan_audit.sql` documents the required trust boundary: runtime roles must not own protected tables, disable triggers, or alter the audit function. The trigger guarantees same-transaction audit for terminal scan updates only while its owner/trigger/function remain protected.
- Existing audit integration tests verify that UPDATE, DELETE, and TRUNCATE are rejected by the trigger in a dedicated test database. They do not prove the production login role's effective grants, role memberships, ownership, superuser/BYPASSRLS attributes, or ability to disable triggers.
- `apps/api/internal/evidencescan/record.go` persists a pending-to-terminal result through a transaction and relies on the DB trigger for the audit event. This supports the narrow scanner workflow but does not itself restrict the DB principal to only that operation.

### What cannot be verified yet
No production database target has been selected or connected for read-only inspection. Therefore the effective production `current_user`, `session_user`, memberships, attributes, object owners, grants, default privileges, sequence/function execute rights, SECURITY DEFINER ownership/search_path, and trigger state are **unknown**. Do not ask for or paste credentials into chat. This is a release gate, not a reason to guess a provider or create production roles against an unselected environment.

### Required sanitized read-only inspection (once a target is selected)
Capture results, with connection strings and personal data excluded, for:
- `current_user`, `session_user`, current database and server version.
- `pg_roles`: `rolsuper`, `rolcreaterole`, `rolcreatedb`, `rolreplication`, `rolbypassrls`, `rolinherit`, `rolcanlogin`.
- `pg_auth_members` role membership/inheritance paths for API, scanner, migration and owner roles.
- `pg_class.relowner`, `pg_namespace.nspowner`, `pg_proc.proowner`, `prosecdef`, `proconfig` for protected tables/functions/schemas.
- `information_schema.role_table_grants`, `role_routine_grants`, `role_usage_grants`, `has_table_privilege`, `has_function_privilege`, and sequence privileges for the actual API/scanner logins.
- Trigger enabled state from `pg_trigger.tgenabled`; confirm no application principal can alter/disable triggers or change protected functions.
- Explicitly prove API cannot UPDATE/DELETE/TRUNCATE `audit.events`, cannot own protected tables/schemas, and cannot mutate migration objects. Prove scanner cannot perform broad organization/finance writes beyond the approved terminal scan persistence path.
- Verify migration execution uses a separately controlled owner principal, never the ordinary API runtime login.

### Proposed PostgreSQL concurrency and bypass regression matrix
These are acceptance tests to implement with the period lifecycle guard; they are not yet run or claimed as passing.

| Test | Transaction A | Transaction B / direct path | Required result |
|---|---|---|---|
| Close wins vs Proker edit | Lock period and archive | Attempt Proker update through API | Update blocks, then fails; no event/audit for mutation. |
| Write wins vs close | Lock active period, write Proker + event + audit | Attempt close | Close waits; write commits fully, then close archives. |
| Close vs member change | Close period first | Submit/approve/revise/cancel member request | All ordinary mutations fail after close; existing request/history remains readable. |
| Close vs finance request | Close period first | Create/edit/submit/review/decision/verify/disburse request | User-initiated mutation fails; no partial event or ledger entry. |
| Close vs cashbook direct DML | Close period first | Attempt direct cashbook insert with otherwise valid source | Database rejects after close, even when source request is valid. |
| Close vs evidence metadata/session | Close period first | Direct INSERT into evidence metadata/version/session tables | Database rejects new evidence/session; no orphan metadata or audit. |
| Close vs object upload/finalize | Close wins DB lock | Object upload already succeeded; confirmation/finalization races | Never mark clean/trusted; record and reconcile orphaned object safely. |
| Scanner after close | Period archived, version pending | Scanner records terminal clean/rejected result | Narrow terminal transition succeeds with immutable `finance-evidence-scanner` audit; no other evidence mutation allowed. |
| SQL function bypass | Period archived | Directly invoke checklist-template instantiation function | Function rejects; no checklist item/event inserted. |
| Trigger/role bypass | API/scanner login | Attempt ALTER/DISABLE TRIGGER, table ownership, audit UPDATE/DELETE/TRUNCATE | Permission denied; protected trigger remains enabled. |
| Lock-order/deadlock | Concurrent close and writes across nested child paths | Multiple parent/child operations | All paths follow period -> parent -> child; bounded completion, no avoidable deadlock. |
| Historical read regression | Period archived | Authorized read of Proker, finance, correspondence and member history | Existing authorized history remains readable; no mutation rights implied. |

Tests must use a dedicated PostgreSQL database and distinct least-privilege principals where practical. Do not run destructive privilege tests against a production database; production verification is read-only and evidence-based.


## Expanded SQL routine and trigger inventory (repository search)

A second targeted search enumerated SQL function/trigger declarations in migrations. The following groups were identified; names below describe their principal purpose, not proof that every branch of each function has been formally verified.

| Migration | SQL routine / trigger family | Principal behavior | Period lifecycle status |
|---|---|---|---|
| `00003` | `access.enforce_delegable_permission` / `delegation_permissions_delegable_guard` | Rejects delegations containing non-delegable permissions | No period-close synchronization; authorization evaluator separately checks authority-period activity. |
| `00004` | `audit.reject_event_mutation` / audit UPDATE-DELETE-TRUNCATE guards | Append-only audit protection | Not a period guard; production bypass resistance depends on role ownership/privileges. |
| `00012` | `organization.reject_member_change_event_mutation` and member-change event guards | Append-only member-change event history | Not a period guard. |
| `00020` | `operations.reject_immutable_history_mutation` and Proker version/workflow-event guards | Immutable Proker versions and workflow history | Not a parent-period guard. |
| `00021` | `operations.proker_amendment_immutable_fields` | Protects amendment origin/content while workflow fields transition | Not a parent-period guard. |
| `00022` | Task-event immutable trigger | Preserves task event history | Not a parent-period guard. |
| `00023` | Committee event/member-history guards | Preserves committee history and constrains member transitions | Not a parent-period guard. |
| `00024` | `operations.protect_milestone_dependency_history` and milestone event guard | Protects dependency identity/retirement and milestone history | Not a parent-period guard. |
| `00025` | Activity/rundown event immutable guard | Preserves activity event history | Not a parent-period guard. |
| `00026` | `operations.protect_proker_role_history` and role event guard | Protects Proker role history and end-of-assignment transition | Not a parent-period guard. |
| `00027` | Issue-event immutable trigger | Preserves issue event history | Not a parent-period guard. |
| `00029` | Checklist event immutable trigger | Preserves checklist item history | Not a parent-period guard. |
| `00030` | Published checklist template/item guards; `operations.instantiate_proker_checklist_template` | Template immutability and atomic snapshot instantiation | Instantiation locks Proker/template but does not lock/check parent period first. |
| `00031` | Correspondence/document-version immutable guards | Preserves secretariat registry and document version history | Not a parent-period guard. |
| `00032` | Budget plan/revision/line/event guards | Protects budget identity, state transitions, editable lines and event history | Document lifecycle only; no common parent-period lock. |
| `00033` | Budget revision insert guard; fund-request workflow guards | Prevents pre-approved revisions and enforces request workflow/actor separation | Document lifecycle only; no common parent-period lock. |
| `00034` | `finance.guard_cashbook_transaction` / `cashbook_insert_guard` | Enforces append-only ledger and source consistency | Locks source request/reversal source; does not lock/check period. |
| `00035` | `finance.record_cashbook_event` / cashbook event guards | Automatically appends immutable ledger event | Event capture only; no period lifecycle check. |
| `00036` | Evidence metadata/version and fund-request status guards | Evidence immutability, version state, request-provided readiness | Evidence/document lifecycle only; no period lifecycle guard. |
| `00037` | `finance.guard_fund_request_evidence_version` | Constrains scan actor provenance, object metadata immutability, one-way scan transition | Must preserve narrow terminal scanner exception; not a blanket parent-period guard. |
| `00038` | `finance.guard_fund_request_evidence_insert_lifecycle` | Locks fund request and checks editable/waiting-for-evidence before metadata insert | Does not lock/check parent period. |
| `00039` | `finance.audit_terminal_evidence_scan` | Appends scanner terminal audit event in same transaction | Approved post-close scanner completion; do not block on archived period. |
| `00040` | Upload-session insert/delete/update guards | Locks fund request for session creation and protects session identity/state | Does not lock/check parent period; user-driven transitions need common period protocol. |

### Search coverage caveat
The declaration search returned the above migration families and no additional SQL functions in the other searched migration files. This is still a repository text search, not a PostgreSQL catalog dump from an applied schema. Dynamic SQL, generated objects, external migration overlays, manual production objects, and objects outside tracked migrations remain unverified. Before implementation, compare this inventory against the actual database catalogs once an environment is selected.

### Consequence for implementation sequencing
Do not write one broad trigger that blocks every UPDATE on every table belonging to an archived period. That would also block immutable history capture, permitted scanner completion, and possibly audit/cleanup paths. Instead:
- classify each write transition as user business mutation, system security completion, reconciliation/cleanup, or immutable audit capture;
- apply the same period-first lock to user business mutations at the transaction boundary and relevant direct SQL entry points;
- keep only specifically approved system transitions possible after close;
- keep reads and immutable history append behavior separate from mutation authorization.


## Recommended implementation sequence after inventory

This is an execution order, not an assertion that implementation has started. Keep runtime changes out of this documentation PR.

### Gate 0 — Resolve governance exceptions
- Decide whether post-close role-assignment revocation is permitted strictly as security containment, and which already-authorized actor(s) may do it.
- Confirm the already-approved close authority (Ketua OSIS or Pembina independently) and no-reopen rule remain unchanged.
- Confirm the approved scanner terminal exception remains the only evidence state transition allowed after close; cleanup/reconciliation must not make evidence trusted.
- Do not add roles or permissions. If existing authorization catalog cannot express the approved scope, pause for a separate decision.

### Stage 1 — Schema and closure primitive
- Add `closed_at` and `closed_by` with constraints consistent with active -> archived only; server controls both values.
- Make archived final at the database boundary; reject archived -> active and generic status rewrites.
- Provide one close transaction that locks the period row, checks current active status and exact close authority, writes closure metadata, archives and appends audit atomically.
- Define a safe legacy backfill procedure only from trustworthy closure evidence. Unknown legacy archive times remain unknown and ineligible for retention expiry.

### Stage 2 — Shared period-first transaction primitive
- Implement a reusable transaction helper to lock the authoritative period row first and require active status.
- Refactor all user-initiated write families to use period -> parent -> child lock order.
- Refactor checklist template creation/item edits so data and audit are in one transaction.
- Make SQL template instantiation require the same period lock, or constrain execution to a transaction that has already acquired it with a database-enforced contract.
- Avoid partial rollout where some paths use period-first and others lock child-first; concurrency tests must cover all mixed paths.

### Stage 3 — Database boundary and direct-writer controls
- Enforce lifecycle checks at every direct SQL mutation boundary that could otherwise bypass HTTP: operational functions, cashbook insert, budget/fund-request mutation, membership mutation, evidence metadata/session creation and user-driven finalization.
- Separate approved system operations (scanner terminal verdict, narrowly scoped object reconciliation) from user business writes.
- Do not apply the archived-period rejection to historical SELECTs, immutable audit/event append triggers, or scanner terminal processing.
- Ensure all audit events remain atomic with their business mutations.

### Stage 4 — Historical reads and authorization
- Add explicit period-addressed archive readers for member, appointment, change-request and organization structure history.
- Preserve existing resource/division scope and current permission catalog; no new role grants.
- Keep active-only operational selectors/inboxes active-only.
- Preserve authorized Proker, correspondence, finance and clean evidence history reads.
- Ensure archive read access never implies write permission.

### Stage 5 — Race, bypass, and regression testing
- Run the documented two-transaction close-vs-write matrix against real PostgreSQL.
- Add direct SQL/function invocation tests, not only HTTP tests.
- Test lock order under concurrency and verify no partial event/audit writes.
- Test scanner post-close terminal completion and evidence cleanup/reconciliation.
- Test archived history reads and cross-period/division IDOR denial.
- Run existing Go/API, Web, and browser E2E suites with a dedicated test DB and non-production principals.

### Stage 6 — Operational readiness and release
- Select hosting/database target before any production role, credential, backup, or deployment configuration is authored.
- Perform read-only production privilege/ownership inspection; API runtime must not own protected objects or bypass triggers.
- Agree and document RPO/RTO before backup architecture is finalized; complete a restore drill.
- Do not launch until Pembina approval and the required admin use-case/QA checks are complete.

### Stop conditions
Stop and request a policy/architecture decision rather than guessing if:
- authorization catalog cannot enforce the already-approved close authority without new grants;
- a direct writer cannot participate in the common period lock;
- a historical reader cannot preserve existing scope safely;
- legacy closure timestamp cannot be evidenced;
- production role ownership/privileges cannot be demonstrated;
- a post-close system exception needs broader authority than already approved.


## Governance decision recorded — post-close role-assignment revocation

Decision approved by the project owner:
- Role assignments scoped to a closed period cannot be revoked through the ordinary role-assignment workflow after closure.
- No automatic emergency/security-containment exception is authorized.
- The period remains final and cannot be reopened to perform the revocation.
- Any future post-close security exception requires a separate explicit governance decision; implementation must not infer or create one.

Implementation consequences:
- The role-assignment revoke path must verify that its authoritative period is still active inside the same transaction and participate in the period-first lock protocol.
- A revoke request racing with closure is serialized by the period row: if revocation commits first, it is a valid pre-close action; if closure commits first, revocation is rejected.
- Do not create a new permission, emergency actor, override flag, or alternate endpoint for this case.


## Role-assignment revocation decision translated to implementation contract

The post-close revocation policy above applies to both period- and division-scoped assignments, because division scope is subordinate to its owning period:
- resolve the assignment's authoritative `period_id`;
- lock that period row before locking or mutating the assignment;
- require `status='active'` in the same transaction;
- then evaluate the existing `access.role_assignment.manage` permission and append the revocation audit event atomically;
- when the period is archived, deny revocation without an override, including a security-emergency override.

A revocation racing with closure must serialize on the period row. Do not rely on a pre-transaction route check or on locking only the assignment row.

The current `RevokeRoleAssignment` implementation locks the assignment row and evaluates authorization, but does not first lock/check the authoritative period. It therefore requires refactoring in the period-first stage; this document does not change runtime behavior.


## Governance decision recorded — delegation lifetime across periods

**Approved rule:** a delegation created under an organizational period is valid only for that period. It ceases to authorize actions when the period in which it was granted is closed. A global resource scope does not make the delegation cross-period: "global" describes the resource scope, not its lifetime.

- A later period requires a newly issued delegation by an actor who has the required authority in that later period.
- Reappointment of the same people does not revive or carry forward an earlier delegation.
- Do not automatically rewrite or delete delegation records at closure; preserve the original grant and its audit history. The authorization decision must treat a delegation from a closed grant period as non-authorizing.
- The currently inspected evaluator already checks current appointments and active authority-period conditions, but that check alone is not proof that every global delegation is bound to its original grant period. Runtime implementation must persist/resolve the grant period and enforce the close boundary transactionally where delegation writes are supported.
- No production delegation create/revoke workflow was found in the inspected source. Do not invent one or grant delegation-management authority as part of period closure. If such workflow is later proposed, its actors, permissions, scope, audit, and close behavior require a separate approved contract.

This decision resolves the cross-period lifetime question. It does not authorize changes to existing delegation records, create new permissions, or establish a delegation CRUD endpoint.


## Governance decision recorded — delegation management feature

**Approved direction:** OWEB should provide an in-application delegation management capability. This approval is for the product capability only; it does not grant delegation-management authority to any role or person and does not approve a new permission by itself.

Required contract before implementation:

- Delegations are explicitly created for one organizational period and cannot authorize actions after that grant period closes.
- A later period requires a new delegation; no automatic carry-forward or revival.
- Creation, amendment (if supported), and revocation must be attributable to the authenticated actor, scoped to the relevant period/resource, and recorded in immutable audit history.
- The application must expose the active/expired/revoked/period-closed state clearly and preserve historical records.
- Delegation-management actions must fail closed when actor authority, target scope, period state, or audit persistence cannot be verified.
- No production delegation CRUD endpoint, database writer, permission grant, or actor role is to be added until the authorized actors, exact permission(s), eligible grantor/delegate roles, scope types, duration rules, amendment/revocation rules, and approval requirements are explicitly decided.
- Do not infer authority for technical Admin, Wakil Ketua, Secretary, or any other role from the approval to build the feature. Existing role-assignment management non-delegability remains unchanged.

**Decision status:** the previously open questions about grantor/revoker authority, amendment, delegable permissions, resource scopes, expiry, recipient acceptance, and Pembina pre-approval have been resolved by the subsequent governance decisions in this document. Do not treat that superseded list as open.


## Governance decision recorded — delegation management authority

**Approved authority:** only the Ketua OSIS may manage delegation records, and only delegations that the same Ketua OSIS personally issued.

- Ketua OSIS may create a delegation within the authority, scope, and delegable-permission limits already approved for that period.
- Ketua OSIS may revoke only a delegation whose recorded grantor is that same authenticated Ketua OSIS.
- A Ketua OSIS cannot create, amend, or revoke a delegation on behalf of another grantor, cannot self-delegate, and cannot delegate delegation-management authority.
- Wakil Ketua OSIS is the recipient/acting delegate only; the Wakil cannot issue or revoke delegations.
- Pembina, technical Admin, Secretary, Treasurer, and other roles do not receive delegation-management authority from this decision.
- The existing permission catalog contains `access.delegation.manage` marked non-delegable, but the inspected baseline does not grant it to a role. Do not change catalog grants or enable the feature until the permission's narrow Ketua-only grant, authenticated-grantor ownership check, period binding, and audit requirements are implemented and tested.
- This decision does not expand which permissions can be delegated. The currently approved delegable permission baseline remains unchanged; final Pembina and finance approvals remain non-delegable.

If a delegation needs to be revoked by someone other than its original Ketua grantor, the normal workflow must deny it. Any exceptional governance path requires a separate explicit policy decision.


## Governance decision recorded — delegation amendment mechanism

**Approved choice:** an existing delegation may be edited directly; revocation and recreation are not mandatory for every change.

To preserve accountability while supporting direct edits, implementation must treat every edit as a new immutable amendment revision rather than overwriting the historical record:

- Only the original authenticated Ketua OSIS grantor may amend a delegation they personally issued, while that grantor still has the required authority in the same active grant period.
- Each amendment must append an immutable audit/revision event containing the prior terms, new terms, actor identity, timestamp, delegation ID, and grant-period identity. The current effective terms may be updated transactionally with that event.
- The grantor and delegate identities are fixed for the lifetime of a delegation. Changing either identity requires revoking the old delegation and creating a new one; an edit cannot transfer a grant between people.
- Changes to permission, resource scope, or expiry are allowed only within the already approved delegable-permission catalog, role authority, resource scope, and grant-period lifetime. This decision does not expand those limits.
- An amendment takes effect only when its transaction commits. Do not rewrite past authorization/audit events or represent the amended terms as if they had applied before the amendment.
- The amendment must lock and recheck the authoritative grant period first, require it to remain active, and enforce the same grantor-ownership check as create/revoke. No amendment is permitted after period closure.
- Failed validation or audit persistence must leave the prior effective delegation unchanged (fail closed).
- No amendment endpoint, schema change, permission grant, or runtime behavior is authorized by recording this policy alone; implementation remains gated on the complete delegation contract and tests.

This resolves the edit-versus-recreate decision. Revoke-and-recreate remains required when the grantor or delegate identity changes.


## Governance decision recorded — delegation recipient acceptance

**Approved choice:** recipient acceptance is not required. A delegation becomes effective once the authorized Ketua OSIS creates it successfully and the creation transaction commits.

- The authenticated Ketua OSIS grantor remains accountable for issuing the delegation; creation must pass the existing authority, scope, period, and delegable-permission checks.
- The delegate does not need to accept, confirm, or activate the delegation in a separate step.
- The application must make the delegation visible to the recipient and clearly show its grantor, permission, resource scope, grant period, effective state, and expiry/revocation state where applicable. Visibility does not confer additional permissions.
- The recipient's awareness or lack of awareness does not change the authorization result. The evaluator uses the persisted valid grant and all existing authorization conditions.
- This decision does not allow self-delegation, change eligible grantors/delegates, expand delegable permissions, or extend a delegation beyond its grant period.
- No new runtime endpoint, notification requirement, permission, or schema change is authorized by recording this policy alone.


## Governance decision recorded — delegation duration and expiry

**Approved rule:** a delegation may have an optional explicit expiry earlier than the close of its grant period. It must never remain valid beyond that period.

- If an explicit expiry is supplied, the delegation stops authorizing at that expiry.
- If no explicit expiry is supplied, the delegation remains eligible to authorize until its grant period closes or it is revoked, subject to all other authorization checks.
- The effective authorization window is bounded by the earliest applicable boundary: explicit expiry, revocation, or closure of the grant period.
- An expiry may not be set beyond the grant period's authoritative close boundary. Do not infer the period boundary from client input or an unrelated date field.
- Amendments to expiry follow the approved immutable amendment-revision mechanism and may only shorten or otherwise set a valid expiry within the same grant period; they cannot extend authorization beyond period closure.
- No automatic carry-forward, renewal, or revival occurs in a later period. A new grant is required from an authorized Ketua OSIS in that later period.
- This decision does not authorize a runtime implementation, schema change, permission grant, or delegation CRUD endpoint by itself.


## Governance decision recorded — delegation review and approval

**Approved rule:** a delegation does not require prior review, approval, or countersignature by Pembina before it becomes effective.

- A valid delegation becomes effective when the authorized Ketua OSIS creates it successfully and the transaction commits, subject to all existing authorization, scope, period, and permission checks.
- The Ketua OSIS remains accountable for each delegation personally issued.
- This does not remove, reduce, or expand Pembina's existing governance and oversight authority; it simply does not create a new mandatory pre-activation approval step for each delegation.
- Do not infer a new Pembina delegation-management, amendment, or revocation permission from this oversight statement.
- No approval queue, approval endpoint, new permission grant, or runtime behavior is authorized by recording this decision alone.


## Governance decision recorded — delegation notifications

**Approved direction:** send informational notifications for delegation lifecycle events without making notification delivery part of the authorization transaction.

- Notify the Wakil Ketua recipient when a delegation is successfully created for them.
- Notify the issuing Ketua OSIS when their delegation is successfully created, amended, or revoked.
- Notifications are informational only; they are not acceptance, approval, or activation steps.
- A notification delivery failure must not roll back or invalidate a delegation transaction that has already committed. The immutable audit event is authoritative.
- Notification content must identify the event and relevant delegation context without exposing unrelated or out-of-scope information.
- Notification retries, if implemented, must not duplicate or mutate the underlying delegation or its audit history.
- This decision does not select a delivery channel, notification provider, queue infrastructure, or retry schedule. Those are implementation details to be designed against the selected platform and existing notification architecture; do not assume a production provider.
- No runtime notification integration, endpoint, schema change, permission grant, or provider configuration is authorized by recording this policy alone.


## Governance decision recorded — delegable permission catalog

**Approved rule:** retain the currently approved delegable-permission catalog without expansion. The only currently approved delegable permission remains `proposal.approve.stage`.

- Do not add permissions to the delegable catalog without a separate explicit governance decision.
- Final Pembina approvals and finance approvals remain non-delegable.
- Delegation creation and amendment must validate the permission against the authoritative catalog at transaction time; a client-supplied permission name is never sufficient.
- The delegation-management feature does not itself make `access.delegation.manage` delegable.
- This decision does not grant any role additional permissions or authorize a runtime catalog change.


## Governance decision recorded — delegation resource scopes

**Approved direction:** delegation resource scope may be division-scoped, period-scoped, or global only where the authoritative permission catalog and grantor's existing authority explicitly permit that scope.

- A division-scoped delegation is limited to the specified division within its grant period.
- A period-scoped delegation is limited to the specified organizational period.
- A global resource scope is not automatically available. It may be used only if explicitly supported by the permission's authoritative scope rules and the grantor's authority; never infer global scope from a missing or empty scope value.
- Every delegation, including one with global resource scope, remains bound to the organizational period in which it was granted and ceases to authorize when that period closes.
- The grantor cannot widen scope beyond their own authority. Creation and amendment must validate scope server-side against the permission catalog, grantor authority, and authoritative period in the same transaction.
- This decision does not expand the currently approved delegable permission catalog, grant new role permissions, or authorize runtime/schema changes by itself.


## Governance decision recorded — delegation revocation semantics

**Approved rule:** the issuing Ketua OSIS may revoke a delegation they personally issued at any time while its grant period remains active.

- Revocation is effective when the revocation transaction commits successfully.
- Revocation must lock and recheck the authoritative grant period first, verify the authenticated actor is the original grantor, and append the immutable revocation audit event atomically.
- A revoked delegation cannot be reactivated or un-revoked. A new delegation must be created as a distinct grant, subject to all current authority and catalog checks.
- Preserve the original grant, all amendment revisions, revocation actor, timestamp, and audit history. Revocation does not delete the delegation record.
- A delegation whose grant period has already closed cannot be revoked through the ordinary delegation-management workflow; it is already non-authorizing due to period closure. No exceptional revoker or emergency override is created by this decision.
- This decision does not authorize a runtime endpoint, schema change, permission grant, or implementation by itself.


## Governance decision recorded — delegation history and visibility

**Approved direction:** OWEB should provide a delegation history view covering current and historical delegation lifecycle states.

The view should distinguish:
- active delegations;
- expired delegations;
- revoked delegations; and
- delegations no longer authorizing because their grant period closed.

History should show, where recorded, the grantor and delegate identities, permission, resource scope, grant period, effective/expiry information, creation time, amendment revisions and their actors/timestamps, revocation actor/time, and period-closure effect. Preserve the immutable underlying grant and audit events; do not synthesize missing historical facts.

**Visibility and authority boundaries:**
- Ketua OSIS may view and manage only delegations personally issued by that same authenticated Ketua OSIS, subject to the approved management contract.
- Wakil Ketua OSIS may view delegations for which they are the recorded delegate; visibility does not grant management rights.
- Other roles receive no delegation-history access from this decision unless an already existing permission independently authorizes a specific view; do not add new grants by implication.
- Historical views must remain scoped to the relevant grant period and resource authorization. No cross-period or cross-division data leakage.
- Read access never enables create, amend, or revoke actions.

This approves the product direction and visibility boundaries only; it does not authorize runtime endpoints, schema changes, permission grants, or production implementation by itself.


## Governance decision recorded — delegation history export

**Approved direction:** provide PDF export for delegation history for documentation and audit purposes.

- Export supports filtering by organizational period and delegation lifecycle status.
- Export content is limited to records the requesting actor is authorized to view under the approved delegation-history visibility rules.
- Ketua OSIS export scope is limited to delegations personally issued by that authenticated Ketua OSIS; Wakil Ketua export scope is limited to delegations for which they are the recorded delegate.
- Export must preserve historical distinctions and must not fabricate missing grant, amendment, revocation, expiry, or period-closure facts.
- Every export request/result must be recorded in the audit trail with authenticated actor, timestamp, applied filters/scope, and outcome. Audit records must not contain the exported document contents or sensitive secrets.
- Export is read-only and does not create, amend, revoke, or reactivate a delegation.
- This decision does not select a PDF generation library, storage provider, delivery channel, or production infrastructure, and does not authorize a runtime implementation or new permission grant by itself.


## Consolidated delegation implementation acceptance contract

This section consolidates the approved governance decisions into implementation requirements. It does not itself authorize a permission grant, migration, production endpoint, or deployment.

### Authority and lifecycle
- Only an authenticated Ketua OSIS may create, amend, or revoke a delegation, and only where the same Ketua OSIS is the recorded original grantor and still holds the required authority in the delegation's active grant period.
- The Ketua OSIS cannot self-delegate, act for another grantor, or delegate delegation-management authority. Wakil Ketua is the delegate/recipient only. Pembina, technical Admin, Secretary, Treasurer, and other roles receive no delegation-management rights from these decisions.
- No recipient acceptance or Pembina pre-approval is required. A grant becomes effective when its create transaction commits.
- The currently approved delegable permission catalog remains unchanged: only `proposal.approve.stage`. Final Pembina and finance approvals remain non-delegable. `access.delegation.manage` itself remains non-delegable.
- Grantor and delegate identities are immutable. Changing either requires revoking the old grant and creating a new grant.
- Amendments to other terms create immutable revision/audit history; they never rewrite the original grant or retroactively alter prior authorization events.
- Revocation is immediate on successful commit, irreversible, and preserves the grant and revision history. A revoked grant cannot be reactivated.
- A delegation ceases authorizing at explicit expiry, revocation, or closure of its grant period, whichever occurs first. Without explicit expiry, it remains eligible only until revocation or period closure. It never carries forward or revives in a later period.

### Scope and period binding
- Supported scope types are division, period, and global only where the permission catalog explicitly permits the scope and the grantor's authority covers it.
- Empty or omitted scope must never be interpreted as global.
- Even global-resource-scope grants are bound to the period in which they were issued. Every create/amend/revoke transaction must resolve and lock that authoritative period first, then revalidate it is active.
- Permission and scope validation must use authoritative server-side catalog and database facts, never client assertions.

### Audit, notifications, history, and export
- Create, amendment, and revoke must commit atomically with immutable audit/revision events recording actor, timestamp, delegation ID, grant-period identity, and the relevant before/after terms.
- A failed validation or audit write must leave the previous effective grant unchanged.
- Notify the Wakil Ketua on successful creation; notify the issuing Ketua OSIS on successful create/amend/revoke. Notifications are informational, not activation/approval. Delivery failure does not roll back the committed grant; delivery provider and infrastructure remain unselected.
- Provide history states for active, expired, revoked, and period-closed grants. Ketua sees/manages only own-issued grants; Wakil sees only grants naming them as delegate. Reads never imply write authority.
- PDF export supports period and status filters, obeys the same visibility rules, and records actor, timestamp, scope/filters, and outcome in audit. Do not log document contents or secrets.
- Preserve all historical grants, revisions, revocation facts, and audit records. Do not fabricate missing legacy facts.

### Required implementation gates
1. Inspect the existing delegation table, triggers, permission catalog, evaluator, and audit schema before designing migrations; reconcile the design with actual production constraints.
2. Add explicit immutable grant-period identity and effective expiry semantics if not already represented; define safe handling for legacy rows without provable grant-period identity (fail closed for authorization rather than guessing).
3. Add a narrowly scoped, non-delegable management permission grant for Ketua OSIS only, conditioned on authenticated grantor ownership and active-period authority. Do not grant it to Wakil, Pembina, Admin, or any other role.
4. Implement create/amend/revoke service operations with period-first locking, transactionally consistent validation, immutable event/audit writes, and idempotent conflict behavior.
5. Ensure authorization evaluation checks the original grant period is active, explicit expiry has not passed, the grant is not revoked, the delegate and grantor satisfy current role/appointment requirements, and the permission/scope remain eligible.
6. Implement recipient/grantor notifications as best-effort post-commit work, with safe retry/idempotency; do not couple delivery to authorization commit.
7. Implement scoped history reads and PDF export with audit coverage; no IDOR or cross-period/division leakage.
8. Add integration tests for concurrent close-vs-create/amend/revoke, grantor ownership spoofing, self-delegation, role/appointment changes, period carryover, global scope period binding, expiry boundaries, immutable revisions, failed audit writes, notification failure/retry, history visibility, export filters, and audit events.
9. Keep feature disabled until migrations, permission grant, evaluator, audit, notifications, history/export, and security tests are all complete and CI passes. Do not add provider/deployment assumptions.


## Delegation implementation baseline — verified gaps

The following are observations from the inspected `main` baseline, not assumptions about production database objects beyond repository migrations/source:

| Area | Verified baseline | Required before enabling the approved feature |
|---|---|---|
| Grant-period identity | `access.delegations.period_id` is nullable and constrained to be NULL for `scope_type='global'`; there is no separate immutable grant-period column. | Add a distinct non-null grant-period identity for every new grant, including global resource scope. Do not overload nullable resource-scope `period_id`. |
| Expiry | `starts_at` and `ends_at` are both NOT NULL and `ends_at > starts_at`. | Preserve a bounded effective interval while supporting the approved "no explicit expiry" meaning. Define an unambiguous representation (for example nullable explicit expiry plus grant-period close boundary); never interpret NULL as unbounded across periods. |
| Amendments | The baseline has no delegation revision/event table or amendment HTTP/service workflow in the inspected source. | Add append-only revision history and transactionally update effective terms; preserve original grant and every prior revision. |
| Revocation | The table has nullable `revoked_at`, but no dedicated production revocation route/service was found in the inspected handler registrations. | Add grantor-owned revocation with period-first lock, immutable actor/time audit, and irreversible state. |
| Management permission | `access.delegation.manage` is seeded non-delegable; migration 00007 explicitly creates no role-permission links. | Keep non-delegable and grant only to the narrowly authorized Ketua OSIS role/scope after authenticated grantor ownership enforcement and tests. Do not add grants as a side effect of catalog seeding. |
| Grantor identity | `created_by` exists separately from `grantor_user_id`; the evaluator checks their consistency, but the inspected schema does not enforce creator=grantor as a database invariant. | Derive both from the authenticated server session and enforce equality in service and database constraints/triggers where compatible with migration/backfill. Never accept actor IDs from request bodies. |
| Permission membership | `access.delegation_permissions` has a delegable-permission trigger, but the inspected baseline does not provide immutable revision history for permission membership. | Treat permission-set changes as amendments; enforce catalog allowlist and preserve before/after snapshots atomically. |
| API/UI | `AssignmentHTTPHandler` exposes role-assignment routes only; no delegation management/history/export handler was found in the inspected registrations. | Add separate authenticated delegation endpoints and UI only after the narrow permission, ownership checks, audit model, and test matrix are ready. |
| Notifications | No delegation-specific notification workflow was identified in the inspected delegation schema/handler paths. | Use existing notification architecture if present; delivery is best-effort post-commit. Do not select a provider/infrastructure prematurely. |

### Compatibility and rollout constraints
- Existing rows cannot be assigned a grant period by guessing from current appointments, current period, nullable scope `period_id`, or migration time. Backfill only from reliable evidence; otherwise mark legacy rows non-authorizing until explicitly reconciled.
- The current evaluator must be changed to check the immutable grant-period identity, not merely the current grantor/delegate appointments. A global resource scope must never bypass grant-period lifetime.
- Keep the feature default-deny and disabled until the migration, legacy-row policy, narrow Ketua-only grant, create/amend/revoke service, immutable audit/revisions, evaluator, history/export, notifications, and integration tests are complete.
- These gaps are repository-level findings. They do not prove which unmanaged objects or privileges exist in a production database; production inspection remains a separate gate.

## Implementation update — membership period-first locking (PR #214)

The member mutation family now follows the required period-first lock order:

1. `lockWritableMemberPeriod` locks the authoritative `organization.periods` row with `FOR UPDATE` before membership, member, appointment, or change-request rows. Draft periods remain writable; archived periods return a conflict.
2. Member-targeted mutations use the server-resolved period scope and acquire this lock before loading/locking the target membership:
   - profile change (direct administrative application);
   - member-number change (direct administrative application);
   - membership-status change request submission;
   - division-placement execution, including its appointment transition and immutable change-request event.
3. Change-request mutations first resolve the request's persisted `period_id`, lock that period, then lock/revalidate the request and related membership/member rows in the same transaction:
   - Pembina decision and application;
   - submitter revision of requested values;
   - submitter cancellation;
   - submitter resubmission.
4. Request lookups are constrained to the same `period_id` whose parent row was locked. Existing active-period checks, membership/date checks, permission middleware, approval separation, audit actor, immutable event history, and transactional boundaries remain in force.
5. No permission grants, role scopes, appointment authority, or post-closure exception were added. A closed-period pending request cannot be ordinarily approved, edited, cancelled, or resubmitted.

Integration coverage added in `apps/api/internal/member/mutations_integration_test.go` verifies archived-period rejection for member and request locks and verifies that a member writer waits on the authoritative period row lock. CI must pass before this work is considered merged.

This implementation closes the member-mutation portion of the period-first inventory only. Organization-wide role-assignment create/revoke and Finance/Evidence writer families remain separate outstanding scopes.
## Implementation update — organization-wide role assignment (PR #215)

`apps/api/internal/authz/assignments.go` now uses the authoritative period row as the serialization point for ordinary role assignment writes:

1. Assignment creation locks the requested non-archived period with `FOR UPDATE` before authorization evaluation, target membership/appointment checks, duplicate detection, insertion, and audit.
2. Ordinary assignment revocation first resolves the persisted assignment scope without locking the child row, locks the parent period, then re-reads and locks the assignment row constrained to the same period.
3. Both operations reject missing/archived periods; draft periods remain writable as before. This prevents ordinary assignment creation or revocation from committing after period closure wins the row-lock race.
4. Existing self-assignment/self-revocation denial, protected `admin`/`pembina` provisioning restrictions, Ketua-only manager permission, exact period/division scope checks, executive appointment validation, immutable assignment history, and audit behavior remain unchanged.
5. No new permission grants or post-closure exception were added. Protected global roles continue through the existing separate provisioning policy.

PostgreSQL integration tests cover create denial in an archived period, revoke denial without changing historical assignment state after archival, and serialization of assignment writers behind the authoritative period row lock.

Finance/cashbook and evidence upload/finalization/scanner writers remain separate outstanding period-closure scopes.

## Implementation update — Finance budget and fund-request period-first locking (PR #216)

The HTTP mutation families for budget plans/revisions/lines and fund requests now acquire the authoritative period row before locking or mutating any finance child row:

- Budget: create plan; create revision; create/update/delete line; submit revision; review/request changes; decide revision.
- Fund requests: create; edit; submit; review/request changes; approve/reject; verify; disburse; cancel.
- Every handler uses the server-authorized period scope, begins its existing serializable transaction, then calls `lockWritablePeriod` before child-row reads with `FOR UPDATE`, inserts, updates, or deletes.
- Draft and active periods remain writable. Archived or missing periods are rejected using the shared period-lock error mapping.
- Existing permission middleware, separation of duties, request/revision state transitions, immutable finance events, audit actor identity, and transaction boundaries are preserved.
- Historical PR #217 review point: Cashbook had no standalone write route and Fund Request disbursement did not yet post a ledger row. This was superseded by PR #523, which added atomic Fund Request → Cashbook posting; see the current reconciliation addendum at the end.

PostgreSQL integration tests cover draft/active allowance, archived rejection, and the serialization race where archival wins the parent-row lock before a finance writer. Evidence upload/finalization is a separate scope because in-flight terminal scanner audit must remain possible after closure.

## Evidence upload/finalization period locking

Evidence mutations follow the same authoritative lock order as Finance: organization period first, then request/evidence/upload-session rows.

- Evidence item creation and upload-session creation lock the period before inserts.
- Content upload and confirmation resolve the immutable session period, then lock that period before locking/updating the upload session and request.
- Expiry/rejection of pre-scan upload sessions locks the period first and is rejected after archival.
- Finalization lease acquisition locks the writable period before locking the upload session and issuing a random token.
- Migration `00049_finance_evidence_finalization_period_binding.sql` records `finalization_started_at` for each new lease and guards the timestamp against rewriting within the same lease.
- A terminal scanner verdict may commit after archival only when the same persisted finalization token and its non-null period-bound start timestamp are verified under the parent period lock. The version metadata, scanner actor trigger audit, and session terminal transition commit atomically.
- A new finalization cannot start after archival. Nonterminal lease release, expiry, and pre-scan rejection remain blocked after archival; the exception is not a general post-closure write path.
- Scanner actor remains the immutable system identity `finance-evidence-scanner`; no user account or permission is created.

PostgreSQL integration tests cover archived-period rejection, period-lock serialization against archival, required lease timestamp, timestamp immutability, and successful terminal scanner audit for an in-flight lease after archival. Production storage/scanner infrastructure remains unconfigured pending provider selection.


## Reconciliation addendum — post-PR #214–#221 baseline (23 Dec 2026)

This addendum supersedes earlier “outstanding writer” statements where later merged implementation updates have closed the corresponding scope. Earlier sections are retained as historical audit snapshots, not as the current implementation status.

### Writer-lock status reconciled

- Membership and member-change mutations: period-first locking is implemented by PR #214.
- Organization role-assignment create/revoke: period-first locking is implemented by PR #215.
- Finance budget and fund-request mutation families: period-first locking is implemented by PR #217 (some earlier text in this document calls it PR #216; that reference is incorrect).
- Evidence item/session creation, upload confirmation, finalization, and the narrowly bound in-flight terminal scanner verdict: period-first locking is implemented by PR #218. The terminal scanner exception remains limited to the already-started, token-bound finalization lease; it is not a general post-closure business-write exception.
- Historical pre-PR #523 status: Cashbook remained append-only and Fund Request disbursement did not post a ledger transaction. Superseded by PR #523's atomic source-to-ledger path; production role/action grants and operational gates remain separate.
- PR #219 established member and appointment public identifiers; PR #220 exposed the approved identifiers through read-only member API/UI. PR #221 reconciled project progress documentation.

These merged changes do not prove every Operations handler, database trigger/function, maintenance command, or production-side worker has been exhaustively audited. The broad repository-wide writer inventory remains a required pre-implementation gate. Do not repeat the old claim that Finance/Evidence period locking is wholly outstanding.

### Historical-read compatibility — concrete current gaps

The current member API remains intentionally active-period-oriented for the directory, member detail, organization structure, division-placement candidates, and review queue. Historical reads are now a separate, narrow surface:

- `memberPeriodScope` continues to resolve a member's active membership period for ordinary member detail/operational routes.
- Appointment history supports an explicit archived-period route bound to the exact persisted member/membership pair; the archived reader includes ended appointments and inactive membership facts.
- Membership-change history supports the same explicit archived-period binding and preserves the request/event timeline for ended memberships.
- `myChangeRequests` remains active-period-only; `myArchivedChangeRequests` serves only the authenticated submitter's requests for one explicitly addressed archived period.
- Member directory/detail, organization structure, and division-placement lookup remain active/current-period operations; they must not be treated as archive browsers.

The PostgreSQL HTTP integration test `TestArchivedMemberHistoryHTTPUsesExplicitPeriodAndExistingPermission` verifies existing-permission access, ended historical facts, bounded pagination, no-store headers, submitter-only archived request history, active/draft/malformed period rejection, cross-period denial, mismatched member/period denial, and no expansion of Ketua executive authority. Do not remove active predicates from operational routes. Any new archive surface must bind to an exact persisted period/resource and preserve the existing visibility rules.

### Closure-authority boundary — unresolved, fail closed

The existing authorization service has explicit configuration for canonical Ketua OSIS and Wakil Ketua OSIS position codes. Its executive direct-role path is tied to an active authority period and does not establish a closed-period closure capability. The inspected code does not establish an equivalent narrowly scoped Pembina closure authorization path.

The approved product policy says Ketua OSIS OR Pembina may close independently, but that policy does not itself create an implementation-ready authorization primitive. Before adding a closure endpoint, identify the authoritative persisted Pembina role/appointment representation and prove the existing authorization catalog can express exactly these two actors for the target period without granting unrelated permissions. Do not infer authority from public role codes, display labels, account role names, or technical Admin status. If the existing model cannot express the approved rule narrowly, stop for a separate authorization design rather than broadening a permission.

### Database lifecycle and metadata gates

The period table's existing status constraint and one-active-period index do not by themselves prevent an archived period from being changed back to active. The closure migration still needs:
- server-generated `closed_at` and authenticated `closed_by` set atomically with `active -> archived`;
- immutable closure metadata and a database-level one-way transition guard that preserves legitimate draft/activation behavior;
- an append-only audit event in the same transaction, with failure rolling back the close;
- deterministic duplicate-close conflict behavior that cannot replace the original actor or timestamp;
- a period-row lock shared with all period-bound writers, followed by a concurrency test proving no ordinary writer commits after closure commits.

Do not infer closure metadata for legacy archived rows from `ends_on`, `updated_at`, or migration time. Such rows remain ineligible for automatic evidence destruction until an evidence-backed backfill is separately approved.

### Current implementation decision

No closure endpoint, permission grant, UI action, or closure migration is authorized by this audit addendum. The next runtime change must be gated on (1) a complete writer/worker lock-order audit, (2) a narrowly proven Ketua/Pembina authorization path, and (3) explicit period-scoped historical-read compatibility tests. Production infrastructure choices remain out of scope.


## Addendum — process entrypoint and indirect-writer audit (23 December 2026)

This addendum records repository evidence gathered after PR #223. It narrows the process inventory but does not claim a complete proof that every database writer has been reviewed.

### Enumerated Go command entrypoints

A recursive Git tree inspection of the current `main` branch found exactly these directories under `apps/api/cmd`:

| Entrypoint | Purpose evidenced by source | Period-bound production writer status |
|---|---|---|
| `apps/api/cmd/api/main.go` | Long-running HTTP API. Registers auth, member, operations, and evidence-upload handlers. Configures R2 only when all required credentials are present; configures ClamAV only when `CLAMAV_ADDRESS` is set. | The only identified long-running Go service entrypoint. Its business writes are handled by the registered packages and their transactions. No separate in-process scheduler/worker is started in this entrypoint. |
| `apps/api/cmd/migrate/main.go` | Explicit Goose migration CLI supporting `up`, `status`, `version`, and `down`. | Administrative schema operation, not a scheduled business-data worker. Migration SQL must still be audited for indirect writes and lifecycle triggers. |
| `apps/api/cmd/e2e-seed/main.go` | Creates isolated browser-test accounts, roles, permissions, memberships, and synthetic Proker fixtures. It explicitly requires the connected database name to end in `_test`. | Test-only fixture writer; not a production worker. Keep its test-only grants and fixture behavior out of production authority policy. |

The recursive repository tree contained 346 entries and was not truncated. It showed no additional `apps/api/cmd` entrypoint, no repository `scripts/` directory, and no path named for a worker, cron, or scheduled job. This is a repository-tree observation, not proof against externally managed processes or tools outside this repository.

### Workflow and local infrastructure evidence

- `.github/workflows/ci.yml` defines Web checks, Go API/database checks, and Browser E2E with a disposable PostgreSQL service. The real-API E2E job runs the migration CLI, E2E seed command, and API command; it is test automation, not a production scheduler.
- `infrastructure/docker/compose.yaml` defines only a local PostgreSQL service and persistent development volume. It does not define an API deployment, ClamAV service, R2 integration worker, cron, or production stack.
- Root `package.json` scripts are limited to Web development, build, start, and typecheck commands.

### Indirect database mutation surfaces inspected

- Migration `00047_period_archive_is_final.sql` installs a trigger preventing an already archived period from transitioning to a non-archived status. It does not implement the close operation or acquire the period lock for every child writer.
- Migration `00048_checklist_period_first_lock.sql` replaces checklist-template instantiation with a database function that locks the authoritative period row first, rejects archived periods, then locks the Proker and template before inserting checklist items and immutable events. Its down migration restores the older child-first implementation if deliberately rolled back; migration rollback must therefore remain a controlled administrative operation.
- Migration `00050_member_public_identifiers.sql` installs member ID and membership-number allocation/immutability triggers. Membership allocation locks the parent period first and rejects archived periods; these triggers protect identity allocation, not every unrelated membership/appointment mutation.
- Finance migrations install state/immutability triggers for budgets, fund requests, evidence versions, and append-only cashbook records. These document and evidence lifecycle guards are not substitutes for a common period lock on every transaction that writes period-bound rows.
- The cashbook trigger records append-only events after ledger insertion. The current fund-request disbursement handler is not a ledger insertion path; no cashbook HTTP mutation route or cashbook worker was found in the inspected route inventory.
- Evidence scanner terminal verdict persistence is invoked through the evidence finalization/scanning application flow. No dedicated scanner daemon or scheduled worker entrypoint is present in this repository tree. This does not establish how an eventual external scanner deployment will be operated; that remains gated on provider/hosting selection and a separate operational design.

### Explicit audit boundary and next verification

The findings above establish the checked-in command entrypoints, CI workflow, local compose services, and selected lifecycle database functions. They do **not** establish a complete table-by-table proof for all 50 migration files, every SQL statement in every package, manual DBA access, external integrations, or externally scheduled jobs. In particular, no production DB or production process inventory was available for inspection.

Before a period-close endpoint is implemented, the remaining audit must enumerate all INSERT/UPDATE/DELETE statements touching period-bound tables across the full Go source and migration history, map indirect trigger/function writes, and prove the period-first lock order and audit actor for each production writer. It must also explicitly classify the scanner's post-close terminal-verdict exception and object-upload orphan reconciliation. Do not infer that a writer is safe merely because its table has a trigger or because no worker path was found.

No endpoint, permission, UI action, schema migration, production worker, R2 bucket, ClamAV deployment, or hosting configuration is enabled by this documentation update.


## Addendum — line-level Operations writer audit (23 December 2026)

A line-level pass reviewed all 19 non-test Go handler/source files in `apps/api/internal/operations` that contain or coordinate business mutations. The review was performed against the repository tree at the PR #224 merge baseline. It supplements, and does not replace, the member/authz/evidence audits above.

### Period-first enforcement observed

| Source family | Mutating paths reviewed | Parent lock observed |
|---|---|---|
| Proker create/update/workflow | `create.go`, `update.go`, `workflow.go` | `lockWritablePeriod` before writes/Proker row lock |
| Proker amendments | `amendments.go` | `lockWritableProject` before amendment/Proker locks in create and review/transition |
| Checklist items | `checklist.go` | Resolve Proker period, lock period, then lock/revalidate Proker and checklist rows |
| Checklist templates | `checklist_templates_admin.go` | All inspected create/item/publish/version mutation transactions call `lockWritablePeriod` before template/item locks |
| Activities, needs, rundown | `activities.go` | Create uses `lockWritableProject`; activity/need/rundown mutations use `lockWritableActivity` before child row locks |
| Committee | `committee.go` | Create section, add member, and end member use `lockWritableProject` first |
| Milestones/dependencies | `milestones.go` | Create/update/reorder/dependency add/remove use `lockWritableProject` before milestone/dependency locks |
| Issues | `issues.go` | Create/update use `lockWritableProject` before issue locks/writes |
| Project roles | `project_roles.go` | Assign/end use `lockWritableProject` before membership/role locks |
| Tasks | `tasks.go` | Create/update resolve and lock parent period before Proker/task locks |
| Budget and fund requests | `finance_budget.go`, `finance_fund_request.go` | Existing merged PR #217 period-first transactions |
| Correspondence and documents | `correspondence.go`, `documents.go` | Create/version transactions call `lockWritablePeriod` before writes/document locks |
| Cashbook/dashboard | `finance_cashbook.go`, `secretariat_dashboard.go` | Read-only HTTP handlers; no independent business mutation path observed |

### Result and limits

- No new missing period-first lock was identified in the reviewed Operations handler mutation paths at this baseline. These findings corroborate the existing shared lock helpers and prior PRs; they do not justify changing already-correct handlers.
- The checklist template instantiation database function remains a separate indirect writer and is guarded by migration `00048` with period-first locking.
- The cashbook remains append-only, but the current `disburseFundRequest` handler does not create a cashbook transaction. No cashbook posting API is registered in the Operations router. Do not describe disbursement as ledger posting or add a posting route until the atomic source-to-ledger contract, authorization, and operational gates are approved.
- This pass does not cover every SQL statement in every migration, every trigger/function reachable from every write, external processes, DBA/manual access, or production runtime roles. It is not a claim of a fully closed repository-wide audit.
- No new runtime code, migration, endpoint, permission, UI, or infrastructure is included in this addendum.

### Remaining blockers before closure runtime

1. Prove the exact persisted Pembina identity/authority representation and a narrow authorization decision for Ketua OSIS OR Pembina. Current evidence does not authorize inferring this from a role label or technical Admin.
2. Design explicit period-scoped historical reads under existing permissions; active-period-only member history endpoints are not an archive interface.
3. Finish the cross-package SQL/trigger/function audit, especially member/authz/evidence exceptions and all indirect writes, then add the close-vs-writer tests.
4. Only after those gates, implement the atomic close metadata, immutable audit, one-way DB guard, endpoint, and UI.


## Addendum — targeted SQL trigger/function review (23 December 2026)

This pass inspected the period lifecycle and identity/evidence database functions in migrations `00047`–`00050`, plus the repository tree for checked-in Go command entrypoints and worker-like paths. It is a targeted review, not a claim that every trigger in all 50 migrations or every production-side SQL writer has been exhaustively proven safe.

### Findings by migration

| Migration | Indirect behavior inspected | Period-closure interpretation |
|---|---|---|
| `00047_period_archive_is_final.sql` | `organization.reject_archived_period_reopen()` and `periods_archived_final_guard` reject a transition from archived to a non-archived status. | Correctly protects finality once archived. It does not create closure metadata, authorize a closer, serialize the initial active-to-archived transition with writers, or make the initial close auditable. |
| `00048_checklist_period_first_lock.sql` | `operations.instantiate_proker_checklist_template()` resolves the Proker period, locks the period row first, rejects archived status, revalidates/locks the Proker and template, then inserts checklist items and immutable events. | The checked function follows the required parent-first order. Its down migration restores the earlier child-first implementation; rolling back this migration would remove that protection and must remain controlled. |
| `00049_finance_evidence_finalization_period_binding.sql` | Trigger `finance.guard_evidence_finalization_period_binding()` requires a start timestamp for a finalizing lease and prevents rewriting it within the same token-bound lease. | This trigger protects lease identity/time semantics; it does not itself resolve or lock the period. The application finalization/scanner transaction remains responsible for period-first locking and for validating the narrowly permitted in-flight terminal scan after archival. |
| `00050_member_public_identifiers.sql` | Member public IDs are immutable; membership number allocation locks the parent period and rejects archived periods; membership and role-identifier history is retained; appointment public-code assignment locks the period; public period/role mappings are explicit and nullable until configured. | The membership allocator and appointment assignment trigger contain parent-period locks. These identity guards do not replace the period-first locks in all member/appointment mutation transactions. |
| `00051_member_public_role_code_period_lock.sql` | First-time position public-role-code mapping locks its owning period row with `FOR UPDATE` and rejects missing/archived periods. | Serializes the trigger-level mapping check against archival. Any future authorized application writer must lock the parent period before touching the position row; no mapping-maintenance route or authority is approved. |

### Specific review notes and remaining verification

- The archived-period trigger in `00047` is a one-way status guard only. The eventual close migration still needs atomic server-generated `closed_at`/`closed_by`, immutable metadata, append-only audit in the same transaction, stable duplicate-close behavior, and serialization on the period row.
- The evidence finalization trigger in `00049` does not independently enforce the period lock. The existing application flow is the enforcement boundary for lease acquisition and terminal scanner persistence; keep its post-archive exception restricted to the already-started, persisted-token lease. Do not turn this into general post-close evidence mutation.
- Migration `00051` replaces the `00050` position public-role-code guard so its first-time mapping check locks the owning period row with `FOR UPDATE`; a PostgreSQL concurrency regression test verifies that if archival holds and commits the parent lock first, the mapping update waits and is rejected. This closes the trigger-level close-vs-mapping race. No dedicated mapping-maintenance API or authorized workflow exists: do not infer who may configure mappings, expose a route, or add a broad Admin permission. Any future approved writer must still acquire the parent period lock before touching the position row, preserving period-first lock order.
- PR #283 adds PostgreSQL race tests for `lockWritableProject` and `lockWritableActivity`: each writer resolves persisted period scope, waits on the parent period lock, and is rejected with the archived-period error when archival commits first. These tests extend helper-level coverage; they do not establish a complete repository-wide audit or production DB privilege proof.
- `organization.refresh_member_appointment_public_codes()` locks the period and rejects archived/missing periods. Its trigger is invoked after first-time public period-code configuration; because the period row is already being updated in that transaction, verify lock/re-entrancy and transaction behavior in PostgreSQL integration tests before treating this path as fully validated.
- The `00050` appointment trigger also locks the period when assigning an appointment public code. This is defense in depth for identity assignment, not proof that every appointment update/delete or membership lifecycle operation is serialized correctly; the application mutation transaction must still acquire the parent lock before child rows.
- Trigger functions used for immutable history, append-only cashbook, evidence metadata, and workflow state are integrity controls. Unless a function explicitly resolves and locks the authoritative period, it must not be counted as period-closure serialization.
- The repository tree currently exposes three Go command entrypoints: API, migration CLI, and test-only E2E seed. No separate checked-in scheduler/worker command was found. This cannot rule out external schedulers, manually run SQL, DBA operations, or future deployment-side workers.
- Production DB roles and grants were not inspected against a live production environment. No conclusion is made about bypass through superuser/owner access, external tools, or production process configuration.

### Gate decision

This targeted SQL review does not clear the repository-wide writer audit. Before closure runtime work, still require:
1. A table-by-table inventory of every production INSERT/UPDATE/DELETE and all trigger/function side effects across the remaining migrations and Go packages.
2. Explicit period-first lock-order proof for each writer, including mapping/catalog maintenance and evidence upload/scanner race handling.
3. Narrow persisted-identity proof for Ketua OSIS OR Pembina authorization.
4. Period-scoped historical-read design and IDOR/visibility integration tests.

No runtime code, migration, endpoint, permission, UI, deployment, or production infrastructure was changed by this addendum.

## Addendum — current evidence-upload period-lock path verification (23 December 2026)

A follow-up inspection of current main source in apps/api/internal/evidenceupload/handler.go supersedes the earlier pre-lock implementation observations in the historical “Finance evidence upload lifecycle audit” section above. The current checked-in handler has period-first locking on the principal evidence business-write paths:

| Path | Current enforcement observed | Post-close interpretation |
|---|---|---|
| Create evidence metadata | createEvidence starts a serializable transaction and calls lockWritableEvidencePeriod before inserting evidence metadata and audit. | New evidence metadata is rejected once archival wins the period lock. |
| Create upload session | createUploadSession locks the writable period before inserting the session and audit. | No new upload session after closure. |
| Upload content | Performs a non-mutating session preflight and reads the bounded request body, then locks the writable period before locking session/request rows and before the external object PUT. | If closure wins, the handler does not perform the storage PUT or commit an uploaded state. A request body may already have been read; that is not a persisted business mutation. |
| Confirm uploaded | For a created session, HEAD is a preflight; the handler then locks the writable period before changing the session to uploaded and writing audit. | No new confirmation/reconciliation state transition after closure. An already-uploaded session returns an idempotent representation without changing state. |
| Pre-scan terminal session failure | finishUploadSession resolves the session period, then calls lockWritableEvidencePeriod before writing expired/rejected state and audit. | Expiry/rejection transitions are denied after closure; they are not treated as scanner terminal completion. |
| Acquire/reacquire finalization lease | finalizeUpload locks the writable period before locking the session and creating/replacing the finalization lease. | New finalization and retry after closure are denied. |
| Release finalization lease / pre-scan rejection | releaseFinalizationLease and finishFinalization use lockFinalizationSession, which resolves the period and calls lockWritableEvidencePeriod before locking the session. | Nonterminal lease release and pre-scan rejection cannot mutate the session after closure. |
| Persist terminal scanner result | After scan, the finalization transaction calls lockEvidencePeriod (not the writable-only helper), then locks and verifies the exact persisted token, finalizing state, and immutable finalization_started_at. An archived period is accepted only when that timestamp exists. | This preserves the narrowly approved exception: a lease already started before closure may finish its terminal scanner verdict and completion atomically. It does not permit a new lease, retry, release, or pre-scan rejection after closure. |

The current evidence period helper tests cover archived-period rejection and close-vs-writer serialization. PR #287 adds positive PostgreSQL integration coverage for draft and active periods, reusing an existing active fixture to respect the single-active-period constraint.

### Remaining verification boundary

- These are source-level observations of the current Go handler and its helper calls, not proof of production database grants, external object-store lifecycle, or every trigger/function reachable from these transactions.
- The terminal scanner exception must remain bound to the exact persisted finalization token and immutable pre-close finalization_started_at; no broad post-close upload permission is implied.
- The current test-only migration fixture that writes evidence rows directly after archival demonstrates the database's narrow in-flight terminal processing shape. It does not authorize arbitrary direct SQL writes by production principals.
- The prior audit wording is retained as historical context; this addendum is the current-main correction for the evidence-upload handler paths. The wider repository writer audit and production privilege inspection remain open.

No runtime code, migration, permission, route, UI, or production infrastructure is changed by this documentation addendum.


## Addendum — current Finance budget and fund-request writer verification (23 December 2026)

A current-main source pass enumerated every transaction-owning mutation handler in `apps/api/internal/operations/finance_budget.go` and `finance_fund_request.go`. All 16 inspected handlers begin a transaction, acquire the shared `lockWritablePeriod` before their resource-row locks and business writes, append a domain event, write an audit event in the same transaction, and commit atomically.

| Source | Mutating handler | Period-first lock | Domain event + audit in transaction |
|---|---|---:|---:|
| `finance_budget.go` | `createBudgetPlan` | Yes | Yes |
| `finance_budget.go` | `createBudgetRevision` | Yes | Yes |
| `finance_budget.go` | `createBudgetLine` | Yes | Yes |
| `finance_budget.go` | `submitBudgetRevision` | Yes | Yes |
| `finance_budget.go` | `reviewBudgetRevision` | Yes | Yes |
| `finance_budget.go` | `decideBudgetRevision` | Yes | Yes |
| `finance_budget.go` | `updateBudgetLine` | Yes | Yes |
| `finance_budget.go` | `deleteBudgetLine` | Yes | Yes |
| `finance_fund_request.go` | `createFundRequest` | Yes | Yes |
| `finance_fund_request.go` | `updateFundRequest` | Yes | Yes |
| `finance_fund_request.go` | `submitFundRequest` | Yes | Yes |
| `finance_fund_request.go` | `reviewFundRequest` | Yes | Yes |
| `finance_fund_request.go` | `decideFundRequest` | Yes | Yes |
| `finance_fund_request.go` | `verifyFundRequest` | Yes | Yes |
| `finance_fund_request.go` | `disburseFundRequest` | Yes | Yes |
| `finance_fund_request.go` | `cancelFundRequest` | Yes | Yes |

The shared helper is `operations.lockWritablePeriod`; PostgreSQL integration coverage in `period_lock_integration_test.go` verifies draft and active success, archived rejection, and serialization against archival. The disbursement handler changes the fund-request lifecycle and writes its event/audit; this observation does not authorize adding a separate cashbook writer or treating disbursement as an approved ledger posting contract.

### Result and boundary

- No missing period-first lock was identified in these 16 current Finance mutation handlers; no runtime change is justified by this pass.
- The inventory is a source-level handler audit. It does not prove production database privileges, direct SQL/owner bypass, external jobs, every trigger side effect, or the missing business contract for atomic cashbook posting.
- Keep fund-request disbursement and cashbook posting gated by the already-recorded Finance Core authorization, operational, and ledger-contract blockers. Do not infer account codes, posting timestamps, or permissions.
- The shared helper's positive/negative/concurrency integration tests do not replace route-level tests for each Finance transition or production DB privilege verification.

No runtime code, migration, permission, route, UI, or production infrastructure is changed by this addendum.


## Addendum — published checklist template item immutability (23 December 2026)

Migration `00052_checklist_template_items_immutable.sql` closes a database-boundary gap in the published checklist-template lifecycle:

- Direct item INSERT is accepted only while the owning template version is `draft`.
- Accepted same-template UPDATE and DELETE operations lock the owning template row with `FOR SHARE` and reject mutation when the parent is published or retired; attempts to reassign `template_id` are rejected immediately.
- UPDATE cannot reassign `template_id`; this prevents moving an item from a draft template into a published/retired version.
- The parent-row lock serializes item writes with concurrent publication/retirement updates. If an item write obtains the shared lock first, publication waits; if publication commits first, the item write observes the non-draft status and is rejected.
- The existing published-template rule remains: published metadata is immutable, with only the approved published-to-retired transition allowed without changing immutable metadata.

PR #301 adds PostgreSQL integration coverage for direct insert into a published template, ownership reassignment, update/delete after publication, insertion after publication, and insertion after retirement. It also updates the existing fixture to create items in draft before publishing the template. Migration application, Go integration tests, `go vet`, Web checks, and Browser E2E with the real Go API and PostgreSQL all passed on the exact PR head before merge.

### Boundary

This migration protects template-item integrity; it does not implement period closure, alter period authorization, or establish production database privilege guarantees. Its rollback restores the pre-00052 item trigger behavior and therefore reintroduces the previously identified direct-insert/ownership gap. Treat rollback as a security-relevant schema rollback requiring explicit approval and compensating controls, not as a routine neutral downgrade.

No API route, permission, UI, production infrastructure, or historical data change is included.

## Update — 23 Desember 2026: rekonsiliasi writer-lock dan cashbook

**Baseline:** `main` after PR #304, commit `9ea971f7c7c95a37dc3b49a42e9a0890c0ee4715`. This update supersedes earlier audit snapshots in this document where they describe writer locks or cashbook posting as outstanding. Historical findings below remain useful as records of the state at the time they were written; they are not current-state claims where this update differs.

### Current period-first writer status

- Operations Proker, workflow, task, activity/rundown/needs, milestone/dependency, issue, committee, and project-role mutation families have period-first locking and PostgreSQL concurrency coverage in the merged implementation waves. The per-handler helper remains `operations.lockWritablePeriod`; route-level and production-privilege audits remain separate.
- Organization role-assignment create/revoke paths use period-first locking; protected `admin`/`pembina` role provisioning remains outside ordinary assignment APIs.
- Finance budget and fund-request mutation handlers use the shared period-first lock before child-row locks and writes. This does not mean fund-request disbursement posts a cashbook ledger transaction.
- Evidence creation, upload-session creation, upload confirmation, and finalization use period-first locking. The only approved post-closure scanner exception is completion of a terminal verdict for an already-started, token-bound finalization lease, with immutable scanner audit identity.
- Migration `00047_period_archive_is_final.sql` already prevents transitions out of `archived`; migration `00052_checklist_template_items_immutable.sql` protects published/retired checklist template items. Neither migration implements an authenticated period-close lifecycle or trusted Pembina authorization.
- These source and test findings do not prove production database grants, ownership, trigger-disable privileges, SECURITY DEFINER safety, external processes, or operator scripts. Those remain unverified until the production provider/database is selected.

### Cashbook correction

- Cashbook transaction and event tables remain append-only, and current HTTP routes expose read/history only.
- The current `disburseFundRequest` handler changes the fund-request lifecycle and writes its domain event/audit; it does **not** insert a cashbook ledger row. There is no identified cashbook posting HTTP route or worker in the inspected repository.
- Do not state or imply that fund-request disbursement posts cashbook. Keep ledger posting gated until the source-to-ledger contract (including account code, transaction time, source identity, amount, reversal/idempotency semantics), authorization matrix, and operational readiness are approved.

### Closure and historical-read gates remain open

- No dedicated period close route/UI or authoritative `closed_at`/`closed_by` lifecycle has been implemented. Archived finality is a guard, not a closure workflow.
- Trusted, persisted Pembina authority bound to the exact period has not been established. The public `PB` identity/display code is not authorization provenance. Do not broaden permissions or infer authority from it.
- Historical reads remain subject to existing authorization and data scope. Current-period read endpoints must not be repurposed as archive readers or widened to expose unrelated archived records.
- Closure remains unimplemented until the authorized actor proof, writer inventory, lock ordering, immutable audit, and narrowly scoped historical-read behavior are complete. No production deployment assumptions are introduced.

## Addendum — delegation service and handler-factory reconciliation (23 December 2026)

This addendum supersedes the older “Delegation lifecycle audit” statements in this file that say no production delegation service exists. Those statements were accurate for an earlier source snapshot but are no longer current.

### Current checked-in implementation

- `apps/api/internal/authz/delegations.go` contains `DelegationService` with `Create`, `Amend`, and `Revoke`. Create locks and validates the active grant period before inserting the grant and its creation event/audit. Amend and revoke resolve the immutable `grant_period_id`, lock that period before the delegation row, require the authenticated actor to be the original grantor, and append revision/lifecycle events with audit in the transaction.
- `apps/api/internal/authz/delegation_http.go` contains authenticated handler factories for create/amend/revoke. `apps/api/internal/authz/delegation_read_http.go` contains read/history/export handler factories. Factories are not equivalent to router registration.
- `apps/api/internal/authz/assignment_http.go` registers role-assignment routes only. The delegation management and history/export factories are deliberately not registered in the production router. No UI route is enabled by this implementation.
- `access.delegation.manage` remains non-delegable and has no role-permission grant. Do not enable it, register the factories, or expose UI until the production database actor/trust boundary, direct-DML denial, least-privilege runtime principal, and all production enablement checks are verified.
- The policy approval for Ketua-only delegation management does not itself establish the production actor channel or authorize Pembina, Admin, Wakil, or any other role to manage delegations.

### Database lifecycle corrections

- Migration `00043_require_delegation_creation_event.sql` adds a deferred constraint requiring a revision-1 `created` lifecycle event for a new delegation before commit. The older statement that migration 00041 leaves creation without a mandatory event is superseded.
- Migration `00044_delegation_canonical_revision_snapshots.sql` enforces canonical state snapshots and same-transaction consistency across effective delegation state, permission membership, and lifecycle events. The old claim that the event ledger is not atomic with effective state is superseded for the guarded mutation paths.
- Migrations `00041`–`00046` provide grant-period binding, immutable lifecycle events, mandatory creation event, canonical revision snapshots, export audit, and bounded export audit counts. They do not prove production runtime principals cannot bypass triggers or directly forge actor identity; that remains a deployment trust-boundary gate.

No runtime behavior, schema, permission grant, route registration, UI, or production infrastructure is changed by this documentation correction.


## Current-source reconciliation — role-assignment period locking (23 December 2026)

This addendum supersedes earlier historical snapshots in this inventory that described role-assignment creation/revocation as lacking an authoritative period-first lock or left ordinary post-close revocation unresolved. The following current-main evidence was rechecked against baseline `087a610f7d5ff739bde7b0ba756462596009c22b`:

- `apps/api/internal/authz/assignments.go` (blob `a3d9633532722c3a74f192f2e8a2891f4dc1bbe3`) defines `lockWritableAssignmentPeriod`, which locks the authoritative `organization.periods` row with `FOR UPDATE` and rejects missing/archived periods.
- `AssignmentService.AssignRole` acquires that parent-period lock inside its serializable transaction before evaluating authorization and inserting the assignment/audit event.
- `AssignmentService.RevokeRoleAssignment` first resolves the immutable period identity without locking the child row, locks the authoritative period, then locks the assignment row `FOR UPDATE`, revalidates scope/status, evaluates permission, and writes the revocation plus audit event in the same transaction. This is parent-before-child lock order.
- `apps/api/internal/authz/assignments_integration_test.go` (blob `bf0126608e760af6f97e910808fd09b817a78aae`) covers archived-period create rejection, archived-period revoke rejection without changing `revoked_at`, and writer serialization while a closer holds the period row lock.
- The approved policy remains: ordinary role-assignment revocation after period closure is prohibited; no automatic emergency exception is implied. This addendum does not authorize any new provisioning workflow or alter protected Admin/Pembina boundaries.

This is a bounded source/test reconciliation, not proof that period closure itself is implemented or that every repository writer, worker, SQL principal, or production database privilege has been audited. The closure endpoint/UI, trusted period-bound Pembina provenance, complete cross-repository writer inventory, and production DB trust-boundary verification remain separate gates.


## Current-source reconciliation — member and Secretariat period-first writers (24 December 2026)

This addendum supersedes earlier historical observations in this inventory that described member mutations or Secretariat correspondence/document creation and versioning as missing an in-transaction parent-period lock. Those observations remain part of the historical audit trail, but are not the current implementation state.

### Member mutation family

Rechecked against current `main`:

- `apps/api/internal/member/mutations.go` (blob `e4a5647e65b48542de4519224f7eaace1065dca3`) defines `lockWritableMemberPeriod`, which takes `organization.periods FOR UPDATE` and rejects a missing or archived period. `lockChangeRequestWritablePeriod` resolves the request's authoritative `period_id` before acquiring that same parent lock.
- Direct member profile/number changes, direct division placement, and membership-status request submission acquire the parent period lock before locking membership/member/appointment rows.
- Change-request decision, cancellation, revision, and resubmission paths resolve and lock the request's period before locking or mutating request/membership rows. Existing submitter ownership, approval separation, active-period checks, field allowlists, event history, and audit behavior remain in place.
- `apps/api/internal/member/mutations_integration_test.go` (blob `9a2c991ae2c742badf5301c249ecba3d0ecb20da`) includes PostgreSQL coverage for archived-period rejection on member and change-request locks, writer serialization against a competing period lock, and active-period acceptance. This is source/test evidence for the member mutation family, not a claim that historical reads for archived periods have been enabled.

### Secretariat correspondence and documents

- `apps/api/internal/operations/correspondence.go` (blob `7b391ddb3baa2e711a499f98ee314e3cfe393541`) creates correspondence inside a serializable transaction after `lockWritablePeriod` has locked and validated the route-resolved period.
- `apps/api/internal/operations/documents.go` (blob `1c74e2a7def9d4849e03f2ff6f5a7c432457f0d9`) acquires `lockWritablePeriod` before creating a document and before locking a document record and inserting a new version. The document parent is then locked before version allocation/insertion.
- These findings supersede the earlier broad inventory rows that presented Secretariat writes as still awaiting period-lock implementation. They do not establish that every read route has archived-period semantics, nor do they prove production database privilege boundaries.

### Remaining boundaries

- The historical-read compatibility gap remains separate: current member history/scope resolution must not be assumed to expose archived records. Do not broaden member or Secretariat read authorization without an explicit period-scoped contract and PostgreSQL authorization tests.
- This is a bounded source/test reconciliation. It does not claim a complete repository-wide writer audit, period-close endpoint/UI, trusted period-bound Pembina provenance, production DB least-privilege verification, or deployment readiness.
- No runtime behavior, schema, permission, role grant, route registration, UI, or production infrastructure is changed by this documentation-only update.


## Operations mutation-handler source sweep — 24 December 2026

A fresh handler-level source sweep was performed against `main` at `c4310ea12c93dd6db9f681def69ca13215b97003`. It covered the registered Operations route handlers and their implementation files, including compact/minified handler declarations that are easy to miss in a line-oriented review.

### Current source finding

Every period-bound Operations mutation handler located in the following implementation files acquires the authoritative parent-period lock in its transaction, either directly through `lockWritablePeriod` or through `lockWritableProject` / `lockWritableActivity` (which resolve the parent period, lock it first, then lock and revalidate the parent resource):

- Proker lifecycle: `create.go`, `update.go`, `workflow.go`, `amendments.go`.
- Checklist and templates: `checklist.go`, `checklist_templates_admin.go`.
- Activities and child resources: `activities.go`, `milestones.go`, `tasks.go`.
- Committee and project roles: `committee.go`, `project_roles.go`.
- Issues: `issues.go` (`createProkerIssue` and `updateProkerIssue` both call `lockWritableProject`; this source is compactly formatted and must be included in automated/manual sweeps).
- Secretariat: `correspondence.go`, `documents.go`.
- Finance: `finance_budget.go` and `finance_fund_request.go`.

Read-only handlers and scope resolvers are not counted as mutation handlers. The finance cashbook HTTP file is read-only. The current fund-request disbursement handler changes the request status and writes its workflow/audit events, but it does **not** insert a cashbook ledger row; the API-level source-to-ledger posting integration remains unimplemented and must not be represented as complete.

### Lock order confirmed in helpers

- `period_lock.go:18-33`: `lockWritablePeriod` obtains `organization.periods FOR UPDATE` and rejects archived/missing periods.
- `period_lock.go:35-44`: `lockWritableProject` resolves the Proker period, locks the period, then locks/revalidates the Proker.
- `period_lock.go:46-59`: `lockWritableActivity` resolves the activity's period/project, locks the period, then the Proker, then the activity.
- Finance budget and fund-request mutation methods start serializable transactions and call `lockWritablePeriod` before locking the finance document/request row.
- Issue create/update call `lockWritableProject` before validating and mutating issue state.

### Existing PostgreSQL concurrency evidence

- `period_lock_integration_test.go`: a writer blocked behind the parent period lock resumes with archived-period rejection after archival commits.
- `project_period_lock_integration_test.go`: project writer uses the same parent-first lock and rejects after closure wins.
- `activity_period_lock_integration_test.go`: activity writer uses period → Proker → activity order and rejects after closure wins.
- `member/mutations_integration_test.go`: PR #509 is merged; its PostgreSQL race test proves a member writer blocked behind archival resumes with archived-period rejection.

### Remaining evidence gaps — do not overstate this finding

This source sweep confirms the period-lock call path for the Operations mutation handlers reviewed. It does **not** prove that every route has a dedicated end-to-end archived-period test, nor does it cover every non-Operations package, database trigger, SQL principal, scheduled/background worker, or production database privilege. In particular:

1. Endpoint-level PostgreSQL close-vs-write coverage now exists for Finance `createBudgetPlan` (PR #520) and `createFundRequest` (PR #521). Both tests prove the HTTP writer waits behind the authoritative parent-period lock, archival commits first, the request fails closed (409 conflict or 503 serialization failure), and no business/event/audit side effects are written. This is representative create-path evidence, not exhaustive route coverage. Remaining Finance transitions still need endpoint-level tests: budget revision/line create-update-delete/submit-review-decision and fund-request update-submit-review-decision-verify-disburse-cancel.
2. Complete separate sweeps for any background worker and non-Operations writer not listed above.
3. Verify trigger/function lock ordering and database grants against the selected production infrastructure; that infrastructure is still unselected.
4. Preserve the approved rule that archived periods are final and cannot be reopened; this audit grants no new permissions or emergency exception.

No runtime behavior, schema, authorization, permissions, role grants, UI, or production infrastructure is changed by this documentation-only reconciliation.


## Update — 24 December 2026: Finance endpoint close-vs-write evidence (PR #520 and #521)

Two real-PostgreSQL HTTP-handler tests now exercise the critical Finance create paths against period archival:

- `TestBudgetPlanCreationSerializesWithPeriodArchival` proves `POST /api/v1/operations/periods/{periodID}/budgets` waits for the parent-period lock, then fails closed after archival commits. It asserts no budget plan, revision, budget event, or audit event is created.
- `TestFundRequestCreationSerializesWithPeriodArchival` proves `POST /api/v1/operations/periods/{periodID}/fund-requests` waits for the same lock, then fails closed after archival commits. It asserts no additional fund request, workflow event, or audit event is created.

Both tests accept HTTP 409 conflict or HTTP 503 when PostgreSQL aborts the serializable transaction after the concurrent archive; neither permits a successful business write. They are integration evidence for the create paths only. Do not extrapolate this coverage to all budget/fund-request transitions, database-side direct writers, background workers, or production DB privilege enforcement.


## Addendum — current period-first and Finance writer reconciliation (25 December 2026)

Earlier sections above record findings at their historical review baselines. The following merged implementation updates supersede those findings where the old text described a missing period-first lock or missing ledger posting:

| Writer family | Current main evidence | Current status |
|---|---|---|
| Member/membership mutations | PR #214; current member mutation handlers use the shared period-first lock before child rows. | Implemented at the reviewed handler family; continue full writer/trigger audit. |
| Organization role assignment create/revoke | PR #215; current assignment service participates in period-first locking. | Implemented at the reviewed create/revoke paths; production DB privilege proof remains separate. |
| Finance budget/fund request | PR #217; finance_budget.go and finance_fund_request.go call lockWritablePeriod before business-row locks/writes. | Implemented at the reviewed mutation handlers. |
| Evidence metadata/session/upload/finalization | PR #218; evidenceupload/handler.go calls lockWritableEvidencePeriod before user-initiated state changes; finalization lease exception remains token-bound. | Implemented at the reviewed evidence application paths; scanner terminal completion remains the narrow system-security exception. |
| Operations writer families | Current period-first matrix above records lockWritableProject/lockWritableActivity for the reviewed Proker, activity, checklist, committee, task, milestone, issue, amendment, and template paths. | Implemented at the reviewed handlers; no claim that every direct SQL/production writer has been exhaustively proven. |
| Fund Request → Cashbook disbursement | PR #523; disburseFundRequest acquires the writable period lock, uses a serializable transaction, changes request status, inserts exactly one linked Cashbook outflow, and writes Cashbook/Fund Request/audit events before commit. | Internal ledger posting is implemented and integration-tested; it is not an external bank transfer. Concurrent duplicate and fault-injection rollback tests remain follow-up work. |

### Important database/application boundary

- Migrations/triggers 00034, 00038, and 00040 still provide append-only/source/state guards and may lock source request rows, but they do not independently prove the production caller's effective privileges or universally acquire the parent period lock for arbitrary direct SQL.
- The application transaction is the current period-first enforcement boundary for the reviewed routes. Production API/migration/scanner role separation, table ownership, trigger-disable/bypass resistance, and direct SQL writer inventory remain unverified until checked against the target production environment.
- The historical statements in sections 3.5, 5.x, and the PR #217 update that say evidence routes lack period-first locking are superseded by PR #218 and the current handler/test evidence. The historical statements that Fund Request disbursement does not create a Cashbook ledger row are superseded by PR #523.
- Period-close runtime is still gated: trusted persisted Pembina provenance tied to the target period, approved close authority, explicit archived-period historical-read boundaries, full cross-package writer/trigger inventory, close-vs-writer tests, and production privilege proof must be complete first.

## Update — 25 Desember 2026: Cashbook disbursement currency guard

- Migration `00055_finance_cashbook_disbursement_currency_guard.sql` extends the existing `finance.guard_cashbook_transaction` trigger. For `fund_disbursement`, it now reads the linked Fund Request and its budget revision and rejects any Cashbook currency mismatch, while retaining completed-request and exact-amount checks.
- The guard is database-enforced so direct SQL cannot post a ledger row in a different currency from its approved source revision. It does not introduce a supported-currency allowlist, account-code policy, or production role grant.
- PostgreSQL integration regression in `finance_fund_request_disbursement_integration_test.go` attempts an IDR Cashbook row for a USD budget request and verifies rejection inside a savepoint, restoring the request to its prior verified state. Merge/acceptance remains gated on exact-head CI.


## Update — 26 Desember 2026: terminal evidence scanner outcome after archival

- The current `apps/api/internal/evidenceupload/handler.go` uses the authoritative period row lock before finalization-session locks. The exact pre-archive lease is persisted with `finalization_started_at` and a token.
- `finishFinalization` now permits the exact still-current lease to persist a terminal scanner rejection after the period is archived, but only when the session remains `finalizing`, the token matches, and the persisted start timestamp is present. The state transition and audit event remain in the same serializable transaction.
- `releaseFinalizationLease` remains writable-period-only. It cannot clear the lease and return the session to `uploaded` after archival; no post-archive retry, new upload, new evidence row, or new finalization lease is enabled.
- PostgreSQL integration coverage in `finalization_lease_takeover_integration_test.go` verifies the post-archive release denial and successful audited terminal rejection for the exact in-flight lease. This is narrow scanner-completion coverage, not a period-close command or a proof of production database privileges.


## Addendum — 26 Desember 2026: Cashbook adjustment route (PR #614 merged)

The `POST /api/v1/operations/periods/{periodID}/cashbook/adjustments` handler uses the existing `finance.cashbook.adjust` permission and calls `lockWritablePeriod` before inserting its append-only adjustment row. It commits the ledger row and audit event in a serializable transaction; the existing database trigger creates the immutable Cashbook event. The route does not update/delete ledger rows, add a chart of accounts, or introduce a double-entry journal model. PostgreSQL integration tests cover atomic ledger/event/audit persistence, idempotency, invalid direction/reason, archived-period rejection, and close-vs-adjustment concurrency; Browser E2E verifies the adjustment UI. PR #614 exact-head run `51834427832` and post-merge run `51835170482` both passed 3/3. Merge commit: `4dcdff676113fdd592ff96cdba4bae1c1dc9c7c7`.


## Implementation update — close command

The initial close command is now implemented on `feat/period-closeout-lifecycle` at `POST /api/v1/organization/periods/{periodID}/close`, with `GET /api/v1/organization/periods/closable` for the authorized UI. It uses `organization.period.close`, granted only to `ketua_osis` and `pembina`, and takes the organization period row lock before performing the transition. Migration `00057` adds paired immutable closure metadata and preserves legacy archived rows with unknown close dates. The API and UI do not claim that all period-bound writers have been audited or that all pending work can be processed after close. The remaining route families and background writers in this inventory must still be checked and tested for consistent period-first locking before period closeout is treated as fully accepted.


## Source-level writer inventory — 26 December 2026

A targeted repository pass inspected the production Go transaction entrypoints returned by searches for `BeginTx(`, plus the API command entrypoint and the period-bound SQL helpers. This is a bounded source inventory; it does not establish the absence of unindexed dynamic SQL, external scripts, DBA activity, or production privilege bypass.

| Writer family | Current source-level enforcement observed | Residual verification |
|---|---|---|
| Operations: Proker create/update/workflow/tasks/checklist, committee, milestones, roles, activities, issues, amendments | Creation/update handlers use `lockWritablePeriod`, `lockWritableProject`, or `lockWritableActivity`; helpers resolve the persisted parent period and lock it before the Proker/activity/child row. | Keep endpoint-by-endpoint close-vs-write tests for each distinct mutation family and review every new route against the helper. |
| Checklist template instantiation | `apps/api/internal/operations/checklist_templates.go` calls `operations.instantiate_proker_checklist_template`; migration `00048` locks the persisted Proker period before Proker/template/item locks. | Retain PostgreSQL concurrency tests and include future function changes in the lock-order audit. |
| Finance budget, Fund Request, Cashbook, Finance report snapshots, correspondence, documents | Mutating transactions in `finance_budget.go`, `finance_fund_request.go`, `finance_cashbook.go`, `finance_reports.go`, `correspondence.go`, and `documents.go` use `lockWritablePeriod` before document/ledger writes. | Existing route-level concurrency coverage is not uniform across every transition; map each mutation to its specific test rather than infer coverage from a shared helper. |
| Member directory and change requests | `mutations.go` uses `lockWritableMemberPeriod` for member mutations and `lockChangeRequestWritablePeriod` for submit/review/revise/cancel/resubmit paths; the latter resolves the request's persisted period before locking it. | Preserve the explicit archived-history read exceptions; add concurrency tests for any newly introduced mutation subtype. |
| Role assignments | `authz/assignments.go` uses `lockWritableAssignmentPeriod` before assignment insert/revoke row locks. | Production runtime role ownership/privileges remain unverified. |
| Ketua-to-Wakil delegations | Create locks the trusted grant period; amend/revoke resolve immutable `grant_period_id`, lock that period, then lock the delegation row. Database lifecycle triggers independently validate the grant-period event. | Preserve legacy NULL-period rows as non-authorizing; production DB privilege proof remains separate. |
| Finance evidence upload/finalization | New evidence/session creation, upload completion, lease acquisition, and pre-scan terminal failure use `lockWritableEvidencePeriod`. Finalization completion locks the period before session/request/evidence rows; only the exact already-started finalization lease can complete its terminal scanner verdict after archival. | Verify provider-specific object reconciliation, actual scanner deployment, and the narrow in-flight exception in production once infrastructure is selected. |
| Read-only report/export transactions | Some report/export paths use a transaction for consistent reads but do not mutate period-bound state. | Do not classify read-only snapshots as missing writer locks; preserve exact period scoping and no-store behavior. |

### Runtime command and background-process check

- `apps/api/cmd/api/main.go` starts the HTTP listener goroutine and graceful shutdown; this source has no scheduled period-bound writer or long-running background worker registration.
- The evidence scanner is invoked synchronously by the authenticated upload-finalization request path; it is not a separate scanner worker process in the current API entrypoint.
- `apps/api/cmd/migrate` and `apps/api/cmd/e2e-seed` are separate one-shot CLI entrypoints, not background workers registered by the API process. The E2E seeder checks `current_database()` and refuses to write unless the database name ends in `_test`; the migration CLI accepts explicit `up/status/version/down` commands against its configured `DATABASE_URL`. Operational invocation permissions and migration-operator controls still need deployment review.
- Repository source inspection cannot prove that no external scheduler, manual SQL operator, one-off script, or separately deployed process exists outside the checked-in API entrypoint.

### Audit disposition

The reviewed production API writer families show explicit period-first locking or a database function that acquires that lock; this pass did not establish a new missing API lock in the inspected transaction files. It is **not** sufficient to mark OWB-243 or OWB-244 PASS: complete route-level concurrency coverage, all remaining trigger/function paths, external writer inventory, and actual production DB ownership/privilege evidence remain separate gates.

## Database lifecycle guard update — PR #621 (26 December 2026)

PR #621 is merged at `9bc7a6d9d34220919a8d7e3f93cad7a68fdd66f1`. Migration `00059_reject_archived_period_insert.sql` adds a `BEFORE INSERT` trigger on `organization.periods` and rejects a new row if its status is `archived` or either closure metadata field is populated. This prevents a caller with direct INSERT access from bypassing the authenticated close command by creating an already-archived row with forged-looking metadata.

The guard deliberately does not rewrite or reject pre-existing legacy archived rows with unknown closure metadata. New period rows must be created without closure metadata; archival continues to require the active-to-archived UPDATE path enforced by migration `00058`, with immutable close metadata and finality from `00057`.

PostgreSQL integration coverage attempts direct archived INSERT both without metadata and with `closed_at`/`closed_by`, asserts the lifecycle-trigger error is the reason for rejection, and confirms no row persisted. Existing test fixtures that previously inserted archived rows directly now create a draft and use the lifecycle helper to reach archived state. Exact-head CI `51843848076` passed all three jobs including real-API Browser E2E.

**Remaining boundary:** migrations and integration tests prove the trigger behavior in CI, not effective production role grants, table ownership, superuser/owner bypass resistance, or the absence of external SQL writers. Those remain explicit deployment/security acceptance gates. No new role grant, provider, or operational assumption is introduced.


## Update — 26 December 2026: archived period DELETE/TRUNCATE finality (PR #624)

- Migration `00060_reject_archived_period_delete.sql` adds a `BEFORE DELETE FOR EACH ROW` trigger that rejects deletion when `OLD.status='archived'`. This covers archived periods even when no child row currently references the period and therefore no foreign-key `ON DELETE RESTRICT` would fire.
- PostgreSQL `TRUNCATE` does not fire row-level DELETE triggers, so migration `00060` adds a separate `BEFORE TRUNCATE FOR EACH STATEMENT` trigger. It rejects the statement when at least one archived period exists; this also blocks `TRUNCATE ... CASCADE` initiated against `organization.periods`.
- Integration tests directly archive a fixture period with paired closure metadata, attempt DELETE and TRUNCATE CASCADE, assert the exact lifecycle-trigger rejection messages, and verify the archived row and both closure metadata fields remain present.
- PR #624 exact-head run `51845673180` passed all three jobs: Web, Go API/database, and real-API Browser E2E. Merge commit: `d2e8a9e5655304b6bdd9eb886cf2c3872c3a0d1d`.
- These guards assume triggers are enabled and invoked. They do not protect against table owners/superusers or principals able to disable triggers, alter schema, or bypass normal PostgreSQL trigger execution; actual production ownership/grants remain unverified.


## Current concurrency evidence — PR #642 (26 December 2026)

- `postCashbookIncome` and `postCashbookReversal` both acquire `lockWritablePeriod` inside their serializable write transaction before inserting ledger/reversal rows or writing audit history.
- PostgreSQL integration tests use the real HTTP routes. They hold the same period row lock as closure, verify the handler is waiting, commit the archived transition, and assert the waiting writer receives HTTP 409 with no ledger/reversal row and no audit event.
- PostgreSQL SQLSTATE `40001` is now translated to `409 Conflict` by `writeWritablePeriodLockError`; unrelated database failures continue to map to 503. This avoids reporting a close-won lifecycle race as a generic service outage.
- PR #642 exact-head CI run `51852438867` passed Web, Go API/database, and real-API Browser E2E (3/3); merge commit `e114c183c8a4b1206057c46a251b94f321b0b36c`.
- This is evidence for two Cashbook writer families only. It does not close the route/worker inventory, prove other module writers, or establish production trigger/ownership/privilege resistance. OWB-243 and OWB-251 remain UNVERIFIED until the broader family matrix is proven.


## Addendum — 26 Desember 2026: serialization conflict response for period-bound writers

- PR #642 sebelumnya menambahkan pemetaan SQLSTATE PostgreSQL `40001` menjadi HTTP `409 Conflict` untuk Cashbook Operations write paths yang diuji.
- PR #644 (MERGED; merge commit `6a89575cfd0d81ae00dff07a7d5dc8215895bef8`; exact-head CI `51853541428` SUCCESS 3/3) menambahkan pemetaan yang sama pada member mutations dan evidence-upload period lock. Unit tests memastikan `40001` menghasilkan 409 dan error database generik tetap 503.
- PR #645 (MERGED; merge commit `b12888ca8c581b071cfe4ca75b828d125b179159`; exact-head CI `51853668582` SUCCESS 3/3) menambahkan pemetaan pada role-assignment period lock; test memastikan domain error menjadi HTTP 409 dan error database generik tetap terbungkus/terpropagasi.
- Hasilnya: response contract untuk serialization conflict kini konsisten pada jalur Cashbook yang diuji (#642), member mutations, evidence upload (#644), dan role-assignment create/revoke lock (#645). Error selain SQLSTATE `40001` tidak disamarkan sebagai konflik periode.
- **Batas bukti penting:** unit/error-mapper tests tidak membuktikan semua mutating endpoint, worker, trigger, retry loop, atau direct SQL sudah memakai lock order yang sama. Tidak ada klaim bahwa inventory writer lengkap atau production least-privilege sudah selesai. Lanjutkan audit per write family dan uji PostgreSQL concurrency untuk setiap keluarga yang belum terbukti.


## Current concurrency evidence — PR #647 (26 December 2026)

- `AssignRole` and `RevokeRoleAssignment` each have deterministic PostgreSQL service-level close-wins tests in `apps/api/internal/authz/assignments_integration_test.go`.
- The test holds the authoritative period row lock in the closer transaction, verifies the service call is waiting on that lock, commits archival first, and asserts the service returns `ErrAssignmentPeriodUnavailable`.
- Create asserts no assignment row and no `authz.role_assignment.created` audit row; revoke asserts the assignment remains unrevoked and no `authz.role_assignment.revoked` audit row exists.
- PR #647 exact-head CI `51855005482` passed all 3 jobs; merge commit `0351f1ac1862b4c117083fb339b2536a5bffd8eb`.
- This closes the specific service-level concurrency gap previously recorded for role-assignment create/revoke. It is not an HTTP handler test. Evidence upload/session/finalization route races and full Operations/Finance route-to-test matrix remain open.


## Evidence upload close-wins coverage — PR #649 (26 December 2026)

- PR #649 is merged as `424269540262a9101491e02d1eb5baf8a9055abd`; exact-head run `51857304540` passed Web, Go API/database, and Browser E2E (3/3).
- The PR adds PostgreSQL-backed race coverage for authenticated upload-session creation and upload-content handling. The upload-content race holds the authoritative period row lock, proves the HTTP writer is waiting, commits archival first, and asserts the losing request returns conflict without issuing the object-storage PUT, changing session state, or writing a success audit.
- The added fixture also checks that no new session or success audit survives a losing creation request.
- PR #650 maps terminal expiry/rejection and finalization lease-release errors through `writeEvidencePeriodLockError`; exact-head CI `51856624385` passed 3/3. Archived/serialization conflicts are 409; unrelated DB failures remain 503.
- **Still not proven:** close-vs-confirmUploaded route race; finalization lease acquisition race; each finalization terminal transition; exact in-flight scanner lease completion exception; external orphan reconciliation when storage write precedes a later DB conflict. Keep these as separate evidence items.
- Do not infer that every evidence route is race-safe from these selected tests. The scanner completion exception remains narrowly limited to an already-acquired in-flight lease and must not authorize new uploads or lease acquisition after closure.


## Confirm-upload and finalization lease close-wins coverage — PR #652 (26 December 2026)

- PR #652 merged as `d7d6da5f6552414d034a4d3f4c9db31a7147f162`; exact-head CI run `51924748723` passed all 3 jobs.
- The PostgreSQL-backed test drives the authenticated `uploaded` confirmation route and `finalize` route concurrently while the closer holds the authoritative period row lock. It proves both writers are queued behind the close transaction, including the transitive blocker chain.
- After archival commits first, both routes return HTTP 409. The confirmation session remains `created` with null `uploaded_at` and no success audit. The finalization session remains `uploaded` with no finalization token, lease expiry, or start timestamp, and no finalization audit. A fail-if-called scanner stub proves scan work does not start before a lease is acquired.
- This complements PR #649 upload-session creation/content tests and PR #650 conflict-response mapping. It does not prove every terminal finalization branch, orphan reconciliation for an object written before a later DB conflict, or every other writer family. Successful terminal completion for the exact pre-archive scanner lease is separately covered by PR #597/OWB-222; PR #652 does not change that exception.
- Preserve the scanner exception narrowly: only a valid lease acquired before archival may finish its terminal security processing. Closure must not authorize a new upload, confirmation, or lease acquisition.


## Finance and evidence close-wins extensions — PR #654/#655 (26 December 2026)

- PR #654 merged as `74dc65e59386abd92b903626645d8fe68a9a58a0`; exact-head CI `51926163688` passed 3/3. Two authenticated PostgreSQL-backed writers—upload-session creation and evidence-metadata creation—are started concurrently while the closer holds the authoritative period lock. Both are observed waiting (including transitive blockers); after archival commits first, both return HTTP 409. No new upload session, metadata row, or corresponding success audit survives.
- PR #655 merged as `981aa7de9d1e85d157a3e5032f9f0ece4f05f8f1`; exact-head CI `51927731988` passed 3/3. Existing close-race tests for Budget Plan creation, Fund Request creation, and Cashbook adjustment now require HTTP 409 when archival wins; generic 503 is no longer accepted as a passing result. This tightens the externally observable contract but does not add new route coverage.
- The two PRs do not close the full Operations/Finance writer matrix, every evidence finalization transition, external object orphan reconciliation, workers/direct SQL, or production effective grants/ownership. Preserve OWB-243 as UNVERIFIED.


## Operations create-route race evidence — PR #657–#659 (26 December 2026)

- PR #657 adds a PostgreSQL-backed real-HTTP race for `POST /api/v1/operations/prokers`. A draft period row is locked by the closer; the create request is observed waiting; archival commits first; the route returns 409 and leaves no project or success audit. Merged as `f57e45ceddea64cecf7a4698f905af835febdd55`; post-merge CI run `51930073428` passed 3/3.
- PR #658 adds equivalent coverage for `POST /api/v1/operations/prokers/{prokerID}/activities`. It requires HTTP 409 and no activity row, activity event, or audit event. The fixture first marks its Proker approved, matching the route's business precondition. Merged as `9ca70521d36cbc2ba176a41356d1f17b1c47e44f`; exact-head CI passed 3/3.
- PR #659 races `POST .../activities/{activityID}/needs` and `POST .../activities/{activityID}/rundown` together against archival. Both writers must be observed waiting on the parent-period lock; both return 409; no need/rundown row, activity event, or success audit remains. The fixture uses an approved Proker. Merged as `11bda546ab03cf6a2e6af184161d100af45aa8b6`; exact-head CI passed 3/3.
- These tests establish only the named HTTP routes and side effects. They do not prove activity/need/rundown updates, task and milestone writers, issue/committee/document/correspondence writers, workers/direct SQL, or external side effects.
- PR #660 is a separate issue-creation close-wins test and remains unverified until its exact-head CI completes.


## Addendum — 26 December 2026: Operations and Secretariat close-wins tests (#657–#664)

- PR #657 proves the authenticated Proker creation route returns 409 and leaves no Proker or success audit when period archival wins; exact-head CI passed 3/3.
- PR #658 proves activity creation close-wins against the authoritative period lock. The fixture uses an approved Proker, and the losing request leaves no activity, event, or audit row; exact-head CI passed 3/3.
- PR #659 races activity need and rundown creation against close. Both requests are observed waiting, return 409 after archival commits, and leave no need/rundown rows, events, or success audit; exact-head CI passed 3/3.
- PR #660 proves Issue creation close-wins; PR #662 proves Issue update close-wins and preserves issue/history/audit state when close wins. Both exact-head CI runs passed 3/3.
- PR #663 adds authenticated real-HTTP tests for document creation and correspondence registration. Both wait on the authoritative period lock, return 409 after close commits, and leave no document/correspondence/history/audit side effects. Exact-head CI run `51931542901` passed all 3 jobs; merge commit `f49d2e204b80feb35575090f34ab4860ebdb78b0`.
- PR #664 adds the document-version creation close-wins test against a pre-existing document. Exact-head CI run `51932104514` passed all three jobs; it was merged as `d795e0f51dd01de9a2eb6b442deae277a0a5a5a8`.
- These additions do not prove update routes for activities, needs, rundowns, milestones/dependencies, tasks, committee/roles, Proker workflow/amendments, every document-version branch, workers/direct SQL, external side effects, or production effective privileges. OWB-243 remains UNVERIFIED.

## Addendum — 26 December 2026: Operations close-wins expansion (#665–#670)

- PR #665 reconciles the project progress and period-close inventory after the preceding #657–#664 batch.
- PR #666 adds three PostgreSQL-backed real-HTTP races: milestone update, dependency creation, and milestone reorder. Each writer is observed waiting on the authoritative period lock; archival commits first; the route returns HTTP 409; the original milestone/dependency state and success-audit history remain unchanged.
- PR #667 adds Task update close-wins coverage; PR #668 adds Task creation close-wins coverage. Both assert HTTP 409 after archival wins and no task mutation/creation, task event, or success audit.
- PR #669 adds Activity update close-wins coverage. It asserts HTTP 409 and preserves the activity fields, activity event history, and audit history when archival wins.
- PR #670 adds Committee Section creation close-wins coverage. It asserts HTTP 409 and no committee section, committee event, or success audit after archival wins.
- Exact-head CI passed all three required checks (Web, Go API/database, Browser E2E with PostgreSQL) for #668 (`51933478171`), #669 (`51933618094`), and #670 (`51933702982`). PRs #665–#670 are merged.
- These tests are limited to the named route and fixture/side effects. They do not prove every update/delete/transition route, external side effect, worker outside the API entrypoint, direct SQL/DBA path, or production effective role/ownership boundary. Keep OWB-243 UNVERIFIED until its complete acceptance scope is evidenced.
- No runtime policy, permission grant, schema, finance/accounting policy, or production provider decision is introduced by this test/documentation batch.


## Addendum — 26 December 2026: Operations close-wins expansion (#671–#676)

- #672: Activity need and rundown updates; both concurrent writers wait on the period lock and return 409 after archival wins, with no mutation/event/audit side effects.
- #673: Committee Member assignment and end-membership; both return 409 and leave no membership/event/audit side effects.
- #674: Proker role assignment and end-role; both return 409 and leave no role/event/audit side effects.
- #675: Proker checklist item create/update; both return 409, no create/update event or success audit, existing item unchanged.
- #676: Proker update and submit; both return 409, Proker state/version/workflow/audit unchanged.
- #671 reconciles earlier inventory and progress documentation. PRs #671–#676 are merged; exact-head CI for each code/test PR passed all three required jobs.
- Evidence is limited to the named handlers and test fixtures. Remaining writer families, background workers, direct SQL/DBA access, external effects, and production effective privileges remain outside this proof. OWB-243 remains UNVERIFIED.


## Addendum — 26 December 2026: Checklist-template close-wins expansion (#677)

- PR #677 covers five period-scoped checklist-template routes: template creation, item creation, item update, template publish, and version creation.
- All five real-HTTP PostgreSQL writers are observed waiting on the authoritative period lock. When archival commits first, all five return HTTP 409; template status, item data/counts, version history, and success-audit history remain unchanged.
- Exact-head workflow run `51936786650` passed all three required jobs (Web, Go API/database, Browser E2E with PostgreSQL). Merged as `f4227112e675c33bd651b1505ae580c371bd8a0a`.
- Evidence is limited to these five handlers and fixture. Remaining writer routes, workers, direct SQL/DBA paths, external effects, and production effective privileges remain outside proof. OWB-243 remains UNVERIFIED.
