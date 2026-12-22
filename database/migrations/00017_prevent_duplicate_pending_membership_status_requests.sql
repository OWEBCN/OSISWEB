-- +goose Up

-- A membership may have only one unresolved membership-status transition.
-- This prevents competing requests from being approved against stale state.
CREATE UNIQUE INDEX member_change_requests_one_pending_membership_status_idx
    ON organization.member_change_requests (membership_id, period_id)
    WHERE requested_changes ? 'membership_status'
      AND status IN ('awaiting_approval', 'needs_revision');

-- +goose Down
DROP INDEX IF EXISTS organization.member_change_requests_one_pending_membership_status_idx;
