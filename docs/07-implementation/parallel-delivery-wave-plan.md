# OWEB — Parallel Delivery Wave Plan

> Status: execution plan, not a product-policy approval.  
> Baseline: `main` at `11c12f056aeb01d1126e6e6eb43c05a4a2d28556` (24 December 2026; PR #396 and progress reconciliation merged).  
> Purpose: increase parallel throughput without weakening authorization, auditability, period boundaries, or CI gates.

## 1. Delivery capacity

Use a rolling queue rather than a fixed small batch:

- Maintain a backlog of at least 50 independently reviewable work packages.
- Start with up to 20 active PRs in a wave when repository capacity permits.
- Increase toward 25–30+ active PRs after stable waves, then scale up to **60 active PRs** only when CI queue time, reviewer bandwidth, merge-conflict rate, and post-merge health demonstrate capacity. The 60-PR target is conditional, not a quota.
- Do not impose a hard PR-count ceiling. The practical limit is the number of independent changes that can be validated and reconciled safely.
- Keep each PR narrow, with one observable outcome and its tests. Split unrelated changes.
- Launch CI as soon as a PR is ready; do not wait for the whole wave.
- Merge in dependency order, rebase/retarget stale branches, and rerun required checks against the final head SHA.

A PR is not considered complete merely because it was opened or because an earlier SHA passed CI.

## 2. Workstream lanes

| Lane | Scope | Parallelization rule |
|---|---|---|
| A — Finance security | Evidence upload/finalization/download, scanner boundaries, finance lifecycle | Independent security tests may run in parallel; shared state-machine or migration changes must be sequenced. |
| B — Finance completion | Cashbook posting, disbursement integration, reconciliation, reporting, closeout | Depends on evidence safety and approved finance workflow rules; do not unlock disbursement early. |
| C — Shared operations (M2.5) | Shared calendar, meetings/minutes, notifications, search, archive | Start with bounded discovery/specification and read-only foundations; avoid assuming notification channels, retention, or archive authority. |
| D — Division extensions (M2.6) | HUMAS, PSDM, MENFOKOM, KESBUD, then BUMF | Each division requires validated workflows and explicit scope/authority; shared primitives may be developed independently. |
| E — Recruitment/member services (M3) | Recruitment, AspiWa, public portal, member self-service | Public exposure and personal-data boundaries require separate review; no accidental publication of private records. |
| F — Help/AI/PWA (M4) | Tutorials, configurable mascot, assistant, PWA | Content and UI shells can be explored independently; AI access must inherit existing user authorization and must not bypass server permissions. |
| G — Release readiness (M5) | QA, security review, backup/restore, monitoring, recovery/load tests | Test plans and evidence inventories can proceed early; provider-specific production configuration waits for explicit infrastructure selection. |
| H — Cross-cutting quality | Accessibility, error handling, pagination, no-store, audit completeness, E2E/default-deny | Independent module-level checks can run concurrently; changes to shared auth/database primitives are serialized. |

## 3. Candidate work packages for the first high-throughput waves

The following are work packages, not claims that implementation already exists. Split them into separate PRs only after inspecting the current code and identifying non-overlapping files/dependencies.

### Ready for safe discovery or implementation

1. Build an endpoint-to-permission inventory for existing M2.2/M2.3/M2.4 routes.
2. Add missing default-deny browser coverage for existing read endpoints, grouped by module.
3. Add pagination/filter boundary tests to existing list endpoints where coverage is missing.
4. Audit no-store behavior for sensitive historical/read endpoints and add regression tests.
5. Audit audit-event completeness for existing business mutations; fix isolated omissions.
6. Audit migration up/down symmetry and permission-catalog cleanup for migrations already merged.
7. Add accessibility and keyboard-navigation coverage to existing operational screens.
8. Add loading, empty, error, and retry-state E2E coverage to existing operational screens.
9. Add API contract tests for malformed UUIDs, invalid enum values, oversized pagination, and strict JSON parsing where applicable.
10. Reconcile implementation docs and progress status against the actual merged source and current CI evidence.

### Gated by existing policy or security prerequisites

11. Complete evidence upload-session authorization and period-boundary proof.
12. Complete evidence finalization against the approved 5 MB and PDF/JPG/JPEG/PNG policy, validating actual bytes and scanning the exact verified bytes.
13. Complete private evidence download with fresh authorization and short-lived access.
14. Complete scanner failure/retry/lease-expiry tests without expanding the scanner's narrow post-closure exception.
15. Complete cashbook posting and disbursement integration only after evidence and finance workflow gates pass.
16. Complete reconciliation/reporting without inventing account codes, payment channels, or dues policies.
17. Implement period closure only after trusted persisted Ketua/Pembina authority, period binding, full writer/trigger serialization, and historical-read boundaries are proven.
18. Implement M2.5 shared calendar/meeting/archive authority only after its ownership, visibility, retention, and cross-period rules are explicitly specified.
19. Implement notification delivery only after channel, recipient, privacy, retry, and delivery-audit policy is settled.
20. Implement M2.6 division workflows only after each division's real process, role authority, data visibility, and audit requirements are validated.
21. Implement M3 recruitment/public portal only with an explicit public/private field allowlist and personal-data review.
22. Implement M4 AI assistant only through existing authenticated APIs and the same authorization checks; no direct database access or hidden permission escalation.
23. Prepare M5 backup/restore, incident response, and load-test plans independent of the eventual hosting provider.
24. Configure production hosting, storage credentials, scanner worker, CORS, or provider-specific deployment only after the infrastructure owner/provider is explicitly selected and approved.

## 4. Dependency and merge discipline

- Independent documentation, accessibility, test-only, and module-isolated work may proceed concurrently.
- Two PRs that edit the same migration sequence, authorization primitive, shared router, or common UI component must coordinate ownership and merge order.
- Schema/API/UI work for one feature should be split only where contracts are stable; otherwise keep it together to avoid unmergeable partial states.
- Dependent PRs must identify their parent PR and must not target a base that omits required migrations/contracts.
- After every merge, re-check the base SHA of remaining PRs. Retarget or rebase stale branches and rerun CI on the new head.
- Never merge based on stale checks, green checks from a different SHA, or a successful subset when required E2E is still running.
- Verify the actual PR state and merge commit after merge; search indexes can be stale.

## 5. Wave operating targets

| Measure | Initial target | Scale-up condition |
|---|---:|---|
| Active PRs | 20 | Increase to 25–30+, then up to 60 only after capacity is demonstrated |
| Backlog | 50+ work packages | Keep at least two waves of ready work |
| PR size | One outcome; prefer narrow diffs | Split when review or CI diagnosis becomes difficult |
| CI | Start immediately when ready | Parallelize by independent PR; prioritize required checks |
| Merge | Continuous, dependency-ordered | No batch merge without final-head verification |
| Failure response | Stop only affected dependency lane | Continue unrelated lanes if their bases remain valid |

These are throughput targets, not permission to bypass review or checks. If CI saturation causes long queues, prioritize security-critical and dependency-unblocking PRs rather than opening more low-value PRs.

## 6. Explicit non-goals

This plan does not approve or implement:
- new production role grants or inferred authority;
- reopening closed periods or weakening period immutability;
- automatic closure exceptions for pending work;
- public access to private finance/secretariat/member records;
- unapproved retention, payment, dues, notification, or division-specific business rules;
- production infrastructure, credentials, buckets, scanner workers, or provider configuration without the required explicit decision.

## 7. Definition of done for each PR

Every implementation PR must state:
1. Exact user-visible or system behavior changed.
2. Authorization and scope boundary, including default-deny behavior.
3. Database migration and rollback impact, if any.
4. Audit/history behavior for mutations.
5. Unit/integration/browser tests added or updated.
6. CI run and exact head SHA that passed.
7. Dependencies and any remaining policy/operational gate.

The wave is successful when validated changes are merged safely—not when a target PR count is reached.


## 8. Scale-up addendum — 600-item verification program (23 December 2026)

The 600-item matrix in `oweb-600-work-item-backlog.md` expands the discovery backlog, not the number of simultaneous code changes.

- Maintain at least 600 uniquely identified audit/verification units across 11 lanes; use status and evidence fields to distinguish verified controls, proven defects, blocked decisions, and non-applicable checks.
- Run 40–80 independent discovery, source-review, test-design, and evidence-reconciliation units concurrently when they do not share mutable files or assumptions.
- Keep implementation PR concurrency initially at 20–30. Increase toward 60 only after at least two stable waves show acceptable CI queue time, reviewer throughput, merge-conflict rate, and post-merge health. If the repository cannot safely validate 60 implementation PRs simultaneously, parallelize 40–80 discovery/test-design/evidence-reconciliation units while keeping implementation PRs within proven capacity.
- Treat PRs as integration units, not work-item counters: one PR may close several tightly related work items, and one work item may require a coordinated multi-PR dependency chain.
- Do not start all 600 implementations at once. Prioritize security defects, dependency-unblocking work, missing regression evidence, and milestone-critical user outcomes.
- Keep policy/provider/authority blockers visible in the matrix. In particular, no inferred Ketua/Pembina authority, no new organizational grants, no closed-period reopening, and no production provider assumptions.


## 9. User-directed scale-up target — up to 60 concurrent PRs (24 December 2026)

- The requested throughput target is up to 60 concurrently active implementation PRs, provided every PR represents a real, independently reviewable change with a concrete test/evidence outcome.
- Start independent lanes together (finance security tests, Operations/Secretariat coverage, Membership read-boundary tests, accessibility/E2E, migration audit, and release-readiness evidence). Serialize shared migrations, authz primitives, shared router changes, and other overlapping files.
- Use the 600-item backlog to select and trace work; do not convert every checklist row into a separate PR. Bundle related tests/fixes when that produces a safer review unit.
- Increase concurrency in measured steps (20 → 30 → 40 → 60). Pause expansion when CI queues saturate, reviewers cannot keep up, conflict/rework rises, or post-merge failures appear.
- Every merge requires final-head CI, dependency order, exact SHA verification, and a post-merge health check. No stale-green merges.
- This scale-up changes delivery throughput only. It does not approve new permissions, business rules, period exceptions, retention/payment policies, or provider-specific production infrastructure.


## 10. Reconciliation — PR #396 (24 December 2026)

- PR #396 is merged at `7f97fca484e6638f75d4cae98a53d8535d309fe3`; its exact-head CI run `51442572185` passed all three required jobs.
- The latest main baseline at the time of this plan refresh is `11c12f056aeb01d1126e6e6eb43c05a4a2d28556`, which includes the progress-record commit.
- The 60-file test inventory is a discovery artifact, not a claim of 60 implementation PRs. Active implementation concurrency remains conditional on CI/reviewer/merge/post-merge capacity.
