# M1.6.6 — Role Assignment HTTP API

## Routes

All routes require a valid __Host-oweb_session cookie and a trusted Origin/Referer enforced by the same exact-origin policy used by authentication.

| Method | Path | Purpose |
|---|---|---|
| POST | /api/v1/admin/role-assignments | Create a scoped role assignment |
| POST | /api/v1/admin/role-assignments/{assignmentID}/revoke | Revoke an existing assignment |

There is intentionally no listing endpoint. A separate read permission and privacy review are required before exposing assignment history.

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

For a division assignment, scope_type is division and both period_id and division_id are required. For a period assignment, division_id must be empty. Global/project assignments and protected Admin/Pembina roles remain unavailable through this API.

Successful creation returns 201 Created with assignment_id.

## Revoke request

    {
      "reason": "Documented reason for revoking this role."
    }

Successful revocation returns 204 No Content. The actor and reason are retained on the assignment history row.

## Security behavior

- Actor identity is derived exclusively from the authenticated server-side session cookie; request JSON cannot provide an actor ID.
- The exact-origin guard rejects untrusted browser origins. The API uses the existing CORS policy.
- Requests require application/json, reject unknown JSON fields, reject trailing JSON values, and are capped at 16 KiB.
- Accounts with must_change_password set are blocked until they change their password.
- The service checks `access.role_assignment.manage` in the requested scope inside its transaction. Revocation loads the assignment's persisted scope before checking permission. Migration `00010` grants this permission only to `ketua_osis`; the actor's active role assignment must cover the exact requested period/division scope. Admin and Wakil Ketua do not receive this permission. Technical Admin provisioning remains a separate workflow.
- The service validates target membership/appointment, rejects self-assignment/self-revocation, rejects overlapping active assignments, and blocks Admin/Pembina provisioning.
- Error messages do not reveal target account existence. No read/list endpoint is provided.

## Response status mapping

- 201 — assignment created.
- 204 — assignment revoked.
- 400 — malformed or invalid request.
- 401 — missing/invalid session.
- 403 — untrusted origin, missing permission, protected operation, or mandatory password change.
- 404 — assignment not found during revocation.
- 409 — overlapping assignment or already-revoked assignment.
- 503 — session, database, or authorization dependency unavailable.

## Verification

PostgreSQL integration tests cover authenticated creation and revocation, missing-session rejection, strict JSON parsing, and the mandatory password-change gate. The existing assignment-service integration tests cover scope validation and transactional audit behavior.
