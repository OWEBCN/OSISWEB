# OWEB — authoritative progress snapshot

Last verified: 24 December 2026 (Asia/Jakarta).

## Current repository baseline

- `main`: `f6cd766bc1c1b0c6d621087b74ee6aada28f0d19`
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

Post-merge push CI is also verified 3/3 for #427 (`51504373607`), #428 (`51504414989`), and #429 (`51504426239`). Post-merge run #432 (`51505034132`) is still running; #426's exact-head PR CI passed, but no separate post-merge push run was returned by the repository query at this update.

Earlier delivery remains merged: #405, #410–#413, #415, #416, and #417–#421. PR #430 was closed without merge; its test was carried by the replacement PR #438, which is still validating. Duplicate PRs #435–#437 were closed after equivalent tests had already been merged as #427–#429.

## Active exact-head validation

Do not merge any active PR until all three required jobs finish successfully at the current exact head, and the PR is mergeable against current `main`.

| PR | Head SHA | Latest CI | Current state |
|---|---|---|---|
| #431 — Upload-session request/evidence/creator binding | `64fc59987ec4fe9be2bab9045cdb218b0ba0aeaa` | `51504593320` | Web PASS; Go API/database PASS; Browser E2E in progress. Earlier run `51504057839` exposed a test-fixture ordering error: the fixture inserted a budget line after its revision was approved. Fixed by inserting the line while the revision was editable; production guards were not changed. |
| #434 — Proker issue-history project scope | `bb563a8a49649fdce16e7d03baaed31b4c325d10` | `51504801854` | Web PASS; Go API/database PASS; Browser E2E in progress. The first fixture incorrectly gave two projects the same period and tried direct project assignments; the authorization service resolves project scope to its persisted period/division. The corrected fixture uses two separate periods and exact period assignments. |
| #438 — Private evidence download cross-period isolation | `15fa9068191452adb9d141f80c6df525146b1ecc` | `51504438024` | Web PASS; Go API/database PASS; Browser E2E in progress. Replacement for the closed, unmerged #430. |
| #439 — Authoritative progress snapshot | `892f7ed91026b72812fa82975800c366b461b4ca` | `51504443541` | Web PASS; Go API/database PASS; Browser E2E in progress before this snapshot correction. This PR is updating its own head and will need a fresh exact-head CI run. |

## Delivery discipline and remaining gates

- The requested throughput target is up to 60 concurrent implementation PRs, but the repository's delivery plan requires measured scale-up (20 → 30 → 40 → 60) after CI queue, merge conflict, and review capacity are demonstrated. Parallelize 40–80 independent audit/verification units meanwhile.
- Do not create artificial or duplicate PRs to reach a count. Each PR must deliver a concrete, independently reviewable result.
- A green partial CI subset is not a merge signal. Require Web, Go API/database, and real-browser E2E at the exact final head; recheck the PR head before merge and verify post-merge health.
- Finance cashbook/source-to-ledger posting remains gated by its approved workflow contract and authorization matrix. Do not turn a disbursement state transition into an automatic ledger post without that approval.
- Keep production role grants, archive/historical-access expansion, period-closure runtime changes, retention/destruction, and production infrastructure configuration behind their own approved requirements.
- Do not infer hosting/provider, credentials, database privileges, scanner deployment, or other production infrastructure decisions from test fixtures.
- Keep the 600-item backlog honest: mark PASS only for the exact invariant evidenced; keep broader or uncovered cases UNVERIFIED/BLOCKED.
