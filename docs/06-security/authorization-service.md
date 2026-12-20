# Authorization Service — M1.6.1

**Status:** implementation baseline  
**Package:** `apps/api/internal/authz`  
**Database dependency:** migration `00003_create_authorization_tables.sql`

## Purpose

The service evaluates a permission against an authenticated user and a server-resolved resource scope. It follows default-deny: a request is allowed only when an active account has an active, unrevoked role assignment whose role is linked to the exact permission and whose scope contains the requested resource scope.

## Scope inheritance

| Assignment scope | Requested global | Requested period | Requested division |
|---|---:|---:|---:|
| Global | Allow | Allow | Allow |
| Period A | Deny | Allow only Period A | Allow only divisions in Period A |
| Division A in Period A | Deny | Deny | Allow only that exact division |

Assignments are time-bounded. The check requires `starts_at <= clock_timestamp()`, `ends_at IS NULL OR ends_at > clock_timestamp()`, and `revoked_at IS NULL`. The user account must also be active.

A division scope always contains both `period_id` and `division_id`; this avoids treating a division UUID as sufficient context. The scope is validated before it is evaluated.

## Project scope

The database schema reserves `project_id`, but the project-domain table and its foreign key do not yet exist. M1.6.1 therefore rejects project scope explicitly, including for global assignments. This is intentional fail-closed behavior; project access must not be inferred from an unverified ID.

## HTTP middleware

Business handlers can use `authz.RequirePermission`:

`go
protected := authz.RequirePermission(
    sessionService,
    authorizationService,
    "proposal.read",
    func(r *http.Request) (authz.Scope, error) {
        // Load the proposal using its route ID, then derive the period/division
        // from the database row. Never trust scope IDs supplied only by client.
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
`

The middleware authenticates the `__Host-oweb_session` cookie, verifies the permission and scope, returns 401 for missing/invalid sessions, 403 for denied access, and 503 for dependency/evaluation failures. It never calls the downstream handler after a failed check.

A scope resolver is trusted server code. It must load the target resource first and derive the scope from persisted attributes. Taking period/division/project IDs directly from query parameters or JSON bodies would allow scope spoofing and is prohibited.

## Audit behavior

Denied decisions append `authz.access.denied` to the append-only audit log. The permission code is recorded as the reason code. If audit persistence fails, authorization returns an error and the HTTP middleware fails closed with 503. Successful read checks are not individually logged to avoid excessive audit volume; sensitive business actions must still emit their own business audit events.

## Boundaries for the next authorization increments

M1.6.1 evaluates direct role assignments only. Explicit delegation enforcement is not yet active. Until its separate implementation verifies:
- the grantor currently holds Ketua authority,
- the delegate currently holds Wakil Ketua authority,
- the delegation's active time window and exact scope,
- the requested permission is attached to that delegation and marked delegable,
- Pembina/final finance approval permissions are non-delegable,

a delegation row does not grant access. This prevents a stored delegation record from becoming authority by itself.

No role-permission seed is included in this increment. Seed catalogs and mappings must be reviewed against the approved OWEB role/permission matrix before any production assignment is made. In particular, Admin remains technical and receives no organizational approval permission by default.

## Verification

PostgreSQL integration tests cover global, period, and exact-division inheritance; cross-period/division mismatch; future, expired, and revoked assignments; inactive users; unknown permissions; project-scope rejection; denial audit; and fail-closed HTTP middleware behavior.
