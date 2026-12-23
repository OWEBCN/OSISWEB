# Finance and Secretariat Historical Read Boundary Audit

**Status:** bounded source audit; documentation only.  
**Baseline:** `main` after PR #230.  
**Purpose:** record cashbook, correspondence, and document-version read boundaries without changing access policy.

## Findings

### 1. Cashbook ledger and transaction history

Inspected `apps/api/internal/operations/finance_cashbook.go` and route registration in `operations/http.go`.

- Both GET routes require `finance.cashbook.read` and use the server-resolved `budgetPeriodScope`.
- Ledger listing requires a valid `ScopePeriod` and filters `finance.cashbook_transactions.period_id` to the resolved period. Running balances are calculated within account and currency partitions for that period.
- Transaction history filters on both `transaction_id` and `period_id`, and returns 404 when no matching event exists.
- Responses set `Cache-Control: no-store`.
- The read queries do not independently require period status active. The append-only ledger's write and reversal rules are separate and must remain unchanged.

Conclusion: cashbook reads are explicitly period-bound and have a dedicated read permission. Archived visibility still depends on the authorization evaluator and the caller's exact period assignment; absence of an active-status predicate is not a universal grant.

### 2. Correspondence list and event history

Inspected `apps/api/internal/operations/correspondence.go` and `operations/http.go`.

- List and history routes require `secretariat.correspondence.read`.
- `correspondencePeriodScope` takes the period UUID from the route and creates a period scope; it does not itself check that the period is active.
- The list query filters records by exact `period_id`.
- History joins events to the parent correspondence record and filters by both correspondence ID and period ID, preventing an event ID or correspondence ID from independently selecting another period's record.
- The handlers set `Cache-Control: no-store` for the list/history responses.
- Manage routes use a distinct `secretariat.correspondence.manage` permission.

Conclusion: period binding is explicit at the query layer and route authorization is distinct for read and manage. Preserve parent join and exact period filter. Do not treat route UUID validation alone as authorization.

### 3. Document records and version history

Inspected `apps/api/internal/operations/documents.go` and `operations/http.go`.

- Document list and version-history routes require `secretariat.documents.read`; create/version routes require the separate `secretariat.documents.manage`.
- Listing filters document records by exact resolved period. Version counts join on document ID.
- Version history joins versions to the parent document and filters by both document ID and period ID.
- The handlers set `Cache-Control: no-store`.
- Version listing returns metadata such as file name, media type, size, checksum, recording actor, and timestamp; this is not itself a private-file download endpoint.

Conclusion: document version metadata remains parent- and period-bound. Any future file-content retrieval must retain its own private authorization, object-key integrity, and audit requirements; metadata visibility must not imply download permission.

## Authorization and test requirements

1. Verify `budgetPeriodScope` and the authorization evaluator against persisted period assignments for each actor. Do not assume the URL's period UUID is sufficient.
2. Test same-period access, unrelated-period substitution, transaction/correspondence/document ID substitution, revoked or expired assignments, and unsupported global scopes.
3. Verify archived-period behavior separately for `finance.cashbook.read`, `secretariat.correspondence.read`, and `secretariat.documents.read`. Do not broaden these permissions or add a generic archive-read permission.
4. Preserve append-only cashbook constraints, reversal provenance, immutable event records, correspondence event history, document version history, private download boundaries, and no-store response headers.
5. Keep every mutation route separate from read routes and retain writable-period checks plus the shared period-first lock order.

## Audit boundary

This is a bounded review of the named handlers and route registrations. It does not prove all callers, external/background readers, production database grants, or runtime identity configuration. The combined historical-read inventory remains open until remaining routes and role-by-role integration coverage are reviewed.

Documentation only: no route, UI, permission, role grant, schema, migration, or infrastructure change.
