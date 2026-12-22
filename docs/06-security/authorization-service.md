# Authorization Service — M1.6.2

**Status:** implementation baseline  
**Package:** `apps/api/internal/authz`  
**Database dependency:** migration `00003_create_authorization_tables.sql`

## Direct role authorization

The service evaluates a requested permission against an active user-role assignment and a server-resolved resource scope. It follows default-deny: the account must be active, the role must contain the exact permission, and the assignment must be active and unrevoked.

| Assignment scope | Requested global | Requested period | Requested division |
|---|---:|---:|---:|
| Global | Allow | Allow | Allow |
| Period A | Deny | Allow only Period A | Allow only divisions in Period A |
| Division A in Period A | Deny | Deny | Allow only that exact division |

Division scope requires both `period_id` and `division_id`. Operational Core project scope is resolved server-side from the persisted `operations.prokers` row into its parent period and optional division; callers cannot supply or override those identifiers. A Proker without a division resolves to period scope, while a division-owned Proker resolves to that exact division scope. Project-scoped role assignments/delegations are not implicitly enabled by this mapping.

## Ketua-to-Wakil delegation

Delegation is evaluated only after direct role authorization fails. A delegation is accepted only when every condition below is true:

1. The delegation is active, not revoked, and its time window contains the current database time.
2. The delegate is the authenticated user and their account is active.
3. The delegation was created by its own grantor: `created_by = grantor_user_id`. A technical Admin cannot create authority on behalf of a Ketua.
4. The exact requested permission is linked in `access.delegation_permissions` and the permission catalog still marks it `is_delegable = true`.
5. The grantor currently has an active organization-wide Ketua appointment, and the delegate currently has an active organization-wide Wakil Ketua appointment.
6. Both appointments, active memberships, active members, and active position records belong to the same active organization period.
7. Delegation scope contains the resource scope: global covers supported scopes; period covers that period and its divisions; division covers only that exact division.

The position codes are explicit configuration, not guessed constants. Construct the service with `NewServiceWithConfig`:

```go
authorizationService, err := authz.NewServiceWithConfig(db, authz.Config{
    KetuaPositionCode: os.Getenv("AUTHZ_KETUA_POSITION_CODE"),
    WakilPositionCode: os.Getenv("AUTHZ_WAKIL_POSITION_CODE"),
})
if err != nil {
    return fmt.Errorf("configure authorization delegation: %w", err)
}
```

Both values must match active `organization.positions.position_code` records, be lowercase codes of at most 32 characters, and be provided together. If either value is absent, delegation is disabled and the service denies delegated-only access. `.env.example` documents the variables but no position values are assumed or seeded by this change.

### Non-delegable authority

The database trigger rejects insertion of any delegation permission whose `is_delegable` flag is false, and the authorization query re-checks the flag on every decision. Pembina final proposal approval and final finance approval must remain non-delegable. The approved role/permission seed must also avoid granting delegated-only stage-approval permissions directly to the Wakil role; direct role grants are evaluated independently from delegations.

## Scope and HTTP middleware

Business handlers use `authz.RequirePermission`. Its `ScopeResolver` must load the resource first and derive scope from database attributes, never from IDs supplied only by the caller.

```go
protected := authz.RequirePermission(
    sessionService,
    authorizationService,
    "proposal.read",
    func(r *http.Request) (authz.Scope, error) {
        proposal, err := proposals.FindByID(r.Context(), r.PathValue("proposalID"))
        if err != nil {
            return authz.Scope{}, err
        }
        if proposal.DivisionID != "" {
            return authz.Scope{
                Type: authz.ScopeDivision,
                PeriodID: proposal.PeriodID,
                DivisionID: proposal.DivisionID,
            }, nil
        }
        return authz.Scope{Type: authz.ScopePeriod, PeriodID: proposal.PeriodID}, nil
    },
)(http.HandlerFunc(getProposal))
```

Missing/invalid sessions return 401, denied access returns 403, and dependency/evaluation/audit failures return 503. The downstream handler is never called after a failed check.

## Delegation-aware audit context

When access is delegated, the authenticated Wakil remains the audit actor. The middleware adds `actor_label` in the form `delegation:<delegation-id>;acting_for:<ketua-user-id>` so later business audit events retain both the actual operator and the authority being exercised. It never impersonates the grantor.

Denied authorization decisions append `authz.access.denied`. If that audit write fails, the middleware fails closed.

## Catalog and seeding boundary

This increment does not seed a production role-permission matrix. That matrix must be reviewed against OWEB's approved responsibilities before any permission is linked to a role. In particular:
- Admin is technical and must not receive organizational approval permissions by default.
- Pembina final proposal and finance approval permissions are non-delegable.
- Wakil stage-approval permissions that require Ketua delegation must not also be granted directly to the Wakil role.
- Secretary and Treasurer pairs receive equivalent role-permission mappings while retaining separate user accounts and audit identities.

No active positions or memberships are inserted by application seed. They belong to the organization's term-by-term data management process.

## Verification

PostgreSQL integration tests cover delegated permission scope, same-active-period Ketua/Wakil appointments, created-by-grantor enforcement, non-delegable trigger rejection, appointment ending, delegation revocation, configuration requirements, and delegation-aware audit actor labels, in addition to direct role/scope checks from M1.6.1.
