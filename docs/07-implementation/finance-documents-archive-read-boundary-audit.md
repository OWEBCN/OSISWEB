# Finance and Secretariat Metadata: Archived-Period Read Boundary Audit

**Baseline:** `73c6de11bedf2dacc83886bb4e39509770d330db`  
**Scope:** source-level review of budget, fund-request, and Secretariat document metadata reads. Documentation only.

## 1. Budget read routes

Route registration in `apps/api/internal/operations/http.go`:
- `GET /periods/{periodID}/budgets`
- `GET /periods/{periodID}/budgets/{planID}/revisions`
- `GET /periods/{periodID}/budget-revisions/{revisionID}/lines`
- `GET /periods/{periodID}/budget-revisions/{revisionID}/history`

Each route requires `finance.budget.read` and uses `budgetPeriodScope`, which resolves the explicit path period as `ScopePeriod`.

Source predicates in `finance_budget.go`:
- Plan listing filters `budget_plans.period_id` to the exact scope period.
- Revision listing binds both `budget_plan_id` and `period_id`.
- Line listing binds the revision ID and its `period_id`.
- Event history binds the revision ID and `period_id`; it joins the revision as a parent-period consistency check.
- Budget history exposes actor user IDs and before/after JSON snapshots, so it is audit-sensitive.
- Responses use `writeOperationsJSON`; the shared writer sets `Cache-Control: no-store` and `Pragma: no-cache`. Do not duplicate per-handler cache headers unless a handler bypasses this writer.

## 2. Fund-request reads

Route registration:
- `GET /periods/{periodID}/fund-requests`
- `GET /periods/{periodID}/fund-requests/{requestID}/history`

Both require `finance.fund_request.read` and use `budgetPeriodScope`.

Source predicates in `finance_fund_request.go`:
- List query filters `fund_requests.period_id` to the exact requested period.
- History query filters by both `fund_request_id` and `period_id`.
- The handlers explicitly set `Cache-Control: no-store`.
- List/history payloads expose financial amounts, workflow actor IDs/timestamps, disbursement reference, reasons, and before/after event snapshots. These are sensitive financial/audit metadata.
- The disbursement handler changes fund-request workflow state only; this audit does not infer that it creates a cashbook transaction.

## 3. Secretariat document metadata reads

Route registration:
- `GET /periods/{periodID}/documents`
- `GET /periods/{periodID}/documents/{documentID}/versions`

Both require `secretariat.documents.read` and use `correspondencePeriodScope`.

Source predicates in `documents.go`:
- Document list filters `document_records.period_id` to the exact resolved period.
- Version list joins the parent document and requires both the requested document ID and exact parent `period_id`.
- Both handlers set `Cache-Control: no-store`.
- Version metadata includes file name, media type, byte size, checksum, note, recorder ID, and timestamp.
- These endpoints are metadata reads, not evidence that document bytes are stored or downloaded through these handlers. No private-download or object-storage guarantee is inferred here.

## 4. Authorization and archive implications

- Each route is wrapped in `RequirePermission` with a server-resolved period scope. A caller-supplied period ID is not authority by itself.
- The inspected SQL queries bind results to the exact period but do not add an active-period predicate. This is a property of the read SQL only; it is not a policy grant to browse archived periods.
- The effective role permission and persisted assignment scope still determine access. Global assignments, where present, are materially broader and must be reviewed against the permission catalog and role policy; this audit does not approve or alter them.
- Closed-period finality is unchanged. None of these GET handlers may be treated as authority for a mutation.
- Audit snapshots, actor identities, finance amounts, and disbursement references require field-level privacy review before any new archive-facing aggregate or UI is built.

## 5. Required integration coverage before expanding archive access

1. Run each route through actual authentication and `RequirePermission` middleware with PostgreSQL.
2. Verify an exact-period assignment can access only the requested period and cannot substitute a foreign plan, revision, line, request, or document ID.
3. Verify unrelated-period assignments, revoked assignments, disabled users, and roles without the specific permission are denied.
4. Verify global-role behavior only against explicitly approved grants.
5. Verify archived-period behavior separately from active executive/delegation authority; historical appointments do not revive current authority.
6. Verify event snapshots and actor fields remain scoped to their parent record and period.
7. Verify every response remains no-store and every GET is side-effect free.

## Audit boundary

This review is limited to the named handlers and route registrations at the stated baseline. It does not prove production database privileges, every permission grant, file-byte confidentiality, object-storage configuration, full repository-wide route coverage, or production readiness. No runtime code, route, permission, role grant, schema, migration, or infrastructure is changed.
