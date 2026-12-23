# Delegation history export — production enablement gates

**Status:** post-merge implementation checklist. This document does not enable routes, UI, permissions, database grants, or production infrastructure.

## Verified repository state
- [x] Delegation history read model and scoped visibility service are implemented.
- [x] Structured append-only delegation export audit ledger and writer are implemented.
- [x] Bounded export service requires a successful audit write before returning PDF bytes.
- [x] Unicode-capable in-memory PDF renderer embeds the repository-pinned Noto Sans static TrueType font; no runtime download or deployment font path is required.
- [x] Font provenance, SIL Open Font License, pinned upstream revision, SHA-256, and binary structure are recorded and tested.
- [x] PR #153 merged after Go API/database, Web, and real-browser E2E checks passed.
- [ ] Production database trust boundary has not been verified.
- [x] Independent PDF structural parsing and truncation rejection are covered by PR #155 (merged; CI passed).
- [x] Independent text extraction, Unicode preservation, and record/event completeness are covered by PR #157 (merged; all three CI checks passed).
- [x] PDF JavaScript detection, malformed-font rejection, and canceled-render behavior are covered by PR #160 (merged; all three CI jobs passed). Additional-actions detection is covered by PR #171 (merged; CI passed).
- [x] Long names/reasons, multi-page extraction, and invisible-formatting-character sanitization are covered by PR #162 (merged; all three CI jobs passed).
- [x] 101-record rejection is covered by PR #168 (merged; all three CI checks passed); exact 100-record acceptance is covered by PR #173 (merged; all three CI checks passed).
- [x] The 8 MiB output boundary (empty rejection, exact-limit acceptance, over-limit rejection) is covered by PR #174 (merged; all three CI checks passed).
- [ ] No export HTTP route or UI is registered.
- [ ] No delegation management permission or route is enabled.

## Gate A — deployed database trust boundary (blocking)

Perform read-only inspection against the actual deployed database, after the deployment target is selected. Record evidence without exposing credentials or personal data.
- [ ] Identify current and session database principals used by the API.
- [ ] Inspect role attributes, inherited memberships, and SET ROLE paths.
- [ ] Inspect ownership of schemas, tables, sequences, functions, triggers, and SECURITY DEFINER routines.
- [ ] Inspect effective grants, including PUBLIC, schema privileges, default privileges, and inherited privileges.
- [ ] Confirm the API runtime principal cannot directly forge or alter delegation lifecycle events, canonical state, or export audit records.
- [ ] Inventory migrations, operational scripts, scheduled jobs, manual DBA procedures, and external writers that can mutate these objects.
- [ ] Verify append-only protections are effective under the real runtime principal, not merely under the migration/test owner.
- [ ] Establish an authenticated actor provenance channel that the runtime caller cannot forge. Do not use caller-settable GUCs or request-body actor IDs.
- [ ] Preserve query outputs/evidence in a reviewed security record with secrets redacted.

**Pass condition:** the actual deployed privilege graph and all effective write paths are understood; runtime direct-DML forgery is prevented; authenticated actor provenance is unforgeable. Otherwise stop and request a separate security/infrastructure decision. Do not invent role names or grants.

## Gate B — PDF font, structural validity, and rendering

### Completed
- [x] Select and pin a maintained TrueType font with Indonesian/Unicode coverage.
- [x] Verify redistribution/embedding license and record exact font version, upstream source, commit, and SHA-256.
- [x] Embed font bytes in the application artifact; no request-time font download or external filesystem path.
- [x] Add an independent PDF parser in tests and require it to parse generated documents and page trees successfully (PR #155).
- [x] Verify text extraction preserves Indonesian punctuation/diacritics and expected delegation fields (PR #157; all three CI checks passed).
- [x] Verify all generated pages are reachable and expected records/events are present after extraction; detect silent truncation (PR #157; all three CI checks passed).
- [x] Test PDF active-content/JavaScript detection, malformed font rejection, and canceled-render behavior (PR #160; all three CI jobs passed).
- [x] Test long names/reasons, multi-page extraction, and control/invisible formatting sanitization (PR #162; all CI passed).
- [x] Test exact 100-record acceptance (PR #173) and 101-record rejection (PR #168); both merged with all three CI checks passed.
- [x] Test empty output rejection, exact 8 MiB acceptance, and over-8 MiB rejection (PR #174; all three CI checks passed).
- [x] Test 5,000-event and 256 KiB source-text caps.
- [x] Inspect the generated synthetic 35-record PDF artifact visually for clipping, layout, font rendering, and page breaks (PR #184 artifact; 9-page A4 PDF inspected after rendering all pages with Poppler and Ghostscript; no clipping, out-of-bounds text, broken glyphs, or split records observed). This passes the fixture visual-review gate only; it is not a production-data or deployment rendering review. Automated pdfcpu structural parsing and validation-notice rejection are enforced at runtime (PR #179; all three CI jobs passed).
- [x] Keep the renderer fail-closed on parse/render errors; PR #179 merged after all three CI jobs passed. Runtime independently parses every generated PDF and rejects parser errors or any validation notice.

## Gate C — authenticated read/export HTTP boundary (not yet registered)
- [x] Build a thin handler that derives actor identity only from the authenticated server session (PR #187 PostgreSQL-backed session integration test).
- [x] Reject caller-supplied actor filters; broader grantor, role, scope, visibility, and permission-field rejection remains subject to the complete request-validation review (PR #187).
- [x] Reuse the same server-side visibility service for history and export; never trust client-provided role or scope (PR #187 confirms identical history/export record projection for authenticated grantor and delegate).
- [ ] Verify Ketua OSIS sees only own-issued grants and Wakil sees only grants where they are delegate; unrelated users receive indistinguishable not-found/denied behavior.
- [ ] Confirm closed-period records remain read-only and status is derived from database state.
- [ ] Require a valid original grant period and normalized, allowlisted filters.
- [x] Return the PDF as a private attachment with no-store protections; do not persist it or expose a public object URL (PR #187 verifies `private, no-store`).
- [x] Verify attachment disposition, PDF content type, and `nosniff` response header (PR #187). Full filename/error-mapping review remains open.
- [ ] Keep the handler unregistered until Gates A and B plus all required tests pass.

## Gate D — audit and failure behavior
- [ ] Confirm every completed export attempt records actor, period, normalized filters, outcome, timestamp, and result count without recording PDF contents, names, or reasons.
- [x] Confirm success audit commits before any PDF bytes are released (existing export service tests and PR #187 verifies persisted success audit metadata).
- [ ] Confirm renderer, history query, overflow, and request-cancellation failures attempt bounded failure-audit persistence.
- [ ] Confirm audit persistence failure never returns a PDF.
- [x] Review invalid actor/filter and authentication-denial behavior: PR #189 records invalid filters as authenticated denied events and invalid/missing sessions as anonymous denied events; PR #191 verifies these events persist in PostgreSQL for history and export denials. The integration test also verifies server-generated request correlation and that an invalid session token is not copied into audit fields. Broader authorization-denial coverage remains open.
- [ ] Verify export audit rows are immutable and protected from direct runtime mutation under the actual production role.
- [ ] Test database outage, timeout, client disconnect, and partial response behavior.

## Gate E — integration and release evidence
- [x] Add HTTP integration tests against real PostgreSQL and the authenticated session middleware (PR #187; real session service; test-only `OWEB_TEST_DATABASE_URL`).
- [ ] Test Ketua own-issued, Wakil recipient, unrelated actor, inactive account, ended appointment, archived period, revoked, expired, scheduled, and legacy NULL grant-period cases.
- [x] Compare list and PDF record sets for identical filters and actor (PR #187 covers authenticated grantor and delegate).
- [ ] Test concurrent period closure/read/export behavior and confirm no mutation is possible through export.
- [x] Run Go API/database, Web, and Browser E2E checks on the final integrated commit (PR #187; all three jobs passed).
- [x] Verify PostgreSQL persistence of anonymous authentication denials and authenticated invalid history/export filter denials (PR #191; all three CI jobs passed, including real API browser E2E with PostgreSQL).
- [ ] Obtain security review of Gates A–D and record explicit pass/fail evidence.
- [ ] Only then propose route registration and any narrowly scoped permission decision in a separate reviewed change.

## Explicit non-goals
This checklist does not authorize delegation CRUD routes, access.delegation.manage grants, UI exposure, database role/grant changes, hosting/storage configuration, or notification-provider selection. The delegation management feature remains disabled until its own trust-boundary gates pass.
