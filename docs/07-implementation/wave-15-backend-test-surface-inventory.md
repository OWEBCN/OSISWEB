# Wave 15 — Backend Test-Surface Source Inventory

**Review date:** 24 December 2026  
**Repository baseline:** main at 98252eea759fd2fd6ed8e08a5ffaacffb1a103a9 (PR #387 merge).  
**Scope:** source-level inventory of 80 Go test files across authentication, authorization, evidence upload/scanning, object storage, membership, and Operations/Finance.  
**Important:** this is a source inventory, not an independent test execution report. Test outcomes are established only by CI on the exact commit SHA recorded in the workflow run.

## 1. Inventory result

- 80 Go test files were retrieved and their declared Test functions inventoried in parallel batches.
- PR #396 head 6157ac1608640d2c1c7f9e5a0cee60310872b3ad completed the Go API/database job successfully. Browser-real-API E2E was still running at the time of review; no overall PR green status is implied.
- Post-merge CI for PR #387 commit 98252eea759fd2fd6ed8e08a5ffaacffb1a103a9 completed all three jobs successfully, including browser E2E.
- Presence of a test file/function is not proof of complete behavior coverage. This inventory is a navigation and reconciliation aid.

## Authentication and authorization (30)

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
- apps/api/internal/authz/assignment_list_required_scope_http_integration_test.go
- apps/api/internal/authz/assignment_list_session_actor_integration_test.go
- apps/api/internal/authz/assignment_list_sibling_division_integration_test.go
- apps/api/internal/authz/assignment_list_time_window_integration_test.go
- apps/api/internal/authz/assignment_ordinary_member_default_deny_integration_test.go
- apps/api/internal/authz/assignment_reason_validation_test.go
- apps/api/internal/authz/assignment_regrant_after_expiry_integration_test.go
- apps/api/internal/authz/assignment_revocation_audit_atomicity_integration_test.go
- apps/api/internal/authz/assignment_scope_shape_validation_integration_test.go
- apps/api/internal/authz/assignment_time_window_overlap_integration_test.go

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

## Operations and Finance (25)

- apps/api/internal/operations/activities_helpers_test.go
- apps/api/internal/operations/activities_scan_test.go
- apps/api/internal/operations/activity_period_lock_integration_test.go
- apps/api/internal/operations/checklist_decode_test.go
- apps/api/internal/operations/committee_decode_test.go
- apps/api/internal/operations/committee_scope_constraints_integration_test.go
- apps/api/internal/operations/finance_budget_decode_test.go
- apps/api/internal/operations/finance_budget_scope_test.go
- apps/api/internal/operations/finance_cashbook_cache_headers_test.go
- apps/api/internal/operations/http_cache_headers_test.go
- apps/api/internal/operations/issues_scan_test.go
- apps/api/internal/operations/json_validation_test.go
- apps/api/internal/operations/member_eligibility_integration_test.go
- apps/api/internal/operations/milestone_dependency_scope_integration_test.go
- apps/api/internal/operations/milestones_scan_test.go
- apps/api/internal/operations/operations_test.go
- apps/api/internal/operations/period_lock_error_test.go
- apps/api/internal/operations/period_lock_integration_test.go
- apps/api/internal/operations/project_period_lock_integration_test.go
- apps/api/internal/operations/project_scope_test.go
- apps/api/internal/operations/tasks_decode_test.go
- apps/api/internal/operations/workflow_helpers_test.go
- apps/api/internal/operations/documents_decode_test.go
- apps/api/internal/operations/committee_decode_test.go
- apps/api/internal/operations/finance_budget_scope_test.go

## 3. Findings and follow-up

1. Authorization tests already cover cross-period isolation, sibling-division exclusion, actor spoofing rejection, bounded history pagination, invalid time windows, concurrency, audit rollback, and ordinary-member default-deny. Continue reviewing missing route permutations rather than duplicating these cases.
2. Evidence and storage tests cover exact 5 MB acceptance, oversized/empty rejection, detected-content validation, malformed PDF/PNG rejection, scanner outage/fail-closed behavior, same-bytes inspection/scanning, redirect rejection, bounded streaming reads, short-lived scoped presigned URLs, and period-lock serialization. Production R2/ClamAV, DB privilege, backup/restore, retention, and destruction gates remain operationally blocked until the target environment and approvals exist.
3. Membership tests cover effective membership/appointment date boundaries, audit rollback, inactive reviewer rejection, actor provenance, trusted-origin enforcement, and period locking. Historical archive read authorization remains a separate gate.
4. Operations/Finance source inventory includes period-lock, scope, dependency, nullable-field, and JSON boundary tests. Finance default-deny E2E checks fund-request mutation routes (including disbursement) for an ordinary account; authorization catalog tests separately verify the new Finance Core permissions have no direct grants to seeded roles.
5. Cashbook/disbursement: finance_cashbook.go currently contains read/history handlers only. The fund-request disbursement workflow records its workflow status/event but does not post a cashbook ledger row. The DB integration test demonstrates a direct ledger insert and duplicate/reversal constraints; it is not an API-level atomic source-to-ledger posting implementation. Do not enable production disbursement or role grants until source-to-ledger atomicity, audit coupling, idempotency, and authorization are implemented and verified.
6. These 80 source files are independent review surfaces, not 80 merged changes or 80 test runs. Use this inventory to launch independent review/test-design work; serialize shared authorization primitives, router contracts, migrations, and common UI changes.

## 4. Next verification units

- Add API-level regression coverage for the eventual atomic Fund Request → Cashbook posting transaction only when that capability is approved and implemented.
- Verify every Finance mutation remains default-deny for all seeded roles and that no legacy finance.disburse grant is mistaken for the newer finance.fund_request.disburse permission.
- Continue route-level tests for archived read boundaries, especially exact period binding and audit behavior.
- Keep production infrastructure and policy blockers in BLOCKED state; do not turn source inventory into production-readiness claims.
