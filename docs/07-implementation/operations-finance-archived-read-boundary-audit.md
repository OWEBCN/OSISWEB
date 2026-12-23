# Operations and Finance Archived-Period Read Boundary Audit

**Status:** bounded source audit; documentation only.  
**Baseline:** `main` after PR #230.  
**Related audit:** `archived-period-historical-read-boundary-audit.md` (member, evidence download, and authorization core).  
**Purpose:** record the read boundaries in additional Operations/Secretariat and Finance handlers. This audit does not grant archive access or change runtime behavior.

## Findings

### 1. Secretariat documents

Inspected `apps/api/internal/operations/documents.go` and route registration in `operations/http.go`.

- `GET /api/v1/operations/periods/{periodID}/documents` requires `secretariat.documents.read` and a server-resolved period scope.
- `listDocuments` filters `document_records.period_id` to the exact resolved period and joins versions by document ID.
- The list query does not itself require `organization.periods.status='active'`.
- Document creation/version routes are separate manage operations; a read route is not authority to mutate.

Conclusion: document listing is period-keyed and structurally does not exclude archived periods in its query. Actual visibility remains dependent on `secretariat.documents.read` and exact period-scope authorization. Do not infer that every role can read archived documents.

### 2. Finance budget read handlers

Inspected `apps/api/internal/operations/finance_budget.go`.

- Budget-plan listing requires a `ScopePeriod` from authorization context and filters `budget_plans.period_id` to that exact period.
- Revision listing filters by both `budget_plan_id` and `period_id`.
- Budget-line listing joins the selected revision and filters its exact `period_id`.
- Budget-event listing joins the revision and filters both revision ID and event period ID.
- These list queries do not themselves include an active-period predicate. Mutation handlers are separate and use writable-period locking/validation.

Conclusion: these are period-explicit read projections, but their archive visibility is controlled by the permission attached at route registration and the authorization evaluator. Preserve exact period joins and never reuse a read permission for writes.

### 3. Finance fund-request read handlers

Inspected `apps/api/internal/operations/finance_fund_request.go` and route registration in `operations/http.go`.

- `fundRequestPeriod` accepts only a server-resolved `ScopePeriod` with a valid period UUID; it does not independently query or require active status.
- Fund-request listing filters by the resolved period ID.
- Fund-request event history filters by both request ID and period ID.
- The history route requires `finance.fund_request.read`.
- The list/history SQL shown in these handlers does not itself exclude archived periods. This does not establish the permission outcome for every actor.

Conclusion: retain exact period binding and `finance.fund_request.read`; do not add a broad global finance archive permission. Verify archived access per role and assignment scope with PostgreSQL integration tests.

### 4. Operations issue history and eligible-member lookup

Inspected `apps/api/internal/operations/issues.go`.

- The issue eligible-member handler resolves a project scope, derives the period from the persisted Proker row, then selects active memberships within that period.
- The issue history handler first verifies the issue belongs to the resolved project, then reads events by issue ID. The project-to-period binding and the authorization route remain material to the effective scope.
- The issue-history event query itself does not join period status.

Conclusion: this is project-bound history, not a free-standing archive search. Do not expose it by accepting arbitrary period/project/issue IDs without server-side relationship verification and the existing permission.

### 5. Secretariat dashboard

Inspected `apps/api/internal/operations/secretariat_dashboard.go`.

- The dashboard requires a server-resolved `ScopePeriod` and all visible aggregates are queried against that scope's period.
- The dashboard query does not itself enforce `status='active'` on the period.
- It is a period-specific operational projection, not evidence that archived periods should be exposed through a general historical dashboard.

Conclusion: preserve the exact scoped query and permission. Decide separately whether a dashboard is intended to remain available after closure; do not infer that product policy from the absence of an active-status predicate.

## Required constraints and tests

1. For every read route, test the exact permission, scope type, persisted parent-to-period relationship, and role-specific evaluator predicates. A route's lack of an active-status SQL predicate is not sufficient evidence of authorization.
2. Test same-period access, unrelated-period substitution, cross-project/request/revision/document substitution, revoked/expired assignments, and global assignments only where explicitly supported.
3. Keep archive history read-only. All write routes must continue to use their existing writable-period checks and parent period-first lock order.
4. Preserve no-store/private handling for sensitive financial and document responses, existing audit events, evidence clean-only rules, and append-only ledger constraints.
5. Do not infer an archive read grant for Admin, Pembina, Ketua, or other roles from role names or general operational responsibilities.

## Audit boundary

This review is limited to the named source handlers and route patterns. It is not a complete route inventory and does not establish production database grants, deployment identity, or all external/background readers. Cashbook, correspondence, other Operations/Proker history, and any remaining read endpoints still require explicit route-to-query-to-authorization review.

Documentation only: no route, UI, permission, role grant, schema, migration, or infrastructure change.
