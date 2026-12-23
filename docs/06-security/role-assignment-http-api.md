# M1.6.6–M1.6.8 — Role Assignment HTTP API

## Routes

All routes require a valid `__Host-oweb_session` cookie and a trusted Origin/Referer enforced by the same exact-origin policy used by authentication.

| Method | Path | Purpose |
|---|---|---|
| GET | /api/v1/admin/role-assignments | List assignment history in an authorized period/division scope |
| POST | /api/v1/admin/role-assignments | Create a scoped role assignment |
| POST | /api/v1/admin/role-assignments/{assignmentID}/revoke | Revoke an existing assignment |

## List request

The GET endpoint accepts query parameters; it does not accept a request body.

| Parameter | Required | Behavior |
|---|---|---|
| `period_id` | Yes | UUID of the period whose assignments are requested |
| `division_id` | No | UUID of a division in that period; when supplied, results include period-wide assignments and assignments for that exact division only |
| `status` | No | `active` (default), `revoked`, or `all` |
| `limit` | No | Default 50; minimum 1 and maximum 100 |
| `offset` | No | Default 0; range 0–10000 |

Status semantics:
- `active`: not revoked, already started, and not past `ends_at`.
- `revoked`: explicitly revoked assignments (`revoked_at` is set).
- `all`: all assignments in the requested scope, including expired and future-scheduled history.

Results are ordered by `created_at` descending and then assignment ID descending. The response includes `items`, `limit`, and `offset`; it does not currently return a total-count field.

The list exposes assignment-management metadata: assignment and user IDs, username, member full name when available, account status, role and scope, period/division, start/end times, assigning actor and name when available, reason, creation time, and revocation metadata. It does not expose passwords, MFA secrets, or session credentials. Responses use `Cache-Control: no-store` and `Pragma: no-cache`.

## List authorization boundary

- The list endpoint reuses the existing `access.role_assignment.manage` permission; it does not introduce a separate read permission or any new role grant.
- The permission is granted only to `ketua_osis` by the existing authorization catalog migration. The authorization service evaluates the actor's active assignment and exact requested period/division scope on every request. Technical Admin and Wakil Ketua receive no implicit access.
- Period scope returns records from that period only. Division scope returns period-wide records plus records for the exact requested division; sibling divisions are excluded.
- Global and project scopes are not accepted by this endpoint.
- Denied scope access is audited. An authorization or audit failure does not return assignment records.

## Create request

    {
      "target_user_id": "UUID",
      "role_code": "anggota",
      "scope_type": "period",
      "period_id": "UUID",
      "division_id": "",
      "starts_at": null,
      "ends_at": null,
      "reason": "Documented reason for granting this role."
    }

For a division assignment, `scope_type` is `division` and both `period_id` and `division_id` are required. For a period assignment, `division_id` must be empty. Global/project assignments and protected Admin/Pembina roles remain unavailable through the create API.

Successful creation returns 201 Created with `assignment_id`.

## Revoke request

    {
      "reason": "Documented reason for revoking this role."
    }

Successful revocation returns 204 No Content. The actor and reason are retained on the assignment history row.

## Shared security behavior

- Actor identity is derived exclusively from the authenticated server-side session cookie; request JSON cannot provide an actor ID.
- The exact-origin guard rejects untrusted browser origins. The API uses the existing CORS policy.
- Create/revoke requests require application/json, reject unknown JSON fields, reject trailing JSON values, and are capped at 16 KiB.
- Accounts with `must_change_password` set are blocked until they change their password.
- Create/revoke operations check `access.role_assignment.manage` inside their transaction. Revocation loads the assignment's persisted scope before checking permission.
- The service validates target membership/appointment, rejects self-assignment/self-revocation, rejects overlapping active assignments, and blocks Admin/Pembina provisioning.
- Error messages do not reveal target account existence.

## Response status mapping

- 200 — assignment list returned.
- 201 — assignment created.
- 204 — assignment revoked.
- 400 — malformed or invalid list filters, pagination, or mutation request.
- 401 — missing/invalid session.
- 403 — untrusted origin, missing permission, protected operation, or mandatory password change.
- 404 — assignment not found during revocation.
- 409 — overlapping assignment or already-revoked assignment.
- 503 — session, database, authorization, or audit dependency unavailable.

## Verification

PostgreSQL integration tests cover:
- List authorization and denial auditing, exact period/division scope, status filters, history, and bounded pagination.
- Missing-session rejection and valid authenticated list responses with no-store caching.
- Invalid status and pagination filters at the service and HTTP boundaries.
- Authenticated creation/revocation, scope and membership/appointment validation, protected-role restrictions, and transactional audit behavior.
