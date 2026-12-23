# OWEB — Cross-Cutting Regression Test Matrix

**Status:** QA planning baseline. A row is incomplete until a passing test and exact CI evidence are linked.

## Regression dimensions

| Dimension | Required scenarios | Evidence |
|---|---|---|
| Authentication | Anonymous, invalid credentials, expired/revoked session, MFA challenge, password rotation | Real Go API browser E2E |
| Authorization | Ordinary account, role without permission, wrong division, wrong period, revoked assignment | API integration + browser E2E |
| Period lifecycle | Active write, archived write denial, close/write race, duplicate close, immutable close metadata | PostgreSQL integration |
| Historical reads | Exact period, authorized archive, unauthorized archive, cross-period ID substitution | API + browser E2E |
| Audit | Actor, action, before/after, reason, rollback on audit failure | Database integration |
| Finance | Budget revision immutability, separation of duties, fund request transitions, cashbook append-only | API + PostgreSQL integration |
| Evidence | Actual-byte validation, scanner fail-closed, private download, replay/expiry/concurrency | API + scanner contract tests |
| Secretariat | Document version history, correspondence uniqueness/history, no-store behavior | API + browser E2E |
| Operations | Proker actor separation, checklist transitions, task/issue history, scope isolation | API + browser E2E |
| UI quality | Loading/empty/error/retry, keyboard access, labels, focus, responsive layout | Component tests + Playwright |

## Test design rules
- Prefer real API + isolated PostgreSQL for authorization and lifecycle assertions.
- Use disposable synthetic fixtures; never use real student or finance records.
- Assert exact status and response shape, not merely that a request failed.
- For denial tests, assert no side effect or audit mutation occurred where relevant.
- For period races, prove the writer blocks on the parent period lock and re-checks status after acquiring it.
- For history, verify both parent ID and period ID constraints.
- Keep fixtures isolated by role; do not depend on execution order or shared mutable state.
- Do not weaken a failing expectation to make CI green without tracing the underlying cause.

## Parallel execution lanes
1. Auth/session and MFA.
2. Operations/Proker/committee/tasks.
3. Secretariat documents/correspondence.
4. Finance budget/fund request/cashbook.
5. Evidence upload/scanner/download.
6. Period closure/archive.
7. UI accessibility and failure states.

Lanes may run in parallel when they use separate fixtures and do not edit the same migrations, auth primitives, shared router, or test support code. Shared fixtures require an owner and merge order.

## CI acceptance
A PR is merge-ready only when required jobs pass against its exact current head SHA. A stale green run, queued job, partial success, or different SHA is not sufficient.