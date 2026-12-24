# OWEB — authoritative project progress

Last verified: 24 December 2026 (Asia/Jakarta).

## Current repository baseline

- `main`: `f9050df88876aee17703814bca92d384243401ac`
- This file is the authoritative rolling progress snapshot.
- Detailed chronological implementation and decision history: `docs/PROJECT_PROGRESS.md`.
- Verification backlog: `docs/07-implementation/oweb-600-work-item-backlog.md` (600 individually scoped verification units; UNVERIFIED is not a confirmed defect).

## Verified merged delivery

Each PR below passed Web, Go API/database, and Browser E2E with real Go API + PostgreSQL on its exact final PR head before merge.

| PR | Merge commit | Exact-head CI | Post-merge CI |
|---|---|---|---|
| #405 | `137e09637da8eb792fbb91a10671f02cb4f9722c` | `51454721140` | (see detailed log) |
| #410 | `9c2e455db50ab62212951a6f4b3cafa1b37e24bd` | `51499979907` | (see detailed log) |
| #411 | `279013495b140ed45af955bb993e119904c115ff` | `51500110025` | (see detailed log) |
| #412 | `22d5d859d8969402c1ebb8114e4c67be2a3b0f4e` | `51500117034` | (see detailed log) |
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
| #438 | `f9050df88876aee17703814bca92d384243401ac` | `51504438024` | `51505326304` |

The post-merge push workflows shown above have all completed successfully except #438, whose Web and Go API/database jobs passed while Browser E2E was still in progress at the last check. #405, #410–#413 post-merge evidence is in the chronological log.

## Active work — exact current heads

Do not merge until all three required jobs pass on the exact current PR head, the PR is mergeable, and the head is rechecked immediately before merge.

| PR | Head SHA | Latest CI | State |
|---|---|---|---|
| #434 — Proker issue-history project scope | `5f33702cce71145983f753ceee04cd02a977e33a` | `51505330867` | Web PASS; Go API/database PASS; Browser E2E running |
| #440 — Upload-session request/evidence/creator binding | `752c2182016ee2e93f704088158ba2678a4e2a37` | `51505418217` | Web PASS; Go API/database PASS; Browser E2E running |
| #441 — Progress snapshot reconciliation | new current-main branch | starts after PR creation | Documentation update; no merge before exact-head CI |

PR #431 was closed unmerged after a fixture-order failure; its corrected replacement is #440. PR #439 is being replaced by #441 because its root snapshot described an older `main` baseline. Duplicate PRs #435–#437 were closed after equivalent tests were merged as #427–#429. PR #432 and #438 are merged.

## Delivery discipline and remaining gates

- Scale implementation concurrency only in measured waves (20 → 30 → 40 → 60) after CI queue, reviewer throughput, conflict rate, and post-merge health support it. In parallel, run 40–80 independent read-only audit, test-design, and evidence-reconciliation tasks where practical.
- Do not create artificial or duplicate PRs to satisfy a count. Every PR must represent a concrete independently reviewable result.
- A green subset is not a merge signal. Require Web, Go API/database, and Browser E2E with real Go API + PostgreSQL at the final exact head.
- Keep cashbook/source-to-ledger posting gated by its approved workflow contract and authorization matrix. No inferred automatic posting from a disbursement state transition.
- Keep production role grants, period closure/reopening, archive/historical-access expansion, evidence retention/destruction, production DB privileges, and deployment infrastructure behind their explicit policy/provider gates.
- Do not infer hosting, credentials, buckets, scanner deployment, or production DB privileges from integration-test fixtures.
- Keep the 600-item backlog honest: PASS only for the exact invariant evidenced; broader/uncovered items remain UNVERIFIED or BLOCKED.
