# OWEB — authoritative project progress

Last verified: 24 December 2026 (Asia/Jakarta)

## Repository baseline

- Repository: `OWEBCN/OSISWEB`
- Current `main`: `b2a92b70c8a89e96731d88a3caf4b2a4d238585b`
- This root file is the authoritative rolling status snapshot.
- Chronological implementation history, decisions, and CI evidence: [`docs/PROJECT_PROGRESS.md`](docs/PROJECT_PROGRESS.md)
- Verification matrix: [`docs/07-implementation/oweb-600-work-item-backlog.md`](docs/07-implementation/oweb-600-work-item-backlog.md)
- Parallel delivery rules: [`docs/07-implementation/parallel-delivery-wave-plan.md`](docs/07-implementation/parallel-delivery-wave-plan.md)

Keep this file current whenever implementation, PR/commit state, tests/CI, decisions, blockers, or remaining work changes.

## Recently merged

| PR | Merge commit | Exact-head CI | Post-merge CI | Result |
|---|---|---|---|---|
| #474 | `daf463958a339b6b2258399c413c81020be24e10` | `51510267027` | `51511108415` | SUCCESS 3/3 |
| #475 | `b087b498f789b3bfb70383297ed46e494bf324a0` | `51510936580` | `51511557207` | SUCCESS 3/3 — task optimistic concurrency and PostgreSQL parameter cast fix |
| #476 | `20113de61fc056c324053367b0f7e133a3668f84` | `51510302549` | `51511233691` | SUCCESS 3/3 |
| #480 | `7b34dbe0eb02c954bc4210b28f88f7a2c057e905` | `51511222976` | `51511563048` | SUCCESS 3/3 — activity/issue read scope |
| #481 | `ac206b51643e3ebdacf666bd465b4a8649bab39b` | `51511242428` | `51511897810` | SUCCESS 3/3 — activity need/rundown resource scope |
| #482 | `0694cad476099bf435b462a285c2af4740f08253` | `51511778404` | `51511809767` | SUCCESS 3/3 — progress/CI audit documentation |
| #483 | `e03578c00a982d099c3c62373bb3b171eb8ff969` | `51512159764` | `51512821703` | SUCCESS 3/3 — write-once evidence object exact-byte reconciliation |
| #484 | `dcfbe4853b7b9bb86e039dd656dff6356cec5ea5` | `51513007434` | `51513685036` | SUCCESS 3/3 |
| #485 | `e6572cbd24fb1fa3894f2a95347be81a5227526e` | `51512343817` | `51513266617` | SUCCESS 3/3 |
| #487 | `8b46b3cb4dac1a3f6507908bfb87a2d2d88187d2` | `51512531956` | `51513344811` | SUCCESS 3/3 |
| #488 | `9d167f858f626fdbc1c8a12d9fac9beacd6afc20` | `51512637746` | `51513380372` | SUCCESS 3/3 |
| #486 | `130347dabbaf758cb52c2fb8f24369700aee46e5` | exact-head run not captured | `51512797201` | Post-merge SUCCESS 3/3 — root progress snapshot established |
| #497 | `b2a92b70c8a89e96731d88a3caf4b2a4d238585b` | `51514671838` | `51515473982` | Exact-head SUCCESS 3/3; post-merge CI running at capture — finalization lease fencing |
| #493 | `2e00e1ba929ccf557042b13ec598b3fd46313640` | `51513730838` | `51514577135` | SUCCESS 3/3 — checklist project reads |

PR #479 was closed unmerged as a duplicate of #476; its test file already existed on main with the same blob. PR #489 was closed unmerged as a duplicate of #486; no unique implementation change was discarded.

## Active pull requests

This snapshot is delivered by documentation-only PR #498; it is not an implementation workstream.

All implementation PRs require Web, Go API/database, and Browser E2E with real Go API + PostgreSQL to pass on the exact final head. Recheck head SHA and mergeability immediately before merge.

No implementation PR remains open in this delivery wave. PR #498 is documentation/backlog reconciliation only.

PR #484's earlier run `51512313048` failed Go compilation because the test omitted the authz import. The import was added in commit `817b2515985081682e0141c025d0da70b34075e6`; run `51513007434` then passed all 3/3 exact-head checks before merge.

PR #493 covers checklist list/history project scoping, no-store/no-cache, anonymous and unrelated-period denial, checklist summary projection, child-ID substitution, and actor/snapshot provenance. Exact-head run `51513730838` passed 3/3; post-merge run `51514577135` had Web/Go success and Browser E2E in progress at capture.

PR #497 is merged as `b2a92b70c8a89e96731d88a3caf4b2a4d238585b`; exact-head run `51514671838` passed 3/3. It tests finalization lease takeover: stale-token finish/release attempts are fenced, only the active token may release, lease fields are cleared, and one failure audit is recorded. It is test-only and does not change scanner policy or production infrastructure.

## Backlog evidence reconciliation

- OWB-059: PASS — PostgreSQL HTTP tests reject missing/malformed/extra/cross-shaped period/division scope identifiers, unsupported global/project scope, and unknown project identifier fields; no assignment is created.
- OWB-060: PASS — cross-period and cross-division list/management boundaries are tested; project/global assignment scopes are unsupported and rejected rather than granting broader scope.
- OWB-061: PARTIAL — archived-period assignment create/revoke denial and period-lock serialization are tested. Historical-read boundaries remain separate and unverified; do not infer archived read authority from mutation denial.
- OWB-064: PASS — duplicate create, stale/repeated revoke, concurrent duplicate creation, concurrent revocation, and transaction serialization against period archival are covered by PostgreSQL integration tests.
- OWB-203 remains UNVERIFIED as a broad actor/request/period/object-identity requirement. PRs #483 and #485 cover focused parts only; do not mark the entire item PASS.

## Current priorities and blockers

1. Finish exact-head CI for #490; fix any failure on a new head and rerun all required checks.
2. Complete post-merge CI for #484, #485, #487, and #488; record terminal results separately from exact-head results.
3. Continue evidence upload authorization, finalization lease/replay, exact-byte scanning, and orphan-object reconciliation only with direct actor/request/period/object-bound evidence.
4. Finance cashbook source-to-ledger atomic posting remains blocked pending explicit source contract and authority matrix. A disbursement transition is not ledger posting.
5. Period closure remains gated by trusted persisted Ketua/Pembina authority, full writer/trigger lock-order proof, historical-read boundaries, and production DB privilege evidence. Do not add inferred authority or a close/reopen path.
6. Hosting, production DB grants, R2 bucket/credentials/CORS, scanner deployment, backup/restore execution, and production configuration remain gated by explicit infrastructure selection/approval.
7. Preserve final closed-period semantics, append-only audit/history, least privilege, private evidence access, and the named system scanner identity.

## Parallel delivery discipline

- The requested target is up to 60 concurrent PRs, not a quota for artificial or duplicate PRs.
- Current implementation queue: no open implementation PR in this wave; PR #498 is documentation-only. Five exact-head/post-merge CI workflows are active. Increase implementation concurrency in measured steps (20 → 30 → 40 → 60) only after CI queue time, review throughput, conflict rate, and post-merge health demonstrate capacity.
- Parallelize independent discovery, test design, documentation reconciliation, and non-overlapping implementation. Serialize shared migrations, authorization primitives, routers, and common API/UI contracts.
- Every PR must represent one independently reviewable outcome with direct regression evidence. Never merge stale-green checks or partial CI.
