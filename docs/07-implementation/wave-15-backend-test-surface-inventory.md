# Wave 15 — Backend Test-Surface Source Inventory

**Review date:** 25 December 2026 (reconciled after PR #523)  
**Repository baseline:** main at `e87c33e25012beb06b8e2ad49be2d278cddc2579` (after PR #562 merge).  
**Scope:** source-level inventory of 61 Go test files across authentication, authorization, evidence upload/scanning, object storage, membership, and Operations/Finance.  
**Important:** this is a source inventory, not an independent test execution report. Test outcomes are established only by CI on the exact commit SHA recorded in the workflow run.

## 1. Inventory result

- 61 Go test files were retrieved and their declared Test functions inventoried in parallel batches (the previous 60-file inventory plus the atomic Fund Request disbursement integration test).
- PR #396 historical baseline: exact-head run `51442572185` passed all required jobs and PR merged at `7f97fca484e6638f75d4cae98a53d8535d309fe3`.
- Current source reconciliation: PR #523 added the serializable Fund Request → Cashbook disbursement transaction; exact-head run `51734774102` on PR #562 head `2b3d25ff01cf934ad39b6e9461f16a667b770317` passed Web, Go API/database, and Browser E2E 3/3.
- Post-merge CI for PR #387 commit 98252eea759fd2fd6ed8e08a5ffaacffb1a103a9 completed all three jobs successfully, including browser E2E.
- Presence of a test file/function is not proof of complete behavior coverage. This inventory is a navigation and reconciliation aid.

## Authentication and authorization (20)

- apps/api/internal/authn/authn_test.go
- apps/api/internal/authn/handler_integration_test.go
- apps/api/internal/authn/handler_recovery_integration_test.go
- apps/api/internal/authz/archived_period_scope_authorization_integration_test.go
- apps/api/internal/authz/assignment_concurrent_duplicate_integration_test.go
- apps/api/internal/authz/assignment_concurrent_revocation_integration_test.go
- apps/api/internal/authz/assignment_creation_audit_atomicity_integration_test.go
- apps/api/internal/authz/assignment_http_cache_headers_test.go
- apps/api/internal/authz/assignment_http_integration_test.go
- apps/api/internal/authz/assignment_invalid_time_windows_integration_test.go
- apps/api/internal/authz/assignment_list_cross_period_isolation_integration_test.go
- apps/api/internal/authz/assignment_list_default_status_integration_test.go
- apps/api/internal/authz/assignment_list_denial_audit_failure_integration_test.go
- apps/api/internal/authz/assignment_list_denial_audit_integration_test.go
- apps/api/internal/authz/assignment_list_division_period_binding_integration_test.go
- apps/api/internal/authz/assignment_list_division_scope_integration_test.go
- apps/api/internal/authz/assignment_list_history_pagination_integration_test.go
- apps/api/internal/authz/assignment_list_http_validation_integration_test.go
- apps/api/internal/authz/assignment_list_integration_test.go
- apps/api/internal/authz/assignment_list_pagination_upper_bounds_integration_test.go

## Evidence and object storage (15)

- apps/api/internal/evidenceupload/finalization_test.go
- apps/api/internal/evidenceupload/handler_test.go
- apps/api/internal/evidenceupload/http_cache_headers_test.go
- apps/api/internal/evidenceupload/period_lock_integration_test.go
- apps/api/internal/evidencescan/clamav_test.go
- apps/api/internal/evidencescan/pipeline_test.go
- apps/api/internal/evidencescan/r2_pipeline_test.go
- apps/api/internal/evidencescan/record_test.go
- apps/api/internal/evidencescan/scanner_test.go
- apps/api/internal/objectstorage/content_inspection_test.go
- apps/api/internal/objectstorage/object_id_test.go
- apps/api/internal/objectstorage/r2_get_test.go
- apps/api/internal/objectstorage/r2_head_test.go
- apps/api/internal/objectstorage/r2_presign_test.go
- apps/api/internal/objectstorage/r2_put_test.go

## Membership (10)

- apps/api/internal/member/division_placement_reads_integration_test.go
- apps/api/internal/member/http_cache_headers_test.go
- apps/api/internal/member/http_integration_test.go
- apps/api/internal/member/http_test.go
- apps/api/internal/member/json_validation_test.go
- apps/api/internal/member/mutations_approval_audit_rollback_integration_test.go
- apps/api/internal/member/mutations_inactive_reviewer_integration_test.go
- apps/api/internal/member/mutations_integration_test.go
- apps/api/internal/member/mutations_review_audit_integration_test.go
- apps/api/internal/member/organization_structure_reads_integration_test.go

## Operations and Finance (16)

- apps/api/internal/operations/activities_helpers_test.go
- apps/api/internal/operations/activities_scan_test.go
- apps/api/internal/operations/activity_period_lock_integration_test.go
- apps/api/internal/operations/checklist_decode_test.go
- apps/api/internal/operations/committee_decode_test.go
- apps/api/internal/operations/finance_budget_decode_test.go
- apps/api/internal/operations/finance_budget_scope_test.go
- apps/api/internal/operations/finance_cashbook_cache_headers_test.go
- apps/api/internal/operations/finance_fund_request_disbursement_integration_test.go
- apps/api/internal/operations/http_cache_headers_test.go
- apps/api/internal/operations/issues_scan_test.go
- apps/api/internal/operations/json_validation_test.go
- apps/api/internal/operations/member_eligibility_integration_test.go
- apps/api/internal/operations/milestone_dependency_scope_integration_test.go
- apps/api/internal/operations/milestones_scan_test.go
- apps/api/internal/operations/operations_test.go

## 3. Findings and follow-up

1. Authorization tests already cover cross-period isolation, sibling-division exclusion, actor spoofing rejection, bounded history pagination, invalid time windows, concurrency, audit rollback, and ordinary-member default-deny. Continue reviewing missing route permutations rather than duplicating these cases.
2. Evidence and storage tests cover exact 5 MB acceptance, oversized/empty rejection, detected-content validation, malformed PDF/PNG rejection, scanner outage/fail-closed behavior, same-bytes inspection/scanning, redirect rejection, bounded streaming reads, short-lived scoped presigned URLs, and period-lock serialization. Production R2/ClamAV, DB privilege, backup/restore, retention, and destruction gates remain operationally blocked until the target environment and approvals exist.
3. Membership tests cover effective membership/appointment date boundaries, audit rollback, inactive reviewer rejection, actor provenance, trusted-origin enforcement, and period locking. Historical archive read authorization remains a separate gate.
4. Operations/Finance source inventory includes period-lock, scope, dependency, nullable-field, and JSON boundary tests. Finance default-deny E2E checks fund-request mutation routes (including disbursement) for an ordinary account; authorization catalog tests separately verify the new Finance Core permissions have no direct grants to seeded roles.
5. Cashbook/disbursement: Fund Request disbursement performs a serializable, period-first transaction that changes request status, inserts exactly one linked append-only Cashbook outflow, and writes Cashbook, Fund Request, and audit events. PR #523 introduced this source-to-ledger path. The current `finance_fund_request_disbursement_integration_test.go` verifies the linked outflow, actor, currency, generated events, audit event, sequential duplicate rejection, two concurrent attempts with exactly one successful posting, and fault-injection rollback when either the database-generated Cashbook event or mandatory audit write fails. The latter tests prove request status, ledger row, Cashbook event, Fund Request event, and audit event roll back together. Exact-head PR #565 CI run `51736197981` and post-merge run `51736777361` passed 3/3; PR #567 exact-head run `51738712051` and post-merge run `51739840988` passed 3/3. This supersedes older pre-PR #523 statements and the pre-follow-up inventory that called concurrency/failure injection unverified. Still open: approved account-code policy, production role/privilege verification, and bank reconciliation. Do not infer external bank transfer or production approval from the internal ledger posting.
6. These 60 source files are independent review surfaces, not 60 merged changes or 80 test runs. Use this inventory to launch independent review/test-design work; serialize shared authorization primitives, router contracts, migrations, and common UI changes.

## 4. Next verification units

- Verify every Finance mutation remains default-deny for all seeded roles and that no legacy finance.disburse grant is mistaken for the newer finance.fund_request.disburse permission; production grants remain unapproved.
- Continue route-level tests for archived read boundaries, especially exact period binding and audit behavior.
- Keep production infrastructure and policy blockers in BLOCKED state; do not turn source inventory into production-readiness claims.


## Addendum — 25 December 2026: Fund Request → Cashbook atomic disbursement reconciliation

- The older finding in section 3.5 was superseded by PR #523 (`23a37a168890283f012492e58c7ab81f091d20a8`). Current `disburseFundRequest` obtains the writable period lock first, uses a serializable transaction, transitions a verified request, inserts one linked Cashbook outflow, and writes the domain/audit events before commit.
- `finance_fund_request_disbursement_integration_test.go` verifies one outflow with matching source request, period, amount, currency, account/category, actor; one Cashbook event; one Fund Request event; one audit event; and no duplicate side effects after a repeated sequential API request.
- Exact-head CI run `51734774102` passed all 3 jobs and included `go test -p 1 ./apps/api/...` plus real-API browser E2E.
- Follow-up PR #565/#567 added two concurrent disbursement attempts with exactly one successful posting and injected Cashbook-event/audit failures that roll back every linked side effect. Exact-head and post-merge CI for both PRs passed 3/3. Still unverified: approved account-code catalog/policy and production role grants/effective DB privileges. Internal ledger posting is not proof of an external bank transfer.
