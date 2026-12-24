# OWEB — authoritative project progress

Last verified: 24 December 2026 (Asia/Jakarta).

## Main baseline

This snapshot is based on `a16529390eb0e66bef5d5379f5f1d04e21e8a183`, the main commit immediately before this progress-record PR. The detailed chronological log is `docs/PROJECT_PROGRESS.md`. The 600-item verification matrix is `docs/07-implementation/oweb-600-work-item-backlog.md`; UNVERIFIED means evidence is incomplete, not that a defect is confirmed.

## Verified merged delivery

Each PR listed below passed Web, Go API/database, and Browser E2E with real Go API + PostgreSQL on its exact final PR head.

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
| #434 | `3c1059b9ba820717812e26502e6a6aa546660f16` | `51505330867` | `51505967088` pending |
| #438 | `f9050df88876aee17703814bca92d384243401ac` | `51504438024` | `51505326304` |
| #440 | `a16529390eb0e66bef5d5379f5f1d04e21e8a183` | `51505418217` | `51506153826` pending |

For #434 and #440 the listed post-merge runs had Web and Go API/database jobs completed successfully; Browser E2E was still in progress at the last check. All other post-merge runs listed as completed passed their three jobs.

## Current PR state

- #441 is superseded by this progress-record PR; it was based on main before #434 and #440 merged.
- #431 was closed unmerged and replaced by #440 after a test fixture ordering error was corrected.
- #442 is a duplicate of #415's upload-session creator-bound read test and was closed.
- #443 is a duplicate of #428's budget read period-scope test and was closed.
- #444 is a duplicate of #434's issue-history test and was closed.
- No other implementation PR is considered complete until its exact current head passes Web, Go API/database, and Browser E2E.

## Delivery rules and remaining gates

- Increase implementation concurrency in measured waves (20 → 30 → 40 → 60) only after CI queue, reviewer throughput, merge-conflict rate, and post-merge health demonstrate capacity. Run 40–80 independent read-only audits, test design, and evidence reconciliation tasks in parallel meanwhile.
- Do not create artificial/duplicate PRs to hit a target count. Every PR must represent a concrete, independently reviewable result.
- Do not merge on green partial checks, stale-head results, or a branch whose base has moved without revalidation.
- Cashbook/source-to-ledger posting remains gated by its approved workflow contract and authorization matrix. No automatic posting is inferred from a disbursement state transition.
- Production role grants, period closure/reopening, archive/historical-access expansion, evidence retention/destruction, production database privileges, and deployment infrastructure remain separately gated.
- Never infer hosting/provider, credentials, buckets, scanner deployment, or effective production DB privileges from integration-test fixtures.
- Keep the 600-item backlog honest: PASS only for the exact invariant evidenced; broader/uncovered items stay UNVERIFIED/BLOCKED.
