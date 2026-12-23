# Operations Project History: Archived-Period Read Boundary Audit

**Baseline:** `75b0b034cd767e604abea6e34d7efb808f60197b`  
**Scope:** source-level audit of project workflow, issue, task, and checklist history reads. Documentation only.

## 1. Route authorization

The inspected routes in `apps/api/internal/operations/http.go` use `authz.RequirePermission` with a project scope resolved by `h.projectScope`:
- Proker workflow history: `proker.read`.
- Issue history: `proker.read`.
- Task history: `task.read`.
- Checklist-item history: `proker.checklist.read`.

The path's project identifier is resolved into `ScopeProject`; the route's permission is still evaluated by the shared authorization middleware. A project ID supplied in a URL is not itself an entitlement.

## 2. Parent binding in read queries

- `getProkerHistory` selects workflow events by `event.proker_id = scope.ProjectID`; version snapshots are joined by both version ID and Proker ID.
- `getProkerIssueHistory` first verifies the issue belongs to the scoped Proker, then selects issue events by the verified issue ID.
- `getProkerTaskHistory` joins events to the parent task and requires both the requested task ID and `task.proker_id = scope.ProjectID`.
- `getProkerChecklistHistory` joins events to the checklist item and requires both the requested item ID and `item.proker_id = scope.ProjectID`.

These parent bindings prevent a caller from substituting an unrelated project's child record through these handlers. The issue history's separate existence check and event query rely on the verified issue ID; this is not a substitute for database-level constraints or authorization middleware.

## 3. Data sensitivity and response handling

The history responses include actor user IDs, timestamps, reasons/notes, and before/after JSON state. Proker workflow history can additionally include version snapshots and event metadata. These fields are audit-sensitive and should not be copied into a cross-project feed or broader archive export without explicit field-level policy.

All four handlers return through `writeOperationsJSON`, whose shared response writer applies `Cache-Control: no-store` and `Pragma: no-cache`. No per-handler cache-header patch is required for these paths.

## 4. Archived-period interpretation

The inspected history SQL binds child records to the project but does not independently filter `organization.periods.status`. This is a SQL observation, not an authorization grant for archived records. Actual access remains constrained by the route permission, the resolved project scope, and the persisted role assignment/authority evaluated by middleware.

Historical workflow events and snapshots must not restore current executive or delegated authority. Closed-period finality is unchanged, and these GET routes do not authorize mutations.

## 5. Required regression coverage before expanding archive access

1. Exercise all four routes through real authentication, `RequirePermission`, and PostgreSQL.
2. Verify exact-project assignment can read only that project's history; foreign project and child IDs cannot be substituted.
3. Verify unrelated-period assignments, revoked assignments, disabled accounts, and missing route permissions are denied.
4. Verify history actor IDs and before/after snapshots remain bound to the correct parent record.
5. Verify archived-period outcomes separately from current executive/delegation authority.
6. Verify GET handlers remain side-effect free and responses remain no-store.

## Audit boundary

This is a source-level review of the named routes and handlers at the stated baseline. It does not prove production database grants, every role permission grant, production runtime configuration, or repository-wide historical-read coverage. No runtime code, route, permission, grant, schema, migration, or infrastructure is changed.
