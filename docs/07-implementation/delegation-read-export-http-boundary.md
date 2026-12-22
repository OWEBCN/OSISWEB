# Delegation history and export HTTP boundary

This implementation adds handler factories for the delegation history projection and PDF export service. The factories are intentionally not registered with the application router.

## Request boundary

- Both handlers authenticate through the existing server-session authenticator and derive the actor only from the authenticated principal.
- Query parameters are allowlisted. Duplicate values, unknown keys, invalid status values, malformed period IDs, invalid RFC3339 timestamps, inverted date ranges, and incomplete or malformed cursors are rejected.
- History pagination is bounded to the existing maximum page size and uses the existing (created_at, id) cursor.
- PDF export requires one explicit grant-period ID and accepts only status/date filters. It cannot accept a client-supplied actor or request ID.
- Export request IDs are generated server-side from cryptographically random bytes.

## HTTP methods

Both handler methods reject every HTTP method except GET and return `405 Method Not Allowed` with `Allow: GET`.

## Response boundary

- History JSON and PDF responses are private and non-cacheable, with nosniff.
- PDF bytes are returned only after the export service persists the successful export audit event.
- The download filename is checked against the exact server-generated period-scoped name.
- Internal database, renderer, and audit errors are not exposed to clients.

## Enablement gates

These factories are not route registration. Do not register them or grant access.delegation.manage until the production database trust-boundary inspection has passed and the remaining production enablement checklist is satisfied. Unicode font selection/provisioning and release evidence remain separate gates.

No production database, role, permission, storage, hosting, or notification-provider configuration is changed by this implementation.
