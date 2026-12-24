# OWEB — authoritative project progress

Last verified: 24 December 2026 (Asia/Jakarta).

## Current main baseline

- `main`: `a16529390eb0e66bef5d5379f5f1d04e21e8a183`
- This file is the authoritative rolling progress snapshot.
- Detailed chronological implementation and decision history: `docs/PROJECT_PROGRESS.md`.
- Verification backlog: `docs/07-implementation/oweb-600-work-item-backlog.md` (600 individually scoped units; UNVERIFIED means evidence is incomplete, not that a defect is confirmed).

## Verified merged delivery

Every PR listed below passed Web, Go API/database, and Browser E2E with real Go API + PostgreSQL on its exact final PR head before merge.

| PR | Merge commit | Exact-head CI | Post-merge CI |
|---|---|---|---|
| #405 | `137e09637da8eb792fbb91a10671f02cb4f9722c` | `51454721140` | `51499850695` |
| #410 | `9c2e455db50ab62212951a6f4b3cafa1b37e24bd` | `51499979907` | `51500671988` |
| #411 | `279013495b140ed45af955bb993e119904c115ff` | `51500110025` | `51500828013` |
| #412 | `22d5d859d8969402c1ebb8114e4c67be2a3b0f4e` | `51500117034` | `51500838364` |
| #413 | `99ffa0c1777634df704a05902418b3a2f0d5bedd` | `51500123066` | (see detailed log) |
| #415 | `3e08fbc306794c1da491bc7da9b92a1f2f895998` | `51500645757` | `51501762147` |
| #416 | `291b0d3ef38d5ca71a351525f40ad47753b9f362` | `51500722154` | `51501775083` |
| #417 | `528d1af3c7901480f3b3f8d7a6b23f9c70270b4d` | `51502132855` | `51502855443` |
| #418 | `558162eddf040de65b8ae27bf31fbd13e63fcc30` | `51502277128` | `51502871400` |
| #419 | `afea42917c7151969c4d39ee2911904f494d7250` | `51502461257` | `51503119572` |
| #420 | `1b10cbb377cf789c3f40a1b50002a41cbef92625` | `51502580515` | `51503441598` |
| #421 | `c6b942093a42626c76e01a6d69adbf2fd2a2c5d0` | `51502702776` | `51503454896` |
| #426 | `e75aa6cc72792026f5d90373133bfca4201a0cfe` | `51503546197` | `51504260825` |
| #427 | `df5d8243c65b627c1ebc42c26f05dabb22b063ee` | `51503551569` | `51504373607` |
| #428 | `d2f91b30bc601f8b6d405ba43849654e63c4a3dd` | `51503556273` | `51504414989` |
| #429 | `8a5471af063bdefc86321c9ab8726f2408e9c19d` | `51503562869` | `51504426239` |
| #432 | `f6cd766bc1c1b0c6d621087b74ee6aada28f0d19` | `51504064147` | `51505034132` |
| #434 | `3c1059b9ba820717812e26502e6a6aa546660f16` | `51505330867` | `51505967088` |
| #438 | `f9050df88876aee17703814bca92d384243401ac` | `51504438024` | `51505326304` |
| #440 | `a16529390eb0e66bef5d5379f5f1d04e21e8a183` | `51505418217` | `51506153826` |

All post-merge runs listed in this table have now completed successfully 3/3, including #434, #438, and #440. The exact-head and post-merge runs are separate validations; neither substitutes for the other.

## Active PRs — exact current heads

Do not merge until Web, Go API/database, and Browser E2E all pass at the exact current head, the PR is mergeable, and the head is rechecked immediately before merge.

| PR | Head SHA | Latest CI | Current state |
|---|---|---|---|
| #445 — Member change-request private cache headers | `b14dce93610e94b44cb17752fb2e88195b1f1f3d` | `51506542200` | Web PASS; Go API/database PASS; Browser E2E running |
| #448 — Upload-session status no-store | `8dff6991980849aa2daacc652b76187b1f6de80d` | `51506836720` | Web PASS; Go API/database PASS; Browser E2E running |
| #449 — Finance budget read no-store | `b7737b1fd894cd2b731ae7dfa37b9f06c74e7ff7` | `51506847952` | Web PASS; Go API/database PASS; Browser E2E running |
| #447 — Authoritative progress record | Current documentation branch | `51506675163` before its last update | Documentation-only; new exact-head CI required after this snapshot refresh |

## Superseded or closed branches

- #431 was closed unmerged after a fixture-order failure; its corrected test was carried to #440, which is now merged.
- #430 was closed unmerged; #438 carries the separate-period evidence-download substitution test and is now merged.
- #442 and #443 were closed unmerged after their tests passed CI but their branches were not integrated. Their isolated no-store assertions were carried onto current-main branches #448 and #449; do not count the old PRs as merged.
- #444 was closed as a duplicate of the merged #434 issue-history test.
- #435–#437 were closed as duplicates after equivalent immutability/period-boundary tests were merged as #427–#429.
- Earlier progress attempts #439, #441, and #446 are superseded by this current-main progress PR. Keep a single canonical root `progress.md`.

## Delivery discipline and remaining gates

- The requested target is up to 60 concurrent implementation PRs, but the repository delivery plan requires measured scale-up (20 → 30 → 40 → 60) after CI queue time, review throughput, conflict rate, and post-merge health demonstrate capacity. Parallelize 40–80 independent read-only audits, test design, and evidence reconciliation tasks meanwhile.
- Do not create artificial or duplicate PRs to satisfy a count. Every PR must represent a concrete, independently reviewable result.
- A green partial CI subset is not a merge signal. Require Web, Go API/database, and real-browser E2E at the exact final head, then verify post-merge health.
- Finance cashbook/source-to-ledger posting remains gated by the approved workflow contract and authorization matrix. Do not infer automatic ledger posting from a disbursement state transition.
- Keep production role grants, period closure/reopening, archive/historical-access expansion, evidence retention/destruction, production database privileges, and deployment infrastructure behind their explicit policy/provider gates.
- Do not infer hosting/provider, credentials, buckets, scanner deployment, or effective production DB privileges from integration-test fixtures.
- Keep the 600-item backlog honest: PASS only for the exact invariant evidenced; broader or uncovered cases remain UNVERIFIED/BLOCKED.
