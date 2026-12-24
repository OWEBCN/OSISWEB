# OWEB — Project Progress Snapshot

Last verified: 24 December 2026 (Asia/Jakarta)

## Authoritative repository state

- Repository: `OWEBCN/OSISWEB`
- Current `main`: `e03578c00a982d099c3c62373bb3b171eb8ff969`
- This file is the authoritative rolling project status snapshot.
- Chronological decisions, implementation details, and CI evidence: `docs/PROJECT_PROGRESS.md`
- Verification backlog: `docs/07-implementation/oweb-600-work-item-backlog.md`
- Delivery and parallelization rules: `docs/07-implementation/parallel-delivery-wave-plan.md`

Keep this file synchronized whenever code, PR/commit state, tests/CI, decisions, blockers, or remaining tasks change.

## Recently merged

| PR | Merge commit | Exact-head CI | Result |
|---|---|---|---|
| #474 | `daf463958a339b6b2258399c413c81020be24e10` | `51510267027` | SUCCESS 3/3 |
| #475 | `b087b498f789b3bfb70383297ed46e494bf324a0` | `51510936580` | SUCCESS 3/3 — task optimistic concurrency and PostgreSQL parameter cast fix |
| #476 | `20113de61fc056c324053367b0f7e133a3668f84` | `51510302549` | SUCCESS 3/3 |
| #480 | `7b34dbe0eb02c954bc4210b28f88f7a2c057e905` | `51511222976` | SUCCESS 3/3 — activity/issue read boundaries |
| #481 | `ac206b51643e3ebdacf666bd465b4a8649bab39b` | `51511242428` | SUCCESS 3/3 — activity need/rundown resource scope |
| #482 | `0694cad476099bf435b462a285c2af4740f08253` | `51511809767` | SUCCESS 3/3 — progress audit |
| #483 | `e03578c00a982d099c3c62373bb3b171eb8ff969` | `51512159764` | SUCCESS 3/3 — exact-byte write-once object reconciliation |

PR #483 exact head was `deae231ae57aeedba89030ff029ce5b003f9620d`. Its post-merge push CI run `51512821703` is still running; Web passed, Go vet and Browser E2E are in progress. Do not record post-merge validation as complete yet.

PR #479 was closed unmerged as a duplicate of #476; its test file was already present on main with the same blob. No unique change was discarded.

## Active pull requests

Every implementation PR requires Web checks, Go API/database checks, and Browser E2E with real Go API + PostgreSQL to pass on the exact final head. Recheck the head and mergeability immediately before merging.

| PR | Exact current head | Latest CI | State |
|---|---|---|---|
| #484 — checklist project read boundaries | `817b2515985081682e0141c025d0da70b34075e6` | `51513007434` | A prior head failed Go compile because the test omitted the authz import; fixed on this head. Rerun in progress; not merge-ready. |
| #485 — upload-session creator ownership | `c413cf69108b26664b8353d1eb2d4a4901ec93f3` | `51512343817` | Web PASS; Go API/database PASS; Browser E2E running. |
| #487 — archived assignment mutation HTTP conflict | `762265776840c17632a098c715eb54e22763c1af` | `51512531956` | Web PASS; Go API/database PASS; Browser E2E running. |
| #488 — malformed role-assignment scope shapes | `bfac684ce5ba63aeb8683a30fb0f72240ac7490e` | `51512637746` | Web PASS; Go API/database PASS; Browser E2E running. |
| #489 — authoritative progress snapshot | `bf10e1d58fd2bb4a12d404bb3061372e8ff4994a` | documentation-only | Snapshot PR; update its baseline/status to this current main before merge. |

PR #484's old exact-head run `51512313048` had Web and Browser E2E success but Go failed at compile time with `undefined: authz` in `checklist_read_scope_integration_test.go`. The missing import was added in commit `817b2515985081682e0141c025d0da70b34075e6`; run `51513007434` is the required new-head validation.

## Backlog evidence reconciliation

- OWB-064 (assignment race/duplicate/stale/serialization) is verified PASS in the backlog with direct integration-test evidence.
- OWB-061 is PARTIAL: archived-period create/revoke mutation denial and period-lock serialization are tested; historical-read boundaries remain separately unverified.
- OWB-059/060 remain unverified until malformed scope and cross-boundary test coverage is fully reconciled and the current PRs pass.
- OWB-203 remains unverified as a broad actor/request/period/object-identity requirement; PR #483 and #485 add focused pieces, not a blanket PASS.

## Current priorities and blockers

1. Complete exact-head CI for #484, #485, #487, and #488. Diagnose and fix failures before merging; do not count a running or failed check as success.
2. Finish post-merge CI for #483 and record its terminal result.
3. Continue evidence-upload authorization, finalization lease/replay, and object-reconciliation work only with direct actor/request/period/object-bound evidence.
4. Finance cashbook source-to-ledger atomic posting remains blocked pending explicit source contract and authority matrix. A disbursement transition is not ledger posting.
5. Period closure remains gated by trusted persisted Ketua/Pembina authority, complete writer/trigger lock-order proof, historical-read boundaries, and production database privilege evidence. Do not add inferred authority or a close/reopen path.
6. Hosting, production DB grants, R2 bucket/credentials, scanner deployment, CORS, backup/restore execution, and production configuration remain gated by explicit infrastructure selection/approval.
7. Preserve final closed-period semantics, append-only audit/history, least privilege, private evidence access, and the named system scanner identity.

## Parallel delivery discipline

- The requested target is up to 60 concurrent PRs, not a quota for artificial or duplicate PRs.
- Current wave: four implementation PRs plus one progress-snapshot PR are open; four CI workflows are active. Increase concurrency in measured steps (20 → 30 → 40 → 60) only after queue time, review throughput, conflict rate, and post-merge health demonstrate capacity.
- Parallelize independent discovery, test design, documentation reconciliation, and non-overlapping implementation. Serialize shared migrations, authorization primitives, routers, and common API/UI contracts.
- Every PR must represent one independently reviewable outcome with direct regression evidence. Never merge stale-green checks or partial CI.
