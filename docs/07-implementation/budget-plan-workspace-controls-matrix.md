# Budget Plan Workspace Controls — Delivery Matrix

Status: implemented on branch `feat/budget-plan-workspace-controls`; exact-head CI pending. Controls operate only on the existing selected-period budget-plan list. The server remains authoritative for plan access and all workflow mutations.

| # | Acceptance unit | Implementation / verification |
|---:|---|---|
| 1 | Plan list remains sourced from selected period endpoint | Existing `loadPlans(periodID)` |
| 2 | Search control is visible | Real-API Browser E2E |
| 3 | Search matches plan title | Search predicate |
| 4 | Search matches plan key | Search predicate |
| 5 | Search matches plan description | Search predicate |
| 6 | Search matches scope type | Search predicate |
| 7 | Search matches raw lifecycle status | Search predicate |
| 8 | Search matches localized lifecycle status | Search predicate |
| 9 | Search trims surrounding whitespace | Search predicate |
| 10 | Search is case-insensitive | Indonesian-locale predicate |
| 11 | Scope filter defaults to all | Real-API Browser E2E |
| 12 | Organization scope is selectable | Real-API Browser E2E |
| 13 | Division scope is selectable | Real-API Browser E2E |
| 14 | Proker scope is selectable | Real-API Browser E2E |
| 15 | Status filter defaults to all | Real-API Browser E2E |
| 16 | Draft status is selectable | Static lifecycle options |
| 17 | Submitted status is selectable | Static lifecycle options |
| 18 | Approved status is selectable | Static lifecycle options |
| 19 | Rejected status is selectable | Static lifecycle options |
| 20 | Revision-required status is selectable | Static lifecycle options |
| 21 | Title ascending sort is default | Deterministic comparator |
| 22 | Title descending sort is available | Deterministic comparator |
| 23 | Latest revision descending sort is available | Deterministic comparator |
| 24 | Latest revision ascending sort is available | Deterministic comparator |
| 25 | Title ties use plan key and ID | Deterministic comparator |
| 26 | Revision ties use plan key and ID | Deterministic comparator |
| 27 | Loaded total is independent of filters | Summary projection |
| 28 | Visible total reflects active filters | Summary projection |
| 29 | Scope summary counts organization plans | Full-list aggregation |
| 30 | Scope summary counts division plans | Full-list aggregation |
| 31 | Scope summary counts Proker plans | Full-list aggregation |
| 32 | Status summary counts use full list | Full-list aggregation |
| 33 | Reset clears search | Real-API Browser E2E |
| 34 | Reset restores all-scope filter | Real-API Browser E2E |
| 35 | Reset restores all-status filter | Real-API Browser E2E |
| 36 | Reset restores default title sort | Real-API Browser E2E |
| 37 | Empty filtered result has explicit message | Real-API Browser E2E |
| 38 | CSV is disabled for empty filtered result | Real-API Browser E2E |
| 39 | CSV exports only visible plans | Filtered projection |
| 40 | CSV quotes cells and escapes embedded quotes | CSV serializer |
| 41 | CSV neutralizes formula-leading cells | CSV serializer |
| 42 | CSV uses UTF-8 BOM and CRLF | CSV serializer |
| 43 | CSV omits plan IDs and private actor/event fields | Explicit export columns |
| 44 | Period changes clear filter state and stale plan options | Period effect + response sequence guard |
| 45 | Out-of-order plan-list responses cannot overwrite the current period | Request sequence guard |

## Explicit non-goals

No API/database/schema change, role/permission grant, new approval rule, new plan scope, default currency, default account code, budget amount assumption, dues/late-fee policy, Cashbook mutation, or payment-provider workflow is introduced.
