-- +goose Up

-- Keep the immutable audit ledger consistent with the bounded PDF export API.
-- This is a database invariant as well as an application-level validation.
ALTER TABLE audit.delegation_export_events
    ADD CONSTRAINT delegation_export_result_count_limit_check
    CHECK (result_count <= 100);

-- +goose Down
ALTER TABLE audit.delegation_export_events
    DROP CONSTRAINT IF EXISTS delegation_export_result_count_limit_check;
