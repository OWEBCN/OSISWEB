# OWEB — authoritative project progress

Last verified: 24 December 2026 (Asia/Jakarta).

## Repository baseline

- Current `main`: `ac206b51643e3ebdacf666bd465b4a8649bab39b`.
- This root file is the rolling authoritative status snapshot.
- Detailed implementation history, decisions, CI evidence, and prior waves: [`docs/PROJECT_PROGRESS.md`](docs/PROJECT_PROGRESS.md).
- Verification matrix: [`docs/07-implementation/oweb-600-work-item-backlog.md`](docs/07-implementation/oweb-600-work-item-backlog.md). The 600 rows are verification units, not a claim that 600 defects exist. `UNVERIFIED` is not a confirmed defect.

## Latest merged delivery — Operations and concurrency hardening

| PR | Merge commit | Exact-head CI | Post-merge CI | Result |
|---|---|---|---|---|
| #463 | `2adf5fdebc464651f2e7ab401ba141a87bdfec61` | `51509137441` | `51509983281` | SUCCESS 3/3 |
| #464 | `46db31427eb89a7dcc24524e9efa8747edd861f1` | `51509154258` | `51510015000` | SUCCESS 3/3 |
| #474 | `daf463958a339b6b2258399c413c81020be24e10` | `51510267027` | `51511108415` | SUCCESS 3/3 |
| #475 | `b087b498f789b3bfb70383297ed46e494bf324a0` | `51510936580` | `51511557207` | SUCCESS 3/3 |
| #476 | `20113de61fc056c324053367b0f7e133a3668f84` | `51510302549` | `51511233691` | SUCCESS 3/3 |
| #480 | `7b34dbe0eb02c954bc4210b28f88f7a2c057e905` | `51510340080` | `51511563048` | SUCCESS 3/3 |
| #481 | `ac206b51643e3ebdacf666bd465b4a8649bab39b` | `51510357295` | `51511897810` | Web + Go PASS; Browser E2E still running |
| #482 | `0694cad476099bf435b462a285c2af4740f08253` | docs-only; no PR workflow under path filters | `51511809767` | SUCCESS 3/3 |

Scope of this wave:

- Proker committee/role reads, task/milestone reads, activity/issue reads, activity needs/rundown subresource boundaries, and private no-store response contracts.
- Append-only Activity/Committee/Task/Milestone history, immutable assignment/dependency source identities, and one-time lifecycle endings/removals.
- Milestone dependency HTTP graph checks: valid edge, cycle rejection, cross-project identifier rejection, duplicate-create denial, anonymous denial, and one-time removal with actor/audit provenance.
- Task and rundown optimistic concurrency: a successful update advances `updated_at`; a stale replay is rejected and cannot create duplicate history/audit.
- PR #475 also fixes a production SQL type-inference bug found by its regression test: the task status parameter is explicitly cast to `varchar` consistently in both the `SET` and `CASE` expressions. The earlier exact-head run failed with PostgreSQL inconsistent parameter type inference; the corrected head and post-merge run both passed 3/3.

## Active work

| PR | Head SHA | Latest CI | State |
|---|---|---|---|
| #483 — write-once evidence object reconciliation | `deae231ae57aeedba89030ff029ce5b003f9620d` | `51512159764` | Web + Go API/database PASS; Browser E2E running |

PR #483 extracts and tests the existing write-once R2 PUT + bounded GET reconciliation path. It accepts a retry only when retrieved bytes match exactly, and covers mismatched bytes, verification outage, missing dependencies, empty input, and oversized input. It does not configure or validate production buckets, credentials, CORS, hosting, or scanner deployment.

## Delivery and merge discipline

- Parallelize independent source audits, verification design, and isolated changes. Increase implementation PR concurrency in measured waves (20 → 30 → 40 → 60) only when CI capacity, review throughput, conflict rate, and post-merge health support it.
- Do not create artificial PRs to hit a number. Each PR must have a distinct invariant, isolated change, exact-head evidence, and current-main base.
- Merge only when Web, Go API/database, and Browser E2E with real Go API + PostgreSQL all succeed on the exact final PR head; recheck the head and mergeability immediately before merge.
- Recheck post-merge CI independently. A green PR workflow is not a substitute for post-merge validation.
- Keep backlog statuses narrowly scoped to the exact invariant proven. Do not turn a narrow regression test into a broad work-item PASS.

## Remaining policy, security, and production gates

- Finance disbursement remains default-deny until the source-to-ledger contract (accounts, date/time, source identity, amount, idempotency, reversal, atomic ledger/audit writes) and role/action matrix are explicitly approved. A `disbursed` state is not proof of cashbook posting.
- Closed periods remain final and cannot be reopened. Do not add an ordinary post-close role-revocation path or broaden archived reads without a separately approved policy and exact scope tests.
- Trusted persisted Ketua/Pembina provenance, full period-closure writer/trigger lock-order proof, and direct production DB privilege evidence remain separate gates.
- Production hosting, R2 bucket/credentials/CORS, ClamAV worker deployment, and production database privileges remain unconfigured until the infrastructure target is explicitly selected.
- Evidence production readiness still requires proof of private-object existence/reconciliation, exact-byte scanning and terminal verdict behavior, and operational recovery. Test presigner fixtures do not prove production R2 or scanner readiness.
- M2.5 remains discovery-only unless separately approved; no broad feed, notification, or archive permission is inferred from existing source endpoints.
