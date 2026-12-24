# OWEB — Project Progress Snapshot

Last verified: 24 December 2026 (Asia/Jakarta)

## Current repository baseline

- Repository: `OWEBCN/OSISWEB`
- Current `main`: `ac206b51643e3ebdacf666bd465b4a8649bab39b`
- Detailed chronological decisions, implementation notes, and CI evidence: `docs/PROJECT_PROGRESS.md`
- Verification backlog: `docs/07-implementation/oweb-600-work-item-backlog.md`
- Delivery/parallelization rules: `docs/07-implementation/parallel-delivery-wave-plan.md`

This file is the concise rolling status snapshot. The detailed project log remains authoritative for historical decisions and evidence. Keep both synchronized whenever implementation, PR/CI, policy, blocker, or remaining-task status changes.

## Recently merged and validated

| PR | Merge commit | Exact-head CI | Post-merge CI | Outcome |
|---|---|---|---|---|
| #474 | `daf463958a339b6b2258399c413c81020be24e10` | `51510267027` | `51511108415` | SUCCESS 3/3 — milestone dependency HTTP graph/cycle/project-boundary tests |
| #475 | `b087b498f789b3bfb70383297ed46e494bf324a0` | `51510936580` | `51511557207` | SUCCESS 3/3 — task optimistic concurrency plus PostgreSQL parameter-type fix |
| #476 | `20113de61fc056c324053367b0f7e133a3668f84` | `51510302549` | `51511233691` | SUCCESS 3/3 — activity-rundown stale update and duplicate-history prevention |
| #480 | `7b34dbe0eb02c954bc4210b28f88f7a2c057e905` | `51511222976` | `51511563048` | SUCCESS 3/3 — activity/issue exact project-scope read boundaries |
| #481 | `ac206b51643e3ebdacf666bd465b4a8649bab39b` | `51511242428` | `51511897810` | SUCCESS 3/3 — activity needs/rundown resource binding and project scope |
| #482 | `0694cad476099bf435b462a285c2af4740f08253` | `51511809767` | `51511809767` | SUCCESS 3/3 — progress/CI scale-up audit documentation |

Earlier validated waves remain recorded in the chronological log, including #405, #410–#413, #415–#421, #426–#429, #432, #434, #438, #440, #445, #448–#451, and #456.

## Active PRs — exact current heads

A PR is not merge-ready until Web checks, Go API/database checks, and Browser E2E with real Go API + PostgreSQL all complete successfully on the exact final head. Recheck the head and base immediately before each merge.

| PR | Exact head | Latest CI | Current state |
|---|---|---|---|
| #483 — write-once object reconciliation | `deae231ae57aeedba89030ff029ce5b003f9620d` | `51512159764` | Web PASS; Go API/database PASS; Browser E2E running |
| #484 — checklist project read boundaries | `ee49b9d178c3eadff5e7dc1935ab57e6a4d1d221` | `51512313048` | Web PASS; Go API/database and Browser E2E running |
| #485 — upload-session creator ownership | `c413cf69108b26664b8353d1eb4d2a4901ec93f3` | `51512343817` | Web PASS; Go API/database and Browser E2E running |

These PRs are independent by file and outcome. They are not merged and their running checks are not PASS until terminal success is recorded.

## Current priorities and blockers

1. Finish #483–#485 only after exact-head CI is fully green; diagnose any failing job from its log and fix the root cause on a new head.
2. Reconcile evidence-upload backlog items OWB-203/208/211/216 against direct actor/request/period/object binding, finalization lease/replay, and object-reconciliation tests. Do not mark broad work items PASS from partial coverage.
3. Finance cashbook source-to-ledger atomic posting remains blocked pending explicit source contract and authority matrix. A disbursement status transition is not a ledger posting.
4. Period closure remains gated by trusted persisted authority, full writer/trigger lock-order evidence, historical-read boundary proof, and production database privilege review. Do not add inferred authority or a close/reopen path.
5. Production database roles, hosting, R2 bucket/credentials, scanner worker deployment, CORS, backup/restore execution, retention enforcement, and production configuration remain gated by explicit infrastructure selection/approval.
6. Keep closed-period finality, append-only audit/history, least privilege, private-data access, and system scanner identity unchanged.

## Parallel delivery discipline

- The requested target is up to 60 concurrent PRs, not an instruction to create artificial or duplicate PRs.
- Increase implementation concurrency in measured steps (20 → 30 → 40 → 60) only after CI queue time, review throughput, conflict rate, and post-merge health demonstrate capacity.
- Parallelize independent discovery, test design, documentation reconciliation, and non-overlapping implementation work. Serialize shared migrations, authz primitives, routers, and common UI/API contracts.
- One PR must represent one independently reviewable outcome with direct regression evidence. Do not merge stale-green checks or a subset of required checks.
