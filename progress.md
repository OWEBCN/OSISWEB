# OWEB — authoritative progress snapshot

Last verified: 24 December 2026 (Asia/Jakarta).

## Current repository baseline

- `main`: `f9050df88876aee17703814bca92d384243401ac`
- Canonical rolling record: this file. The detailed chronological implementation log remains in `docs/PROJECT_PROGRESS.md`.
- Verification backlog: `docs/07-implementation/oweb-600-work-item-backlog.md` (600 scoped verification units; UNVERIFIED means evidence is incomplete, not that a defect is confirmed).

## Latest verified delivery

All PRs below were merged after their exact-head Web, Go API/database, and Browser E2E checks passed 3/3:

| PR | Merge commit | Exact-head CI |
|---|---|---|
| #417 — Secretariat document HTTP scope/audit | `528d1af3c7901480f3b3f8d7a6b23f9c70270b4d` | `51502855443` |
| #418 — Correspondence period/history isolation | `558162eddf040de65b8ae27bf31fbd13e63fcc30` | `51502871400` |
| #419 — Fund-request read period boundary | `afea42917c7151969c4d39ee2911904f494d7250` | `51502461257` |
| #420 — Cashbook read period boundary | `1b10cbb377cf789c3f40a1b50002a41cbef92625` | `51502580515` |
| #421 — Cashbook ledger/event immutability | `c6b942093a42626c76e01a6d69adbf2fd2a2c5d0` | `51502702776` |
| #426 — Immutable Secretariat document versions | `e75aa6cc72792026f5d90373133bfca4201a0cfe` | `51503546197` |
| #427 — Immutable correspondence events | `df5d8243c65b627c1ebc42c26f05dabb22b063ee` | `51503551569` |
| #428 — Budget read period boundaries | `d2f91b30bc601f8b6d405ba43849654e63c4a3dd` | `51503556273` |
| #429 — Immutable budget/fund-request events | `8a5471af063bdefc86321c9ab8726f2408e9c19d` | `51503562869` |
| #432 — Budget line amount/sort boundaries | `f6cd766bc1c1b0c6d621087b74ee6aada28f0d19` | `51504064147` |
| #438 — Private evidence download cross-period isolation | `f9050df88876aee17703814bca92d384243401ac` | `51504438024` |

Post-merge push CI is verified 3/3 for #427 (`51504373607`), #428 (`51504414989`), and #429 (`51504426239`). Post-merge run #432 (`51505034132`) and #438 (`51505326304`) are still running. PR #426 exact-head CI passed; no separate post-merge push run was returned for its merge commit at this check.

Earlier delivery remains merged: #405, #410–#413, #415–#421, #426–#429, #432, and #438. PR #430 was closed without merge; #438 carries the corresponding cross-period download regression on a current branch. Duplicate PRs #435–#437 were closed after equivalent tests were merged as #427–#429.

## Active exact-head validation

Do not merge any active PR until all three required jobs finish successfully at the current exact head, and the PR is mergeable against current `main`.

| PR | Head SHA | Latest CI | Current state |
|---|---|---|---|
| #434 — Proker issue-history project scope | `5f33702cce71145983f753ceee04cd02a977e33a` | `51505330867` | Web PASS; Go API/database running; Browser E2E running. The first fixture used same-period projects and direct project assignments; the corrected test uses separate persisted periods and exact period assignments. |
| #440 — Upload-session request/evidence/creator binding | `752c2182016ee2e93f704088158ba2678a4e2a37` | `51505418217` | Current-main replacement for #431; all three CI jobs running. The original fixture failure was fixed by creating the budget line while its revision was editable, before approval. |
| #439 — This authoritative progress snapshot | Updated by this documentation commit | A fresh exact-head CI run is required after this update | Documentation-only; do not merge until its new run succeeds. |

PR #431 was closed as superseded after its test was carried to #440. Its corrected pre-rebase exact-head run passed 3/3, but the old branch was no longer mergeable against current main.

## Delivery discipline and remaining gates

- The requested throughput target is up to 60 concurrent implementation PRs, but the repository's delivery plan requires measured scale-up (20 → 30 → 40 → 60) after CI queue, merge-conflict, and review capacity are demonstrated. Parallelize 40–80 independent audit/verification units meanwhile.
- Do not create artificial or duplicate PRs to reach a count. Each PR must deliver a concrete, independently reviewable result.
- A green partial CI subset is not a merge signal. Require Web, Go API/database, and real-browser E2E at the exact final head; recheck the PR head before merge and verify post-merge health.
- Finance cashbook/source-to-ledger posting remains gated by its approved workflow contract and authorization matrix. Do not turn a disbursement state transition into an automatic ledger post without that approval.
- Keep production role grants, archive/historical-access expansion, period-closure runtime changes, retention/destruction, and production infrastructure configuration behind their own approved requirements.
- Do not infer hosting/provider, credentials, database privileges, scanner deployment, or other production infrastructure decisions from test fixtures.
- Keep the 600-item backlog honest: mark PASS only for the exact invariant evidenced; keep broader or uncovered cases UNVERIFIED/BLOCKED.
