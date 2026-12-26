# Period Closure Database Trigger and Indirect-Writer Audit

**Status:** source-level audit slice; not a production database privilege audit.  
**Baseline:** `main` after PR #225 merge (`b536d67d339c8cd68648e7dafb0a9e835ca16c18`).  
**Reconciled through:** main after PR #647 merge (`0351f1ac1862b4c117083fb339b2536a5bffd8eb`).  
**Scope:** source-level review of migrations `00032`–`00060` that define finance, delegation, checklist, member identifier, or period-lifecycle triggers/functions. This remains a source-level audit, not a production DB privilege audit.  
**Purpose:** distinguish lifecycle/state-integrity triggers from triggers that actually serialize writes against period closure. This document changes no runtime behavior, schema, permissions, or deployment configuration.

## Findings

| Migration / database object | What the database guard does | Period-close conclusion |
|---|---|---|
| `00032_finance_budget_foundation.sql` — budget plan/revision/line/event triggers | Protects identity, revision state, editable-line state, and immutable event history. The inspected line trigger locks the revision row. | These are finance document-integrity guards, not parent-period locks. The application writer must acquire the authoritative period lock before revision/line locks. Do not treat the triggers as closed-period enforcement. |
| `00033_finance_fund_requests.sql` — fund-request state trigger | Enforces fund-request state transitions, actor separation, budget-line consistency, and event-history rules; locks the budget line where applicable. | No universal `organization.periods` lock/status validation is established by this trigger. It does not replace period-first locking in the API transaction. |
| `00034_finance_cashbook.sql` — cashbook insert guard | Enforces append-only semantics; for disbursement it locks the source fund request and verifies disbursed state/amount; for reversal it locks the original cashbook row and verifies exact offset. | It does not itself lock/check the parent period. The approved fund-request disbursement path must hold the period lock before the request lock and cashbook insert. Direct SQL insertion must remain unavailable to ordinary runtime principals unless it is routed through an equivalently guarded path. |
| `00035_finance_cashbook_events.sql` — cashbook event trigger | Creates the immutable cashbook event atomically after ledger insertion; rejects event mutation/truncation. | Audit atomicity is covered; period serialization is inherited from the transaction that inserts the ledger row, not independently enforced by this trigger. |
| `00038_finance_evidence_insert_lifecycle.sql` — evidence insert guards | Locks the owning fund-request row and restricts new evidence/version rows to editable requests waiting for evidence. | It does not lock/check the parent period. Keep the application period-first lock before request/evidence writes; trigger request locks must not be the first lock in the transaction. |
| `00039_finance_evidence_terminal_scan_audit.sql` — terminal scan audit | On `pending -> clean/rejected`, writes an immutable audit event in the same transaction with actor `system/finance-evidence-scanner`. | Intentionally not an ordinary user business write. Preserve the narrowly scoped in-flight scanner completion after closure; it must not create new evidence, sessions, or business edits. Audit failure must continue to roll back the verdict. |
| `00040_finance_evidence_upload_sessions.sql` — upload-session guards | Insert guard locks the owning fund request and checks request/evidence state; update guard protects immutable identity/scope and allowed session transitions; delete/truncate are rejected. | The trigger's request lock is not a period lock. Session creation/finalization must be serialized with closure by the application transaction's authoritative period lock and the existing finalization protocol. |
| `00041_delegation_grant_period_and_events.sql` — delegation guards | New grants require explicit period; insert and lifecycle-event guards lock the grant period before delegation rows and require it active. Event insert validates actor/period/revision and atomically applies revocation. | This is a positive period-first DB guard example. Preserve explicit non-NULL grant-period provenance; legacy NULL rows remain non-authorizing and must not be auto-filled. Verify application paths do not acquire delegation rows before invoking the event trigger. |
| `00047_period_archive_is_final.sql` — `periods_archived_final_guard` | Rejects any update that changes an already archived period to a different status. | The no-reopen database guard protects finality, but does not authorize the actor, write the closure audit event, serialize every child writer, or prove production DB least privilege. Later migrations `00057` and `00058` add closure metadata and the active-only transition constraint described below. |
| `00048_checklist_period_first_lock.sql` — checklist template instantiation function | Resolves Proker period, locks `organization.periods` first, rejects archived state, then locks/revalidates Proker and template before inserts/events. | Positive period-first database-function pattern. Keep this order and concurrency coverage. |
| `00049_finance_evidence_finalization_period_binding.sql` — finalization lease guard | Requires a finalization start timestamp and makes it immutable for the same lease. | Enforces lease identity/timing, not the period lock itself. The close-vs-finalize protocol also depends on the API transaction and the approved in-flight terminal scanner exception. |
| `00050_member_public_identifiers.sql` — member, membership, and appointment public identifiers | Allocates immutable per-period membership numbers under a parent-period `FOR UPDATE` lock; rejects new memberships in archived periods; appointment public-code assignment locks the parent period and rejects new appointments after archival; public IDs and structural codes are immutable. | The original position public-role-code mapping guard checked status without locking the period; migration `00051` corrects that race. Direct database privilege boundaries remain unverified until production DB roles are selected and inspected. |
| `00051_member_public_role_code_period_lock.sql` — public role-code mapping guard | Replaces the `00050` guard so first-time role-code mapping locks the owning period row with `FOR UPDATE` before checking archived status; PostgreSQL concurrency coverage proves an archive that wins the parent lock causes the mapping update to fail. | The row-level position trigger may already hold the position row before taking the parent lock. Any future authorized application writer must explicitly lock the period first, before touching the position. No mapping-maintenance API or organizational authority is approved. |

## Update — PR #618: closure metadata and active-only database transition

- Migration `00057_period_closure_metadata_and_authority.sql` adds paired `closed_at`/`closed_by` metadata, requires metadata on archival, prevents metadata on non-archived rows, and makes archived state/metadata immutable. Its original trigger did not distinguish `draft -> archived` from `active -> archived` if the caller supplied both metadata values.
- Migration `00058_require_active_period_for_archival.sql` corrects that gap: for every non-archived row, a transition to `archived` is rejected unless `OLD.status = 'active'`. The PostgreSQL lifecycle test supplies valid-looking metadata while attempting to archive a draft and verifies the rejected statement leaves it `draft`. Exact-head PR #618 CI run `51841492502` passed all three jobs; merge commit `76c14eac5c824d90c64fd0b67e4d9d8624d9f5c5`.
- This database trigger checks state and metadata presence, not whether supplied `closed_by` is the authenticated session actor. Actor authorization and audit atomicity remain enforced by the close API. Whether production SQL principals can bypass or impersonate the application path remains unverified until actual production DB ownership/privileges are selected and audited.
- The update does not prove all period-bound API writers, indirect trigger writers, background processes, or external maintenance scripts use the period-first lock. The full writer inventory and concurrency proof remain open.


## Update — PR #621: reject direct insertion of archived periods

- Migration `00059_reject_archived_period_insert.sql` adds `organization.periods_archived_insert_guard`, a `BEFORE INSERT` trigger on `organization.periods`. A newly inserted row is rejected if `status='archived'` or either closure metadata field (`closed_at`, `closed_by`) is non-NULL. New periods must begin without closure metadata; closure must use the approved active-to-archived UPDATE path.
- The trigger deliberately leaves pre-existing legacy archived rows untouched, including historical rows with NULL/NULL closure metadata. It also leaves ordinary draft/active inserts supported; this is not a period-creation authorization workflow.
- `apps/api/internal/authz/period_lifecycle_integration_test.go` tests direct archived INSERT both without metadata and with forged-looking `closed_at`/`closed_by`, checks the rejection comes from the lifecycle trigger, and verifies no row persists. Existing evidenceupload/member/operations archived fixtures now create a draft and archive through the lifecycle fixture helper instead of bypassing the state machine.
- Exact-head PR #621 CI run `51843848076` passed Go API/database, Web, and real-API Browser E2E (3/3); merge commit `9bc7a6d9d34220919a8d7e3f93cad7a68fdd66f1`.
- The INSERT guard does not authenticate an actor or authorize direct creation of active periods. Source search still finds no normal period-management route; the E2E seed may provision an active test period. Any operational/manual active-period provisioning must be separately controlled and audited. The trigger also cannot prove that a production runtime principal lacks ownership, trigger-disable, schema-alter, superuser, or inherited privilege paths.

## Concrete conclusions

1. Database triggers in the finance area primarily protect document workflow, evidence state, append-only history, and audit integrity. They do not collectively form a universal parent-period guard.
2. A trigger that locks a request, revision, or cashbook row can create a lock-order inversion if an application path locks that child first and later tries to lock the period. The required order remains: resolve authoritative parent IDs without locking; lock the period row; verify writable state; then lock request/document/child rows; write business state and audit atomically.
3. Delegation lifecycle and checklist template instantiation already demonstrate period-first DB-level locking. Migration `00050` adds parent-period locks for membership numbering and appointment code assignment; migration `00051` serializes first-time position role-code mapping against archival. Preserve the existing lock order in every future application writer.
4. Migration `00047` already provides the database no-reopen invariant. Earlier inventory passages that describe the absence of an archived-final trigger are historical observations from before migration `00047`; they must not be read as current-main state.
5. No trigger reviewed here establishes that production runtime roles cannot bypass these guards by owning tables, disabling triggers, using elevated `SECURITY DEFINER` functions, or writing through a separate principal. This requires a separate production privilege/ownership inspection when the production database and deployment provider are selected. No production infrastructure is selected now.
6. The migration `00051` regression test covers the trigger-level archive-vs-role-code race; PR #283 adds PostgreSQL concurrency coverage for the Operations `lockWritableProject` and `lockWritableActivity` helper paths. Migrations `00058` and `00059` now reject draft archival through UPDATE and direct archived/closure-metadata-bearing INSERT respectively. Neither replaces the remaining repository-wide writer inventory or production privilege audit.

## Required verification before closure runtime work

- Endpoint-level PostgreSQL close-vs-write tests now cover Finance budget-plan creation (`createBudgetPlan`, PR #520) and Fund Request creation (`createFundRequest`, PR #521). Both assert the writer blocks on the parent-period lock, archival commits first, the handler fails closed (409 conflict or 503 serialization failure), and no business/event/audit side effects occur. Continue adding route-level coverage for the remaining budget/fund-request transitions, cashbook (if a future write path is approved), evidence-row/upload-session, delegation, and checklist writes. Assert that a write either commits before closure or fails after closure; never allow a business write to commit after closure commits.
- Test lock ordering for every trigger that acquires a child row lock, especially evidence/session and cashbook paths, against the application's parent-period-first transaction.
- Test direct SQL attempts under the actual least-privilege runtime role, not a table owner/superuser: insert/update/delete/truncate boundaries, trigger disable/alter privileges, and function execution/ownership.
- Keep scanner terminal completion separate: only an already-authorized in-flight lease/version may finish after closure; no new upload/evidence work is allowed after closure wins.
- Enumerate remaining migrations, every SQL function/trigger, all API package writers, command entrypoints, scripts, and external processes before declaring the repository-wide writer audit complete.
- Do not infer production role grants or runtime privileges from migration ownership or local test fixtures. Production database access and deployment selection remain prerequisites for that operational audit.

## Explicit non-changes

No migration, trigger, API route, role grant, UI, worker, R2/ClamAV deployment, or production database privilege was changed by this audit. The Pembina authorization proof and period-scoped historical-read design remain separate blockers. No closure endpoint or UI should be implemented until those blockers and the remaining writer audit are resolved.

## Update — 23 Desember 2026: checklist template item guard (PR #301)

**Reconciled baseline:** `main` after PR #303, commit `ff12b16ea49598ac44d717589dbb84e85e73fcc7`. This update extends the migration scope through `00052`; earlier sections remain historical snapshots and must not be read as the complete current state where superseded below.

| Migration / database object | What the database guard does | Period-close conclusion |
|---|---|---|
| `00052_checklist_template_items_immutable.sql` — checklist template item guard | Item INSERT is allowed only while the owning template is draft. UPDATE rejects template reassignment, locks the parent template with `FOR SHARE`, and rejects published/retired templates. DELETE uses the same parent lock and status check. Parent-row locking serializes item mutations against publication/retirement transitions. | This closes the published-template item mutation/reassignment gap at the database boundary. The migration does not implement period closure or replace the period-first lock required for period-bound API writes. Preserve the approved published-to-retired transition and the documented rollback risk: rolling back to the older trigger restores the item-insert/reassignment gap. |

### Current scope reconciliation

- The prior scope statement covering migrations `00032`–`00051` is a historical snapshot. The current trigger audit now includes `00052`.
- PR #301 merged the migration and its PostgreSQL integration coverage after all three required CI jobs passed on the exact PR head; post-merge CI also passed 3/3.
- The checklist template guard protects template/item lifecycle integrity. It does not establish a period-close command, trusted Pembina provenance, archived historical-read authorization, production DB privilege boundaries, or production deployment readiness.
- Do not infer that a migration trigger is bypass-resistant under production runtime roles until actual production table/function ownership, grants, trigger-alter privileges, and SECURITY DEFINER paths can be inspected. Production provider/database remain unselected.


## Update — 26 Desember 2026: migration scope and in-flight scanner completion

The earlier migration inventory through `00052` is a historical snapshot. Current main also contains:

| Migration | Database integrity change | Period-close interpretation |
|---|---|---|
| `00053_committee_event_project_scope.sql` | Composite foreign keys bind committee and Proker-role history rows to the same Proker. | Parent/child identity integrity; not a parent-period closure lock. |
| `00054_milestone_dependency_project_scope.sql` | Composite foreign keys bind both ends of a dependency edge to the same Proker. | Cross-project edge prevention; not a parent-period closure lock. |
| `00055_finance_cashbook_disbursement_currency_guard.sql` | Cashbook disbursement must match the approved Fund Request amount and budget revision currency. | Ledger integrity; it locks the Fund Request row but does not itself acquire the parent-period lock. Application writers must preserve period-first ordering. |
| `00056_finance_report_versioned_workflow.sql` | Adds period-bound immutable Finance report snapshots, workflow provenance, and retained report history. | The migration does not itself implement closure; current report writer handlers use `lockWritablePeriod` before report/version locks. Production direct-DML privileges remain unverified. |

The in-flight scanner exception was also verified and tightened in PR #597: an exact, already-started lease may commit its terminal rejection after archival; a lease release/retry remains blocked after archival. See the current route-inventory addendum and `apps/api/internal/evidenceupload/finalization_lease_takeover_integration_test.go`. This does not remove the trusted Pembina provenance, full writer audit, or production privilege gates.



## Update — 26 December 2026: migration 00060 archived period DELETE/TRUNCATE protection (PR #624)

| Migration / database object | What the database guard does | Period-close conclusion |
|---|---|---|
| `00060_reject_archived_period_delete.sql` — archived period DELETE and TRUNCATE guards | A `BEFORE DELETE FOR EACH ROW` trigger rejects deletion when `OLD.status='archived'`. A separate `BEFORE TRUNCATE FOR EACH STATEMENT` trigger rejects truncation of `organization.periods` whenever at least one archived row exists. | Preserves archived period rows and their closure metadata against ordinary trigger-respecting DELETE and TRUNCATE/TRUNCATE CASCADE statements, including periods without child-row FK references. It does not establish resistance to owner/superuser, disabled-trigger, schema-owner, replication, or restore paths. |

- `TestArchivedOrganizationPeriodCannotBeDeleted` and `TestArchivedOrganizationPeriodsCannotBeTruncated` archive a fixture row with valid closure metadata, attempt each destructive SQL operation, assert the guard-specific exception, and verify the archived state plus `closed_at`/`closed_by` remain intact.
- PR #624 exact-head CI run `51845673180` passed all 3 jobs (Web, Go API/database, Browser E2E + PostgreSQL); merge commit `d2e8a9e5655304b6bdd9eb886cf2c3872c3a0d1d`.
- Scope remains a database trigger guarantee under normal trigger execution. Do not mark production effective grants/ownership, trigger-disable prevention, or privileged maintenance controls PASS without inspecting the actual selected production deployment.


## Current-main reconciliation — 26 December 2026 (PR #644–#645)

The following later changes supersede older snapshot statements above where applicable:

- PR #618 migration `00058_require_active_period_for_archival.sql` permits the archival transition only from `active`; a direct `draft -> archived` UPDATE is rejected even if closure metadata is supplied.
- PR #621 migration `00059_reject_archived_period_insert.sql` rejects INSERT of rows already marked `archived` or carrying `closed_at`/`closed_by`. Ordinary draft/active provisioning remains a separate authorization and operational concern.
- PR #624 migration `00060_reject_archived_period_delete.sql` rejects DELETE of archived periods and TRUNCATE while archived periods exist. These are trigger-respecting SQL guarantees, not proof against owner/superuser or disabled-trigger paths.
- PR #642 maps SQLSTATE `40001` to HTTP `409 Conflict` for the Operations/Cashbook period-lock helper.
- PR #644 (MERGED; exact-head CI `51853541428` SUCCESS 3/3) adds the same conflict mapping for member mutation and evidence-upload period locks. Generic database failures remain service-unavailable errors.
- PR #645 (MERGED; exact-head CI `51853668582` SUCCESS 3/3) adds the same mapping for role-assignment period locks. The role-assignment HTTP mapper returns 409 for the period-unavailable domain error and preserves unrelated DB failures.
- These application error mappings do not modify triggers or broaden database guarantees. They ensure the client receives a conflict response when a serializable transaction loses to a committed closure, rather than treating the expected race as an infrastructure outage.

**Still unproven / not waived:** exhaustive route/worker/trigger/direct-SQL writer inventory; all write-family PostgreSQL close-vs-write integration tests; actual production database table/function ownership and effective grants; trigger-disable/schema-alter/superuser controls; operational scripts and external principals. No production provider, database host, storage bucket, or scanner deployment is selected by these PRs.


## Writer-family evidence reconciliation — 26 December 2026

The current code and test surface was rechecked after PR #644/#645. Keep the following distinctions explicit:

| Writer family | Current implementation evidence | Concurrency evidence / remaining gap |
|---|---|---|
| Member and membership mutations | `member/mutations.go` resolves and locks the authoritative period row with `FOR UPDATE` before membership/member/change-request locks; PostgreSQL serialization conflicts map to HTTP 409. | `mutations_integration_test.go` includes `TestMemberPeriodWriteLockSerializesOnPeriodRow`: it holds the period lock, starts the writer, archives first, and asserts the member lock resumes with archived denial. This is helper/lock-path coverage, not a real HTTP race for every mutation handler. |
| Evidence upload/session/finalization | `evidenceupload/handler.go` uses period-first lock for user-initiated creation, upload confirmation/finalization and lease operations; terminal scanner completion has the exact pre-archive lease exception. SQLSTATE `40001` maps to 409 for ordinary evidence writes. | Existing finalization lease and period-lock tests cover selected lifecycle cases, but do not establish close-vs-write HTTP race coverage for every metadata/session/upload/finalization route or external-object orphan reconciliation. Add deterministic route-level races and verify no untrusted object/session/version/audit side effects survive when close wins. |
| Organization role-assignment create/revoke | `authz/assignments.go` locks the resolved period before assignment insert/revoke child-row work; `40001` maps to the period-unavailable domain error and HTTP 409. | PR #645 tests SQLSTATE/domain-to-HTTP mapping. No equivalent deterministic close-vs-create/revoke PostgreSQL concurrency test was identified in the current reviewed test surface. Add one for each mutation path before treating the family as concurrency-proven. |
| Operations/Cashbook | Operations resource writers have family-specific period-first locks. Cashbook income and exact income reversal have real HTTP close-vs-write tests; Cashbook adjustment has archived-period and concurrency coverage. | The PR #642 tests specifically prove close wins over income/reversal without ledger/reversal/audit side effects. Do not extrapolate that proof to all Operations routes or every Cashbook posting type. |

**Next verification batch (no policy/permission expansion):**
1. Add real PostgreSQL HTTP close-vs-write races for role-assignment create and revoke; assert 409 and zero assignment/revocation/audit side effects when close wins.
2. Add real PostgreSQL HTTP close-vs-write races for evidence metadata/session creation and finalization; assert no session/version/evidence/audit mutation when close wins. For bytes already written to external storage before the database race is lost, prove a traceable orphan/reconciliation outcome rather than marking it trusted.
3. Enumerate each Operations and Finance mutation route against the period-lock helper and its own concurrency test. Existing helper tests are not substitutes for route-level side-effect assertions.
4. Keep scanner terminal completion of an exact pre-existing in-flight lease as a separately tested security exception; do not allow it to authorize new uploads or retries after closure.
5. Complete SQL function/trigger, scheduled job, CLI/script, external principal, and production effective-grant inventories only when their source/deployment identity is available. No selected production target means production least-privilege cannot yet be verified.


## Addendum — 26 Desember 2026: role-assignment close-wins service concurrency (PR #647)

- PR #647 menambahkan `TestAssignRoleCloseWinsWithoutAssignmentOrAuditSideEffects` dan `TestRevokeRoleAssignmentCloseWinsWithoutRevocationSideEffects` pada `authz/assignments_integration_test.go`.
- Kedua tes menggunakan PostgreSQL nyata: transaksi penutup memegang row lock `organization.periods`; service mutation dibuktikan menunggu lock; transaksi penutup mengarsipkan periode dan commit; operasi create/revoke harus kembali dengan `ErrAssignmentPeriodUnavailable`.
- Assertions memverifikasi create tidak menyimpan assignment maupun `authz.role_assignment.created` audit event; revoke tidak mengisi `revoked_at` dan tidak menulis `authz.role_assignment.revoked` audit event.
- Exact-head CI run `51855005482` lulus 3/3 (Web, Go API/database, Browser E2E); PR merged sebagai `0351f1ac1862b4c117083fb339b2536a5bffd8eb`.
- Ini adalah bukti service-level PostgreSQL concurrency, bukan HTTP route-level test. Klaim lama di bagian writer-family table dan next verification batch yang menyatakan tes close-vs-create/revoke belum ada kini superseded; tetap uji route HTTP jika nantinya ada jalur route berbeda yang melewati service tersebut.
- Bukti ini tidak menyelesaikan evidence-upload metadata/session/finalization race, seluruh Operations/Finance mutation route matrix, external writer inventory, atau production DB effective grants/ownership. Tidak ada role policy atau permission baru.


## Evidence-upload writer family — PR #649/#650 (26 December 2026)

- PR #649 merged as `424269540262a9101491e02d1eb5baf8a9055abd`; exact-head CI `51857304540` SUCCESS 3/3. PostgreSQL-backed HTTP races cover upload-session creation and upload-content handling when period closure wins. The upload-content test verifies no object-storage PUT, session-state transition, or success audit occurs after the close lock wins.
- PR #650 merged as `fccfdeefc7362768238041f5f7736ac026895653`; exact-head CI `51856624385` SUCCESS 3/3. Expiry/rejection terminal paths and finalization lease release now use the common period-lock response mapper; archived/serialization conflicts return 409 and unrelated DB failures remain 503.
- These tests do not prove confirmUploaded close-vs-write behavior, every finalization transition, scanner terminal completion exception, or external orphan reconciliation where storage writes precede a later DB conflict.
- The scanner is currently invoked synchronously from the authenticated finalization request path in the reviewed API entrypoint. Do not invent a separate worker deployment or infer its operational controls.
- Production DB ownership/effective grants, trigger-disable resistance, and external writers remain unverified until a production deployment target and its principals are identified.


## Confirm-upload and finalization lease close-wins evidence — PR #652 (26 December 2026)

- PR #652 merged as `d7d6da5f6552414d034a4d3f4c9db31a7147f162`; exact-head CI `51924748723` passed 3/3.
- The authenticated confirmation route and finalization route were started concurrently while a PostgreSQL closer held the authoritative period row lock. The test uses a recursive `pg_blocking_pids` chain so both queued writers are observed even when one writer is blocked transitively by the other.
- Once archival commits first, both requests return 409. The confirmation path leaves the upload session in `created`, with no `uploaded_at` and no `finance.evidence.uploaded` audit. The finalization path leaves the existing uploaded session without a finalization token, lease expiry, or started-at timestamp, and without a finalization audit. The scanner stub fails if called before lease acquisition.
- This proves only these two close-wins paths. It does not prove every terminal transition, external object orphan reconciliation, all Operations/Finance writer families, or production DB effective grants/ownership. The narrowly scoped valid in-flight scanner lease completion after archival is separately covered by PR #597/OWB-222; PR #652 does not change that exception.
- The scanner's post-archive exception remains limited to terminal processing under an exact valid lease acquired before archival. Do not permit new upload/confirmation/finalization lease acquisition after closure.


## Evidence metadata and finance close-conflict response contract — PR #654/#655 (26 December 2026)

- PR #654 merged as `74dc65e59386abd92b903626645d8fe68a9a58a0`; exact-head CI `51926163688` passed 3/3. The evidence metadata creation and upload-session creation handlers are raced together against a PostgreSQL period-close transaction. Both wait on the authoritative period lock; when closure commits first, both return 409 and leave no new metadata/session or success audit.
- PR #655 merged as `981aa7de9d1e85d157a3e5032f9f0ece4f05f8f1`; exact-head CI `51927731988` passed 3/3. Existing Budget Plan, Fund Request, and Cashbook adjustment close-wins tests now reject HTTP 503 as a valid outcome and require HTTP 409 for a serialization/archival conflict. This is a stricter test contract, not evidence for untested writer families.
- No production database grants, trigger ownership, external worker paths, or storage-provider assumptions are certified by these PRs. OWB-243 and production privilege checks remain open.


## Operations close-wins evidence extension — PR #657–#659 (26 December 2026)

- PR #657 merged as `f57e45ceddea64cecf7a4698f905af835febdd55`. The test exercises the authenticated Proker creation route against a concurrent period archive and verifies HTTP 409 with no project or audit side effect. Post-merge CI `51930073428` passed 3/3.
- PR #658 merged as `9ca70521d36cbc2ba176a41356d1f17b1c47e44f`. The activity creation HTTP route is proven to wait on the authoritative parent-period lock and lose to archival with HTTP 409; no activity/event/audit side effect remains. Exact-head CI passed 3/3.
- PR #659 merged as `11bda546ab03cf6a2e6af184161d100af45aa8b6`. Activity need and rundown creation HTTP routes are raced concurrently against period closure; both return 409 and leave no child rows/events/audit. Exact-head CI passed 3/3.
- These additions extend selected Operations create-route evidence only. Do not infer complete period-close safety for all Operations routes, workers, direct SQL, or external systems. PR #660 issue creation coverage is pending CI.
