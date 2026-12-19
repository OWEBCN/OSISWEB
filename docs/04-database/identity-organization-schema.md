# Identity & Organization Database Schema

**Status:** Implementation baseline for local development
**Migration:** `00002_create_identity_organization_tables.sql`

## Scope

This migration establishes the first application tables for Identity and Organization. It does not create application roles, permissions, role assignments, delegation records, audit event tables, member contact profiles, or business workflows. Those remain separate migrations after their designs are reconciled.

## Identity tables

### `identity.users`

Application login accounts. Usernames are normalized to lowercase and constrained to 3–64 characters using letters, digits, dot, underscore, and hyphen. Passwords are stored as encoded password hashes, never plaintext. Account status is one of `pending`, `active`, `locked`, or `disabled`.

The nullable `member_id` has a unique index, allowing an account to be linked to zero or one member. Organization position and application role are deliberately not stored in this table.

### `identity.sessions`

Stores a SHA-256 token hash (32 bytes), not the raw session token. Idle expiration and absolute expiration are stored separately to support the 24-hour inactivity policy and 30-day absolute maximum. Revocation is represented by `revoked_at`.

### `identity.mfa_factors`

Stores encrypted TOTP secret material in `secret_ciphertext`. Encryption/decryption and key management remain application responsibilities. A user can have only one confirmed, non-disabled TOTP factor at a time.

### `identity.mfa_recovery_codes`

Stores recovery-code hashes only. A recovery code is considered used when `used_at` is set. Plain recovery codes must only be shown once when generated and must never be written to logs.

## Organization tables

### `organization.periods`

Stores organization periods with `draft`, `active`, or `archived` status. A partial unique index allows at most one active period at a time.

### `organization.divisions`

Stores divisions within a period. Division codes are unique inside a period.

### `organization.positions`

Stores organization positions within a period. A position is not an application role or permission.

### `organization.members`

Stores the minimum member identity record: optional member number, full name, and lifecycle status (`active`, `inactive`, `alumni`, `removed`). Personal contact fields are intentionally excluded until their requirements and access policy are finalized.

### `organization.memberships`

Connects a member to a period and preserves history. A member can have at most one membership record per period.

### `organization.member_appointments`

Connects a period membership to a position and optional division. Composite foreign keys enforce that the membership, division, and position belong to the same period. The model supports historical appointments and does not yet impose an unresolved single-position restriction.

## Design constraints

- Primary keys use UUID.
- Time values use `TIMESTAMPTZ`; organizational date ranges use `DATE`.
- Application roles and organization positions remain separate concepts.
- User-to-member linkage is optional and unique.
- Session token hashes and recovery-code hashes are stored instead of raw secrets.
- MFA ciphertext encryption is performed by the application, not by PostgreSQL.
- No real member or login data should be inserted in the migration.
- Business tables and full audit schema remain out of scope for this migration.

## Local verification

```powershell
go run ./apps/api/cmd/migrate up
go run ./apps/api/cmd/migrate status
```

Do not edit this migration after applying it in a shared environment. Add a new migration for subsequent schema changes.
