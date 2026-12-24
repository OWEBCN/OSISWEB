# Cashbook Ledger Workspace Controls — Delivery Matrix

Status: implemented on branch `feat/cashbook-ledger-workspace-controls-v2`; exact-head CI pending. This is a read-only projection over the already-authorized, selected-period Cashbook list. It does not claim that the client-loaded list is the complete ledger if the API applies a response bound.

| # | Acceptance unit | Implementation / verification |
|---:|---|---|
| 1 | Ledger remains loaded from selected period endpoint | Existing `loadEntries(periodID)` |
| 2 | Search control is available | Real-API Browser E2E |
| 3 | Search matches transaction number | Search predicate |
| 4 | Search matches description | Search predicate |
| 5 | Search matches account code | Search predicate |
| 6 | Search matches category code | Search predicate |
| 7 | Search matches transaction type | Search predicate |
| 8 | Search matches localized direction | Search predicate |
| 9 | Search is case-insensitive | Indonesian-locale predicate |
| 10 | Search trims surrounding whitespace | Search predicate |
| 11 | Direction defaults to all | Real-API Browser E2E |
| 12 | Incoming direction filter | Real-API Browser E2E |
| 13 | Outgoing direction filter | Real-API Browser E2E |
| 14 | Transaction type defaults to all | Real-API Browser E2E |
| 15 | Available transaction types are derived from loaded authorized rows | Unique-value options |
| 16 | Currency defaults to all | Real-API Browser E2E |
| 17 | Currency options are derived from loaded authorized rows | Unique-value options |
| 18 | Account-code filter defaults to all | Real-API Browser E2E |
| 19 | Account options are derived from loaded authorized rows | Unique-value options |
| 20 | Category-code filter defaults to all | Real-API Browser E2E |
| 21 | Category options are derived from loaded authorized rows | Unique-value options |
| 22 | Start-date filter is inclusive | Local calendar date predicate |
| 23 | End-date filter is inclusive | Local calendar date predicate |
| 24 | Invalid timestamps are excluded when date bounds are active | Date-key validation |
| 25 | Newest-first sort is default | Deterministic comparator |
| 26 | Oldest-first sort is available | Deterministic comparator |
| 27 | Largest-amount sort is available | Deterministic comparator |
| 28 | Smallest-amount sort is available | Deterministic comparator |
| 29 | Transaction-number ascending sort is available | Deterministic comparator |
| 30 | Date ties use transaction number and ID | Deterministic comparator |
| 31 | Amount ties use transaction number and ID | Deterministic comparator |
| 32 | Loaded count is distinct from visible count | Summary projection |
| 33 | Visible count follows active filters | Summary projection |
| 34 | Visible incoming totals are grouped by currency | Currency-safe summary |
| 35 | Visible outgoing totals are grouped by currency | Currency-safe summary |
| 36 | Mixed currencies are never summed together | Currency-keyed aggregation |
| 37 | Reset clears search and direction/type filters | Real-API Browser E2E |
| 38 | Reset clears currency/account/category filters | Real-API Browser E2E |
| 39 | Reset clears date bounds and restores default sort | Real-API Browser E2E |
| 40 | Empty filtered result has explicit message and disables CSV | Real-API Browser E2E |
| 41 | CSV is disabled when a visible amount exceeds safe integer precision | Client-side safety guard |

## CSV safety and scope

- Export contains only the currently visible filtered rows.
- Every cell is quoted; embedded quotes are doubled; formula-leading values are neutralized; UTF-8 BOM and CRLF are used.
- Export columns omit actor IDs, event history, object IDs, and private evidence metadata.
- Amount summaries are grouped by currency; IDR, USD, or any other currency is never combined into one total.
- The page uses the existing selected-period permission boundary. No unscoped fallback or new API permission is introduced.
- This UI labels counts as loaded/visible; it does not claim to aggregate beyond the canonical endpoint response.

## Explicit non-goals

No API/database/schema changes, account-code defaults, currency defaults, dues policy, late-fee policy, automatic transfers, bank reconciliation, payment provider, Midtrans, or mutation of existing ledger entries.
