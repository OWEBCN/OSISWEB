# Delegation history and PDF export contract

Status: implementation contract; routes and UI remain disabled pending the production database trust-boundary gate.

## 1. Purpose and non-goals

Provide a read-only, period-filterable history of delegation grants and an equivalent PDF export. The history is a projection of the authoritative delegation row plus its append-only lifecycle event ledger. It must not become a second source of truth or a way to mutate a grant.

This stage does not register routes, grant permissions, enable delegation management, select a PDF vendor/provider, or change production database roles. It does not expose proposal contents or any other resource content.

## 2. Visibility and authorization

Visibility is default-deny and is evaluated server-side for every list, detail, and export request:

- A current Ketua OSIS may see delegations that they personally issued, subject to the existing authenticated-session and period scope checks.
- A current Wakil Ketua OSIS may see delegations where they are the delegate.
- The Wakil is a recipient/read-only viewer; this does not grant create, amend, or revoke capability.
- A person who is neither the issuing Ketua nor the named Wakil receives no delegation history by default.
- Another role may read only if a pre-existing, independently approved permission explicitly grants the same resource visibility. This contract does not create such a permission or infer it from broad admin access.
- No caller-supplied actor ID, grantor ID, role, scope, or visibility flag is trusted. Actor identity is derived from the authenticated server session and current appointment/membership data.
- Closed-period records remain readable to a user who satisfies the visibility rule, but their state is shown as period-closed and no mutation capability is implied.

Do not leak whether an inaccessible delegation ID exists: return the same not-found response for absent and out-of-scope records.

## 3. Filters and ordering

Supported filters:

- Original grant period (grant_period_id) — required for an unambiguous filtered export; the list may default to the user's visible current period only if that period is resolved server-side.
- Lifecycle status: active, expired, revoked, period_closed, or all.
- Optional date range over original created_at / creation event time, with inclusive lower and exclusive upper bounds.

Status is derived, never client-authored:

1. revoked when revoked_at is present.
2. period_closed when the original grant_period_id is archived, unless already revoked.
3. expired when ends_at is present and at or before the database current time.
4. active when the grant period is active, starts_at has passed, no revocation exists, and explicit expiry has not passed.
5. A future starts_at grant is not active yet; expose it as scheduled in the UI/API rather than mislabeling it active. scheduled is a display state, not a new lifecycle event.
6. Legacy rows with NULL grant_period_id are excluded from ordinary active/authorized results and surfaced only in a separately approved reconciliation view; never infer their period.

Order newest creation first, then stable delegation UUID. Pagination must use a stable cursor and a bounded page size. Export must apply exactly the same filters and visibility as the list/detail view.

## 4. History fields

The read model may expose only:

- Delegation identifier (opaque UUID), original grant period identifier and safe period label.
- Grantor and delegate display names as permitted by existing directory visibility.
- Exact permission code(s) and safe human-readable labels from the authoritative permission catalog.
- Scope type and its safe period/division label; global scope is displayed only when it is genuinely persisted and authorized.
- Start time, optional explicit expiry, created time, derived current status.
- Immutable revision number, event type, actor display name, event time, and reason.
- Revocation actor/time when represented by the terminal event.

Do not expose session tokens, internal credential data, IP addresses, user-agent strings, database role information, raw SQL, private resource contents, or unbounded arbitrary JSON snapshots. Canonical before/after snapshots remain internal audit material. The public history response should project an allowlisted subset of fields from each event.

## 5. PDF export

- PDF export is a read-only representation of the exact filtered history result; it does not change grant state.
- The PDF contains a generated-at timestamp, selected period, selected status/date filters, and the same allowlisted fields as the history view.
- Apply the same visibility predicate and filters before rendering. Do not create a broader export-only permission.
- Use server-side generation. Return as a private, non-cacheable attachment; do not publish a public URL or place the file in object storage by default.
- Bound the number of records and output size. If the requested range exceeds the configured bound, return a clear validation error and require narrower filters; never silently truncate.
- Escape/encode user-controlled reason and display-name text for PDF rendering. Do not allow user content to inject markup, links, or document actions.
- Audit each export attempt with authenticated actor, timestamp, selected period, normalized status/date filters, outcome, and result count. The current generic audit writer has no structured filter metadata field, so implementation must add a dedicated append-only export audit record (or a separately reviewed structured audit extension) rather than packing filters into reason_code. Do not place document contents, reasons, names, or secrets into audit metadata. The record must be immutable and access-controlled; export must fail closed if it cannot be written.
- A failed render or audit write must not return a successful export. Audit failures fail closed.
- Do not persist generated PDFs unless a separate retention/security policy explicitly approves that storage path.

## 6. Implementation sequence

1. Add a read-only repository query with one shared server-side visibility predicate, status derivation, stable pagination, and period/status filters.
2. Add integration tests for Ketua-own-issued, Wakil-recipient, unrelated user denied, archived period read-only, revoked/expired/scheduled states, and legacy NULL grant-period exclusion.
3. Add a thin authenticated handler that derives actor identity only from the session. Keep it unregistered until the DB trust-boundary gate passes.
4. Add a PDF renderer only after checking repository dependencies and selecting a maintained, offline-capable implementation. Keep it in-memory and bounded; no provider assumption.
5. Add export audit tests proving actor/filter/outcome are recorded and contents/secrets are not.
6. Add UI only after the API authorization and read/export tests pass. The Wakil view remains read-only.
7. Register routes and grant any required permission only after production runtime DB identity, ownership, inherited memberships, effective privileges, direct-DML denial, and trusted actor provenance have been verified.

## 7. Acceptance tests

- Ketua A can see only grants issued by Ketua A; Ketua B cannot see them.
- Wakil A can see only grants where Wakil A is the delegate.
- A user outside both identities receives no result and cannot infer existence by ID.
- Closed-period grants remain visible as period_closed to authorized viewers, but create/amend/revoke remain unavailable.
- Revoked and expired grants remain visible in history with their terminal status.
- Future-start grants are shown as scheduled.
- NULL grant-period legacy rows are not treated as active and are not assigned a guessed period.
- List and PDF export return the same filtered record set.
- Export audit includes actor, timestamp, scope/period, normalized filters, outcome, and count, but not the PDF contents or sensitive fields.
- Pagination and export bounds prevent unbounded memory or response sizes.
- No route, permission grant, provider integration, production role change, or feature activation occurs as part of this contract.
