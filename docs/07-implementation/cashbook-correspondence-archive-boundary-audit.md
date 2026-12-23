# Cashbook and Correspondence Archived-Period Read Boundary Audit

**Status:** bounded source audit; documentation only.  
**Baseline:** `main` at `99897b4eeaed07a07633bcd7781580fa80bdbf6e`.  
**Related audits:** `archived-period-historical-read-boundary-audit.md` and `operations-finance-archived-read-boundary-audit.md`.  
**Purpose:** close two explicitly outstanding source-review areas: cashbook reads and correspondence history. This audit does not grant archive access or change runtime behavior.

## 1. Cashbook read routes

Inspected:
- `apps/api/internal/operations/http.go` (route registration)
- `apps/api/internal/operations/finance_cashbook.go` (read queries)

Registered GET routes:
- `GET /api/v1/operations/periods/{periodID}/cashbook`
- `GET /api/v1/operations/periods/{periodID}/cashbook/{transactionID}/history`

Both require `finance.cashbook.read` and resolve the route period through `budgetPeriodScope`.

Observed query constraints:
- Ledger listing filters `finance.cashbook_transactions.period_id` to the exact resolved period.
- Running balances partition by `account_code,currency_code`; no cross-account or cross-currency aggregation is introduced.
- Transaction history filters by both `transaction_id` and `period_id`.
- Both handlers set `Cache-Control: no-store`; the shared operations JSON writer also emits `Pragma: no-cache`.
- No active-period predicate appears in these two read queries. This means the SQL does not itself exclude an archived period; it does not establish that a given user is entitled to see it.
- The inspected route registrations are GET-only for cashbook. This bounded observation is not a claim that no other cashbook writer exists elsewhere in the repository.

## 2. Correspondence records and history

Inspected:
- `apps/api/internal/operations/http.go`
- `apps/api/internal/operations/correspondence.go`

Registered read routes:
- `GET /api/v1/operations/periods/{periodID}/correspondence`
- `GET /api/v1/operations/periods/{periodID}/correspondence/{correspondenceID}/history`

Both require `secretariat.correspondence.read` and resolve the explicit route period with `correspondencePeriodScope`.

Observed query constraints:
- Correspondence listing filters `operations.correspondence_records.period_id` to the resolved period.
- History joins events to their parent correspondence record and requires both `c.id=correspondenceID` and `c.period_id=resolvedPeriodID`; substituting an unrelated period does not match.
- Both handlers set `Cache-Control: no-store`.
- History returns actor user IDs and before/after snapshots. Treat these fields as sensitive audit data; any future archive-facing UI/API must preserve the existing permission, no-store behavior, exact parent-period binding, and a separately reviewed field/privacy policy.
- No active-period predicate appears in these read queries. This is a query property, not a grant of archived access.

## 3. Authorization implications

- Both route families pass a server-resolved `ScopePeriod` to `RequirePermission`; a path period ID is context, not authority by itself.
- The general authorization evaluator compares a period-scoped assignment to the exact period ID and also accepts global assignments where the role has the required permission. Consequently, the permission catalog and persisted assignment scope materially affect archived read visibility.
- Executive direct roles still require an active authority period and a current matching appointment. Delegation independently requires an active grant period and current grantor/delegate appointments. An archived record's historical appointment or delegation does not revive current executive authority.
- Do not infer archive access from a role name, a route lacking an active-status SQL predicate, or the existence of a historical record.
- Correspondence creation uses a writable-period lock in its transaction. The read routes must not be reused as mutation authority. The existing closed-period finality and no-reopen policy remains unchanged.

## 4. Required tests before archive-history exposure

1. Exercise each read route through real middleware and PostgreSQL, not only direct handler invocation.
2. Verify exact-period assignment and unrelated-period substitution for the same permission.
3. Verify global assignment behavior only for roles whose permission grant is explicitly approved.
4. Verify revoked, expired, disabled-account, executive-role, and delegation denials.
5. For cashbook history, prove a transaction ID from another period cannot be substituted.
6. For correspondence history, prove a correspondence ID from another period cannot be substituted and preserve actor/snapshot privacy expectations.
7. Confirm read-only requests never mutate period, ledger, correspondence, or event state.

## Audit boundary

This is a source-level review of the named cashbook and correspondence read handlers and their route registrations. It does not verify production database privileges, all cashbook writers, all document/correspondence file access, every role-to-permission grant, production deployment, or the complete Operations route inventory.

No API route, UI, permission, role grant, schema, migration, or infrastructure is changed by this document.
