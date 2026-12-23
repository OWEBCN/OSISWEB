# OWEB — 600 Work-Item Backlog & Verification Matrix

> Status: **audit backlog / verification program**, not a claim that 600 defects exist. Each item must be checked against current code, tests, policy, and evidence. Implement a fix only when a concrete gap is demonstrated. Mark DONE only with a linked commit/PR and passing evidence. Items blocked by policy or infrastructure remain BLOCKED, never silently skipped.

## Operating rules

- Baseline at backlog creation: `b3defae9708065d1341038be59a39fdfa28abda6` (23 December 2026). Current verification baseline: `21a0639a87c64dd84ad75a4909eb9cad4ddd7849` after PR #313–#318; see the dated baseline updates below.
- 600 individually trackable verification units across 11 lanes; this is a multi-wave backlog, not a single PR batch.
- Run 40–80 independent audit/verification tasks concurrently where practical. Keep implementation PR concurrency around 20–30 until CI queue, review quality, and merge-conflict rates demonstrate safe headroom.
- Each task may end as PASS (evidence exists), FIX (gap found and corrected), BLOCKED (policy/provider/authority gate), or NOT-APPLICABLE (with reason). Initial state is UNVERIFIED.
- Parallelize read-only audits, independent tests, docs reconciliation, and isolated UI/accessibility work. Serialize shared migrations, authorization primitives, router changes, common UI components, and dependent API/schema contracts.
- Never weaken default-deny, period finality, audit immutability, least privilege, private-data boundaries, or CI requirements to increase throughput.
- Production provider/hosting, R2 bucket/credentials/CORS, ClamAV worker deployment, and production DB grants remain gated until the infrastructure target is explicitly selected and verified.

## Status legend

[ ] UNVERIFIED · [x] PASS · [!] FIX REQUIRED · [B] BLOCKED · [-] NOT APPLICABLE

## Lane A — Identity & authentication

| ID | Area | Verification unit | Initial status |
|---|---|---|---|
| OWB-001 | Login dan sesi (authn handler/session) | Verify positive flow, final state, and response contract; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-002 | Login dan sesi (authn handler/session) | Verify anonymous actor denial before private data access; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-003 | Login dan sesi (authn handler/session) | Verify invalid credentials/input without detail leakage; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-004 | Login dan sesi (authn handler/session) | Verify locked, disabled, revoked, or expired account/session; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-005 | Login dan sesi (authn handler/session) | Verify malformed, oversized, duplicate, and boundary input; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-006 | Login dan sesi (authn handler/session) | Verify replay, brute-force, throttling, and concurrency behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-007 | Login dan sesi (authn handler/session) | Verify expiry, rotation, revocation, and stale-token invalidation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-008 | Login dan sesi (authn handler/session) | Verify audit actor/event, no-store header, and sensitive-data redaction; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-009 | Password change dan credential lifecycle | Verify positive flow, final state, and response contract; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-010 | Password change dan credential lifecycle | Verify anonymous actor denial before private data access; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-011 | Password change dan credential lifecycle | Verify invalid credentials/input without detail leakage; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-012 | Password change dan credential lifecycle | Verify locked, disabled, revoked, or expired account/session; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-013 | Password change dan credential lifecycle | Verify malformed, oversized, duplicate, and boundary input; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-014 | Password change dan credential lifecycle | Verify replay, brute-force, throttling, and concurrency behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-015 | Password change dan credential lifecycle | Verify expiry, rotation, revocation, and stale-token invalidation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-016 | Password change dan credential lifecycle | Verify audit actor/event, no-store header, and sensitive-data redaction; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-017 | MFA enrollment dan verification | Verify positive flow, final state, and response contract; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-018 | MFA enrollment dan verification | Verify anonymous actor denial before private data access; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-019 | MFA enrollment dan verification | Verify invalid credentials/input without detail leakage; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-020 | MFA enrollment dan verification | Verify locked, disabled, revoked, or expired account/session; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-021 | MFA enrollment dan verification | Verify malformed, oversized, duplicate, and boundary input; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-022 | MFA enrollment dan verification | Verify replay, brute-force, throttling, and concurrency behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-023 | MFA enrollment dan verification | Verify expiry, rotation, revocation, and stale-token invalidation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-024 | MFA enrollment dan verification | Verify audit actor/event, no-store header, and sensitive-data redaction; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-025 | Account recovery dan recovery codes | Verify positive flow, final state, and response contract; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-026 | Account recovery dan recovery codes | Verify anonymous actor denial before private data access; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-027 | Account recovery dan recovery codes | Verify invalid credentials/input without detail leakage; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-028 | Account recovery dan recovery codes | Verify locked, disabled, revoked, or expired account/session; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-029 | Account recovery dan recovery codes | Verify malformed, oversized, duplicate, and boundary input; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-030 | Account recovery dan recovery codes | Verify replay, brute-force, throttling, and concurrency behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-031 | Account recovery dan recovery codes | Verify expiry, rotation, revocation, and stale-token invalidation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-032 | Account recovery dan recovery codes | Verify audit actor/event, no-store header, and sensitive-data redaction; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-033 | Cookie, origin, CSRF, dan rate limiter | Verify positive flow, final state, and response contract; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-034 | Cookie, origin, CSRF, dan rate limiter | Verify anonymous actor denial before private data access; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-035 | Cookie, origin, CSRF, dan rate limiter | Verify invalid credentials/input without detail leakage; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-036 | Cookie, origin, CSRF, dan rate limiter | Verify locked, disabled, revoked, or expired account/session; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-037 | Cookie, origin, CSRF, dan rate limiter | Verify malformed, oversized, duplicate, and boundary input; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-038 | Cookie, origin, CSRF, dan rate limiter | Verify replay, brute-force, throttling, and concurrency behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-039 | Cookie, origin, CSRF, dan rate limiter | Verify expiry, rotation, revocation, and stale-token invalidation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-040 | Cookie, origin, CSRF, dan rate limiter | Verify audit actor/event, no-store header, and sensitive-data redaction; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |

## Lane B — Authorization, roles & delegation

| ID | Area | Verification unit | Initial status |
|---|---|---|---|
| OWB-041 | Scope validator and scope context | Verify valid actor and valid scope positive path; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-042 | Scope validator and scope context | Verify anonymous/ordinary actor default-deny and least privilege; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-043 | Scope validator and scope context | Verify missing, malformed, extra, or cross-shaped scope identifiers; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-044 | Scope validator and scope context | Verify cross-period, cross-division, and cross-project isolation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-045 | Scope validator and scope context | Verify archived-period mutation denial and historical read boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-046 | Scope validator and scope context | Verify protected role and self-operation denial invariants; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-047 | Scope validator and scope context | Verify immutable audit, actor provenance, and denial reason; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-048 | Scope validator and scope context | Verify race, duplicate, stale assignment, and transaction serialization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-049 | Permission catalog and middleware | Verify valid actor and valid scope positive path; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-050 | Permission catalog and middleware | Verify anonymous/ordinary actor default-deny and least privilege; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-051 | Permission catalog and middleware | Verify missing, malformed, extra, or cross-shaped scope identifiers; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-052 | Permission catalog and middleware | Verify cross-period, cross-division, and cross-project isolation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-053 | Permission catalog and middleware | Verify archived-period mutation denial and historical read boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-054 | Permission catalog and middleware | Verify protected role and self-operation denial invariants; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-055 | Permission catalog and middleware | Verify immutable audit, actor provenance, and denial reason; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-056 | Permission catalog and middleware | Verify race, duplicate, stale assignment, and transaction serialization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-057 | Role assignment create/revoke | Verify valid actor and valid scope positive path; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL integration test verifies successful scoped role creation and persisted role/scope/actor metadata: [assignments_integration_test.go#L72-L118](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/authz/assignments_integration_test.go#L72-L118). |
| OWB-058 | Role assignment create/revoke | Verify anonymous/ordinary actor default-deny and least privilege; record code/test/evidence and fix only a proven gap. | [x] PASS — unauthenticated create requests return 401; a same-period ordinary member without `access.role_assignment.manage` cannot create or revoke, no unauthorized assignment/revocation persists, and both denials are audited to that actor. Evidence: [assignment_http_integration_test.go#L94-L100](../../apps/api/internal/authz/assignment_http_integration_test.go#L94-L100), [assignments_integration_test.go#L718-L770](../../apps/api/internal/authz/assignments_integration_test.go#L718-L770), [assignment_ordinary_member_default_deny_integration_test.go#L9-L64](../../apps/api/internal/authz/assignment_ordinary_member_default_deny_integration_test.go#L9-L64). |
| OWB-059 | Role assignment create/revoke | Verify missing, malformed, extra, or cross-shaped scope identifiers; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-060 | Role assignment create/revoke | Verify cross-period, cross-division, and cross-project isolation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-061 | Role assignment create/revoke | Verify archived-period mutation denial and historical read boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-062 | Role assignment create/revoke | Verify protected role and self-operation denial invariants; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL integration tests verify self-revoke denial/audit, self-assignment denial, protected-role assignment denial, and protected-role revocation denial/audit: [assignments_integration_test.go#L120-L135](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/authz/assignments_integration_test.go#L120-L135), [#L236-L267](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/authz/assignments_integration_test.go#L236-L267), [#L336-L368](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/authz/assignments_integration_test.go#L336-L368). |
| OWB-063 | Role assignment create/revoke | Verify immutable audit, actor provenance, and denial reason; record code/test/evidence and fix only a proven gap. | [x] PASS — audit events reject UPDATE/DELETE/TRUNCATE; assignment creation and revocation both roll back when their required success-audit insert fails; unauthorized create/revoke/list denials retain the actor and `access.role_assignment.manage` reason; denied listing fails closed when denial-audit storage fails. Evidence: [audit_log_integration_test.go#L68-L117](../../apps/api/internal/database/audit_log_integration_test.go#L68-L117), [assignment_creation_audit_atomicity_integration_test.go#L8-L67](../../apps/api/internal/authz/assignment_creation_audit_atomicity_integration_test.go#L8-L67), [assignment_revocation_audit_atomicity_integration_test.go#L9-L80](../../apps/api/internal/authz/assignment_revocation_audit_atomicity_integration_test.go#L9-L80), [assignment_list_denial_audit_integration_test.go#L9-L55](../../apps/api/internal/authz/assignment_list_denial_audit_integration_test.go#L9-L55), [assignment_list_denial_audit_failure_integration_test.go#L9-L52](../../apps/api/internal/authz/assignment_list_denial_audit_failure_integration_test.go#L9-L52), [assignment_ordinary_member_default_deny_integration_test.go#L27-L64](../../apps/api/internal/authz/assignment_ordinary_member_default_deny_integration_test.go#L27-L64). |
| OWB-064 | Role assignment create/revoke | Verify race, duplicate, stale assignment, and transaction serialization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-065 | Delegation grant, revoke, lifecycle, and visibility | Verify valid actor and valid scope positive path; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL integration verifies an authorized delegated decision is allowed only for the exact configured permission/scope and preserves delegation plus grantor identity: [delegation_integration_test.go#L224-L249](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/authz/delegation_integration_test.go#L224-L249). |
| OWB-066 | Delegation grant, revoke, lifecycle, and visibility | Verify anonymous/ordinary actor default-deny and least privilege; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-067 | Delegation grant, revoke, lifecycle, and visibility | Verify missing, malformed, extra, or cross-shaped scope identifiers; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-068 | Delegation grant, revoke, lifecycle, and visibility | Verify cross-period, cross-division, and cross-project isolation; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL integration verifies period delegation does not cross periods and division delegation cannot expand to a sibling division: [delegation_integration_test.go#L224-L269](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/authz/delegation_integration_test.go#L224-L269). |
| OWB-069 | Delegation grant, revoke, lifecycle, and visibility | Verify archived-period mutation denial and historical read boundaries; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL integration archives the original grant period, confirms ordinary revoke is rejected, and proves neither `revoked_at` nor a revocation lifecycle event is written: [delegation_integration_test.go#L744-L782](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/authz/delegation_integration_test.go#L744-L782). |
| OWB-070 | Delegation grant, revoke, lifecycle, and visibility | Verify protected role and self-operation denial invariants; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-071 | Delegation grant, revoke, lifecycle, and visibility | Verify immutable audit, actor provenance, and denial reason; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL lifecycle-event tests verify sequenced actor/period/reason snapshots and reject UPDATE/DELETE/TRUNCATE; export-audit integration verifies persisted actor and grant-period provenance with immutable records; denial-audit tests verify authenticated/anonymous actor handling, explicit denial reasons, middleware request metadata, and propagation of audit failure: [delegation_integration_test.go#L563-L617](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/authz/delegation_integration_test.go#L563-L617), [delegation_export_audit_integration_test.go#L8-L46](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/authz/delegation_export_audit_integration_test.go#L8-L46), [delegation_read_audit_test.go#L23-L78](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/authz/delegation_read_audit_test.go#L23-L78). |
| OWB-072 | Delegation grant, revoke, lifecycle, and visibility | Verify race, duplicate, stale assignment, and transaction serialization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-073 | Protected Admin/Pembina provisioning | Verify valid actor and valid scope positive path; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-074 | Protected Admin/Pembina provisioning | Verify anonymous/ordinary actor default-deny and least privilege; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-075 | Protected Admin/Pembina provisioning | Verify missing, malformed, extra, or cross-shaped scope identifiers; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-076 | Protected Admin/Pembina provisioning | Verify cross-period, cross-division, and cross-project isolation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-077 | Protected Admin/Pembina provisioning | Verify archived-period mutation denial and historical read boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-078 | Protected Admin/Pembina provisioning | Verify protected role and self-operation denial invariants; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-079 | Protected Admin/Pembina provisioning | Verify immutable audit, actor provenance, and denial reason; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-080 | Protected Admin/Pembina provisioning | Verify race, duplicate, stale assignment, and transaction serialization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |

## Lane C — Membership, period & public identifiers

| ID | Area | Verification unit | Initial status |
|---|---|---|---|
| OWB-081 | Member profile and personal-data mutation | Verify authoritative period resolution and period-first parent lock; record code/test/evidence and fix only a proven gap. | [x] PASS — all seven transaction-owning mutation paths call the member period-lock helper or request resolver before mutation; the helper locks `organization.periods` with `FOR UPDATE`, and PostgreSQL integration coverage proves writer serialization: [mutations.go#L55-L85](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/member/mutations.go#L55-L85), [mutation call sites](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/member/mutations.go#L176-L649), [mutations_integration_test.go#L591-L652](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/member/mutations_integration_test.go#L591-L652). |
| OWB-082 | Member profile and personal-data mutation | Verify draft/active writable behavior and archived-period denial; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL integration tests cover draft-period lock/serialization, active-period acceptance, and archived-period rejection: [mutations_integration_test.go#L531-L548](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/member/mutations_integration_test.go#L531-L548), [#L591-L674](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/member/mutations_integration_test.go#L591-L674). |
| OWB-083 | Member profile and personal-data mutation | Verify separation of requester, decision-maker, and executor; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-084 | Member profile and personal-data mutation | Verify history preservation, immutable identifiers, and no row deletion; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-085 | Member profile and personal-data mutation | Verify concurrent allocation, duplicate prevention, and stable numbering; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-086 | Member profile and personal-data mutation | Verify scope isolation and field-level authority allowlist; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL-backed HTTP tests prove a cross-period target is denied and role-specific field allowlists are enforced: Sekretaris BPH may request member-number changes but cannot edit profile fields; PSDM may request profile changes; Bendahara cannot change member numbers. Evidence: [mutations_integration_test.go#L64-L93](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/member/mutations_integration_test.go#L64-L93), [#L171-L187](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/member/mutations_integration_test.go#L171-L187). |
| OWB-087 | Member profile and personal-data mutation | Verify audit completeness, actor identity, and atomic rollback; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL-backed HTTP integration verifies the authenticated Ketua actor is persisted consistently in the applied domain event and immutable audit event, including actor type, action, entity binding, and reason code. A separate audit-storage failure test verifies HTTP 503 and atomic rollback of both the member update and change-request row: [mutations_integration_test.go#L679-L722](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/member/mutations_integration_test.go#L679-L722), [audit failure rollback test](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/member/mutations_integration_test.go). |
| OWB-088 | Member profile and personal-data mutation | Verify API/DTO/UI consistency, null handling, and legacy compatibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-089 | Membership status and lifecycle | Verify authoritative period resolution and period-first parent lock; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-090 | Membership status and lifecycle | Verify draft/active writable behavior and archived-period denial; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-091 | Membership status and lifecycle | Verify separation of requester, decision-maker, and executor; record code/test/evidence and fix only a proven gap. | [x] PASS — membership-status integration tests verify Ketua as requester and Pembina as the distinct decision-maker; approval and application events retain the authenticated Pembina actor. Disabled Pembina review is denied without changing the pending request or membership. Scope is limited to this designated membership-status workflow: [PR #326](https://github.com/OWEBCN/OSISWEB/pull/326), [PR #327](https://github.com/OWEBCN/OSISWEB/pull/327). |
| OWB-092 | Membership status and lifecycle | Verify history preservation, immutable identifiers, and no row deletion; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-093 | Membership status and lifecycle | Verify concurrent allocation, duplicate prevention, and stable numbering; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-094 | Membership status and lifecycle | Verify scope isolation and field-level authority allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-095 | Membership status and lifecycle | Verify audit completeness, actor identity, and atomic rollback; record code/test/evidence and fix only a proven gap. | [x] PASS — the approval integration test verifies Pembina actor provenance on approval/application domain events and the immutable audit event; a forced audit-write failure returns 503 and rolls back the decision, membership mutation, and events atomically: [PR #327](https://github.com/OWEBCN/OSISWEB/pull/327), [PR #328](https://github.com/OWEBCN/OSISWEB/pull/328). |
| OWB-096 | Membership status and lifecycle | Verify API/DTO/UI consistency, null handling, and legacy compatibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-097 | Division placement and appointment transitions | Verify authoritative period resolution and period-first parent lock; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-098 | Division placement and appointment transitions | Verify draft/active writable behavior and archived-period denial; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-099 | Division placement and appointment transitions | Verify separation of requester, decision-maker, and executor; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-100 | Division placement and appointment transitions | Verify history preservation, immutable identifiers, and no row deletion; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL-backed execution tests verify all active appointments are ended and recreated in the target division while preserving each original position ID; both ended history and new active rows remain, with before/after snapshots recorded. Evidence: [mutations_integration_test.go#L453-L509](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/member/mutations_integration_test.go#L453-L509). |
| OWB-101 | Division placement and appointment transitions | Verify concurrent allocation, duplicate prevention, and stable numbering; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-102 | Division placement and appointment transitions | Verify scope isolation and field-level authority allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-103 | Division placement and appointment transitions | Verify audit completeness, actor identity, and atomic rollback; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-104 | Division placement and appointment transitions | Verify API/DTO/UI consistency, null handling, and legacy compatibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-105 | Member change-request submit/decision/revision/cancel | Verify authoritative period resolution and period-first parent lock; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-106 | Member change-request submit/decision/revision/cancel | Verify draft/active writable behavior and archived-period denial; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-107 | Member change-request submit/decision/revision/cancel | Verify separation of requester, decision-maker, and executor; record code/test/evidence and fix only a proven gap. | [x] PASS — for membership-status approval, the submitter remains Ketua and the distinct Pembina performs the approval/application; the persisted actor is verified in both domain events and audit. Disabled Pembina cannot decide. This is not a blanket approval model for other mutation types: [PR #326](https://github.com/OWEBCN/OSISWEB/pull/326), [PR #327](https://github.com/OWEBCN/OSISWEB/pull/327). |
| OWB-108 | Member change-request submit/decision/revision/cancel | Verify history preservation, immutable identifiers, and no row deletion; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-109 | Member change-request submit/decision/revision/cancel | Verify concurrent allocation, duplicate prevention, and stable numbering; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-110 | Member change-request submit/decision/revision/cancel | Verify scope isolation and field-level authority allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-111 | Member change-request submit/decision/revision/cancel | Verify audit completeness, actor identity, and atomic rollback; record code/test/evidence and fix only a proven gap. | [x] PASS — membership approval actor provenance is verified in domain and audit records; an injected audit-write failure leaves the request awaiting approval, membership active, decision actor unset, and no approval/application events persisted: [PR #327](https://github.com/OWEBCN/OSISWEB/pull/327), [PR #328](https://github.com/OWEBCN/OSISWEB/pull/328). |
| OWB-112 | Member change-request submit/decision/revision/cancel | Verify API/DTO/UI consistency, null handling, and legacy compatibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-113 | Public member IDs and appointment codes | Verify authoritative period resolution and period-first parent lock; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-114 | Public member IDs and appointment codes | Verify draft/active writable behavior and archived-period denial; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-115 | Public member IDs and appointment codes | Verify separation of requester, decision-maker, and executor; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-116 | Public member IDs and appointment codes | Verify history preservation, immutable identifiers, and no row deletion; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL integration verifies permanent member IDs, period-person numbers, membership-to-member identity, appointment public codes, period codes, position role codes, and role identifier mappings reject mutation; membership history and its counter reject deletion/reset. Archived periods reject new membership and appointment rows: [public_organization_identifiers_integration_test.go](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/database/public_organization_identifiers_integration_test.go). |
| OWB-117 | Public member IDs and appointment codes | Verify concurrent allocation, duplicate prevention, and stable numbering; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL integration starts two concurrent membership inserts for one period and verifies unique sequential numbers [1, 2]; after retained history prevents deletion, the next membership receives [3], not a reused number. The same identifier test verifies deterministic appointment codes per period/person and stable role-code reuse on reappointment: [public_organization_identifiers_integration_test.go](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/database/public_organization_identifiers_integration_test.go). |
| OWB-118 | Public member IDs and appointment codes | Verify scope isolation and field-level authority allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-119 | Public member IDs and appointment codes | Verify audit completeness, actor identity, and atomic rollback; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-120 | Public member IDs and appointment codes | Verify API/DTO/UI consistency, null handling, and legacy compatibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |

## Lane D — Operational Core & Secretariat

| ID | Area | Verification unit | Initial status |
|---|---|---|---|
| OWB-121 | Proker, checklist, and checklist templates | Verify authorized positive CRUD/state transition and response contract; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-122 | Proker, checklist, and checklist templates | Verify unauthenticated and unauthorized default-deny behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-123 | Proker, checklist, and checklist templates | Verify malformed UUID, enum, JSON, pagination, and filter boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-124 | Proker, checklist, and checklist templates | Verify period-first lock and archived close-vs-write serialization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-125 | Proker, checklist, and checklist templates | Verify scope isolation across period/division/project/resource; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-126 | Proker, checklist, and checklist templates | Verify audit event completeness and rollback on audit failure; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-127 | Proker, checklist, and checklist templates | Verify no-store, pagination stability, and historical read visibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-128 | Proker, checklist, and checklist templates | Verify browser E2E loading, empty, error, retry, and keyboard flow; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-129 | Activities, needs, and rundown | Verify authorized positive CRUD/state transition and response contract; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-130 | Activities, needs, and rundown | Verify unauthenticated and unauthorized default-deny behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-131 | Activities, needs, and rundown | Verify malformed UUID, enum, JSON, pagination, and filter boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-132 | Activities, needs, and rundown | Verify period-first lock and archived close-vs-write serialization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-133 | Activities, needs, and rundown | Verify scope isolation across period/division/project/resource; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-134 | Activities, needs, and rundown | Verify audit event completeness and rollback on audit failure; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-135 | Activities, needs, and rundown | Verify no-store, pagination stability, and historical read visibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-136 | Activities, needs, and rundown | Verify browser E2E loading, empty, error, retry, and keyboard flow; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-137 | Tasks, issues, milestones, and dependencies | Verify authorized positive CRUD/state transition and response contract; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-138 | Tasks, issues, milestones, and dependencies | Verify unauthenticated and unauthorized default-deny behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-139 | Tasks, issues, milestones, and dependencies | Verify malformed UUID, enum, JSON, pagination, and filter boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-140 | Tasks, issues, milestones, and dependencies | Verify period-first lock and archived close-vs-write serialization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-141 | Tasks, issues, milestones, and dependencies | Verify scope isolation across period/division/project/resource; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-142 | Tasks, issues, milestones, and dependencies | Verify audit event completeness and rollback on audit failure; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-143 | Tasks, issues, milestones, and dependencies | Verify no-store, pagination stability, and historical read visibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-144 | Tasks, issues, milestones, and dependencies | Verify browser E2E loading, empty, error, retry, and keyboard flow; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-145 | Committee and project-role assignments | Verify authorized positive CRUD/state transition and response contract; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-146 | Committee and project-role assignments | Verify unauthenticated and unauthorized default-deny behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-147 | Committee and project-role assignments | Verify malformed UUID, enum, JSON, pagination, and filter boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-148 | Committee and project-role assignments | Verify period-first lock and archived close-vs-write serialization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-149 | Committee and project-role assignments | Verify scope isolation across period/division/project/resource; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-150 | Committee and project-role assignments | Verify audit event completeness and rollback on audit failure; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-151 | Committee and project-role assignments | Verify no-store, pagination stability, and historical read visibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-152 | Committee and project-role assignments | Verify browser E2E loading, empty, error, retry, and keyboard flow; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-153 | Correspondence, documents, and document versions | Verify authorized positive CRUD/state transition and response contract; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-154 | Correspondence, documents, and document versions | Verify unauthenticated and unauthorized default-deny behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-155 | Correspondence, documents, and document versions | Verify malformed UUID, enum, JSON, pagination, and filter boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-156 | Correspondence, documents, and document versions | Verify period-first lock and archived close-vs-write serialization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-157 | Correspondence, documents, and document versions | Verify scope isolation across period/division/project/resource; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-158 | Correspondence, documents, and document versions | Verify audit event completeness and rollback on audit failure; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-159 | Correspondence, documents, and document versions | Verify no-store, pagination stability, and historical read visibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-160 | Correspondence, documents, and document versions | Verify browser E2E loading, empty, error, retry, and keyboard flow; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |

## Lane E — Finance Core & accounting integrity

| ID | Area | Verification unit | Initial status |
|---|---|---|---|
| OWB-161 | Budget, revision, and budget line | Verify authorized state transitions and separation-of-duties matrix; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL integration verifies treasurer submission, chair revision/review as a separate step, Pembina final approval only after review, and rejection of chair final approval or Pembina review. Submitted lines/revision terms become immutable, while requested revisions can be corrected and resubmitted: [finance_budget_integration_test.go#L54-L105](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/database/finance_budget_integration_test.go#L54-L105). |
| OWB-162 | Budget, revision, and budget line | Verify period-first locking and archived-period mutation rejection; record code/test/evidence and fix only a proven gap. | [x] PASS — all eight budget mutation handlers acquire `lockWritablePeriod` before their business writes; PostgreSQL tests cover draft/active acceptance, archived rejection, and close-vs-writer serialization: [finance_budget.go#L90-L249](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/operations/finance_budget.go#L90-L249), [period_lock_integration_test.go#L58-L171](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/operations/period_lock_integration_test.go#L58-L171). |
| OWB-163 | Budget, revision, and budget line | Verify amount precision, sign, currency, and rounding boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-164 | Budget, revision, and budget line | Verify duplicate/idempotency and concurrent posting prevention; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-165 | Budget, revision, and budget line | Verify append-only correction/reversal without rewriting original entries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-166 | Budget, revision, and budget line | Verify source-to-ledger linkage and referential integrity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-167 | Budget, revision, and budget line | Verify audit actor, immutable event, and failed-audit rollback; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-168 | Budget, revision, and budget line | Verify private response/cache policy and report scope isolation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-169 | Fund request submission and approval workflow | Verify authorized state transitions and separation-of-duties matrix; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL workflow integration covers approved-budget reservation and enforces distinct requester, reviewer, final approver, verifier, and disburser responsibilities; it explicitly rejects requester review, reviewer final approval, requester/Pembina verification, and verifier disbursement: [finance_budget_integration_test.go#L289-L321](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/database/finance_budget_integration_test.go#L289-L321). |
| OWB-170 | Fund request submission and approval workflow | Verify period-first locking and archived-period mutation rejection; record code/test/evidence and fix only a proven gap. | [x] PASS — all eight fund-request mutation handlers acquire `lockWritablePeriod` before their business writes; PostgreSQL tests cover draft/active acceptance, archived rejection, and close-vs-writer serialization: [finance_fund_request.go#L170-L753](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/operations/finance_fund_request.go#L170-L753), [period_lock_integration_test.go#L58-L171](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/operations/period_lock_integration_test.go#L58-L171). |
| OWB-171 | Fund request submission and approval workflow | Verify amount precision, sign, currency, and rounding boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-172 | Fund request submission and approval workflow | Verify duplicate/idempotency and concurrent posting prevention; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-173 | Fund request submission and approval workflow | Verify append-only correction/reversal without rewriting original entries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-174 | Fund request submission and approval workflow | Verify source-to-ledger linkage and referential integrity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-175 | Fund request submission and approval workflow | Verify audit actor, immutable event, and failed-audit rollback; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-176 | Fund request submission and approval workflow | Verify private response/cache policy and report scope isolation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-177 | Disbursement and cashbook ledger posting | Verify authorized state transitions and separation-of-duties matrix; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-178 | Disbursement and cashbook ledger posting | Verify period-first locking and archived-period mutation rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-179 | Disbursement and cashbook ledger posting | Verify amount precision, sign, currency, and rounding boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-180 | Disbursement and cashbook ledger posting | Verify duplicate/idempotency and concurrent posting prevention; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-181 | Disbursement and cashbook ledger posting | Verify append-only correction/reversal without rewriting original entries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-182 | Disbursement and cashbook ledger posting | Verify source-to-ledger linkage and referential integrity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-183 | Disbursement and cashbook ledger posting | Verify audit actor, immutable event, and failed-audit rollback; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-184 | Disbursement and cashbook ledger posting | Verify private response/cache policy and report scope isolation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-185 | Correction, reversal, and append-only ledger history | Verify authorized state transitions and separation-of-duties matrix; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-186 | Correction, reversal, and append-only ledger history | Verify period-first locking and archived-period mutation rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-187 | Correction, reversal, and append-only ledger history | Verify amount precision, sign, currency, and rounding boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-188 | Correction, reversal, and append-only ledger history | Verify duplicate/idempotency and concurrent posting prevention; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-189 | Correction, reversal, and append-only ledger history | Verify append-only correction/reversal without rewriting original entries; record code/test/evidence and fix only a proven gap. | [x] PASS — PostgreSQL integration verifies a reversal is linked to the original ledger entry with the same period/currency/amount, database-generated `posted`/`reversed` events are created, duplicate reversals are rejected, and transaction/event UPDATE/DELETE are denied: [finance_budget_integration_test.go#L323-L390](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/database/finance_budget_integration_test.go#L323-L390). Database-level ledger integrity only; this does not prove an application disbursement route automatically posts to cashbook or approve a new source-to-ledger workflow. |
| OWB-190 | Correction, reversal, and append-only ledger history | Verify source-to-ledger linkage and referential integrity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-191 | Correction, reversal, and append-only ledger history | Verify audit actor, immutable event, and failed-audit rollback; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-192 | Correction, reversal, and append-only ledger history | Verify private response/cache policy and report scope isolation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-193 | Reconciliation, summaries, and finance reporting | Verify authorized state transitions and separation-of-duties matrix; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-194 | Reconciliation, summaries, and finance reporting | Verify period-first locking and archived-period mutation rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-195 | Reconciliation, summaries, and finance reporting | Verify amount precision, sign, currency, and rounding boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-196 | Reconciliation, summaries, and finance reporting | Verify duplicate/idempotency and concurrent posting prevention; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-197 | Reconciliation, summaries, and finance reporting | Verify append-only correction/reversal without rewriting original entries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-198 | Reconciliation, summaries, and finance reporting | Verify source-to-ledger linkage and referential integrity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-199 | Reconciliation, summaries, and finance reporting | Verify audit actor, immutable event, and failed-audit rollback; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-200 | Reconciliation, summaries, and finance reporting | Verify private response/cache policy and report scope isolation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |

## Lane F — Evidence upload, storage & malware scanning

| ID | Area | Verification unit | Initial status |
|---|---|---|---|
| OWB-201 | Evidence item and upload-session lifecycle | Verify 5 MB limit and PDF/JPG/JPEG/PNG content policy; record code/test/evidence and fix only a proven gap. | [x] PASS — the server allowlist is PDF, JPEG, and PNG; the byte limit is 5,000,000 bytes; tests cover valid PDF/JPEG/PNG, exact-limit acceptance, and over-limit rejection: [content_inspection.go#L71-L112](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/objectstorage/content_inspection.go#L71-L112), [content_inspection_test.go#L63-L112](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/objectstorage/content_inspection_test.go#L63-L112), [#L158-L204](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/objectstorage/content_inspection_test.go#L158-L204). |
| OWB-202 | Evidence item and upload-session lifecycle | Verify actual-byte MIME/signature validation; reject empty/corrupt/mismatch; record code/test/evidence and fix only a proven gap. | [x] PASS — content is detected from bytes, image formats are decoded, and PDF structure is checked; tests reject browser-MIME spoofing, malformed PNG/PDF, empty content, and oversized content: [content_inspection.go#L89-L203](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/objectstorage/content_inspection.go#L89-L203), [content_inspection_test.go#L27-L129](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/objectstorage/content_inspection_test.go#L27-L129). |
| OWB-203 | Evidence item and upload-session lifecycle | Verify authorization binds actor, fund request, period, and object identity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-204 | Evidence item and upload-session lifecycle | Verify session state transitions, replay, idempotency, and expiry; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-205 | Evidence item and upload-session lifecycle | Verify period-first locking; archived-period denial for new business writes; record code/test/evidence and fix only a proven gap. | [x] PASS — current evidence upload handler acquires the authoritative period lock before metadata/session/upload/finalization writes; PostgreSQL tests verify archived rejection, draft/active acceptance, and serialization with archival. The pre-existing terminal scanner lease exception is tracked separately and remains token-bound: [handler.go#L99-L191](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/evidenceupload/handler.go#L99-L191), [#L292-L292](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/evidenceupload/handler.go#L292-L292), [#L458-L489](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/evidenceupload/handler.go#L458-L489), [period_lock_integration_test.go#L55-L155](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/evidenceupload/period_lock_integration_test.go#L55-L155). |
| OWB-206 | Evidence item and upload-session lifecycle | Verify terminal in-flight scan exception only for exact valid lease; record code/test/evidence and fix only a proven gap. | [x] PASS — archived-period terminal completion requires the persisted lease token, `finalizing` state, and immutable non-null `finalization_started_at`; PostgreSQL tests prove timestamp requirement/immutability and successful terminal scan completion for an already-started lease after archival: [handler.go#L630-L647](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/evidenceupload/handler.go#L630-L647), [finance_evidence_upload_session_integration_test.go#L127-L169](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/database/finance_evidence_upload_session_integration_test.go#L127-L169). |
| OWB-207 | Evidence item and upload-session lifecycle | Verify fail-closed timeout, unavailable scanner, malformed response, and FOUND; record code/test/evidence and fix only a proven gap. | [x] PASS — FOUND maps to rejection; malformed/incomplete responses never return clean; missing scanner socket and response timeout both fail closed: [clamav.go#L73-L101](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/evidencescan/clamav.go#L73-L101), [#L143-L154](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/evidencescan/clamav.go#L143-L154), [clamav_test.go#L39-L58](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/evidencescan/clamav_test.go#L39-L58), [#L83-L138](https://github.com/OWEBCN/OSISWEB/blob/main/apps/api/internal/evidencescan/clamav_test.go#L83-L138). |
| OWB-208 | Evidence item and upload-session lifecycle | Verify private object, fresh authorization, no-store, audit, and reconciliation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-209 | Content inspection and file validation | Verify 5 MB limit and PDF/JPG/JPEG/PNG content policy; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-210 | Content inspection and file validation | Verify actual-byte MIME/signature validation; reject empty/corrupt/mismatch; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-211 | Content inspection and file validation | Verify authorization binds actor, fund request, period, and object identity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-212 | Content inspection and file validation | Verify session state transitions, replay, idempotency, and expiry; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-213 | Content inspection and file validation | Verify period-first locking; archived-period denial for new business writes; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-214 | Content inspection and file validation | Verify terminal in-flight scan exception only for exact valid lease; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-215 | Content inspection and file validation | Verify fail-closed timeout, unavailable scanner, malformed response, and FOUND; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-216 | Content inspection and file validation | Verify private object, fresh authorization, no-store, audit, and reconciliation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-217 | Finalization lease and exact-byte processing | Verify 5 MB limit and PDF/JPG/JPEG/PNG content policy; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-218 | Finalization lease and exact-byte processing | Verify actual-byte MIME/signature validation; reject empty/corrupt/mismatch; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-219 | Finalization lease and exact-byte processing | Verify authorization binds actor, fund request, period, and object identity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-220 | Finalization lease and exact-byte processing | Verify session state transitions, replay, idempotency, and expiry; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-221 | Finalization lease and exact-byte processing | Verify period-first locking; archived-period denial for new business writes; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-222 | Finalization lease and exact-byte processing | Verify terminal in-flight scan exception only for exact valid lease; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-223 | Finalization lease and exact-byte processing | Verify fail-closed timeout, unavailable scanner, malformed response, and FOUND; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-224 | Finalization lease and exact-byte processing | Verify private object, fresh authorization, no-store, audit, and reconciliation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-225 | ClamAV adapter, timeout, and scanner result | Verify 5 MB limit and PDF/JPG/JPEG/PNG content policy; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-226 | ClamAV adapter, timeout, and scanner result | Verify actual-byte MIME/signature validation; reject empty/corrupt/mismatch; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-227 | ClamAV adapter, timeout, and scanner result | Verify authorization binds actor, fund request, period, and object identity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-228 | ClamAV adapter, timeout, and scanner result | Verify session state transitions, replay, idempotency, and expiry; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-229 | ClamAV adapter, timeout, and scanner result | Verify period-first locking; archived-period denial for new business writes; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-230 | ClamAV adapter, timeout, and scanner result | Verify terminal in-flight scan exception only for exact valid lease; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-231 | ClamAV adapter, timeout, and scanner result | Verify fail-closed timeout, unavailable scanner, malformed response, and FOUND; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-232 | ClamAV adapter, timeout, and scanner result | Verify private object, fresh authorization, no-store, audit, and reconciliation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-233 | Private evidence download and object storage | Verify 5 MB limit and PDF/JPG/JPEG/PNG content policy; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-234 | Private evidence download and object storage | Verify actual-byte MIME/signature validation; reject empty/corrupt/mismatch; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-235 | Private evidence download and object storage | Verify authorization binds actor, fund request, period, and object identity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-236 | Private evidence download and object storage | Verify session state transitions, replay, idempotency, and expiry; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-237 | Private evidence download and object storage | Verify period-first locking; archived-period denial for new business writes; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-238 | Private evidence download and object storage | Verify terminal in-flight scan exception only for exact valid lease; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-239 | Private evidence download and object storage | Verify fail-closed timeout, unavailable scanner, malformed response, and FOUND; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-240 | Private evidence download and object storage | Verify private object, fresh authorization, no-store, audit, and reconciliation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |

## Lane G — Database, migrations, audit & data lifecycle

| ID | Area | Verification unit | Initial status |
|---|---|---|---|
| OWB-241 | Period closure and archive immutability | Verify schema invariant and constraint positive/negative tests; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-242 | Period closure and archive immutability | Verify transaction rollback and partial-failure atomicity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-243 | Period closure and archive immutability | Verify concurrent writer vs closure serialization at PostgreSQL level; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-244 | Period closure and archive immutability | Verify trigger/function coverage and bypass-resistant behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-245 | Period closure and archive immutability | Verify migration up ordering, repeatability, and data preservation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-246 | Period closure and archive immutability | Verify migration down safety or documented irreversible migration policy; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-247 | Period closure and archive immutability | Verify runtime role privilege/ownership evidence distinct from test DB; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-248 | Period closure and archive immutability | Verify retention clock, legal hold, deletion authorization, and audit evidence; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-249 | Writer-family lock ordering and database triggers | Verify schema invariant and constraint positive/negative tests; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-250 | Writer-family lock ordering and database triggers | Verify transaction rollback and partial-failure atomicity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-251 | Writer-family lock ordering and database triggers | Verify concurrent writer vs closure serialization at PostgreSQL level; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-252 | Writer-family lock ordering and database triggers | Verify trigger/function coverage and bypass-resistant behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-253 | Writer-family lock ordering and database triggers | Verify migration up ordering, repeatability, and data preservation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-254 | Writer-family lock ordering and database triggers | Verify migration down safety or documented irreversible migration policy; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-255 | Writer-family lock ordering and database triggers | Verify runtime role privilege/ownership evidence distinct from test DB; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-256 | Writer-family lock ordering and database triggers | Verify retention clock, legal hold, deletion authorization, and audit evidence; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-257 | Audit schema, append-only events, and actor identity | Verify schema invariant and constraint positive/negative tests; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-258 | Audit schema, append-only events, and actor identity | Verify transaction rollback and partial-failure atomicity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-259 | Audit schema, append-only events, and actor identity | Verify concurrent writer vs closure serialization at PostgreSQL level; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-260 | Audit schema, append-only events, and actor identity | Verify trigger/function coverage and bypass-resistant behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-261 | Audit schema, append-only events, and actor identity | Verify migration up ordering, repeatability, and data preservation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-262 | Audit schema, append-only events, and actor identity | Verify migration down safety or documented irreversible migration policy; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-263 | Audit schema, append-only events, and actor identity | Verify runtime role privilege/ownership evidence distinct from test DB; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-264 | Audit schema, append-only events, and actor identity | Verify retention clock, legal hold, deletion authorization, and audit evidence; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-265 | Migration sequence, constraints, and rollback behavior | Verify schema invariant and constraint positive/negative tests; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-266 | Migration sequence, constraints, and rollback behavior | Verify transaction rollback and partial-failure atomicity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-267 | Migration sequence, constraints, and rollback behavior | Verify concurrent writer vs closure serialization at PostgreSQL level; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-268 | Migration sequence, constraints, and rollback behavior | Verify trigger/function coverage and bypass-resistant behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-269 | Migration sequence, constraints, and rollback behavior | Verify migration up ordering, repeatability, and data preservation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-270 | Migration sequence, constraints, and rollback behavior | Verify migration down safety or documented irreversible migration policy; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-271 | Migration sequence, constraints, and rollback behavior | Verify runtime role privilege/ownership evidence distinct from test DB; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-272 | Migration sequence, constraints, and rollback behavior | Verify retention clock, legal hold, deletion authorization, and audit evidence; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-273 | Runtime DB privileges, ownership, retention, and legal holds | Verify schema invariant and constraint positive/negative tests; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-274 | Runtime DB privileges, ownership, retention, and legal holds | Verify transaction rollback and partial-failure atomicity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-275 | Runtime DB privileges, ownership, retention, and legal holds | Verify concurrent writer vs closure serialization at PostgreSQL level; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-276 | Runtime DB privileges, ownership, retention, and legal holds | Verify trigger/function coverage and bypass-resistant behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-277 | Runtime DB privileges, ownership, retention, and legal holds | Verify migration up ordering, repeatability, and data preservation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-278 | Runtime DB privileges, ownership, retention, and legal holds | Verify migration down safety or documented irreversible migration policy; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-279 | Runtime DB privileges, ownership, retention, and legal holds | Verify runtime role privilege/ownership evidence distinct from test DB; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-280 | Runtime DB privileges, ownership, retention, and legal holds | Verify retention clock, legal hold, deletion authorization, and audit evidence; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |

## Lane H — Delegation history, exports & PDF security

| ID | Area | Verification unit | Initial status |
|---|---|---|---|
| OWB-281 | Participant eligibility and period binding | Verify participant identity, membership, period, and status eligibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-282 | Participant eligibility and period binding | Verify outsider isolation and unauthorized query-dimension rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-283 | Participant eligibility and period binding | Verify legacy NULL grant-period and non-active state behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-284 | Participant eligibility and period binding | Verify cursor/date boundaries, ordering, and stable pagination; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-285 | Participant eligibility and period binding | Verify event completeness, revoked/expired/scheduled status visibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-286 | Participant eligibility and period binding | Verify PDF parser independence, malformed/active-content rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-287 | Participant eligibility and period binding | Verify Unicode, long text, pagination, output-size, and visual fixture; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-288 | Participant eligibility and period binding | Verify route/UI/permission remain gated; production trust-boundary evidence; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-289 | History filters, pagination, and visibility | Verify participant identity, membership, period, and status eligibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-290 | History filters, pagination, and visibility | Verify outsider isolation and unauthorized query-dimension rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-291 | History filters, pagination, and visibility | Verify legacy NULL grant-period and non-active state behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-292 | History filters, pagination, and visibility | Verify cursor/date boundaries, ordering, and stable pagination; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-293 | History filters, pagination, and visibility | Verify event completeness, revoked/expired/scheduled status visibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-294 | History filters, pagination, and visibility | Verify PDF parser independence, malformed/active-content rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-295 | History filters, pagination, and visibility | Verify Unicode, long text, pagination, output-size, and visual fixture; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-296 | History filters, pagination, and visibility | Verify route/UI/permission remain gated; production trust-boundary evidence; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-297 | Event completeness and lifecycle status | Verify participant identity, membership, period, and status eligibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-298 | Event completeness and lifecycle status | Verify outsider isolation and unauthorized query-dimension rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-299 | Event completeness and lifecycle status | Verify legacy NULL grant-period and non-active state behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-300 | Event completeness and lifecycle status | Verify cursor/date boundaries, ordering, and stable pagination; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-301 | Event completeness and lifecycle status | Verify event completeness, revoked/expired/scheduled status visibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-302 | Event completeness and lifecycle status | Verify PDF parser independence, malformed/active-content rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-303 | Event completeness and lifecycle status | Verify Unicode, long text, pagination, output-size, and visual fixture; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-304 | Event completeness and lifecycle status | Verify route/UI/permission remain gated; production trust-boundary evidence; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-305 | PDF renderer, font assets, and pagination | Verify participant identity, membership, period, and status eligibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-306 | PDF renderer, font assets, and pagination | Verify outsider isolation and unauthorized query-dimension rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-307 | PDF renderer, font assets, and pagination | Verify legacy NULL grant-period and non-active state behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-308 | PDF renderer, font assets, and pagination | Verify cursor/date boundaries, ordering, and stable pagination; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-309 | PDF renderer, font assets, and pagination | Verify event completeness, revoked/expired/scheduled status visibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-310 | PDF renderer, font assets, and pagination | Verify PDF parser independence, malformed/active-content rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-311 | PDF renderer, font assets, and pagination | Verify Unicode, long text, pagination, output-size, and visual fixture; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-312 | PDF renderer, font assets, and pagination | Verify route/UI/permission remain gated; production trust-boundary evidence; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-313 | HTTP/export boundary and production enablement | Verify participant identity, membership, period, and status eligibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-314 | HTTP/export boundary and production enablement | Verify outsider isolation and unauthorized query-dimension rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-315 | HTTP/export boundary and production enablement | Verify legacy NULL grant-period and non-active state behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-316 | HTTP/export boundary and production enablement | Verify cursor/date boundaries, ordering, and stable pagination; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-317 | HTTP/export boundary and production enablement | Verify event completeness, revoked/expired/scheduled status visibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-318 | HTTP/export boundary and production enablement | Verify PDF parser independence, malformed/active-content rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-319 | HTTP/export boundary and production enablement | Verify Unicode, long text, pagination, output-size, and visual fixture; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-320 | HTTP/export boundary and production enablement | Verify route/UI/permission remain gated; production trust-boundary evidence; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |

## Lane I — Web UI, accessibility & browser quality

| ID | Area | Verification unit | Initial status |
|---|---|---|---|
| OWB-321 | Login, MFA, and recovery screens | Verify keyboard-only navigation, focus order, and visible focus; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-322 | Login, MFA, and recovery screens | Verify semantic labels, accessible names, error association, and announcements; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-323 | Login, MFA, and recovery screens | Verify responsive layout and zoom/reflow at narrow and wide viewports; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-324 | Login, MFA, and recovery screens | Verify loading, empty, error, retry, and disabled-submit states; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-325 | Login, MFA, and recovery screens | Verify permission-aware rendering without treating UI as authorization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-326 | Login, MFA, and recovery screens | Verify API failure, stale data, duplicate submit, and idempotent UX; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-327 | Login, MFA, and recovery screens | Verify privacy: no sensitive cache, URL leakage, or console exposure; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-328 | Login, MFA, and recovery screens | Verify real API E2E, deterministic fixtures, and screenshot/visual regression; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-329 | Member list/detail and placement screens | Verify keyboard-only navigation, focus order, and visible focus; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-330 | Member list/detail and placement screens | Verify semantic labels, accessible names, error association, and announcements; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-331 | Member list/detail and placement screens | Verify responsive layout and zoom/reflow at narrow and wide viewports; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-332 | Member list/detail and placement screens | Verify loading, empty, error, retry, and disabled-submit states; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-333 | Member list/detail and placement screens | Verify permission-aware rendering without treating UI as authorization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-334 | Member list/detail and placement screens | Verify API failure, stale data, duplicate submit, and idempotent UX; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-335 | Member list/detail and placement screens | Verify privacy: no sensitive cache, URL leakage, or console exposure; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-336 | Member list/detail and placement screens | Verify real API E2E, deterministic fixtures, and screenshot/visual regression; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-337 | Role management and Pembina workflows | Verify keyboard-only navigation, focus order, and visible focus; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-338 | Role management and Pembina workflows | Verify semantic labels, accessible names, error association, and announcements; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-339 | Role management and Pembina workflows | Verify responsive layout and zoom/reflow at narrow and wide viewports; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-340 | Role management and Pembina workflows | Verify loading, empty, error, retry, and disabled-submit states; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-341 | Role management and Pembina workflows | Verify permission-aware rendering without treating UI as authorization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-342 | Role management and Pembina workflows | Verify API failure, stale data, duplicate submit, and idempotent UX; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-343 | Role management and Pembina workflows | Verify privacy: no sensitive cache, URL leakage, or console exposure; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-344 | Role management and Pembina workflows | Verify real API E2E, deterministic fixtures, and screenshot/visual regression; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-345 | Operations Proker, checklist, and activity screens | Verify keyboard-only navigation, focus order, and visible focus; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-346 | Operations Proker, checklist, and activity screens | Verify semantic labels, accessible names, error association, and announcements; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-347 | Operations Proker, checklist, and activity screens | Verify responsive layout and zoom/reflow at narrow and wide viewports; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-348 | Operations Proker, checklist, and activity screens | Verify loading, empty, error, retry, and disabled-submit states; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-349 | Operations Proker, checklist, and activity screens | Verify permission-aware rendering without treating UI as authorization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-350 | Operations Proker, checklist, and activity screens | Verify API failure, stale data, duplicate submit, and idempotent UX; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-351 | Operations Proker, checklist, and activity screens | Verify privacy: no sensitive cache, URL leakage, or console exposure; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-352 | Operations Proker, checklist, and activity screens | Verify real API E2E, deterministic fixtures, and screenshot/visual regression; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-353 | Secretariat registers and document screens | Verify keyboard-only navigation, focus order, and visible focus; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-354 | Secretariat registers and document screens | Verify semantic labels, accessible names, error association, and announcements; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-355 | Secretariat registers and document screens | Verify responsive layout and zoom/reflow at narrow and wide viewports; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-356 | Secretariat registers and document screens | Verify loading, empty, error, retry, and disabled-submit states; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-357 | Secretariat registers and document screens | Verify permission-aware rendering without treating UI as authorization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-358 | Secretariat registers and document screens | Verify API failure, stale data, duplicate submit, and idempotent UX; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-359 | Secretariat registers and document screens | Verify privacy: no sensitive cache, URL leakage, or console exposure; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-360 | Secretariat registers and document screens | Verify real API E2E, deterministic fixtures, and screenshot/visual regression; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |

## Lane J — M2.5, M2.6, M3, M4 & M5 readiness

| ID | Area | Verification unit | Initial status |
|---|---|---|---|
| OWB-361 | M2.5 shared operations: calendar, meetings, notifications, archive | Verify workflow discovery against real process and role authority; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-362 | M2.5 shared operations: calendar, meetings, notifications, archive | Verify data classification, visibility, and explicit public/private allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-363 | M2.5 shared operations: calendar, meetings, notifications, archive | Verify scope inheritance, cross-period boundaries, and default-deny behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-364 | M2.5 shared operations: calendar, meetings, notifications, archive | Verify retention, legal hold, archival, and audit requirements; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-365 | M2.5 shared operations: calendar, meetings, notifications, archive | Verify delivery channel/provider dependencies and no invented assumptions; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-366 | M2.5 shared operations: calendar, meetings, notifications, archive | Verify accessibility, mobile behavior, offline/cache, and failure states; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-367 | M2.5 shared operations: calendar, meetings, notifications, archive | Verify threat model, abuse cases, rate limits, and privacy review; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-368 | M2.5 shared operations: calendar, meetings, notifications, archive | Verify acceptance criteria, test plan, release evidence, and unresolved gate; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-369 | M2.6 division modules: HUMAS, PSDM, MENFOKOM, KESBUD, BUMF | Verify workflow discovery against real process and role authority; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-370 | M2.6 division modules: HUMAS, PSDM, MENFOKOM, KESBUD, BUMF | Verify data classification, visibility, and explicit public/private allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-371 | M2.6 division modules: HUMAS, PSDM, MENFOKOM, KESBUD, BUMF | Verify scope inheritance, cross-period boundaries, and default-deny behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-372 | M2.6 division modules: HUMAS, PSDM, MENFOKOM, KESBUD, BUMF | Verify retention, legal hold, archival, and audit requirements; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-373 | M2.6 division modules: HUMAS, PSDM, MENFOKOM, KESBUD, BUMF | Verify delivery channel/provider dependencies and no invented assumptions; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-374 | M2.6 division modules: HUMAS, PSDM, MENFOKOM, KESBUD, BUMF | Verify accessibility, mobile behavior, offline/cache, and failure states; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-375 | M2.6 division modules: HUMAS, PSDM, MENFOKOM, KESBUD, BUMF | Verify threat model, abuse cases, rate limits, and privacy review; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-376 | M2.6 division modules: HUMAS, PSDM, MENFOKOM, KESBUD, BUMF | Verify acceptance criteria, test plan, release evidence, and unresolved gate; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-377 | M3 recruitment, public portal, and member self-service | Verify workflow discovery against real process and role authority; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-378 | M3 recruitment, public portal, and member self-service | Verify data classification, visibility, and explicit public/private allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-379 | M3 recruitment, public portal, and member self-service | Verify scope inheritance, cross-period boundaries, and default-deny behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-380 | M3 recruitment, public portal, and member self-service | Verify retention, legal hold, archival, and audit requirements; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-381 | M3 recruitment, public portal, and member self-service | Verify delivery channel/provider dependencies and no invented assumptions; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-382 | M3 recruitment, public portal, and member self-service | Verify accessibility, mobile behavior, offline/cache, and failure states; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-383 | M3 recruitment, public portal, and member self-service | Verify threat model, abuse cases, rate limits, and privacy review; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-384 | M3 recruitment, public portal, and member self-service | Verify acceptance criteria, test plan, release evidence, and unresolved gate; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-385 | M4 help, AI assistant, mascot, and PWA | Verify workflow discovery against real process and role authority; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-386 | M4 help, AI assistant, mascot, and PWA | Verify data classification, visibility, and explicit public/private allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-387 | M4 help, AI assistant, mascot, and PWA | Verify scope inheritance, cross-period boundaries, and default-deny behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-388 | M4 help, AI assistant, mascot, and PWA | Verify retention, legal hold, archival, and audit requirements; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-389 | M4 help, AI assistant, mascot, and PWA | Verify delivery channel/provider dependencies and no invented assumptions; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-390 | M4 help, AI assistant, mascot, and PWA | Verify accessibility, mobile behavior, offline/cache, and failure states; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-391 | M4 help, AI assistant, mascot, and PWA | Verify threat model, abuse cases, rate limits, and privacy review; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-392 | M4 help, AI assistant, mascot, and PWA | Verify acceptance criteria, test plan, release evidence, and unresolved gate; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-393 | M5 release, observability, recovery, and provider-neutral readiness | Verify workflow discovery against real process and role authority; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-394 | M5 release, observability, recovery, and provider-neutral readiness | Verify data classification, visibility, and explicit public/private allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-395 | M5 release, observability, recovery, and provider-neutral readiness | Verify scope inheritance, cross-period boundaries, and default-deny behavior; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-396 | M5 release, observability, recovery, and provider-neutral readiness | Verify retention, legal hold, archival, and audit requirements; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-397 | M5 release, observability, recovery, and provider-neutral readiness | Verify delivery channel/provider dependencies and no invented assumptions; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-398 | M5 release, observability, recovery, and provider-neutral readiness | Verify accessibility, mobile behavior, offline/cache, and failure states; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-399 | M5 release, observability, recovery, and provider-neutral readiness | Verify threat model, abuse cases, rate limits, and privacy review; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-400 | M5 release, observability, recovery, and provider-neutral readiness | Verify acceptance criteria, test plan, release evidence, and unresolved gate; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |

## Exit and reporting rules

- Each lane records exact file/path, test command, environment, commit SHA, result, and residual risk.
- Test DB success is not production DB privilege attestation. CI success is not a restore drill, storage policy proof, or production scanner deployment.
- A control is production-verified only against the actual selected deployment environment with dated evidence and approval.
- At the end of each wave, reconcile this matrix with docs/PROJECT_PROGRESS.md, milestone documents, PRs, CI runs, and the security evidence register.
- Do not convert all 600 items into PRs. Group changes by coherent outcome and dependency; keep each PR independently reviewable and testable.


## Lane K — Role-specific workflows mapped from ROLE NEEDS.txt (OWB-401–OWB-600)

These items expand the broad module lanes into concrete role workflows found in the agreed ROLE NEEDS.txt. They are verification units, not assumptions that every feature is already implemented or approved.

| ID | Role/workflow area | Verification unit | Initial status |
|---|---|---|---|
| OWB-401 | HUMAS — partnership pipeline | Verify lead intake and contact provenance; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-402 | HUMAS — partnership pipeline | Verify partner qualification and fit; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-403 | HUMAS — partnership pipeline | Verify owner/PIC assignment and scope; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-404 | HUMAS — partnership pipeline | Verify follow-up scheduling and reminders; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-405 | HUMAS — partnership pipeline | Verify negotiation notes and decision history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-406 | HUMAS — partnership pipeline | Verify agreement/commitment evidence and expiry; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-407 | HUMAS — partnership pipeline | Verify access isolation between HUMAS roles; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-408 | HUMAS — partnership pipeline | Verify closure, outcome, and archive traceability; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-409 | HUMAS — sponsor management | Verify sponsor prospect and status lifecycle; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-410 | HUMAS — sponsor management | Verify sponsorship package/benefit catalog governance; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-411 | HUMAS — sponsor management | Verify proposal and offer versioning; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-412 | HUMAS — sponsor management | Verify approval authority and conflict-of-interest checks; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-413 | HUMAS — sponsor management | Verify deliverable and fulfillment tracking; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-414 | HUMAS — sponsor management | Verify financial commitment and finance handoff; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-415 | HUMAS — sponsor management | Verify communications history and privacy; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-416 | HUMAS — sponsor management | Verify completion, renewal, and archive; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-417 | HUMAS — school and institution directory | Verify institution identity and duplicate detection; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-418 | HUMAS — school and institution directory | Verify contact-person data minimization; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-419 | HUMAS — school and institution directory | Verify source verification and update history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-420 | HUMAS — school and institution directory | Verify PIC assignment and handover; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-421 | HUMAS — school and institution directory | Verify meeting/visit records and attendance; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-422 | HUMAS — school and institution directory | Verify permission-scoped directory reads; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-423 | HUMAS — school and institution directory | Verify personal-data exposure and export controls; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-424 | HUMAS — school and institution directory | Verify archive and retention boundaries; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-425 | HUMAS — communications and correspondence | Verify message/announcement author and audience scope; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-426 | HUMAS — communications and correspondence | Verify draft/review/approval/publish lifecycle; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-427 | HUMAS — communications and correspondence | Verify recipient validation and privacy; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-428 | HUMAS — communications and correspondence | Verify attachment content and access validation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-429 | HUMAS — communications and correspondence | Verify delivery/failure tracking if channel approved; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-430 | HUMAS — communications and correspondence | Verify duplicate-send/idempotency handling; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-431 | HUMAS — communications and correspondence | Verify audit and correction history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-432 | HUMAS — communications and correspondence | Verify archive and search boundaries; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-433 | HUMAS — events and coordination | Verify event planning and approval workflow; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-434 | HUMAS — events and coordination | Verify participant list and consent/data minimization; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-435 | HUMAS — events and coordination | Verify committee/PIC responsibility; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-436 | HUMAS — events and coordination | Verify schedule and venue conflict validation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-437 | HUMAS — events and coordination | Verify resource and logistics checklist; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-438 | HUMAS — events and coordination | Verify event completion and incident records; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-439 | HUMAS — events and coordination | Verify report/documentation attachment access; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-440 | HUMAS — events and coordination | Verify archive and cross-period visibility; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-441 | HUMAS — reports and documentation | Verify report completeness and required fields; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-442 | HUMAS — reports and documentation | Verify review/revision/re-submission history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-443 | HUMAS — reports and documentation | Verify document version and checksum integrity; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-444 | HUMAS — reports and documentation | Verify private file read/download scope; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-445 | HUMAS — reports and documentation | Verify approval identity and timestamp; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-446 | HUMAS — reports and documentation | Verify late/missing report status derivation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-447 | HUMAS — reports and documentation | Verify dashboard aggregation correctness; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-448 | HUMAS — reports and documentation | Verify archive and export authorization; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-449 | PSDM — member data and personal records | Verify authoritative member identity and public ID mapping; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-450 | PSDM — member data and personal records | Verify field-level data authority and edit permissions; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-451 | PSDM — member data and personal records | Verify sensitive personal-data minimization; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-452 | PSDM — member data and personal records | Verify period and membership binding; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-453 | PSDM — member data and personal records | Verify duplicate/member merge prevention; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-454 | PSDM — member data and personal records | Verify data correction history and audit; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-455 | PSDM — member data and personal records | Verify list/search/filter leakage prevention; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-456 | PSDM — member data and personal records | Verify export/download and archived record boundary; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-457 | PSDM — member evaluation | Verify evaluation criteria/version governance; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-458 | PSDM — member evaluation | Verify evaluator authority and self-evaluation conflict; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-459 | PSDM — member evaluation | Verify evaluation period and member binding; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-460 | PSDM — member evaluation | Verify score/rating range and input validation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-461 | PSDM — member evaluation | Verify private evaluation visibility; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-462 | PSDM — member evaluation | Verify review/revision and decision history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-463 | PSDM — member evaluation | Verify follow-up action linkage; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-464 | PSDM — member evaluation | Verify retention and archive policy; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-465 | PSDM — member follow-up | Verify follow-up reason and sensitive-note handling; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-466 | PSDM — member follow-up | Verify assigned PIC and accountability; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-467 | PSDM — member follow-up | Verify deadline/status transition rules; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-468 | PSDM — member follow-up | Verify visibility to authorized roles only; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-469 | PSDM — member follow-up | Verify reminder/notification privacy and deduplication; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-470 | PSDM — member follow-up | Verify completion evidence and immutable history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-471 | PSDM — member follow-up | Verify escalation and overdue calculation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-472 | PSDM — member follow-up | Verify period close and archive behavior; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-473 | PSDM — attendance and member activity | Verify attendance event identity and duplicate prevention; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-474 | PSDM — attendance and member activity | Verify event/period membership eligibility; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-475 | PSDM — attendance and member activity | Verify authorized attendance recorder; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-476 | PSDM — attendance and member activity | Verify correction/absence reason audit; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-477 | PSDM — attendance and member activity | Verify aggregate counts and denominator correctness; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-478 | PSDM — attendance and member activity | Verify member self-view vs manager visibility; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-479 | PSDM — attendance and member activity | Verify import/export privacy and integrity; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-480 | PSDM — attendance and member activity | Verify late edits and archived-period denial; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-481 | BUMF — product catalog and inventory | Verify product identity/SKU uniqueness; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-482 | BUMF — product catalog and inventory | Verify product status and availability rules; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-483 | BUMF — product catalog and inventory | Verify stock-in source and actor; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-484 | BUMF — product catalog and inventory | Verify stock-out authorization and reason; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-485 | BUMF — product catalog and inventory | Verify concurrent stock reservation/decrement; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-486 | BUMF — product catalog and inventory | Verify negative-stock and boundary prevention; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-487 | BUMF — product catalog and inventory | Verify inventory adjustment append-only history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-488 | BUMF — product catalog and inventory | Verify period and archive reporting; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-489 | BUMF — production planning | Verify production batch identity and product linkage; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-490 | BUMF — production planning | Verify ingredient/material requirement records; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-491 | BUMF — production planning | Verify planned vs actual quantity and variance; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-492 | BUMF — production planning | Verify production PIC and approval authority; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-493 | BUMF — production planning | Verify waste/damage recording and audit; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-494 | BUMF — production planning | Verify stock reservation and release consistency; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-495 | BUMF — production planning | Verify concurrent batch and inventory updates; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-496 | BUMF — production planning | Verify production closeout and archive; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-497 | BUMF — sales and orders | Verify order identity and idempotent creation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-498 | BUMF — sales and orders | Verify customer data minimization; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-499 | BUMF — sales and orders | Verify product price snapshot and quantity validation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-500 | BUMF — sales and orders | Verify order status transition and cancellation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-501 | BUMF — sales and orders | Verify stock reservation/fulfillment consistency; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-502 | BUMF — sales and orders | Verify duplicate payment/order replay prevention; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-503 | BUMF — sales and orders | Verify sales return/refund correction history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-504 | BUMF — sales and orders | Verify period-scoped sales reporting and export; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-505 | BUMF — payments and expenses | Verify payment amount and method allowlist; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-506 | BUMF — payments and expenses | Verify payment confirmation actor and evidence; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-507 | BUMF — payments and expenses | Verify QR/payment reference validation without storing secrets; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-508 | BUMF — payments and expenses | Verify expense request and approval separation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-509 | BUMF — payments and expenses | Verify expense evidence privacy and scan policy; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-510 | BUMF — payments and expenses | Verify ledger linkage and exactly-once posting; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-511 | BUMF — payments and expenses | Verify reversal/refund append-only handling; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-512 | BUMF — payments and expenses | Verify daily/monthly reconciliation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-513 | BUMF — suppliers, targets, and finance | Verify supplier identity and contact-data access; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-514 | BUMF — suppliers, targets, and finance | Verify supplier quote/version evidence; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-515 | BUMF — suppliers, targets, and finance | Verify purchase approval and conflict checks; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-516 | BUMF — suppliers, targets, and finance | Verify sales target period and product binding; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-517 | BUMF — suppliers, targets, and finance | Verify target progress calculation correctness; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-518 | BUMF — suppliers, targets, and finance | Verify supplier invoice and expense linkage; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-519 | BUMF — suppliers, targets, and finance | Verify supplier performance history and visibility; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-520 | BUMF — suppliers, targets, and finance | Verify archive and retention boundaries; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-521 | MENFOKOM — content calendar and workflow | Verify calendar entry identity and period scope; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-522 | MENFOKOM — content calendar and workflow | Verify content owner and role authorization; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-523 | MENFOKOM — content calendar and workflow | Verify deadline/status transitions; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-524 | MENFOKOM — content calendar and workflow | Verify duplicate scheduling and collision detection; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-525 | MENFOKOM — content calendar and workflow | Verify draft/review/approval/publish sequence; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-526 | MENFOKOM — content calendar and workflow | Verify content change/version history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-527 | MENFOKOM — content calendar and workflow | Verify calendar filters and cross-division isolation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-528 | MENFOKOM — content calendar and workflow | Verify archive and historical reads; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-529 | MENFOKOM — content brief and CTA | Verify brief required fields and template version; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-530 | MENFOKOM — content brief and CTA | Verify audience/claim/source validation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-531 | MENFOKOM — content brief and CTA | Verify CTA target and link safety; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-532 | MENFOKOM — content brief and CTA | Verify asset rights/attribution metadata; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-533 | MENFOKOM — content brief and CTA | Verify reviewer approval and revision history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-534 | MENFOKOM — content brief and CTA | Verify sensitive/private content classification; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-535 | MENFOKOM — content brief and CTA | Verify brief-to-publication linkage; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-536 | MENFOKOM — content brief and CTA | Verify retention and archive; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-537 | MENFOKOM — publication management | Verify channel/platform allowlist and policy; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-538 | MENFOKOM — publication management | Verify publication authorization and approval; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-539 | MENFOKOM — publication management | Verify scheduled vs published state correctness; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-540 | MENFOKOM — publication management | Verify public/private content boundary; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-541 | MENFOKOM — publication management | Verify URL/metadata validation and link safety; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-542 | MENFOKOM — publication management | Verify publication evidence and timestamp integrity; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-543 | MENFOKOM — publication management | Verify correction/takedown audit history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-544 | MENFOKOM — publication management | Verify performance metrics provenance and archive; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-545 | MENFOKOM — digital assets, design, and talent | Verify asset identity/version/checksum; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-546 | MENFOKOM — digital assets, design, and talent | Verify license/permission and attribution tracking; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-547 | MENFOKOM — digital assets, design, and talent | Verify private draft vs public published asset access; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-548 | MENFOKOM — digital assets, design, and talent | Verify design request and approval workflow; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-549 | MENFOKOM — digital assets, design, and talent | Verify talent consent and personal-data minimization; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-550 | MENFOKOM — digital assets, design, and talent | Verify asset replacement and immutable history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-551 | MENFOKOM — digital assets, design, and talent | Verify download/export authorization; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-552 | MENFOKOM — digital assets, design, and talent | Verify archive and retention; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-553 | KESBUD — cultural event planning | Verify concept/objective and approval lifecycle; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-554 | KESBUD — cultural event planning | Verify event date/location and conflict validation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-555 | KESBUD — cultural event planning | Verify participant eligibility and scope; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-556 | KESBUD — cultural event planning | Verify committee/PIC assignment and authority; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-557 | KESBUD — cultural event planning | Verify budget/needs linkage and finance approval; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-558 | KESBUD — cultural event planning | Verify safety/logistics checklist and completion; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-559 | KESBUD — cultural event planning | Verify event changes and decision history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-560 | KESBUD — cultural event planning | Verify archive and historical event visibility; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-561 | KESBUD — participants and committee | Verify participant identity and membership binding; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-562 | KESBUD — participants and committee | Verify registration capacity and duplicate prevention; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-563 | KESBUD — participants and committee | Verify attendance and cancellation correction; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-564 | KESBUD — participants and committee | Verify committee role assignment and revocation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-565 | KESBUD — participants and committee | Verify participant personal-data privacy; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-566 | KESBUD — participants and committee | Verify PIC and role-specific access; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-567 | KESBUD — participants and committee | Verify history and audit actor correctness; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-568 | KESBUD — participants and committee | Verify post-event archive; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-569 | KESBUD — rundown, needs, and rehearsal | Verify rundown sequence and time-bound validation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-570 | KESBUD — rundown, needs, and rehearsal | Verify resource/venue/equipment requirement linkage; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-571 | KESBUD — rundown, needs, and rehearsal | Verify rehearsal schedule and attendance; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-572 | KESBUD — rundown, needs, and rehearsal | Verify change approval and version history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-573 | KESBUD — rundown, needs, and rehearsal | Verify dependency and conflict detection; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-574 | KESBUD — rundown, needs, and rehearsal | Verify completion evidence and issue escalation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-575 | KESBUD — rundown, needs, and rehearsal | Verify cross-period write denial; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-576 | KESBUD — rundown, needs, and rehearsal | Verify archive and report traceability; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-577 | Secretary — correspondence and numbering | Verify incoming/outgoing classification and ownership; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-578 | Secretary — correspondence and numbering | Verify number format and uniqueness per approved scope; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-579 | Secretary — correspondence and numbering | Verify concurrent number allocation; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-580 | Secretary — correspondence and numbering | Verify draft/final immutability and correction history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-581 | Secretary — correspondence and numbering | Verify signature/send state and actor timestamp; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-582 | Secretary — correspondence and numbering | Verify attachment privacy and version history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-583 | Secretary — correspondence and numbering | Verify search/export authorization; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-584 | Secretary — correspondence and numbering | Verify archived register visibility; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-585 | Secretary — meetings, minutes, calendar, reports | Verify meeting agenda and participant scope; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-586 | Secretary — meetings, minutes, calendar, reports | Verify minutes completeness and approval lifecycle; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-587 | Secretary — meetings, minutes, calendar, reports | Verify decision owner/deadline/action linkage; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-588 | Secretary — meetings, minutes, calendar, reports | Verify calendar conflict and timezone handling; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-589 | Secretary — meetings, minutes, calendar, reports | Verify report submission/revision/approval history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-590 | Secretary — meetings, minutes, calendar, reports | Verify document access and version integrity; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-591 | Secretary — meetings, minutes, calendar, reports | Verify notification deduplication and privacy; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-592 | Secretary — meetings, minutes, calendar, reports | Verify archive and cross-period reads; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-593 | Project leader — project execution and access | Verify project scope and period/division binding; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-594 | Project leader — project execution and access | Verify committee/member assignment authority; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-595 | Project leader — project execution and access | Verify task ownership/deadline/state history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-596 | Project leader — project execution and access | Verify timeline/dependency and milestone consistency; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-597 | Project leader — project execution and access | Verify budget/needs/document linkage; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-598 | Project leader — project execution and access | Verify decision/follow-up owner and due date; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-599 | Project leader — project execution and access | Verify role-specific access and member self-view; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-600 | Project leader — project execution and access | Verify closeout, archive, and immutable history; compare against approved workflow, code, and tests; record evidence and fix only a proven gap. | [ ] UNVERIFIED |

## Traceability to agreed source TXT files

- ROLE NEEDS.txt (Library file: `ROLE NEEDS.txt`, 12,545 lines) is the source for role-oriented workflows: Admin, Ketua OSIS, Sekretaris, Bendahara, HUMAS, PSDM, BUMF, MENFOKOM, KESBUD, wakil divisi, anggota, and Ketua Pelaksana Proker. The additional OWB-401–OWB-600 items make those workflows individually auditable without copying the entire source document into the repository.
- CHECKLIST.txt (Library file: `CHECKLIST.txt`, 937 lines) is the cross-cutting engineering/quality checklist covering planning, UI/UX, mobile-first, PWA, technology, AI/tool governance, architecture, frontend/backend, database, auth/security, API, accessibility, privacy, performance, SEO, analytics, notifications, storage, integrations, development workflow, QA, DevOps, CI/CD, deployment, observability, maintenance, and final acceptance. Map each applicable section to the relevant lane and do not mark conditional/provider-dependent entries complete without evidence.
- Pasted text.txt is a terminal transcript containing migration/schema and local environment snippets; it is not an independent approval to create production credentials or deployment settings.



## Baseline update — 23 December 2026 (after PR #311–#312)

- Current `main` baseline is `df0d17e3a1809aad49f126e327b8dbab4d884bdd`.
- PR #311 and #312 are merged; post-merge CI runs `51373621658` and `51373689058` both completed successfully with 3/3 jobs, including real API/PostgreSQL Browser E2E.
- This baseline update does not change the verification state of any `OWB-001`–`OWB-600` item. Each item remains UNVERIFIED until its own current-source/test evidence is recorded; do not infer PASS from a related PR or from a broad CI run.
- Keep blocked policy/provider/authority work marked BLOCKED rather than treating it as a code defect or silently closing it. No provider-specific production setup, protected-role grant, period-closure workflow, or cashbook posting contract is authorized by this update.


## Baseline update — 23 December 2026 (delivery wave #10)

- Current `main` baseline: `21a0639a87c64dd84ad75a4909eb9cad4ddd7849` after PRs #313–#318.
- PR #315 verified OWB-057, OWB-062, OWB-081, OWB-082, OWB-162, OWB-170, and OWB-205. PR #316 verified OWB-202 and OWB-206. This update adds OWB-201 and OWB-207 based on merged valid-image and ClamAV failure-mode tests. Total explicitly evidenced PASS items in this batch: 11; every other item retains its prior status.
- PR #317 adds positive valid JPEG/PNG acceptance tests; PR #318 adds ClamAV unavailable-socket and response-timeout fail-closed tests. These complement, rather than replace, the existing PDF, malformed content, FOUND, and incomplete-response tests.
- Pre-merge CI for PR #316, #317, and #318 passed 3/3 each. Post-merge CI runs `51378011616` (#316), `51378149474` (#317), and `51378383553` (#318) each completed successfully 3/3, including real API/PostgreSQL Browser E2E.
- The 600-item catalogue remains a verification plan, not a count of defects. Only the eleven explicitly linked items above are marked PASS in this batch. Production scanner deployment, R2/provider configuration, and private download operational readiness remain separate gates.


## Baseline update — 23 Desember 2026 (delegation verification wave)

- Current source baseline: `be96dbe85d5f18f59412f334970d38fbf99f90c0` after PR #319.
- This update verifies three additional delegation invariants: valid scoped delegated authorization (OWB-065), period/division isolation (OWB-068), and closed grant-period revocation denial (OWB-069). Evidence is linked to PostgreSQL integration tests.
- These checks do not establish trusted Pembina provenance or implement period closure. They preserve the existing rule that ordinary delegation revocation is denied after its grant period has been archived.


## Baseline update — 23 Desember 2026 (cashbook database-integrity verification)

- Current code baseline: `34acf1458f5122b547414e0c6a9deb156c55cef9` after PR #320 and #321.
- OWB-189 is marked PASS for the database-level append-only reversal contract, backed by PostgreSQL integration tests. This is intentionally narrower than application-level fund-request disbursement posting. The automatic source-to-ledger application workflow remains unapproved/default-deny until its source contract and permission matrix are explicitly approved.

- OWB-071 is also verified in this wave from delegation lifecycle, export audit, and denial-audit tests. This brings the total explicitly evidenced PASS count recorded by the delivery waves to 16; it does not close remaining delegation, Pembina provenance, or period-closure gates.

- OWB-169 is also verified by the same PostgreSQL-backed fund-request workflow: distinct requester/reviewer/approver/verifier/disburser actors are enforced. Total explicitly evidenced PASS items across the current delivery waves: 17. This does not grant permissions or make the application auto-post disbursements to cashbook.

- OWB-161 is also verified by the PostgreSQL budget revision lifecycle test: submission, separate chair review, Pembina final decision, revision correction/resubmission, and post-submit immutability. Total explicitly evidenced PASS items in the delivery batch: 18.

- OWB-086 and OWB-100 are verified from PostgreSQL-backed member API tests for cross-period/default-deny, role-specific field allowlists, and appointment history preservation. The total explicitly evidenced PASS items in the current backlog wave is now 20; OWB-087 remains unverified because its actor-identity coverage is not established by the cited mutation test.


## Baseline update — 23 Desember 2026 (member audit provenance)

- Current `main` baseline: `358d4d7ac76600319d34ee4d29675c2b92e092df` after PR #324.
- OWB-087 is marked PASS based on the new PostgreSQL integration test for authenticated actor identity in both the member domain event and immutable audit event, plus existing audit-failure atomic rollback coverage. This verifies the direct member mutation path tested; it does not imply every member workflow or every audit path is covered.
- PR #324 pre-merge CI run `51385520318` completed successfully 3/3, including real API/PostgreSQL Browser E2E. Post-merge CI must be checked independently.
