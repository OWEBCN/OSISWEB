-- +goose Up
CREATE SCHEMA IF NOT EXISTS identity;
CREATE SCHEMA IF NOT EXISTS organization;
CREATE SCHEMA IF NOT EXISTS access;
CREATE SCHEMA IF NOT EXISTS audit;

COMMENT ON SCHEMA identity IS 'User identities, credentials, sessions, and authentication factors.';
COMMENT ON SCHEMA organization IS 'Organization periods, divisions, positions, members, and memberships.';
COMMENT ON SCHEMA access IS 'Application roles, permissions, assignments, and delegations.';
COMMENT ON SCHEMA audit IS 'Append-only security and business audit records.';

-- +goose Down
-- Deliberately omit CASCADE: rollback must fail if later objects still depend on these schemas.
DROP SCHEMA IF EXISTS audit;
DROP SCHEMA IF EXISTS access;
DROP SCHEMA IF EXISTS organization;
DROP SCHEMA IF EXISTS identity;
