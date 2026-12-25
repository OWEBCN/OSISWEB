# Archived-Period Historical Read Boundary Audit

**Status:** bounded source audit; documentation only. Initial findings are historical and are superseded only where the current-state addendum below says so.  
**Initial baseline:** PR #229 (`db56305ed4ab10a3ece7299890e49fcc9f3ea1c5`). **Current reconciliation:** PR #638 (`a6455b34e0fbb2a9ab86353f8561fdd400a9e862`).  
**Purpose:** distinguish current-period member views from read paths that are structurally period-scoped and may serve archived records. This document does not authorize new access or change runtime behavior.

## Findings (initial audit snapshot; see current-state addendum below)

### 1. Member history endpoints are active-period views, not archive history

Inspected sources:

- `apps/api/internal/member/http.go`
- `apps/api/internal/member/appointment_history_reads.go`
- `apps/api/internal/member/membership_change_history_reads.go`
- `apps/api/internal/member/change_request_reads.go`

Observed behavior:

- Member detail, appointment history, membership-change history, and member-specific division-placement options use `memberPeriodScope`. That resolver joins memberships and periods with `p.status='active'` and active membership/member status.
- Appointment history additionally joins `organization.periods` with `p.status='active'`.
- Membership-change history filters `p.status='active'`.
- The review queue resolves `activePeriodScope`; the submitter's `mine` view separately queries the active period and filters list rows to active periods.
- Division-placement capability and member search are explicitly active-period scoped.

Conclusion: these endpoints do not establish an archived-period history interface. Their current-period behavior must remain unchanged unless a separately reviewed, period-explicit read design is approved. Do not weaken `memberPeriodScope` or remove active-period predicates as a shortcut.

### 2. Evidence download is explicitly period-scoped and does not itself filter archived status

Inspected sources:

- `apps/api/internal/evidenceupload/handler.go`
- `apps/api/internal/evidenceupload/download.go`

Observed behavior:

- The download route requires `finance.fund_request.read` and resolves scope by verifying the fund request belongs to the exact route period.
- `downloadEvidence` requires the resolved period to equal the route period, joins evidence/version/request by their matching IDs and period IDs, and only returns versions with `scan_status='clean'`.
- The download query does not filter `organization.periods.status`. The request-scope resolver also does not reject archived periods.
- A successful URL issuance is audited as the authenticated user; clean-only download and private presigning behavior remain in force.
- The upload-session read route resolves the period from the persisted session and returns only a session created by the authenticated actor. Its lookup does not filter period status.

Conclusion: these read handlers are structurally capable of resolving records by their persisted period identity without an active-period predicate. This is not, by itself, proof that a particular archived-period actor is authorized: the authorization service must still allow the exact permission and scope. Preserve the existing permission, exact parent/period joins, creator ownership check for upload-session reads, clean-only download rule, and audit behavior. Do not widen the scope or treat a route period ID as authority.

### 3. Authorization middleware does not globally require an active period for every period scope

Inspected sources:

- `apps/api/internal/authz/middleware.go`
- `apps/api/internal/authz/service.go`

Observed behavior:

- Middleware authenticates the session, resolves a server-side scope, calls `Service.Authorize`, and only then invokes the handler.
- For `ScopePeriod`, the evaluator validates the scope and compares role-assignment scope to the exact period ID. The general direct-assignment predicate checks assignment validity and exact scope; it does not universally require the referenced period to be active.
- Separate executive-role checks for `ketua_osis` and `wakil_ketua_osis` explicitly require an active authority period and current appointment. Delegation has its own independent provenance, period, and appointment predicates.

Conclusion: archive visibility cannot be inferred from a blanket “authorization requires active period” assumption. It depends on the exact permission, role/assignment scope, and any role-specific authority predicates. No new role or permission is authorized by this audit.

## Required design constraints before adding archive history

1. Keep current member endpoints active-period-only; do not silently change their resolver or predicates.
2. If archived member history is required, design a separate explicit period-ID read path that first verifies the member's persisted membership in that exact period, then authorizes the existing permission against that exact period. Preserve member privacy and avoid cross-period member enumeration.
3. Keep evidence download bound to the persisted request/evidence/version chain and existing `finance.fund_request.read` authorization. Never relax clean-only download or private object access.
4. Verify each role's archived-period read behavior with real PostgreSQL integration tests, including exact-period assignments, unrelated-period assignments, global assignments where applicable, revoked/expired assignments, and role-specific executive/delegation constraints.
5. Test that an actor authorized for one period cannot substitute another period ID, another member, another request, or another evidence/version ID.
6. Treat historical visibility as read-only. No archive read path may enable mutations, period reopening, assignment revocation, or correction of original records.

## Audit boundary

This is a bounded audit of the named member, evidence, and authorization sources. It does not claim a complete inventory of all Operations/Proker, finance budget/fund-request/cashbook, correspondence, document, delegation, or other historical read routes. Those families require separate handler/query and authorization tests before the period-closure read contract can be marked complete.

No API route, UI, permission, role grant, schema, migration, or production infrastructure is changed by this document.


## Update — 26 Desember 2026: explicit archived member-history routes

The historical finding above that member history has no archived-period interface is superseded for the two narrowly scoped history resources below. The ordinary member directory, member detail, division-placement options, member search, and mutation routes remain on their established active-period scopes.

Current source evidence on main:

- `apps/api/internal/member/http.go` registers explicit `GET /api/v1/organization/periods/{periodID}/members/{memberID}/appointment-history` and `.../membership-change-history` routes. Both retain the existing `member.read` permission and resolve an exact archived period/member pair by joining `organization.periods` to `organization.memberships` with `p.status='archived'`.
- The handler queries bind every row to the authenticated middleware-resolved `scope.PeriodID` and the route `memberID`; archived mode is derived only from the explicit period route. They do not relax `memberPeriodScope` or change active member directory/detail behavior.
- PR #591 adds bounded `limit`/`offset` pagination and exact filtered totals using a read-only PostgreSQL `REPEATABLE READ` transaction, with deterministic ordering. The current page bounds are limit 1–100 and offset 0–10,000.
- These two history routes are read-only and do not grant general archive browsing, period catalog enumeration, other-member change-request access, review authority, or mutation rights. A broader archive browser still requires per-resource field/privacy review and exact-period authorization tests.

This update supersedes only the historical statement that there is no archived member-history path. It does not supersede the audit's requirement to preserve exact period/member binding, existing permission, no cross-period enumeration, and read-only behavior.


## Current-state addendum — PR #638 (26 December 2026)

The original member-history finding above was accurate for its initial audit baseline but is no longer the current implementation state for the three narrow resources below:

- Appointment history: `GET /api/v1/organization/periods/{periodID}/members/{memberID}/appointment-history` accepts an explicitly addressed archived period only when the exact persisted member/membership pair exists; it preserves ended historical appointments. Existing `member.read` authorization is retained.
- Membership-change history: `GET /api/v1/organization/periods/{periodID}/members/{memberID}/membership-change-history` uses the same exact period/member binding and preserves ended/inactive historical membership events under existing `member.read`.
- Personal change-request history: `GET /api/v1/organization/periods/{periodID}/member-change-requests/mine` returns only the authenticated submitter's records for that archived period. It does not create an archived review queue or expose other submitters' requests.
- PR #591 adds bounded pagination (limit 1–100, offset 0–10,000), stable tie-break ordering, exact filtered totals, repeatable-read consistency, and private no-store behavior for appointment/membership-change history.
- PR #638 reconciles the period-close inventory with these routes and explicitly retains active-only member directory/detail, organization structure, division-placement candidate/lookup, and shared review queue. These remain operational views, not archive browsers.

The remaining boundary is per-resource: this audit does not establish historical organization-structure/division-placement views, every Proker/Finance/correspondence/document archive read, or production authorization. Exact-period scope, existing permissions, submitter/member binding, read-only behavior, and no cross-period enumeration remain mandatory.
