# Closed Period Behavior Contract

## Status

This is the governance/compatibility contract for period closure. The initial period-close runtime slice is already implemented and merged by PR #616, with follow-up database lifecycle guards in PRs #618, #621, and #624. The contract remains relevant for outstanding-work handling, historical access, Finance book closeout, and production gates; it is not a claim that those broader capabilities are complete.

This document consolidates approved governance decisions and the repository findings needed to operate and extend period closure safely.

## Approved governance decisions

- A period may be closed by either Ketua OSIS or Pembina acting independently.
- The authenticated server session is the source of the closing actor. A client-supplied actor ID is never trusted.
- Closure is final and permanent. A closed period must never be reopened or returned to `active`.
- Pending finance transactions/workflows, proposals, and operational tasks do not block closure.
- Closure does not complete, cancel, delete, rewrite, or silently transfer outstanding work. Their original period association and histories remain traceable.
- A post-closure correction must be a separately authorized and audited correction/annotation. It must not reactivate the period or alter the original closure timestamp, actor, or closure event.
- Financial evidence is retained for at least five years from the authoritative close timestamp. Active legal, audit, or dispute holds suspend destruction.

## Current repository facts

### Period schema

The base migration `database/migrations/00002_create_identity_organization_tables.sql` defines `organization.periods` with `starts_on`, nullable `ends_on`, status values `draft`, `active`, and `archived`, and created/updated timestamps. A partial unique index permits at most one active period.

Migrations `00057`–`00060` now add paired immutable `closed_at` and `closed_by` metadata and enforce active-only archival, reject direct archived inserts, and reject DELETE/TRUNCATE of archived periods. Legacy archived rows may still have NULL closure metadata; they must not be assigned inferred retention dates.

### Active-period assumptions

The repository contains multiple explicit active-period filters. Examples found during the audit:

- `apps/api/internal/member/http.go` resolves the active period for member operations.
- `apps/api/internal/member/mutations.go` requires the member's period to be active when applying the relevant membership-change mutation.
- `apps/api/internal/authz/catalog.go` lists only active periods in the role-assignment catalog.
- `apps/api/internal/authz/assignments.go` checks that the authority period is active for the relevant assignment path.
- Operational mutation handlers such as `apps/api/internal/operations/update.go` require the parent Proker's period to remain active.

Historical-read status is now narrower than the initial audit: explicit archived-period appointment and membership-change routes exist for an exact member/period pair (PR #586); a submitter-only archived change-request history route exists (PR #588); bounded history pagination is implemented (PR #591). The current directory/detail, organization-structure, division-placement candidate/lookup, and shared review-queue routes remain active-period operations. Therefore, do not claim a general archive browser or full historical visibility for every resource family.

These are examples, not a complete inventory of every period-bound handler. A route-by-route read/write/background-job audit is required before rollout.

### Period closure workflow

The initial design review found no close command. That gap was closed by PR #616: `GET /api/v1/organization/periods/closable` and `POST /api/v1/organization/periods/{periodID}/close`, with `/organization/periods` UI. PRs #618, #621, and #624 added database lifecycle guards. This does not complete Finance book closing, balanced journals, handover, outstanding-work processing, retention/hold/destruction, or production operations.

## Required behavior contract

### State transition

- Only an existing `active` period can be closed.
- The closure transition is `active -> archived`, performed only by an explicit close command.
- `draft -> archived` and all transitions out of `archived` are denied unless a separate future governance decision explicitly defines them.
- No generic period update endpoint may change an archived period back to active.
- A duplicate close request must not replace the original close actor or timestamp. Return a stable already-closed/conflict result without mutating closure metadata.

### Closure metadata

Implemented by migration `00057` and guarded by follow-up migrations `00058`–`00060`:

- `closed_at TIMESTAMPTZ`: authoritative server/database timestamp for successful closure.
- `closed_by UUID`: authenticated user who executed closure.

Both values are written in the same transaction as the active-to-archived transition and immutable audit event. They are set once and cannot be changed or cleared through ordinary APIs or guarded database update paths.

Use `closed_at + INTERVAL '5 years'` for the financial-evidence minimum retention clock. Do not infer closure time from `ends_on`, `updated_at`, migration time, or archive status alone.

### Authorization

- Permit only the approved Ketua OSIS and Pembina roles to execute closure.
- Evaluate the actor's current authenticated identity and approved role at execution time.
- Either role can close independently; do not require a second signature.
- Do not grant closure authority to Admin, other officers, or system actors by inference.
- The implementation uses a dedicated `organization.period.close` permission granted only to `ketua_osis` and `pembina`; it does not broaden unrelated permissions.

### Outstanding work

Closure is not gated on pending finance transactions, proposals, or operational tasks. The close transaction must not mutate those records. Their own workflow state, period foreign keys, and append-only event histories remain intact.

A separate follow-up audit must identify how users can continue to read and, where explicitly authorized, process outstanding items after closure. Narrow archived member-history reads now exist as described above; other resource families must be verified independently. Any permitted post-closure processing must be narrowly specified and audited; it must not implicitly reopen the period.

### Reads and writes after closure

- Historical reads remain subject to existing authorization and data scope. Do not expose all archived-period data merely because it is historical.
- Ordinary business mutations scoped to a closed period are denied by default.
- A narrowly defined post-closure correction or outstanding-work action may be added only after its authority, allowed fields/state transitions, and audit semantics are specified.
- Corrections preserve the original values/events and add new correction records or annotations; they do not rewrite history or closure metadata.
- A closed period must not appear as an active period in selectors that initiate new-period work. Historical archive browsing requires a separately authorized read path; do not silently broaden existing catalog permissions.

### Audit and failure semantics

- Successful closure, including period ID, actual actor, and authoritative timestamp, is recorded immutably in the same transaction as the state transition.
- Unauthorized attempts and invalid state transitions are denied and logged using the existing security/audit conventions where available.
- Database errors or audit-write failures fail the closure transaction closed: neither the period transition nor closure metadata may commit without the audit event.
- Concurrency must be serialized/guarded so two simultaneous requests cannot replace the first closure metadata or create duplicate terminal events.

## Legacy archived periods

Legacy archived periods may have no authoritative close timestamp because they predate migration `00057`. Do not backfill from `ends_on`, `updated_at`, or migration time. Until an evidence-based backfill policy is separately approved and applied, those specific rows are not eligible for automated financial-evidence destruction based on a calculated five-year date.

## Remaining work and verification gates

1. Continue route-by-route inventory of period-bound mutations, background jobs, and read paths; the source inventory is bounded and does not prove absence of external writers or DBA bypass.
2. Preserve the implemented Ketua OSIS/Pembina close authority without adding unrelated grants.
3. Define any narrowly scoped post-close correction/annotation or outstanding-work processing only after its authority, fields, state transitions, and audit semantics are approved.
4. Retain the implemented database guards and add regression coverage if new period mutation paths appear.
5. Keep legacy archived periods with NULL `closed_at` out of automated retention/destruction eligibility; never infer dates from `ends_on`, `updated_at`, or migration time.
6. Finance book closing, balanced adjustment journals, handover records, retention/legal holds/destruction, and production operational evidence remain separate acceptance gates.

No production hosting, database privilege, R2, scanner deployment, or backup configuration is implied by this design.


## Implementation update — initial closeout slice

The current implementation branch adds migration `00057_period_closure_metadata_and_authority.sql`, the `organization.period.close` permission mapped only to `ketua_osis` and `pembina`, and the authenticated routes `GET /api/v1/organization/periods/closable` and `POST /api/v1/organization/periods/{periodID}/close`. The close transaction locks the period row first, evaluates the existing scoped authorization engine, changes only `active -> archived`, records database-generated `closed_at` and session-derived `closed_by`, and writes `organization.period.closed` in the same transaction. The API rejects draft/non-active periods; a database trigger requires paired closure metadata and prevents reopening or changing it. Legacy archived periods retain NULL closure metadata; no date is inferred or backfilled. A dedicated `/organization/periods` page presents the action only for periods returned by the authorized API.

This is not yet the full period closeout/handover capability. The route/write-family inventory, post-close outstanding-work workflows, book closing, adjustment journals, archive/retention/hold/destruction, and production evidence gates remain separate work. PR #616, #618, #621, and #624 are merged with their exact-head CI passing. The period-close transition is implemented; the broader closeout and production gates listed above remain open.
