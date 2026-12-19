# Audit Log Database Specification

**Status:** M1.4 design baseline — approved decisions  
**Target migration:** `00004_create_audit_log_table.sql`  
**Depends on:** identity and authorization schemas (migrations 00001–00003)

## 1. Purpose and scope

The audit log provides a traceable, append-only record of security-relevant activity and important organizational data changes. It supports accountability, incident investigation, and authorized review.

This document defines the database design and enforcement requirements. The database migration and writer service are implemented. HTTP request-context integration is in progress; authentication, domain-event integration, authorization-filtered audit reads, and exports are not yet implemented.

## 2. Events that must be audited

### 2.1 Important data changes

Record create, update, status transition, approval, rejection, revocation, and other material changes to important records, including (when those domains exist):

- Identity and account security settings.
- Role, permission, role assignment, and delegation changes.
- Organizational structure and membership changes.
- Proposal submission, review, approval, rejection, and cancellation.
- Finance records, disbursement, posting, and reversal.
- Changes to configuration that affect access or business rules.

### 2.2 Authentication and authorization events

Record at minimum:

- Successful and failed login attempts.
- MFA verification success and failure.
- Access denial caused by insufficient permission or scope.
- Invalid, expired, revoked, or out-of-scope delegation attempts.
- Failed proposal or transaction approval caused by authorization/business-rule enforcement.
- Viewing or exporting audit records.

Ordinary reads of non-sensitive data do not need to be recorded by this audit log. Sensitive-data access may be audited when required by the relevant domain policy.

## 3. Event record fields

The baseline event record should support these fields:

| Field | Purpose |
|---|---|
| `id` | Unique event identifier (UUID). |
| `occurred_at` | Event time, stored as `TIMESTAMPTZ`. |
| `actor_user_id` | User UUID; nullable for system or anonymous actors. |
| `actor_type` | One of `user`, `system`, or `anonymous`. |
| `actor_label` | Optional contextual label; never a replacement for a known user ID. |
| `action` | Stable action code such as `created`, `updated`, `approved`, `login_failed`, or `access_denied`. |
| `entity_type` | Logical resource type affected; nullable for events without a target record. |
| `entity_id` | Target record identifier; nullable when no specific record exists. |
| `outcome` | Result such as `success` or `failure`. |
| `reason_code` | Optional safe, machine-readable reason; do not store secrets or raw credentials. |
| `request_id` | Optional request correlation identifier. |
| `ip_address` | Optional source IP using PostgreSQL `INET`. |
| `user_agent` | Optional client user-agent string. |
| `before_data` | Allowlisted JSON snapshot before a change; nullable. |
| `after_data` | Allowlisted JSON snapshot after a change; nullable. |
| `metadata` | Optional allowlisted contextual metadata, not an unrestricted request dump. |

The exact SQL types, constraints, and indexes are to be finalized in migration 00004. Actor type and outcome must have database constraints. A user actor should reference `identity.users`; system and anonymous actors may have a null user ID. Avoid foreign-key delete behavior that would erase audit history; user deletion must not cascade into audit records.

## 4. Before/after data and allowlisting

Only explicitly approved fields may be written to `before_data` and `after_data`. New fields are excluded until reviewed and added to the allowlist.

Examples of potentially allowed values, subject to domain review:

- Proposal title and status.
- Activity name and status.
- Transaction amount and status.
- Organizational position or membership status.

Never record passwords, password hashes, access tokens, refresh tokens, session secrets, MFA shared secrets, recovery codes, API keys, or equivalent authentication secrets. Do not store unrestricted request bodies, headers, or arbitrary application objects. Sensitive personal information should be omitted or minimized unless a documented requirement justifies it.

## 5. Append-only protection

- Application-facing database roles must not have `UPDATE`, `DELETE`, or `TRUNCATE` privileges on the audit table.
- A database trigger must reject row-level `UPDATE` and `DELETE` as defense in depth.
- Application APIs must expose no edit or delete operation for audit records.
- Admin technical access does not include a feature or ordinary database privilege to rewrite audit history.
- Corrections are represented by a new event referencing the relevant prior event or entity; the original event remains unchanged.

PostgreSQL table owners and superusers can bypass or alter some protections. Production operations must therefore separate application roles from ownership, tightly restrict privileged database access, and monitor privileged maintenance. Append-only controls are not a claim that a database superuser is technically incapable of tampering.

## 6. Access policy

| Role | Read/export scope |
|---|---|
| Pembina | All organizational audit records. |
| Ketua | Organizational activity within the Ketua's authorized scope. |
| Wakil Ketua | Only the matching scope and authority of a valid delegation. |
| Secretary | Administrative records within the Secretary's authorized scope. |
| Treasurer | Financial records within the Treasurer's authorized scope. |
| Technical Admin | Technical/security operational records required for support; no edit/delete capability and no automatic unrestricted access to organizational audit content. |

The application must enforce these rules using RBAC + ABAC and default-deny. A user must not gain broader audit visibility merely by being able to access the audit screen. Every audit-log read and export must itself generate an audit event. Prevent infinite recursion by writing access events through a dedicated, controlled path that does not recursively audit its own insert.

## 7. Retention and export

- Retain audit records for at least five years.
- Deletion after the minimum retention period requires a documented procedure and Pembina approval.
- Create and verify a backup before any approved deletion.
- Audit records must remain searchable and exportable by authorized roles during the retention period.
- Retention cleanup must be a controlled operational process, not an ordinary application feature. Any cleanup must itself be recorded in a separate protected operational record.

The five-year period is the minimum policy baseline; applicable legal, school, or organizational requirements may require longer retention.

## 8. Indexing and query requirements

The migration should add indexes to support common investigations, such as:

- Event time (descending).
- Actor user ID with event time.
- Entity type and entity ID with event time.
- Action and outcome with event time.
- Request ID where present.

Avoid indexing large JSON payloads by default. Add specialized indexes only when demonstrated query needs justify their storage and write cost.

## 9. Implementation boundaries and acceptance criteria

Migration 00004 and its tests should verify:

1. The audit table and required constraints can be created after migrations 00001–00003.
2. User actor references are valid while system/anonymous events can use a null actor user ID.
3. Application database roles cannot update, delete, or truncate audit records.
4. Row-level update/delete attempts are rejected by the trigger.
5. The application writes only allowlisted before/after fields and never writes prohibited secrets.
6. Authorization checks enforce the access policy with default-deny and correct scope handling.
7. Audit reads and exports produce audit events without recursive logging.
8. Retention and approved cleanup procedures are documented and tested outside normal application CRUD.

## 10. Explicitly out of scope for this specification

- The final role/permission seed catalog.
- User-facing audit-log screens and export formats.
- Application event-writer implementation.
- Partitioning, archival storage, and automated retention jobs.
- Final operational procedures for privileged database maintenance.

These items require their own implementation or operational decisions. Do not treat them as completed by approval of this design.

## 11. Application request context baseline

The API's HTTP middleware assigns a server-generated UUID request ID and returns it in the `X-Request-ID` response header. It attaches the same ID, the direct network peer IP, and the request's user-agent to the request context so application handlers can construct audit events with `EventFromContext`.

Security boundaries:

- Caller-supplied `X-Request-ID` is not trusted; the server generates a fresh ID.
- `X-Forwarded-For` and `Forwarded` are ignored until an explicit trusted-proxy configuration exists. The recorded IP is the direct peer address.
- Requests without an authenticated actor are attributed as `anonymous`. Authentication middleware may attach a verified actor with `WithActor`; handlers must never derive actor identity from request parameters or headers.
- System-initiated work must explicitly attach a system actor before creating its event.
- User-agent and IP are contextual metadata, not identity or proof of user intent.
- The context helpers do not themselves write audit events. Business handlers must call the writer, preferably using the same database transaction as the business change.
- Never place credentials, cookies, authorization headers, request bodies, or MFA material in audit context.

This baseline does not imply that login, MFA, authorization, or business actions are already audited. Those integrations are separate acceptance items.
