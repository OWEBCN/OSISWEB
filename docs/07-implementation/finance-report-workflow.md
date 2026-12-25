# Finance report versioning and approval workflow

## Contract

Implements the approved M2.4 report sequence:

1. Treasurer prepares a server-generated period snapshot.
2. Chair reviews the submitted version or requests a revision.
3. Pembina approves/rejects the reviewed version or requests a revision.
4. A correction creates a new version; prior snapshots and decision events are retained.

The permission catalog entries are finance.report.read, finance.report.prepare, finance.report.review, and finance.report.approve. The migration creates no role grants. All actions remain default-deny until the separately approved role/action matrix is provisioned.

## API

- GET /api/v1/operations/periods/{periodID}/finance-reports
- POST /api/v1/operations/periods/{periodID}/finance-reports
- GET /api/v1/operations/periods/{periodID}/finance-reports/{reportID}/versions
- GET /api/v1/operations/periods/{periodID}/finance-reports/{reportID}/history
- POST /api/v1/operations/periods/{periodID}/finance-reports/{reportID}/versions
- POST /api/v1/operations/periods/{periodID}/finance-reports/versions/{versionID}/submit
- POST /api/v1/operations/periods/{periodID}/finance-reports/versions/{versionID}/review
- POST /api/v1/operations/periods/{periodID}/finance-reports/versions/{versionID}/decision

All read responses are no-store and period-scoped. Writes acquire the authoritative writable-period lock before reading or writing report state. The server, not the browser, generates the snapshot from persisted Cashbook data. Amounts remain exact decimal strings in JSONB aggregates. Preparing a snapshot requires report read/prepare permission plus both Cashbook and Budget read permissions; submit/review/decision actions also require report read permission alongside their action-specific permission.

## State and integrity

- draft → submitted → reviewed → approved|rejected
- Chair may transition submitted → revision_required.
- Pembina may transition reviewed → revision_required.
- Corrections after revision_required, approved, or rejected create a new draft version with a new version number.
- The database prevents same-actor preparation/submission and Chair review, and prevents the preparer or reviewer from making the final Pembina decision.
- Version payload and identity are immutable; report identities, versions, and event history cannot be updated, deleted, or truncated.
- Every version creation/state transition generates an immutable finance.report_events row in the same database transaction. API audit events are written in that transaction too; failure rolls back the mutation.

## Current boundary

This increment snapshots Cashbook totals, account/category breakdowns, per-currency balances, and Budget vs Actual using the latest approved budget revision per plan with exact currency/category matching. It labels the report scope as finance_period and explicitly records that dues/member payment status is omitted. The dues workflow and its amount, cadence, due-date, exemption, late-fee, and account policy are not invented here. Bank reconciliation, report calendar/export formats, role grants, and production database privileges are not changed or claimed complete.

The workspace is available at /operations/finance/report-workflow. The existing read-only Cashbook report remains available separately.
