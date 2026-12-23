-- +goose Up

-- Preserve immutable before/after snapshots for applied member mutations.
ALTER TABLE organization.member_change_request_events
    ADD COLUMN before_values JSONB,
    ADD COLUMN after_values JSONB;

ALTER TABLE organization.member_change_request_events
    DROP CONSTRAINT member_change_request_events_type_check,
    ADD CONSTRAINT member_change_request_events_type_check
        CHECK (event_type IN (
            'created',
            'submitted',
            'revision_requested',
            'resubmitted',
            'changes_updated',
            'approved',
            'rejected',
            'cancelled',
            'applied'
        )),
    ADD CONSTRAINT member_change_request_events_snapshot_pair_check
        CHECK (
            (before_values IS NULL AND after_values IS NULL)
            OR (
                jsonb_typeof(before_values) = 'object'
                AND jsonb_typeof(after_values) = 'object'
                AND octet_length(before_values::text) <= 16384
                AND octet_length(after_values::text) <= 16384
            )
        );

-- +goose Down
ALTER TABLE organization.member_change_request_events
    DROP CONSTRAINT member_change_request_events_snapshot_pair_check,
    DROP COLUMN after_values,
    DROP COLUMN before_values;

-- Keep the expanded event_type check: immutable history may already contain
-- 'changes_updated' events, and rollback must not invalidate retained history.
