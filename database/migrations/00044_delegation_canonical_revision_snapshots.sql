-- +goose Up
-- Delegation Stage B2b foundation: canonical snapshots and same-transaction
-- effective-state enforcement. Management remains disabled; no runtime grants.

ALTER TABLE access.delegation_events
    ADD COLUMN mutation_txid BIGINT NOT NULL DEFAULT txid_current();

-- Canonical state includes revoked_at so a terminal revocation snapshot records
-- the database-authored timestamp. The permission codes are sorted for stable
-- JSONB equality.

