# OWEB — 400 Work-Item Backlog & Verification Matrix

> Status: **audit backlog / verification program**, not a claim that 400 defects exist. Each item must be checked against current code, tests, policy, and evidence. Implement a fix only when a concrete gap is demonstrated. Mark DONE only with a linked commit/PR and passing evidence. Items blocked by policy or infrastructure remain BLOCKED, never silently skipped.

## Operating rules

- Baseline: main at 26778f8dca6db354b600ba2437f2e45630df5c25 (23 December 2026).
- 400 individually trackable verification units across 10 lanes; this is a multi-wave backlog, not a single PR batch.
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
| OWB-057 | Role assignment create/revoke | Verify valid actor and valid scope positive path; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-058 | Role assignment create/revoke | Verify anonymous/ordinary actor default-deny and least privilege; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-059 | Role assignment create/revoke | Verify missing, malformed, extra, or cross-shaped scope identifiers; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-060 | Role assignment create/revoke | Verify cross-period, cross-division, and cross-project isolation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-061 | Role assignment create/revoke | Verify archived-period mutation denial and historical read boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-062 | Role assignment create/revoke | Verify protected role and self-operation denial invariants; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-063 | Role assignment create/revoke | Verify immutable audit, actor provenance, and denial reason; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-064 | Role assignment create/revoke | Verify race, duplicate, stale assignment, and transaction serialization; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-065 | Delegation grant, revoke, lifecycle, and visibility | Verify valid actor and valid scope positive path; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-066 | Delegation grant, revoke, lifecycle, and visibility | Verify anonymous/ordinary actor default-deny and least privilege; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-067 | Delegation grant, revoke, lifecycle, and visibility | Verify missing, malformed, extra, or cross-shaped scope identifiers; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-068 | Delegation grant, revoke, lifecycle, and visibility | Verify cross-period, cross-division, and cross-project isolation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-069 | Delegation grant, revoke, lifecycle, and visibility | Verify archived-period mutation denial and historical read boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-070 | Delegation grant, revoke, lifecycle, and visibility | Verify protected role and self-operation denial invariants; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-071 | Delegation grant, revoke, lifecycle, and visibility | Verify immutable audit, actor provenance, and denial reason; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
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
| OWB-081 | Member profile and personal-data mutation | Verify authoritative period resolution and period-first parent lock; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-082 | Member profile and personal-data mutation | Verify draft/active writable behavior and archived-period denial; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-083 | Member profile and personal-data mutation | Verify separation of requester, decision-maker, and executor; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-084 | Member profile and personal-data mutation | Verify history preservation, immutable identifiers, and no row deletion; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-085 | Member profile and personal-data mutation | Verify concurrent allocation, duplicate prevention, and stable numbering; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-086 | Member profile and personal-data mutation | Verify scope isolation and field-level authority allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-087 | Member profile and personal-data mutation | Verify audit completeness, actor identity, and atomic rollback; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-088 | Member profile and personal-data mutation | Verify API/DTO/UI consistency, null handling, and legacy compatibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-089 | Membership status and lifecycle | Verify authoritative period resolution and period-first parent lock; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-090 | Membership status and lifecycle | Verify draft/active writable behavior and archived-period denial; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-091 | Membership status and lifecycle | Verify separation of requester, decision-maker, and executor; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-092 | Membership status and lifecycle | Verify history preservation, immutable identifiers, and no row deletion; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-093 | Membership status and lifecycle | Verify concurrent allocation, duplicate prevention, and stable numbering; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-094 | Membership status and lifecycle | Verify scope isolation and field-level authority allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-095 | Membership status and lifecycle | Verify audit completeness, actor identity, and atomic rollback; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-096 | Membership status and lifecycle | Verify API/DTO/UI consistency, null handling, and legacy compatibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-097 | Division placement and appointment transitions | Verify authoritative period resolution and period-first parent lock; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-098 | Division placement and appointment transitions | Verify draft/active writable behavior and archived-period denial; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-099 | Division placement and appointment transitions | Verify separation of requester, decision-maker, and executor; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-100 | Division placement and appointment transitions | Verify history preservation, immutable identifiers, and no row deletion; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-101 | Division placement and appointment transitions | Verify concurrent allocation, duplicate prevention, and stable numbering; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-102 | Division placement and appointment transitions | Verify scope isolation and field-level authority allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-103 | Division placement and appointment transitions | Verify audit completeness, actor identity, and atomic rollback; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-104 | Division placement and appointment transitions | Verify API/DTO/UI consistency, null handling, and legacy compatibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-105 | Member change-request submit/decision/revision/cancel | Verify authoritative period resolution and period-first parent lock; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-106 | Member change-request submit/decision/revision/cancel | Verify draft/active writable behavior and archived-period denial; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-107 | Member change-request submit/decision/revision/cancel | Verify separation of requester, decision-maker, and executor; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-108 | Member change-request submit/decision/revision/cancel | Verify history preservation, immutable identifiers, and no row deletion; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-109 | Member change-request submit/decision/revision/cancel | Verify concurrent allocation, duplicate prevention, and stable numbering; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-110 | Member change-request submit/decision/revision/cancel | Verify scope isolation and field-level authority allowlist; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-111 | Member change-request submit/decision/revision/cancel | Verify audit completeness, actor identity, and atomic rollback; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-112 | Member change-request submit/decision/revision/cancel | Verify API/DTO/UI consistency, null handling, and legacy compatibility; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-113 | Public member IDs and appointment codes | Verify authoritative period resolution and period-first parent lock; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-114 | Public member IDs and appointment codes | Verify draft/active writable behavior and archived-period denial; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-115 | Public member IDs and appointment codes | Verify separation of requester, decision-maker, and executor; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-116 | Public member IDs and appointment codes | Verify history preservation, immutable identifiers, and no row deletion; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-117 | Public member IDs and appointment codes | Verify concurrent allocation, duplicate prevention, and stable numbering; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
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
| OWB-161 | Budget, revision, and budget line | Verify authorized state transitions and separation-of-duties matrix; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-162 | Budget, revision, and budget line | Verify period-first locking and archived-period mutation rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-163 | Budget, revision, and budget line | Verify amount precision, sign, currency, and rounding boundaries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-164 | Budget, revision, and budget line | Verify duplicate/idempotency and concurrent posting prevention; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-165 | Budget, revision, and budget line | Verify append-only correction/reversal without rewriting original entries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-166 | Budget, revision, and budget line | Verify source-to-ledger linkage and referential integrity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-167 | Budget, revision, and budget line | Verify audit actor, immutable event, and failed-audit rollback; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-168 | Budget, revision, and budget line | Verify private response/cache policy and report scope isolation; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-169 | Fund request submission and approval workflow | Verify authorized state transitions and separation-of-duties matrix; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-170 | Fund request submission and approval workflow | Verify period-first locking and archived-period mutation rejection; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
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
| OWB-189 | Correction, reversal, and append-only ledger history | Verify append-only correction/reversal without rewriting original entries; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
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
| OWB-201 | Evidence item and upload-session lifecycle | Verify 5 MB limit and PDF/JPG/JPEG/PNG content policy; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-202 | Evidence item and upload-session lifecycle | Verify actual-byte MIME/signature validation; reject empty/corrupt/mismatch; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-203 | Evidence item and upload-session lifecycle | Verify authorization binds actor, fund request, period, and object identity; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-204 | Evidence item and upload-session lifecycle | Verify session state transitions, replay, idempotency, and expiry; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-205 | Evidence item and upload-session lifecycle | Verify period-first locking; archived-period denial for new business writes; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-206 | Evidence item and upload-session lifecycle | Verify terminal in-flight scan exception only for exact valid lease; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
| OWB-207 | Evidence item and upload-session lifecycle | Verify fail-closed timeout, unavailable scanner, malformed response, and FOUND; record code/test/evidence and fix only a proven gap. | [ ] UNVERIFIED |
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
- Do not convert all 400 items into PRs. Group changes by coherent outcome and dependency; keep each PR independently reviewable and testable.
