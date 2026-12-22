# Period Closure Route and Mutation Inventory

**Status:** implementation-planning inventory  
**Scope:** Go API operations routes inspected on `main` after the closed-period behavior contract.  
**Purpose:** provide an auditable route-family checklist before implementing the one-way period closure lifecycle. This document does not change runtime behavior, schema, permissions, or policy.

## Approved behavior carried forward

- A period transitions once from `active` to `archived`; closure is final and cannot be reopened.
- Ketua OSIS or Pembina may close the period independently. Actor identity comes from the authenticated server session and is audited.
- Closure is not blocked by incomplete transactions, proposals, tasks, or other operational work.
- Pending work remains traceable. Corrections after closure must preserve history and must not reactivate the period.
- Ordinary mutations against a closed period are denied by default. Authorized historical reads remain available.
- No new organization permissions or role grants are implied.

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
| Cashbook | Transaction list/history | No ordinary update/delete route; append-only transaction creation is reached through finance workflow | Cashbook DB trigger protects append-only semantics, but the period-bound insertion path must still enforce open-period policy. |
| Secretariat correspondence | Correspondence list/history | Create correspondence | Period comes from route and database scope resolver. |
| Secretariat documents | Document list and versions | Create document and document version | Period comes from route; preserve document/version history. |
| Division and secretariat overview | Division list and overview | No write route in this family | Historical access policy must be considered separately; active-period-only overview may remain current-period-specific. |

## Specific source observations

- `apps/api/internal/authz/middleware.go`: permission middleware resolves scope and calls authorization service; no period-row lock or status recheck is performed there.
- `apps/api/internal/operations/tasks.go`: task create/update lock the parent Proker and check its workflow status. The inspected queries do not themselves lock and validate `organization.periods.status`.
- `apps/api/internal/operations/workflow.go`: Proker workflow transitions lock the Proker and validate workflow state; period status must be enforced in the same transaction.
- `apps/api/internal/operations/finance_budget.go`: `budgetPeriodScope` resolves a period scope from the route parameter. Finance revision/line state guards protect document lifecycle, not the parent period lifecycle.
- `apps/api/internal/operations/finance_fund_request.go`: fund-request transitions are protected by document-state and audit rules; those rules are not a substitute for checking the parent period.
- `database/migrations/00032_finance_budget_foundation.sql`: budget triggers enforce identity, editable revision states, and immutable events.
- `database/migrations/00033_finance_fund_requests.sql`: fund-request trigger enforces workflow and actor separation.
- `database/migrations/00034_finance_cashbook.sql`: cashbook trigger enforces append-only transaction semantics and source consistency.

These observations identify enforcement work; they do not by themselves prove that every endpoint is currently exploitable. Some handlers may have additional checks in helpers, SQL predicates, or database functions that must be included in the final per-handler audit.

## Required implementation inventory before coding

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
