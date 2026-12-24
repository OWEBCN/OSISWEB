# Finance Budget vs Actual — 30 deliverables

**Status:** implemented on branch `feat/finance-budget-vs-actual-report`; exact-head CI pending.

This read-only report compares approved budget plans with the Cashbook ledger without inventing allocations, currency conversion, dues rules, or bank reconciliation. The 30 delivered behaviors are grouped below.

## API and data integrity (1–15)

1. Period identity is taken from the persisted authorization scope, not a client-supplied period in the body.
2. The route requires `finance.budget.read` and `finance.cashbook.read` on the same period.
3. Responses use `Cache-Control: no-store` through the shared JSON response writer.
4. Only approved budget revisions contribute to planned totals.
5. Only the latest approved revision per budget plan contributes; older approved revisions are not double-counted.
6. Draft revisions are excluded.
7. Submitted revisions are excluded.
8. Revision-required revisions are excluded.
9. Rejected revisions are excluded.
10. Planned values are grouped by exact ISO currency code.
11. Planned values are grouped by exact category code; no fuzzy category matching is performed.
12. Cashbook actuals include canonical expense outflows for the selected period.
13. Reversals of expense outflows are netted against their referenced original transaction.
14. Reversals of income are not reclassified as expense actuals.
15. Aggregated planned, actual, and variance amounts are serialized as decimal strings, with line and transaction counts separate.

## Workspace and reporting (16–30)

16. The page lists periods available through the budget-read period catalog.
17. The selected period is explicit and can be changed without changing any financial record.
18. A currency selector filters the visible report without summing currencies together.
19. Category search filters by the canonical category code.
20. Coverage filter shows all, budgeted, actual-only, or matched categories.
21. Reset restores the full report view.
22. Reload fetches the current report again with no browser cache.
23. Per-currency summary cards aggregate planned totals.
24. Per-currency summary cards aggregate actual totals.
25. Per-currency summary cards calculate variance without floating-point arithmetic.
26. The detail table shows planned amount, actual amount, variance, budget-line count, and transaction count.
27. Budget-only categories remain visible with zero actuals.
28. Actual-only categories remain visible with zero planned amounts.
29. CSV export follows the active filters and neutralizes spreadsheet formula-leading cells.
30. The page and module documentation state the reporting basis and limitations: category-code aggregation is not row-level allocation, bank reconciliation, cash forecasting, or dues reporting.

## Validation gates

- Integration test covers IDR and USD separately, exact category matching, actual-only categories, reversed expenses, and cross-period denial.
- Browser E2E checks the real API contract and renders the workspace with the dual-permission test account.
- Exact-head Web, Go API/database, and Browser E2E checks must all pass before merge.
