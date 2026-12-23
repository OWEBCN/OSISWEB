# Period Closure Database Trigger and Indirect-Writer Audit

**Status:** source-level audit slice; not a production database privilege audit.  
**Baseline:** `main` after PR #225 merge (`b536d67d339c8cd68648e7dafb0a9e835ca16c18`).  
**Scope:** migrations `00032`–`00049` that define finance, delegation, checklist, or period-lifecycle triggers/functions.  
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
| `00047_period_archive_is_final.sql` — `periods_archived_final_guard` | Rejects any update that changes an already archived period to a different status. | The no-reopen database guard **already exists**. It protects finality, but does not create/authorize closure, record `closed_at/closed_by`, serialize child writers, or prevent direct active-to-archived updates by a principal with table privileges. |
| `00048_checklist_period_first_lock.sql` — checklist template instantiation function | Resolves Proker period, locks `organization.periods` first, rejects archived state, then locks/revalidates Proker and template before inserts/events. | Positive period-first database-function pattern. Keep this order and concurrency coverage. |
| `00049_finance_evidence_finalization_period_binding.sql` — finalization lease guard | Requires a finalization start timestamp and makes it immutable for the same lease. | Enforces lease identity/timing, not the period lock itself. The close-vs-finalize protocol also depends on the API transaction and the approved in-flight terminal scanner exception. |

## Concrete conclusions

1. Database triggers in the finance area primarily protect document workflow, evidence state, append-only history, and audit integrity. They do not collectively form a universal parent-period guard.
2. A trigger that locks a request, revision, or cashbook row can create a lock-order inversion if an application path locks that child first and later tries to lock the period. The required order remains: resolve authoritative parent IDs without locking; lock the period row; verify writable state; then lock request/document/child rows; write business state and audit atomically.
3. Delegation lifecycle and checklist template instantiation already demonstrate period-first DB-level locking. Their exact order should be preserved.
4. Migration `00047` already provides the database no-reopen invariant. Earlier inventory passages that describe the absence of an archived-final trigger are historical observations from before migration `00047`; they must not be read as current-main state.
5. No trigger reviewed here establishes that production runtime roles cannot bypass these guards by owning tables, disabling triggers, using elevated `SECURITY DEFINER` functions, or writing through a separate principal. This requires a separate production privilege/ownership inspection when the production database and deployment provider are selected. No production infrastructure is selected now.

## Required verification before closure runtime work

- Add/retain PostgreSQL integration tests for close-vs-budget, fund-request, cashbook, evidence-row, upload-session, delegation, and checklist writes. Assert that a write either commits before closure or fails after closure; never allow a business write to commit after closure commits.
- Test lock ordering for every trigger that acquires a child row lock, especially evidence/session and cashbook paths, against the application's parent-period-first transaction.
- Test direct SQL attempts under the actual least-privilege runtime role, not a table owner/superuser: insert/update/delete/truncate boundaries, trigger disable/alter privileges, and function execution/ownership.
- Keep scanner terminal completion separate: only an already-authorized in-flight lease/version may finish after closure; no new upload/evidence work is allowed after closure wins.
- Enumerate remaining migrations, every SQL function/trigger, all API package writers, command entrypoints, scripts, and external processes before declaring the repository-wide writer audit complete.
- Do not infer production role grants or runtime privileges from migration ownership or local test fixtures. Production database access and deployment selection remain prerequisites for that operational audit.

## Explicit non-changes

No migration, trigger, API route, role grant, UI, worker, R2/ClamAV deployment, or production database privilege was changed by this audit. The Pembina authorization proof and period-scoped historical-read design remain separate blockers. No closure endpoint or UI should be implemented until those blockers and the remaining writer audit are resolved.
