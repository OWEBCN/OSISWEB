# OWEB — authoritative progress snapshot

Last verified: 24 December 2026 (Asia/Jakarta).

## Current repository baseline

- `main`: `c6b942093a42626c76e01a6d69adbf2fd2a2c5d0`
- Canonical rolling record: this file. The detailed chronological implementation log remains in `docs/PROJECT_PROGRESS.md`.
- Verification backlog: `docs/07-implementation/oweb-600-work-item-backlog.md` (600 scoped verification units; an UNVERIFIED item is not a defect or a completed task).

## Latest verified delivery wave

The following PRs were merged after their exact PR-head checks passed (Web, Go API/database, Browser E2E with real Go API + PostgreSQL), and their post-merge push workflows also passed 3/3:

| PR | Merge commit | Post-merge CI run |
|---|---|---|
| #417 — Secretariat document HTTP scope/audit | `528d1af3c7901480f3b3f8d7a6b23f9c70270b4d` | `51502855443` |
| #418 — Correspondence period/history isolation | `558162eddf040de65b8ae27bf31fbd13e63fcc30` | `51502871400` |
| #419 — Fund-request read period boundary | `afea42917c7151969c4d39ee2911904f494d7250` | `51503119572` |
| #420 — Cashbook read period boundary | `1b10cbb377cf789c3f40a1b50002a41cbef92625` | `51503441598` |
| #421 — Cashbook ledger/event immutability | `c6b942093a42626c76e01a6d69adbf2fd2a2c5d0` | `51503454896` |

Previous delivery remains merged: PR #405, #410–#413, #415, and #416. Original conflicting/stale PRs #406–#409 and #422–#425 were closed only after their isolated work was carried forward to clean branches or merged replacements; no duplicate implementation remains intended.

## Active exact-head validation

The following PRs are independently scoped and based on the current main baseline. Do not merge them until all three required jobs finish successfully on the exact current head and the PR is confirmed mergeable.

| PR | Head SHA | Latest CI | Current verified state |
|---|---|---|---|
| #426 — immutable Secretariat document versions | `29f32c3fb5b5d03f133d4cbaae15bc1fa7ff59c8` | `51503546197` | Web PASS; Go API/database PASS; Browser E2E in progress |
| #427 — immutable correspondence events | `dd301a172e66b517465d26fe6ae10bb24b9b5f57` | `51503551569` | Web PASS; Go API/database PASS; Browser E2E in progress |
| #428 — budget read period boundaries | `fc559e7811398c8abc989b772dffb3e255f2ee3d` | `51503556273` | Web PASS; Go API/database PASS; Browser E2E in progress |
| #429 — immutable budget/fund-request events | `be02dfad8ef8d862f54ffbd42e79aea56431cdba` | `51503562869` | Web PASS; Go API/database PASS; Browser E2E in progress |
| #430 — private evidence download cross-period isolation | `e6ae70bb0456fef35d2d435fe9dd217851cf8c07` | `51503745664` | Web PASS; Go API/database PASS; Browser E2E in progress |

## Delivery discipline and remaining gates

- Scale concurrency in measured waves. Parallelize independent read-only audits, tests, and isolated changes; serialize shared authorization primitives, migrations, router contracts, and overlapping files.
- A green partial CI subset is not a merge signal. Require Web, Go API/database, and real-browser E2E at the final head, then verify post-merge CI.
- Do not open artificial PRs to satisfy a target count. One PR must represent a concrete, independently reviewable result.
- Keep finance cashbook/source-to-ledger posting, production role grants, archive/historical access expansion, and period-closure runtime changes gated by their separate approved contracts and tests.
- Do not infer hosting/provider, credentials, database privileges, scanner deployment, or other production infrastructure decisions from test fixtures.
- Keep the 600-item backlog honest: mark PASS only for the exact invariant evidenced; retain broader or uncovered cases as UNVERIFIED/BLOCKED.

