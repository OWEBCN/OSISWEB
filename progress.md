# OWEB — authoritative project progress

Last verified: 24 December 2026 (Asia/Jakarta).

## Current main baseline

- `main` at this snapshot: `f5e38451ff294eaa1bfc33a5793e5182cd181475`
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
| #445 | `f193b79b0f44cb837e7081c54770151ac8ced456` | `51506542200` | `51507607993` |
| #448 | `13764383d44d8e404a01061478231115731a26e6` | `51506836720` | `51507795280` |
| #449 | `54ba6d2cafc97a6f37a5f27ed42c5dd9a2923a80` | `51506847952` | `51507845701` (running at capture) |
| #450 | `37da33fec346d30eeb6467698726c30f24de7ea2` | `51507025410` | `51507889679` (running at capture) |
| #451 | `c6dc4e4d3ff5f412610ead82561f441343c05d3c` | `51507302023` | `51508016629` (running at capture) |
| #456 | `f5e38451ff294eaa1bfc33a5793e5182cd181475` | `51508205105` | `51508847503` |

All listed post-merge runs #434, #438, #440, #445, #448–#451, and #456 have completed SUCCESS 3/3. Exact-head and post-merge runs are separate validations; neither substitutes for the other.

## Active PRs — exact current heads

Do not merge until Web, Go API/database, and Browser E2E all pass at the exact current head, the PR is mergeable, and the head is rechecked immediately before merge.

| PR | Head SHA | Latest CI | Current state |
|---|---|---|---|
| #465 — Activity and issue project read boundaries | `c44a9ed7e6fcbf7fe8d4869ebfed5c9b72733f76` | `51509327646` | Web PASS; Go API/database and Browser E2E running |
| #466 — Activity needs and rundown scope | `f19db29aa48bfa1cde2c65e36e8b4256af4ac015` | `51509333948` | Web PASS; Go API/database and Browser E2E running |
| #467 — Committee and Proker-role read boundaries | `7305f496c95ecc6971ae54fc2257b10fb09e99b1` | `51509340329` | Web PASS; Go API/database and Browser E2E running |
| Progress snapshot | this branch | new CI after file updates | Documentation-only; exact-head CI required |

## Superseded or closed branches

- #431 was closed unmerged after a fixture-order failure; its corrected test was carried to #440, which is now merged.
- #430 was closed unmerged; #438 carries the separate-period evidence-download substitution test and is now merged.
- #442 and #443 were closed unmerged; their isolated no-store assertions were carried onto current-main PRs #448 and #449, both now merged. Follow-up PRs #453/#454 were closed because their changed file blobs were already identical to main after those merges.
- #444 was closed as a duplicate of the merged #434 issue-history test.
- #435–#437 were closed as duplicates after equivalent immutability/period-boundary tests were merged as #427–#429.
- #452 was superseded by #456, which is merged with exact-head and post-merge CI SUCCESS 3/3.
- #455/#459 committee-role branches and #457/#458 activity branches were closed during rebase cleanup; the distinct activity/issue, needs/rundown, and committee/role test files have been reapplied to current-main PRs #465–#467. Their exact-head CI is still running.
- Earlier progress attempts #439, #441, #446, and #447 are superseded by this root progress restoration. Keep a single canonical root `progress.md`.

## Delivery discipline and remaining gates

- The requested target is up to 60 concurrent implementation PRs, but the repository delivery plan requires measured scale-up (20 → 30 → 40 → 60) after CI queue time, review throughput, conflict rate, and post-merge health demonstrate capacity. Parallelize 40–80 independent read-only audits, test design, and evidence reconciliation tasks meanwhile.
- Do not create artificial or duplicate PRs to satisfy a count. Every PR must represent a concrete, independently reviewable result.
- A green partial CI subset is not a merge signal. Require Web, Go API/database, and real-browser E2E at the exact final head, then verify post-merge health.
- Finance cashbook/source-to-ledger posting remains gated by the approved workflow contract and authorization matrix. Do not infer automatic ledger posting from a disbursement state transition.
- Keep production role grants, period closure/reopening, archive/historical-access expansion, evidence retention/destruction, production database privileges, and deployment infrastructure behind their explicit policy/provider gates.
- Do not infer hosting/provider, credentials, buckets, scanner deployment, or effective production DB privileges from integration-test fixtures.
- Keep the 600-item backlog honest: PASS only for the exact invariant evidenced; broader or uncovered cases remain UNVERIFIED/BLOCKED.
