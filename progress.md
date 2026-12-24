
## Cashbook exact-reversal work — 24 December 2026

- PR #530 adds a period-scoped exact-offset reversal endpoint using the existing `finance.cashbook.adjust` permission catalog entry. It locks the period and original transaction, reverses the original direction/amount/currency/account/category exactly, and links the new immutable row to the original.
- Only income entries are reversible in this increment, matching the approved rule for auditable income correction. Fund disbursements and other adjustment types remain blocked pending separate correction/refund and adjustment-journal policy. An income transaction can be reversed only once; reversal-of-reversal is rejected.
- The ledger row, database-generated `reversed` event, and audit event are committed atomically. Archived periods reject reversal; no production role grants, cash movement/refund integration, or ordinary record mutation/deletion is introduced.
- Exact-head CI remains pending; do not merge before all required checks pass.

---


## Manual cashbook income posting — 24 December 2026

- PR #528 adds a period-scoped, permission-gated manual income endpoint using the existing `finance.cashbook.post` catalog entry. No production role grants or account/category catalog are added.
- Requires explicit positive integer amount, currency, account code, category code, description, RFC3339 occurrence time, and idempotency key. Duplicate retries conflict without duplicate ledger/event/audit rows.
- Ledger insert, database-generated immutable cashbook event, and audit event are atomic under the writable-period lock. PostgreSQL integration tests cover success, idempotency, invalid amount, anonymous and default-deny actors.
- This does not settle dues policy or add Midtrans webhook/reconciliation. PR #528 exact-head CI passed 3/3 on `809ef94def94b82d5f57e66760897a42f409c6db`; post-merge main run `51585128414` also passed 3/3 after merge as `e43e3a904d7080bb6a9af19d4292e949a56dd02b`.

---

## Current verified delivery checkpoint — 24 December 2026

- Main is at `e43e3a904d7080bb6a9af19d4292e949a56dd02b` after PR #528 merged.
- PR #523 atomic Fund Request disbursement to append-only Cashbook merged as `23a37a168890283f012492e58c7ab81f091d20a8`; exact-head Web, Go API/database, and real-API/PostgreSQL Browser E2E passed 3/3.
- PR #526 Midtrans Snap adapter foundation merged as `e2ddfc2244cc317a9c38b36b67d2efd94f29de62`; exact-head and post-merge main checks passed 3/3. This remains an adapter foundation, not end-to-end payments.
- PR #525 read-only Proker calendar projection merged as `4515bdf7ee303f2e98af7ef466f195e341b1899d`; exact-head and post-merge checks passed 3/3.
- PR #522 period-closure database-trigger and route-inventory evidence merged as `b47caa37baabb543f6bdce7177b942460f3c7b0e`; exact-head and post-merge main checks passed 3/3 (post-merge run `51582220699`).
- PR #527 progress reconciliation merged as `754b60c3196c4e7708aadd53b900403b73a59fdb`; exact-head and post-merge main checks passed 3/3 (post-merge run `51583759352`).
- PR #528 manual Cashbook income posting merged as `e43e3a904d7080bb6a9af19d4292e949a56dd02b`; exact-head Web, Go API/database, and real-API/PostgreSQL Browser E2E passed 3/3 on head `809ef94def94b82d5f57e66760897a42f409c6db`. Post-merge main run `51585128414` completed SUCCESS 3/3.
- These merges do not mean Finance MVP, M2.5, or the wider OWEB roadmap is complete.

---

## Historical intermediate checkpoint — superseded by current verified checkpoint above (24 December 2026)

- PR #523 atomic Fund Request disbursement to append-only Cashbook merged to main as `23a37a168890283f012492e58c7ab81f091d20a8`. Its exact rebased head passed Web, Go API/database, and real-API/PostgreSQL Browser E2E before merge.
- PR #526 Midtrans Snap adapter foundation merged as `e2ddfc2244cc317a9c38b36b67d2efd94f29de62`. Exact-head checks passed 3/3 and post-merge main checks passed 3/3. It is only the server-side adapter/signature-verification foundation; no credentials, payment route, invoice/dues workflow, reconciliation, or Cashbook income posting.
- PR #525 M2.5 read-only Proker calendar merged as `4515bdf7ee303f2e98af7ef466f195e341b1899d`. Exact-head Web, Go API/database, and real-API/PostgreSQL Browser E2E checks passed 3/3.
- At this historical snapshot PR #522 was still described as pending; superseded when it merged as `b47caa37baabb543f6bdce7177b942460f3c7b0e` with exact-head and post-merge CI 3/3.

---

## PR #526 Midtrans Snap adapter merged — 24 December 2026 (historical detail)

- PR #526 merged after all three required checks passed on exact head `1716b716a5d06e6cc10ad10a8d47d80d041886bf`: Web, Go API/database, and real-API/PostgreSQL Browser E2E. Merge commit: `e2ddfc2244cc317a9c38b36b67d2efd94f29de62`.
- This is an adapter foundation only: no credentials, payment/webhook route, invoice/dues schema, reconciliation, or Cashbook income posting. Billing rules remain undecided.

## Historical CI note for PR #525 M2.5 read-only Proker calendar — superseded 24 December 2026

- This was an interim pre-merge snapshot. Superseded: PR #525 merged as `4515bdf7ee303f2e98af7ef466f195e341b1899d`; exact-head and post-merge checks passed 3/3.
- Do not merge until all three checks pass on the current exact head.

---

## Midtrans Snap adapter foundation — rebased after Finance disbursement merge — 24 December 2026

- PR #526 adds an isolated Go Snap client and notification signature verifier. Snap creation is server-side, requires an explicit HTTPS origin and Server Key, and uses Basic authentication; notification verification uses the distinct Signature Secret Key and constant-time SHA-512 comparison.
- Unit tests cover request authentication/payload, invalid inputs, provider errors, URL validation, signature tampering, and key separation.
- No credentials, merchant/environment selection, payment or webhook route, invoice/dues schema, idempotent reconciliation, or Cashbook income posting is added. Billing inputs remain undecided and are not inferred.
- Rebased onto main after PR #523. Exact-head Web, Go API/database, and real-API/PostgreSQL Browser E2E checks must pass before merge.

---

## Finance disbursement integration test and CI — 24 December 2026

- PR #523 is rebased onto current main `8ebc8ab7ef9514a116040f3e65fa98aad8d5b966`; the current branch head includes the atomic disbursement handler and a PostgreSQL-backed API test.
- The test prepares clean scanned evidence and distinct requester, submitter, reviewer, Pembina, verifier, and disburser actors; invokes the real HTTP handler; verifies exactly one Cashbook outflow, generated Cashbook event, fund-request event, and audit event; then retries and proves no duplicate immutable side effects.
- Prior pre-rebase exact head passed Web and Go API/database checks, including the new PostgreSQL test; Browser E2E was still running. Re-run all required checks on this rebased head and do not merge until they pass.

---

## Finance disbursement test added — 24 December 2026

- PR #523 now includes `apps/api/internal/operations/finance_fund_request_disbursement_integration_test.go` at head `91d9cad8605f7104a25cdd4aba7826ae3cce0ca8`. The PostgreSQL-backed handler test prepares clean scanned evidence, uses distinct requester/submitter/reviewer/Pembina/verifier/disburser identities, verifies exactly one Cashbook outflow plus generated Cashbook event, fund-request event, and audit event, then retries the endpoint and asserts no duplicate immutable side effects.
- CI for that exact head is running as workflow run `51576828659`. Do not merge until all three required checks pass on this exact head, the test is reviewed against schema/trigger behavior, and post-merge checks pass.
- This supersedes the earlier note that the dedicated test was absent; it was absent at the initial reconciliation and has now been added. The result is pending, not yet verified.

---

## Parallel execution accepted — 24 December 2026

- Project owner approved execution of all eight coordinated workstreams: Finance Core MVP; M2.5 shared organization operations; M2.6 division extensions; M3 recruitment/AspiWa/public portal/member self-service; M4 tutorials/AI/PWA; UI/Figma/design system; cross-cutting security/authorization/audit; and M5 QA/reliability/release.
- Execution must follow `docs/07-implementation/parallel-delivery-wave-plan.md`: parallelize independent code and discovery, serialize shared migrations/authz/router contracts, continuously integrate, and never treat an opened PR or stale CI as completion.
- Live main checkpoint for this execution record: `969e0f7e7944a14072a049204ee388832fa75213`. Two PRs were open at reconciliation: #522 (documentation-only, base behind current main) and #523 (Finance disbursement-to-Cashbook atomicity).
- PR #523 exact head `80fb45e321e7bcf8eb09152a757f37d101661a39` has all three required GitHub Actions checks SUCCESS (Web, Go API/database, and real-API/PostgreSQL Browser E2E). It is **not approved for merge yet**: its own validation contract requires a PostgreSQL-backed API test for successful disbursement and duplicate/retry behavior; the PR currently changes only the handler and progress documents, with no such test file in its diff.
- PR #522 must be reconciled against the current main base before merge; do not rely on its recorded earlier base SHA.
- Parallel work begins with code-backed, policy-safe packages. No invented role grants, dues amounts/cadence/deadlines/exemptions/late fees, public personal-data fields, cash/bank account catalog, payment credentials, production storage/scanner, or hosting assumptions.
- Existing approved boundaries remain binding: closed periods are permanent; no ordinary post-close role-assignment revocation; no self-approval or bypass of Pembina final finance approval; Finance evidence is private and must pass the approved 5 MB/PDF/JPG/JPEG/PNG content-validation and security-scan policy; scanner actor is `finance-evidence-scanner` with immutable audit; Midtrans secrets remain server-side.
- Figma migration remains after integrated Finance MVP acceptance and before M2.5 implementation. Interim UI work must keep domain/API logic modular and centralize theme tokens.
- This entry records accepted execution scope and verified repository state; it does not mark any of the eight workstreams complete. Continue updating this file for every material code, PR, CI, decision, blocker, and release change.

---

# OWEB — authoritative project progress

## Latest verified execution — 24 December 2026 (parallel test expansion)

- Live `main` checkpoint before this progress update: `5964364f4f555adfb0a3ba6011579ec5a2badf6f`. Verify the live branch for any subsequent commits.
- PR #509 merged at `cbaefb2d19a357088ac0d55c5846bc34536cff35`; exact-head and post-merge CI SUCCESS 3/3. PostgreSQL race test proves archival winning the parent-period lock race rejects the blocked writer.
- PR #510 merged at `4df9b95f86f0b71b7e3f201d3f910ed19deffde6`; exact-head and post-merge CI SUCCESS 3/3. Operations mutation-handler source sweep recorded; endpoint-level, background-worker, trigger, and production DB privilege gaps remain. Disbursement currently changes request status/events but does **not** create a cashbook ledger row.
- PR #511 merged at `3f72bbf50554aed06e094e5d84cf4dd5f6244362`; exact-head and post-merge CI SUCCESS 3/3. Login anti-enumeration coverage for pending/locked/disabled accounts; no auth runtime changes.
- PR #512 merged at `a2a3faf3621b8885ff3310e240d712112d58ede6`; exact-head and post-merge CI SUCCESS 3/3. Session issuance/invalidation coverage for pending/locked/disabled accounts; no runtime changes.
- PR #513 merged at `c0fe46d9f83c1b64f779b02c199a06a6715db1bd` from exact head `0838a3a5bd075db4a637c45e764d8034e8ce8f90`. Exact-head CI `51560859657` SUCCESS 3/3; post-merge run `51562553154` SUCCESS 3/3, including real-API/PostgreSQL Browser E2E. Adds recovery-code rotation lifecycle coverage; no MFA runtime changes.
- PR #514 merged at `95f0d08cda9ed0387d38fc18e71bcc4fa85f7da8` from exact head `da30e7ddc1a4422bd2478ffdcc7c79e37e1f2328`. Exact-head CI `51562873289` SUCCESS 3/3. Adds Operations strict JSON decoder tests for malformed/empty/trailing/multiple/unknown/oversized bodies and one valid object. Post-merge run `51563652306` SUCCESS 3/3.
- PR #515 was closed without merge; its authn decoder tests were carried forward to PR #519. No test change was discarded.
- PR #516 merged at `9f173a7888eb108386a71aa1e2e05154df5fdc0d` from exact head `8160d0bcc6ebeec24d0853ed454f3bb51725f138`. Exact-head CI `51563035104` SUCCESS 3/3. Adds PostgreSQL-backed negative password-change tests and proves rejected requests preserve the session and password hash. Post-merge run `51563917785` SUCCESS 3/3.
- PR #517 merged at `fae04f4da1f56151ebf6d0fadbee74e4f9189166` from exact head `69bb87312e97ac04e22112b664def12c8f05a197`. Exact-head CI `51563890440` SUCCESS 3/3. Adds Playwright coverage for login keyboard focus order, Enter submission, response/error announcement, and native required-field blocking. Test-only; no runtime UI changes. Post-merge run `51564816424` SUCCESS 3/3.
- PR #518 was closed as duplicate after #514 merged the same Operations decoder tests. No unique change was lost.
- PR #519 merged at `d90fc4d30d5196f8646671b205e53532141357a` from exact head `a204c4c45d4ee02fea513e0e2a67a85e9321352a`. Exact-head CI `51563432651` SUCCESS 3/3, including real-API/PostgreSQL Browser E2E. Adds authn strict JSON decoder boundary coverage; no auth runtime changes. Post-merge run `51564333571` SUCCESS 3/3, including real-API/PostgreSQL Browser E2E.
- PR #520 and #521 are merged test-only changes. No production runtime or authorization changes were part of either PR.
- PR #520 merged at `71d7200da4234edf7b2d5b2a5688f5a8178542ea` from corrected exact head `2598f9cd11b794638a25871820043994acb8a5a6`. Exact-head CI `51565079429` SUCCESS 3/3, including real-API/PostgreSQL Browser E2E. Adds Finance budget-plan endpoint coverage for the close-vs-write race and verifies no budget/revision/event/audit side effects. A review caught and fixed the audit assertion's parameter mismatch before the successful run. No Finance runtime behavior changes. Post-merge run `51565788552` SUCCESS 3/3, including real-API/PostgreSQL Browser E2E.
- PR #521 merged at `33ea792a543f4040b8df665e9cadd0adeff30aea` from exact head `dc00ef10d73050b393048d2bf8dbebd1b2a75554`. Exact-head CI `51565323930` SUCCESS 3/3, including real-API/PostgreSQL Browser E2E. Adds an independent PostgreSQL endpoint-level close-vs-write race test for Fund Request creation and proves no new request/event/audit record is created after archival wins the parent lock. Test-only; no Finance runtime behavior changes. Post-merge run `51566017755`: Web and Go API/database SUCCESS; Browser E2E still in progress.
- PR #522 (`docs/finance-period-close-race-evidence`, head `44275c5c60d24717c7f0c3c3683d49a3cb0755fc`) is open. It reconciles period-closure route/trigger documentation with PR #520/#521 evidence, scopes remaining finance transition tests, and corrects the stale PR #509 status. Documentation-only. Exact-head CI run `51566300824`: Web and Go API/database SUCCESS; real-API/PostgreSQL Browser E2E still in progress.
- Backlog remains 39 PASS / 561 UNVERIFIED / 600 total. UNVERIFIED means evidence is incomplete, not a confirmed defect.
- Finance source-to-ledger atomic posting remains unimplemented. Do not enable production disbursement grants or assume account codes, posting timestamps, or idempotency policy. Existing role separation and Pembina final approval remain mandatory.
- Trusted persisted Pembina provenance, production host, R2/private storage, scanner deployment, DB grants/ownership, CORS, and provider-specific configuration remain blocked pending explicit policy/infrastructure decisions.
- Continue independent, isolated work in parallel. Each merge requires exact-head CI, current-base compatibility, and post-merge verification. Do not inflate PR counts or mark unverified work complete.

## Previous execution update — 24 December 2026 (16:31 Asia/Jakarta)

- Latest application merge: PR #507 at `811235fb7d286bd780ca2a09f491c4de2f229bd9`. Subsequent commits reconcile the progress/history documents; consult GitHub `main` for the moving branch head.
- PR #505 — merged as `fd5d72745be728c6321eae73ca18545f3f6dac17`; exact-head CI `51551019862` SUCCESS 3/3 and post-merge CI `51551809681` SUCCESS 3/3.
- PR #506 — merged as `834556c3364798358c7672a4e32bbd8d62e9e893`; exact-head CI `51552600030` SUCCESS 3/3 and post-merge CI `51553445864` SUCCESS 3/3.
- PR #507 — documentation reconciliation merged as `811235fb7d286bd780ca2a09f491c4de2f229bd9` from exact head `018f8d4b21cfcd3da92d2a73b62ba7faef78a139`. Exact-head CI `51554543772` SUCCESS 3/3. Scope: root/Web/Database README corrections, docs authority/index, historical progress ledger, safe environment template cleanup, backlog evidence and auth limiter deployment boundary. No application runtime, authorization, migration, finance, or production infrastructure behavior changed.
- Post-merge push CI for PR #507: run `51556439897`; Web and Go API/database passed, Browser E2E is still running. Verify all three jobs reach SUCCESS before considering the post-merge gate complete.
- PR #508 was closed without merge after inspection showed its proposed role-assignment period-lock correction was already covered by the current-source addendum in `docs/07-implementation/period-closure-route-inventory.md` (including archived create/revoke and writer-serialization evidence). It was intentionally closed as duplicate work; no runtime change was made.
- Current open PR search returned no open PRs. This is not a claim that all 600 verification units are complete.
- The verification matrix remains 39 PASS and 561 UNVERIFIED; UNVERIFIED means evidence is incomplete, not a confirmed defect.
- Next work: verify PR #507 post-merge CI; then run a dependency-aware security/contract audit against current `main`, prioritize Finance atomic Fund Request-to-Cashbook posting contract, trusted persisted Ketua/Pembina provenance, full period-close writer/trigger lock-order proof, database privilege evidence, evidence storage/scanner operational readiness, and backup/restore. Production hosting/R2/ClamAV/DB privilege configuration remains blocked until infrastructure is explicitly selected.
- Delivery discipline remains: parallelize independent audit lanes; merge only exact-head Web + Go API/database + real-API/PostgreSQL Browser E2E success, then independently verify post-merge CI. Do not create PRs just to inflate counts.

## Latest execution update — 24 December 2026

- Verified current main: `fd5d72745be728c6321eae73ca18545f3f6dac17`. This supersedes the older baseline references in the historical sections below.
- PR #505 — merged as `fd5d72745be728c6321eae73ca18545f3f6dac17` from exact head `334fe41904dc6dbd9318957b28eb99af3092863d`. Exact-head run `51551019862` passed all three required jobs (Web, Go API/database, Browser E2E; 10 browser tests passed). Post-merge push run `51551809681` completed SUCCESS 3/3.
- PR #506 — merged as `834556c3364798358c7672a4e32bbd8d62e9e893` from exact head `2fa3927b64fc25a7d14bb1f02a840c9c56ee8c6f`. Exact-head CI run `51552600030` passed 3/3; Browser E2E passed 11 tests. Post-merge push run `51553445864` completed SUCCESS 3/3: Web, Go API/database, and real-API Browser E2E.
- PR #507 — documentation reconciliation is open and based on current main. Scope spans root README, Web README, Database README, docs index, historical progress header, .env.example, verification backlog, and this progress record. Its exact current head and required CI checks must be read from the PR immediately before merge; this file records the scope and merge gate, not a self-referential branch SHA.
- PRs #505 and #506 are merged and exact-head plus post-merge CI are being tracked separately. PR #507 remains open; verify its final exact-head CI and mergeability before merge, then verify post-merge CI.
- The 600-row verification matrix currently has 39 PASS and 561 UNVERIFIED rows. UNVERIFIED means evidence is incomplete, not that a defect is confirmed.
- No production authorization, finance posting, database schema, hosting, object-storage, scanner, or period-closure behavior was changed in this work.


## Latest verified continuation — 24 December 2026 (15:18 Asia/Jakarta)

- PRs #481 and #483 have since been verified as merged (`ac206b51643e3ebdacf666bd465b4a8649bab39b` and `e03578c00a982d099c3c62373bb3b171eb8ff969`). PR #503 then merged at `1407130c67205c8b0ccad4c847b2d385a1373405`. The progress update itself is now on main at `ddb756dbe2bc358b56a47760c7b1329b945764dc`; PRs #505/#506 were opened against the immediately preceding main and must be checked against the latest base before merge.
- PR #503 — `test(authn): deny anonymous private endpoint access` — merged at `1407130c67205c8b0ccad4c847b2d385a1373405`.
- PR #504 was closed as superseded; its member-directory default-deny E2E work was reapplied to current main in PR #505.
- PR #505 — `test(web): cover member directory authorization UI` — open, head `b03f5721a2a3d2667877395adc05e509901ab6a4`, opened against the PR #503 merge commit. CI run `51520723532`: Web PASS; Go API/database PASS; real-API Browser E2E FAIL. The failing assertion uses `getByRole("alert")`, which matches two alerts (strict-mode violation); the API denial path was reached. The authorized member-directory scenario was added to cover scoped access, detail, and histories.
- PR #506 — `test(web): cover authorized Secretariat registers UI` — open, head `de3efee63adc5194afefb825e82e2309475ddc4f`, opened against the PR #503 merge commit. CI run `51520744898`: Web PASS; Go API/database PASS; real-API Browser E2E FAIL. The test assumes the correspondence register is empty, but the isolated E2E database already contains seeded correspondence rows. Update the assertions to verify the seeded records/visible populated state rather than an empty-state message.
- Neither PR #505 nor #506 is merge-ready. Fix the exact browser assertions, rerun all three checks on each final head, verify the PR head/base and mergeability, then merge and verify post-merge CI.
- No production authorization or runtime behavior change is included in PR #505/#506; they are browser-test/CI coverage and disposable E2E fixture changes only.

Last verified: 24 December 2026 (Asia/Jakarta).

## Repository baseline

- Latest application merge: PR #507 at `811235fb7d286bd780ca2a09f491c4de2f229bd9`; subsequent commits update project progress/history.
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

- PR #483 — write-once evidence object reconciliation — merged at `e03578c00a982d099c3c62373bb3b171eb8ff969`. It extracts and tests the existing write-once R2 PUT + bounded GET reconciliation path; retries are accepted only when retrieved bytes match exactly. Coverage includes mismatched bytes, verification outage, missing dependencies, empty input, and oversized input. This does not configure or validate production buckets, credentials, CORS, hosting, or scanner deployment.
- PRs #505, #506, and #507 are merged; see the latest execution update above.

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

## Additional documentation reconciliation — 24 December 2026

- A repository-wide documentation search found additional stale statements beyond the root README: the Web README still described the landing page as the only scaffold, and the database README said business tables would be added later even though ordered domain migrations already exist. Both were corrected in PR #507 using verified package, app, migration, and Compose configuration.
- Root README now gives reproducible local PowerShell setup, actual Node/Go/PostgreSQL versions, API/web startup, validation commands, and explicit boundaries between local development and production readiness.
- The historical progress ledger was retained in full and explicitly marked historical; root progress.md remains the only live status authority.

## PR #505 merge update — 24 December 2026

- PR #505 merged successfully after exact-head CI passed 3/3. Main advanced to `fd5d72745be728c6321eae73ca18545f3f6dac17`. Post-merge CI run `51551809681` is queued and remains a separate verification gate.
- PR #506 remains open at head `031bf671706cb593d3c3606d2cbd51aa012f2ac3`; Web and Go API/database passed, Browser E2E was still running at the last check. Do not merge until it passes.
- PR #507 now needs its base/mergeability rechecked after main advanced. If GitHub's mergeability calculation reports conflicts, reconcile against current main rather than force-moving its branch.

## Current-main branch reconciliation — 24 December 2026

- After PR #505 merged, PR #506 initially became non-mergeable because its CI workflow change overlapped the already-merged member-directory workflow additions. The branch was reconciled by merging current main `fd5d72745be728c6321eae73ca18545f3f6dac17` into it and preserving both member and Secretariat E2E registrations. New PR head: `26cf40df6cb4328c2dda3fe1bc2b2aba79e927c7`; GitHub now reports mergeable=true; exact-head CI run `51552109140` is in progress.
- PR #507 documentation branch was also reconciled with current main via a two-parent merge commit. New head: `8fecfafa7253500ef3f222baf216e996d0258d01`; compare against current main shows zero commits behind and only the six intended documentation/status files changed. Await CI on this final head.
- PR #505 post-merge CI run `51551809681` remains in progress at the latest check. Its exact-head PR CI already passed 3/3; post-merge validation remains mandatory.

## Local environment documentation verification — 24 December 2026

- Verified that apps/web/next.config.ts uses OWEB_API_INTERNAL_URL for the server-side /api rewrite and defaults to http://127.0.0.1:8080. Browser pages use NEXT_PUBLIC_OWEB_API_URL only for a deliberate split-origin setup.
- Clarified that browser-facing Next.js variables belong in apps/web/.env.local (ignored by Git), not the root .env.example. Removed WEB_BASE_URL and API_BASE_URL from the root template after repository-wide search found no code references to either variable.
- Root README now distinguishes the default same-origin rewrite from split-origin CORS configuration; apps/web/README documents both paths and the correct env-file location.

## Secretariat UI assertion hardening — 24 December 2026

- Final code review of PR #506 caught a second ambiguous assertion before merge: the page-wide generic alert role also matches the Next.js route announcer, as demonstrated by the earlier #505 failure. Replaced it with the application-specific .auth-error selector. This preserves the intended no-application-error assertion without depending on framework accessibility markup.
- PR #506's new head and exact-head CI must be re-read; earlier runs on superseded heads are not merge evidence.

## PR #505 post-merge verification — 24 December 2026

- Post-merge push run `51551809681` completed SUCCESS 3/3 on main after merge commit `fd5d72745be728c6321eae73ca18545f3f6dac17`: Browser E2E with Go API/PostgreSQL, Web checks, and Go API/database.
- PR #505 is fully verified through both exact-head and post-merge CI. This closes the member-directory authorization UI test work package; it does not certify unrelated member authorization paths beyond the tested cases.

## Backlog evidence reconciliation — 24 December 2026

- Marked OWB-333 PASS in the 600-item matrix after PR #505's real-API member-directory authorization E2E passed on exact head and post-merge CI. The evidence is intentionally scoped to ordinary-account 403/no-store denial, absence of member rows/placement actions, scoped-reader member list/detail, and two history views. Other accessibility, responsive, privacy, and authorization cases remain unverified.
- Current backlog row counts after this evidence update: 35 PASS, 565 UNVERIFIED, 0 FIX/BLOCKED rows. UNVERIFIED remains a verification state, not a defect count.

## Authentication evidence reconciliation — 24 December 2026

- Marked OWB-001, OWB-002, OWB-003, and OWB-008 PASS using the existing PostgreSQL-backed login audit/rate-limit integration test and real-API browser login/session E2E. Evidence covers successful session creation, secure cookie attributes, authenticated /me, logout revocation, post-logout 401, generic invalid-credential responses, no-store headers, audit actor/request metadata, and credential redaction.
- These are narrow evidence updates, not a blanket authentication security certification. Session expiry/rotation, all MFA/recovery concurrency paths, locked/disabled account combinations, malformed/boundary inputs, and other authn cases remain unverified.
- Verified backlog row count after this update: 39 PASS, 561 UNVERIFIED out of 600; no row is promoted without linked test evidence and passing exact-head/post-merge CI.

## PR #506 merge update — 24 December 2026

- PR #506 merged after exact-head CI run `51552600030` completed SUCCESS 3/3. Browser E2E passed 11 tests, including the authorized Secretariat register scenario; Go API/database and Web checks also passed.
- Merge commit: `834556c3364798358c7672a4e32bbd8d62e9e893`. Post-merge push CI run `51553445864` was queued at the time of this update and must reach 3/3 before post-merge validation is complete.
- The PR branch was reconciled with current main after PR #505 to avoid overlapping CI workflow edits; the final PR diff against current main contains only the intended CI registration and Secretariat E2E test.

## Verification baseline ledger update — 24 December 2026

- The backlog now has a dated 24 December baseline update after PR #505/#506 merges at `834556c3364798358c7672a4e32bbd8d62e9e893`. The older 23 December baseline is explicitly labelled historical.
- The matrix's current evidence count remains 39 PASS and 561 UNVERIFIED out of 600. Five PASS rows were added only where direct test files and exact-head/post-merge CI supported the narrow claim.
- PR #506 post-merge run `51553445864` was still in progress at the time of this record. Do not mark the post-merge gate complete until all three jobs pass.

## PR #506 post-merge CI verification — 24 December 2026

- Post-merge push run `51553445864` completed SUCCESS 3/3 on main after merge commit `834556c3364798358c7672a4e32bbd8d62e9e893`: Web checks, Go API/database, and Browser E2E with Go API/PostgreSQL.
- PR #506 is fully verified through exact-head CI `51552600030` (3/3; 11 browser tests passed) and post-merge CI `51553445864` (3/3). This closes the Secretariat register UI coverage work package within the tested scope.

## Authentication rate-limit deployment boundary — 24 December 2026

- Audited `apps/api/internal/authn/limiter.go`: current login throttling is bounded, mutex-protected, process-local fixed-window state keyed by source IP and normalized username; default capacity is 10,000 keys and the handler configures 10 attempts per 15 minutes per pair. It fails closed at capacity.
- It is not a shared/distributed limiter. Multiple API replicas have independent counters and process restarts clear the map. Before multi-replica production, either enforce a single-replica deployment constraint or implement a shared atomic limiter with cross-instance tests. No provider is assumed before infrastructure selection.
- Added this implementation boundary to the authentication security specification. OWB-006 and OWB-038 remain UNVERIFIED for cross-instance/replay/concurrency evidence; no false PASS was added.
