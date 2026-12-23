# Security Review Evidence Register

**Status:** evidence index template. Empty or unchecked entries mean unverified, not passed.

| Control | Required evidence | Current evidence boundary |
|---|---|---|
| Default-deny authorization | Real API tests by anonymous and ordinary actors | CI test coverage only; not production authorization attestation |
| Period writer serialization | PostgreSQL concurrency tests for each writer family | Reviewed app/migration subsets; external writers and production DB privileges remain separate |
| Period closure finality | Trigger/function tests and immutable actor/time evidence | Closure activation remains gated by trusted authority and complete writer proof |
| Audit immutability | Trigger tests plus effective runtime grants/ownership | Test DB proves behavior under test role only |
| Evidence scanning | Exact-byte scanner contract tests and terminal audit events | Production scanner service and signature operations are not deployed |
| Private object access | Private bucket policy, gateway test, signed-access denial | Target storage provisioning/verification remains outstanding |
| Retention and legal holds | Approved policy, hold lifecycle, destruction authorization tests | Do not run automated purge or weaken append-only controls |
| Historical reads | Route permission and exact period/parent scoping tests | Existing bounded route audits are not a full production access review |
| Public data | DTO allowlist and anonymous E2E | Public endpoint approval is separate from internal API readiness |
| Recovery | Isolated restore drill and reconciliation evidence | CI success is not a restore test |

## Review record template
For each control capture: reviewer, date, commit SHA, target environment, test/procedure, result, evidence location, unresolved risks, and approval authority. Redact credentials, personal data, and financial evidence.

## Sign-off rule
Do not label a control production-verified without evidence from the actual selected environment. A passing unit or CI test proves only the behavior exercised in that test environment.