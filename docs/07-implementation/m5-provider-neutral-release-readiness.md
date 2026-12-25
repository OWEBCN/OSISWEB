# M5 — Provider-Neutral Release Readiness Gates

**Status:** checklist and evidence plan. No hosting provider or production deployment is selected here.

## Purpose
Make release readiness measurable while separating application verification from infrastructure provisioning. No production environment is assumed to exist or be accessible.

## 1. Application correctness
- [ ] Required unit, integration, migration, and browser E2E suites pass on the exact release candidate SHA.
- [ ] Migration apply and supported rollback/forward-recovery behavior are documented and tested.
- [ ] Authentication, MFA, session revocation, default-deny, and scope isolation tests pass.
- [ ] Period closure, archive reads, and writer serialization are proven before closure is enabled.
- [ ] Finance evidence upload, scan, finalization, and private download gates pass before evidence is considered operational.

## 2. Security and privacy
- [ ] Threat model covers public routes, authenticated APIs, object storage, scanner, and integrations.
- [ ] Effective database runtime privileges and ownership are verified in the selected environment.
- [ ] Secrets are absent from source control, logs, browser payloads, and audit events.
- [ ] Sensitive responses have intentional cache controls and logs are appropriately redacted.
- [ ] Public data uses reviewed allowlists; private finance/member/secretariat data remains private.

## 3. Operations and recovery
- [ ] Named operational owner and incident escalation path.
- [x] Basic HTTP liveness/readiness probes: `GET /healthz` and DB-backed `GET /readyz` (2-second ping timeout), with unit tests for healthy/unavailable DB states. This is application-level evidence only.
- [ ] Monitoring, alert routing, production probe integration, and log retention.
- [ ] Backup schedule, encryption, access control, and restore drill.
- [ ] Recovery objectives (RPO/RTO) explicitly approved rather than assumed.
- [ ] Object/database reconciliation and partial-failure recovery tested where object storage is used.
- [ ] Incident, key rotation, credential revocation, and response runbooks reviewed.

## 4. Performance and accessibility
- [ ] Load tests cover expected peak concurrency and critical workflows.
- [ ] Pagination and expensive search/report queries have bounded resource use.
- [ ] Keyboard navigation, labels, focus order, contrast, and mobile layouts reviewed.
- [ ] Browser compatibility and low-bandwidth behavior tested.

## 5. Governance and release
- [ ] Product owner signs off workflow and policy boundaries.
- [ ] Data owners approve publication and retention classifications.
- [ ] Release notes, known limitations, rollback/forward-fix plan, and support instructions prepared.
- [ ] No unresolved critical/high security findings without documented disposition.

## Environment separation
- Local and ephemeral CI success are evidence about those environments only.
- Production readiness requires evidence from the actual selected environment.
- Provider-specific manifests, buckets, CORS, scanner workers, credentials, and database grants remain blocked until the owner selects and approves infrastructure.
- Never place secrets, raw personal data, or financial evidence in release artifacts.

## Definition of ready
Every applicable gate needs dated evidence, an accountable reviewer, and a target environment. A green CI badge alone is not production sign-off.