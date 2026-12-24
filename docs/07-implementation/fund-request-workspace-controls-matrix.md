# Fund Request Workspace Controls — Delivery Matrix

Status: implemented on replacement branch `feat/fund-request-workspace-controls-v3`; exact-head CI pending after fixing empty-list filtered-state rendering. This matrix records 36 acceptance units for the client-side workspace controls. The API remains the authority for period scope, permissions, workflow transitions, evidence safety, and amounts.

| # | Acceptance unit | Implementation / verification |
|---:|---|---|
| 1 | Request list remains sourced from selected period endpoint | Existing `loadRequests(periodID)` |
| 2 | Search control is visible | Real-API Browser E2E |
| 3 | Search matches purpose | Filter predicate |
| 4 | Search matches category code | Filter predicate |
| 5 | Search matches raw lifecycle status | Filter predicate |
| 6 | Search matches localized lifecycle label | Filter predicate |
| 7 | Search trims surrounding whitespace | Filter predicate |
| 8 | Search is case-insensitive using Indonesian locale | Filter predicate |
| 9 | Status filter defaults to all | Real-API Browser E2E |
| 10 | Draft status is selectable | Real-API Browser E2E |
| 11 | Submitted status is selectable | Real-API Browser E2E |
| 12 | Revision-required status is selectable | Real-API Browser E2E |
| 13 | Approved status is selectable | Real-API Browser E2E |
| 14 | Rejected status is selectable | Real-API Browser E2E |
| 15 | Cancelled status is selectable | Real-API Browser E2E |
| 16 | Verified status is selectable | Real-API Browser E2E |
| 17 | Disbursed status is selectable | Real-API Browser E2E |
| 18 | Evidence filter defaults to all | Real-API Browser E2E |
| 19 | Provided evidence is selectable | Real-API Browser E2E |
| 20 | Waiting-for-evidence is selectable | Real-API Browser E2E |
| 21 | Newest-first sort is selectable/default | Real-API Browser E2E |
| 22 | Oldest-first sort is selectable | Real-API Browser E2E |
| 23 | Largest-amount sort is selectable | Real-API Browser E2E |
| 24 | Smallest-amount sort is selectable | Real-API Browser E2E |
| 25 | Timestamp ties are deterministic by request ID | Sort comparator |
| 26 | Amount ties are deterministic by request ID | Sort comparator |
| 27 | Total count remains independent of filters | Summary projection |
| 28 | Visible count reflects active filters | Summary projection |
| 29 | Visible nominal total uses only filtered rows | Summary projection |
| 30 | Status summary counts use full period list | Summary projection |
| 31 | Empty search result has explicit message | Real-API Browser E2E |
| 32 | Reset clears search | Real-API Browser E2E |
| 33 | Reset restores all-status filter | Real-API Browser E2E |
| 34 | Reset restores all-evidence filter | Real-API Browser E2E |
| 35 | Reset restores newest-first sort | Real-API Browser E2E |
| 36 | CSV is disabled when no rows are visible | Real-API Browser E2E |

## CSV safety contract

- Export includes only currently visible/filtered rows.
- Columns are limited to purpose, category, requested amount, localized status, evidence status, and creation timestamp.
- Cells are quoted; embedded quotes are doubled.
- Formula-leading values are prefixed with an apostrophe after leading whitespace/control characters.
- UTF-8 BOM and CRLF are emitted for spreadsheet compatibility.
- No actor IDs, evidence object IDs, checksums, signed URLs, or private evidence metadata are exported.
- Export does not mutate workflow state and does not bypass server authorization; the underlying list is already period-scoped.

## Explicit non-goals

No new endpoint, database/schema migration, permission/role grant, default account code, currency, dues policy, payment provider, Midtrans workflow, or evidence storage behavior is introduced. API/database remains authoritative for every mutation and authorization decision.
