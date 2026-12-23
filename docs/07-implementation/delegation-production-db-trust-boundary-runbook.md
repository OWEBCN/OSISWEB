# Delegation Production Database Trust-Boundary Inspection

**Status:** deployment-neutral, read-only verification runbook. This document does not provision roles, change grants, create credentials, select a hosting provider, or enable delegation routes.

## Purpose

Before any delegation-management route or `access.delegation.manage` grant is enabled, verify the actual PostgreSQL identity used by the API and whether it can bypass the application-authenticated actor boundary by writing delegation state or lifecycle events directly.

The repository cannot establish production database ownership or effective privileges. CI tests against an ephemeral database are not evidence of production role configuration.

## Execution rules

- Run against the actual target database using the same connection identity and connection path used by the API. Have a database owner/administrator independently verify ownership and role inheritance.
- Use a read-only session. The statements below are catalog inspection only; do not run ad hoc grant/revoke or ownership changes as part of this check.
- Capture timestamp, database/server identity, `session_user`, `current_user`, and the exact deployment revision. Redact connection strings, secrets, hostnames if sensitive, and personal data.
- If the target deployment is not selected or the API runtime identity cannot be identified, mark this gate **NOT VERIFIED**. Do not infer a role from local development or CI.
- Repeat after any role, ownership, migration, pooler, or deployment change.

## 1. Identify the connected principal

```sql
BEGIN READ ONLY;
SELECT
    clock_timestamp() AS inspected_at,
    current_database() AS database_name,
    current_user AS current_user,
    session_user AS session_user,
    current_setting('server_version') AS server_version,
    current_setting('application_name', true) AS application_name,
    current_setting('search_path') AS search_path;
```

Record both identities. If a proxy, pooler, `SET ROLE`, or connection bootstrap changes the effective identity, document the complete path and verify it with the deployment owner.

## 2. Inspect role attributes and inherited memberships

```sql
SELECT
    role.rolname,
    role.rolsuper,
    role.rolinherit,
    role.rolcreaterole,
    role.rolcreatedb,
    role.rolcanlogin,
    role.rolreplication,
    role.rolbypassrls
FROM pg_roles AS role
WHERE role.rolname IN (current_user, session_user)
ORDER BY role.rolname;

WITH RECURSIVE effective_roles(role_oid, role_name, depth, path) AS (
    SELECT r.oid, r.rolname, 0, ARRAY[r.rolname]::text[]
    FROM pg_roles AS r
    WHERE r.rolname = current_user
    UNION ALL
    SELECT parent.oid, parent.rolname, child.depth + 1,
           child.path || parent.rolname
    FROM effective_roles AS child
    JOIN pg_auth_members AS membership ON membership.member = child.role_oid
    JOIN pg_roles AS parent ON parent.oid = membership.roleid
    WHERE NOT parent.rolname = ANY(child.path)
)
SELECT role_name, depth, path
FROM effective_roles
ORDER BY depth, role_name;
```

Review direct and inherited superuser, owner-equivalent, role-switching, and bypass capabilities. Do not treat `rolinherit = false` alone as proof that membership cannot be used.

## 3. Inspect schema, table, and sequence ownership

```sql
SELECT
    namespace.nspname AS schema_name,
    relation.relname AS object_name,
    pg_get_userbyid(relation.relowner) AS owner,
    relation.relkind
FROM pg_class AS relation
JOIN pg_namespace AS namespace ON namespace.oid = relation.relnamespace
WHERE namespace.nspname IN ('access', 'audit', 'organization', 'identity')
  AND (
      (namespace.nspname = 'access' AND relation.relname IN (
          'delegations',
          'delegation_permissions',
          'delegation_events',
          'periods',
          'users',
          'audit_events'
      ))
      OR (namespace.nspname = 'audit' AND relation.relname = 'delegation_export_events')
      OR relation.relname LIKE 'delegation%'
  )
ORDER BY namespace.nspname, relation.relname;
```

A runtime role must not own protected objects or inherit an owner role that can alter/drop protections. Include partitions and related objects if present.

## 4. Inspect effective table privileges, including PUBLIC

```sql
WITH target_objects AS (
    SELECT c.oid, n.nspname, c.relname
    FROM pg_class AS c
    JOIN pg_namespace AS n ON n.oid = c.relnamespace
    WHERE (n.nspname = 'access' AND c.relname IN ('delegations', 'delegation_permissions', 'delegation_events'))
       OR (n.nspname = 'audit' AND c.relname = 'delegation_export_events')
)
SELECT
    target_objects.nspname,
    target_objects.relname,
    grantee.rolname AS grantee,
    privilege.privilege_type,
    privilege.is_grantable
FROM target_objects
CROSS JOIN LATERAL aclexplode(
    COALESCE(
        (SELECT c.relacl FROM pg_class AS c WHERE c.oid = target_objects.oid),
        acldefault('r', (SELECT c.relowner FROM pg_class AS c WHERE c.oid = target_objects.oid))
    )
) AS privilege
LEFT JOIN pg_roles AS grantee
  ON grantee.oid = privilege.grantee
  OR (privilege.grantee = 0 AND grantee.rolname = 'PUBLIC')
WHERE privilege.grantee = 0
   OR privilege.grantee IN (
       SELECT role_oid FROM (
           WITH RECURSIVE memberships(role_oid) AS (
               SELECT oid FROM pg_roles WHERE rolname = current_user
               UNION
               SELECT m.roleid
               FROM pg_auth_members m
               JOIN memberships x ON x.role_oid = m.member
           )
           SELECT role_oid FROM memberships
       ) AS effective
   )
ORDER BY target_objects.relname, grantee.rolname, privilege.privilege_type;
```

Also inspect column-level grants and grants to any service roles used by the API, migration runner, background workers, or operators. In particular, determine whether the runtime can directly INSERT/UPDATE/DELETE/TRUNCATE delegation tables, the `audit.delegation_export_events` ledger, or alter their triggers.

## 5. Inspect function ownership and SECURITY DEFINER surface

```sql
SELECT
    namespace.nspname AS schema_name,
    procedure.proname AS function_name,
    pg_get_userbyid(procedure.proowner) AS owner,
    procedure.prosecdef AS security_definer,
    procedure.proconfig AS function_settings,
    pg_get_function_identity_arguments(procedure.oid) AS arguments
FROM pg_proc AS procedure
JOIN pg_namespace AS namespace ON namespace.oid = procedure.pronamespace
WHERE namespace.nspname IN ('access', 'audit', 'organization', 'identity')
  AND (
      procedure.proname LIKE '%delegation%'
      OR procedure.prosecdef
  )
ORDER BY namespace.nspname, procedure.proname;
```

For every SECURITY DEFINER function reachable by the runtime principal, inspect its complete definition, owner, fixed search path, executable grants, and whether untrusted callers can influence dynamic SQL or actor identity. Do not assume a trigger function is safe solely because it is not directly callable through HTTP.

## 6. Inspect default privileges and schema grants

```sql
SELECT
    pg_get_userbyid(default_acl.defaclrole) AS grantor_role,
    namespace.nspname AS schema_name,
    default_acl.defaclobjtype AS object_type,
    acl.grantee,
    acl.privilege_type,
    acl.is_grantable
FROM pg_default_acl AS default_acl
LEFT JOIN pg_namespace AS namespace ON namespace.oid = default_acl.defaclnamespace
CROSS JOIN LATERAL aclexplode(default_acl.defaclacl) AS acl
WHERE namespace.nspname IN ('access', 'audit', 'organization', 'identity')
ORDER BY grantor_role, schema_name, object_type, acl.grantee, acl.privilege_type;

SELECT
    namespace.nspname AS schema_name,
    grantee.rolname AS grantee,
    privilege.privilege_type,
    privilege.is_grantable
FROM information_schema.schema_privileges AS privilege
JOIN pg_namespace AS namespace ON namespace.nspname = privilege.schema_name
LEFT JOIN pg_roles AS grantee ON grantee.rolname = privilege.grantee
WHERE namespace.nspname IN ('access', 'audit', 'organization', 'identity')
ORDER BY namespace.nspname, privilege.grantee, privilege.privilege_type;
```

Check privileges granted to PUBLIC, migration roles, inherited groups, and future objects created by default ACLs.

Inspect column-level grants explicitly for the protected tables; table-level ACL output alone is not a complete privilege review:

```sql
SELECT
    table_schema,
    table_name,
    grantee,
    privilege_type,
    column_name
FROM information_schema.column_privileges
WHERE (table_schema = 'access' AND table_name IN (
    'delegations', 'delegation_permissions', 'delegation_events'
))
   OR (table_schema = 'audit' AND table_name = 'delegation_export_events')
ORDER BY table_schema, table_name, grantee, column_name, privilege_type;
```

Review grants to PUBLIC and all direct or inherited runtime, worker, migration, and operator roles. Column-level grants can permit writes even when the table-level privilege listing appears restrictive.

## 7. Inspect triggers and trigger enablement

```sql
SELECT
    namespace.nspname AS schema_name,
    relation.relname AS table_name,
    trigger.tgname AS trigger_name,
    trigger.tgenabled,
    pg_get_triggerdef(trigger.oid, true) AS definition,
    procedure.proname AS function_name,
    pg_get_userbyid(procedure.proowner) AS function_owner,
    procedure.prosecdef AS security_definer
FROM pg_trigger AS trigger
JOIN pg_class AS relation ON relation.oid = trigger.tgrelid
JOIN pg_namespace AS namespace ON namespace.oid = relation.relnamespace
JOIN pg_proc AS procedure ON procedure.oid = trigger.tgfoid
WHERE NOT trigger.tgisinternal
  AND (
      (namespace.nspname = 'access' AND relation.relname IN ('delegations', 'delegation_permissions', 'delegation_events'))
      OR (namespace.nspname = 'audit' AND relation.relname = 'delegation_export_events')
  )
ORDER BY relation.relname, trigger.tgname;
```

Verify all expected lifecycle, immutable-event, canonical-snapshot, deferred creation-event, and export-audit append-only triggers exist and are enabled. Compare definitions to the deployed migration revision; catalog presence alone does not prove the definitions match the reviewed source.

## 8. Inspect external and manual writer paths

This cannot be established by SQL catalog queries alone. The deployment owner must enumerate:
- API instances, background workers, migration runners, scheduled jobs, administrative consoles, and support tooling that connect to this database.
- Their connection identities, credential distribution, role memberships, and ability to change role.
- Any manual SQL process or third-party integration with write access to the protected tables.
- Whether application runtime and migration identities are separated, and who can assume either identity.

Do not accept a statement that “only the API writes” without a verified inventory of credentials and operational paths.

## 9. Required evidence and decision

Attach a sanitized evidence bundle containing the outputs above, deployment revision, identity/role graph, object ownership, effective grants, function review, trigger definitions, and writer inventory.

Mark the gate **PASS** only when all of the following are demonstrated:
1. The actual API runtime principal and every inherited/effective role are known.
2. The runtime cannot own, alter, disable, replace, or bypass the delegation guards.
3. Direct effective-table DML on delegation state and export-audit ledger is denied to untrusted runtime paths, or a separately reviewed, unforgeable actor channel is proven.
4. SECURITY DEFINER functions and other database entry points cannot forge an actor or bypass lifecycle checks.
5. Migration/admin identities and external/manual writers are separately controlled and audited.
6. The authenticated HTTP actor is derived from the server session; request payloads cannot supply grantor, creator, or event actor identity.

If any item is unknown, mark **NOT VERIFIED** and keep delegation routes and `access.delegation.manage` disabled. Do not remediate by adding caller-settable custom GUCs, broad grants, weakening triggers, or guessing production role names.

## Completion record

Record the reviewer, date, deployment revision, database identity fingerprint, evidence location, findings, exceptions, and explicit PASS/NOT VERIFIED decision. Do not include passwords, connection strings, access tokens, or raw personal data.


## 10. Repository-side runtime identity findings

Reviewed against the repository source on the branch used for this inspection:

- `apps/api/cmd/api/main.go` loads one `DATABASE_URL` from the process environment and passes it to `database.Open`. The API does not select a named database runtime role in application code, and startup does not record `session_user` or `current_user`.
- `apps/api/internal/database/postgres.go` opens a pgx `database/sql` pool with up to 20 open and 5 idle connections. The pool uses the supplied connection URL; this source alone does not reveal the actual database principal, inherited memberships, object ownership, grants, pooler behavior, or deployment secret value.
- The API startup path shown in `main.go` does not run database migrations. This is useful separation at the process-code level, but it does not prove that the deployed migration runner uses a distinct identity or that operators cannot assume the runtime identity.
- The delegation mutation and read/export handlers are not passed to `newRouter` in the current API startup path. The history/export endpoints therefore remain unregistered by default; this source review does not authorize registering them.
- The current code does not provide evidence of the production database role, so the production trust-boundary gate remains **NOT VERIFIED** until the read-only catalog inspection and writer inventory in this runbook are completed against the actual target database.

### What this source review establishes — and does not establish

| Finding | Evidence status |
|---|---|
| API obtains its database connection string from `DATABASE_URL` | Verified in repository source |
| API uses pgx through `database/sql` | Verified in repository source |
| API startup path does not invoke migrations | Verified in repository source |
| Delegation read/export handlers are not registered by current startup path | Verified in repository source |
| Actual production `session_user` / `current_user` | Not verified |
| Effective production role memberships and grants | Not verified |
| Production object ownership and trigger ownership/enablement | Not verified |
| Migration/admin/runtime identity separation in deployment | Not verified |
| Complete external/manual writer inventory | Not verified |

Do not add a role name, grant statement, credential, startup identity assertion, or deployment configuration based on this source review. Once a deployment target exists, the operator can supply sanitized read-only catalog evidence and the deployment revision; the review can then be completed without exposing credentials.


### Additional local and CI identity observations

A follow-up inspection of the migration runner, local Compose file, environment template, and CI workflow adds important context:

- The API and migration runner both read the same `DATABASE_URL` variable. The repository does not currently expose distinct `API_DATABASE_URL` and `MIGRATION_DATABASE_URL` settings or enforce separate principals in code.
- The local Compose defaults create `oweb_dev` as `POSTGRES_USER`; the local `.env.example` uses that same account in `DATABASE_URL`. This is explicitly local-development configuration and must not be copied into production.
- CI uses one ephemeral PostgreSQL account/URL for applying migrations and running API tests. The real-API browser workflow likewise applies migrations and starts the API with the same ephemeral test database URL. This is acceptable as isolated test infrastructure but is not evidence of production least privilege.
- The migration runner accepts `up`, `status`, `version`, and `down`, all through the same `DATABASE_URL`. The production operational procedure must therefore ensure the migration command receives a separately controlled migration identity, while the long-running API receives a restricted runtime identity. The current source does not yet implement or enforce that separation.
- `AUTHZ_KETUA_POSITION_CODE` and `AUTHZ_WAKIL_POSITION_CODE` are optional API configuration values; their presence does not establish DB privilege boundaries or enable delegation HTTP routes.

| Environment/source | Database identity behavior | Security interpretation |
|---|---|---|
| Local Compose + `.env.example` | Same local account used to create DB and connect | Development convenience only; not a production template |
| Go API source | Reads `DATABASE_URL` | Principal is deployment-supplied and currently unverified |
| Migration runner source | Also reads `DATABASE_URL` | No source-enforced separation from API identity |
| CI API tests | One ephemeral test account applies migrations and runs tests | Test-only; cannot prove production least privilege |
| CI browser-real-API | One ephemeral test account applies migrations and runs API | Test-only; cannot prove production least privilege |
| Actual production deployment | No target/principal evidence in repository | **NOT VERIFIED** |

Do not solve this by silently changing the shared local/CI connection behavior or by inventing production variable names and role grants. A production identity split must be designed against the selected deployment and reviewed migration ownership model before implementation. Until then, retain the **NOT VERIFIED** status.
