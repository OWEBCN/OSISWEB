# Period-Scoped Historical Read Compatibility Contract

**Status:** partially implemented on `main` by PR #586 (explicit archived appointment/membership-change history), PR #588 (submitter-only archived change-request history), and PR #591 (bounded pagination for member history). The full historical-read contract and period-closure gates remain incomplete.  
**Baseline:** `main` after PR #227 merge (`850cfa39c92d97c5830399c28cbe2eba6e7af705`).  
**Scope:** member, appointment, membership-change, change-request, and division-placement read paths.  
**Security invariant:** closing a period must not erase authorized historical facts, and historical access must not become a cross-period directory or a new permission grant.

## Current source findings

| Source | Current behavior | Compatibility gap |
|---|---|---|
| `member/http.go` — `memberPeriodScope` | Resolves a member's period by joining membership/member and requiring `period.status='active'`, `membership.status='active'`, and `member.status='active'`. | Cannot resolve a closed period or a member whose membership ended. |
| `member/http.go` — directory/detail/list | Operational directory and detail SQL require active period and active membership/member. | Keep these as current operational views; do not silently convert them into archive browsing. |
| `member/appointment_history_reads.go` | Route uses `memberPeriodScope`; SQL requires parent period active and membership active. | Existing history endpoint is not a closed-period archive reader; ended membership facts are hidden. |
| `member/membership_change_history_reads.go` | Route uses `memberPeriodScope`; SQL requires membership active and period active. | Closed-period timeline is unavailable; inactive/ended membership history is also excluded. |
| `member/change_request_reads.go` | Personal list resolves the single active period and constrains to submitter; shared review queue uses active-period scope and active-period SQL. | No explicit period-addressed historical request view. Personal submitter restriction must remain intact. |
| `member/division_placement_reads.go` | Member/placement lookups require active period and active membership; candidate and option lookups are operational. | These are current placement tools, not historical placement records. Do not repurpose them as archive readers. |
| `member/mutations.go` | Mutation eligibility checks active period/membership/member. | Keep these mutation gates; historical read support must not make an archived record writable. |

## Implemented slice — PR #586 (merged; exact-head and post-merge CI passed)

The following explicit, read-only routes are added without changing current operational routes:

- `GET /api/v1/organization/periods/{periodID}/members/{memberID}/appointment-history`
- `GET /api/v1/organization/periods/{periodID}/members/{memberID}/membership-change-history`

Both routes require the existing `member.read` permission and resolve authorization scope from the exact persisted archived period/member membership pair. The resolver rejects malformed IDs, non-archived periods, and member/period mismatches. The handlers include ended membership/appointment rows and associated immutable request events only on these explicit archive paths. Current member directory/detail/placement/mutation and legacy current-period history routes retain their existing active-period and effective-date behavior. No new permission, role grant, or executive-role exception is added. PostgreSQL integration coverage is included for exact-period Pembina access, denial to a Pembina assigned only in another period, mismatch denial, and no-store headers.

This is only the member appointment/membership-change slice. It does not add a general archive browser, period list API, archived change-request review queue, or period-close endpoint. Ketua/Wakil authority still follows its existing active-appointment checks; do not infer archive access for those roles. Pagination and remaining historical resource families are still to be audited.



## Additional personal-history slice — archived submitter-only change requests

Merged PR #588 adds one explicit route:

- `GET /api/v1/organization/periods/{periodID}/member-change-requests/mine`

This route authenticates the real session actor and returns only rows whose `submitted_by` equals that actor and whose request belongs to the exact requested period. The period must exist and have `status='archived'`; active, draft, malformed, and unknown period identifiers fail closed. It does not invoke or broaden the Pembina review-queue permission and does not expose another submitter's request. Historical membership/member inactivity does not erase the authenticated submitter's own recorded request. Pagination retains the existing bounded limit/offset and deterministic `created_at DESC, id DESC` ordering; responses retain no-store/no-cache headers. The legacy `/member-change-requests/mine` remains active-period-only and the shared review queue remains active-period-only and permission-gated.

This route is a personal self-history view only. It does not authorize review, decision, cancellation, revision, or mutation of archived requests. Those remain rejected by the existing writable-period lock.

## Required read contract

1. **Explicit period identity.** A historical request must name one persisted `period_id` in the route/resource. Do not infer a historical period from a member's current membership or accept an unscoped “all periods” request.
2. **Same existing permission.** Continue to require the existing permission (for example `member.read` or the relevant existing request-read permission). Resolve the authorization scope to exactly the requested persisted period and let the existing authorization service evaluate the caller's current role/assignment/delegation against that period. Do not add role grants or treat a human-readable public period code as authority.
3. **Resource binding.** For member history, query by both `member_id` and the explicitly requested `period_id`, joining through the membership row. A mismatched member/period pair returns the same non-disclosing not-found/denied behavior as other out-of-scope resources.
4. **Historical facts, not current eligibility.** Appointment and membership-change history must preserve ended/inactive membership and appointment facts where the existing data model records them. Return their historical statuses/dates; do not represent them as current office or current membership.
5. **No accidental cross-period expansion.** The current member directory, active organization structure, division-placement candidate search, and operational pickers remain active-period views. Archive visibility is a separate explicit resource path, not a relaxation of their global predicates.
6. **Submitter privacy.** Personal change-request history remains filtered to the authenticated submitter. A shared/reviewer history path remains subject to its existing permission and period/division/resource scope; an explicit period ID does not grant access to another submitter's requests.
7. **Read-only guarantee.** Historical routes are SELECT-only. Existing mutation endpoints continue to reject archived periods under their existing period-first transaction lock. Never use a historical read scope to authorize mutation.
8. **Stable pagination and audit.** Paginated historical lists must have deterministic ordering with a unique tie-breaker. Any read audit required by existing policy must retain the real authenticated actor and requested period; do not synthesize membership or appointment events.

## Suggested route shape (design only)

Use a period-addressed path for archive-specific reads, for example:

- `GET /api/v1/organization/periods/{periodID}/members/{memberID}/appointment-history`
- `GET /api/v1/organization/periods/{periodID}/members/{memberID}/membership-change-history`
- `GET /api/v1/organization/periods/{periodID}/members/{memberID}/change-requests` (only if policy authorizes this view; personal variant must enforce submitter identity)
- A separate period-addressed organization structure/history read only if a concrete consumer and existing permission scope are identified.

This is a route-contract proposal, not an authorization approval or instruction to expose every endpoint. Reuse the existing permission identifiers and scope evaluator. The resolver must validate that the period exists and that the requested member has a membership row in that period; it must not require that the period or membership is currently active.

## Required negative and positive tests

- Authorized actor reads an archived period's member/appointment/membership-change facts within their exact existing period scope.
- Same actor cannot read another period by substituting `periodID`.
- Member ID from Period A paired with Period B is denied/not-found and leaks no member details.
- A user cannot read another user's personal change requests by changing member/request IDs.
- An authorized reviewer sees only requests in the reviewer’s permitted period/resource scope.
- Ended membership and inactive historical appointment facts remain visible as historical facts, but never appear in current member directory/current office pickers.
- An archived-period history GET succeeds while every corresponding mutation remains denied.
- Unknown period, malformed UUID, absent membership association, and revoked/expired authority fail closed.
- Pagination is stable across equal timestamps and does not duplicate/skip rows.
- No endpoint returns an unbounded cross-period list.

## Gates before implementation

- Confirm the exact existing permission and scope behavior for each proposed route with authorization integration tests; do not assume `member.read` alone authorizes every data family.
- Confirm the data model's authoritative history tables/events and distinguish current-state rows from immutable history.
- Add the period-addressed route resolver and SQL together; do not merely remove `p.status='active'` predicates from existing routes.
- Keep active operational routes unchanged and keep all historical handlers read-only.
- Do not implement a closure endpoint until the separate complete writer/worker lock-order audit and the narrowly proven Ketua OSIS/Pembina close-authorization path are resolved.

## Explicit non-changes

This contract does not change runtime code, schema, permissions, role grants, UI, production infrastructure, or retention policy. It does not approve a global archive browser, new roles, or broader member/request visibility. It does not change the approved final/no-reopen closure policy.


## Bounded pagination for member history reads

The active-period and explicit archived-period appointment-history and membership-change-history GET routes support the same bounded offset contract:

- Optional `limit` defaults to 100 and must be an integer from 1 through 100.
- Optional `offset` defaults to 0 and must be an integer from 0 through 10,000.
- Responses include `limit`, `offset`, and the exact filtered `total` alongside `items`.
- Appointment rows sort by effective start date ascending (NULL first), then immutable appointment ID. Change requests sort by creation time descending, then immutable request ID.
- The count query uses the same exact member/period and active-versus-archived predicates as the row query.
- Invalid pagination parameters return 400. Existing authentication, `member.read`, period scope, archived-state requirement, resource binding, read-only behavior, and private no-store headers are unchanged.
- The member detail UI requests 25 rows at a time and exposes independent keyboard-accessible previous/next controls for the two history lists.
