-- +goose Up

-- Routine administrative corrections (full_name/member_number) are directly
-- executable by their field-authorized officers. Preserve their audit trail
-- without fabricating a Pembina approval decision.
ALTER TABLE organization.member_change_requests
    DROP CONSTRAINT member_change_requests_status_check,
    ADD CONSTRAINT member_change_requests_status_check
        CHECK (status IN (
            'draft',
            'submitted',
            'needs_revision',
            'awaiting_approval',
            'approved',
            'rejected',
            'cancelled',
            'applied'
        )),
    DROP CONSTRAINT member_change_requests_applied_state_check,
    ADD CONSTRAINT member_change_requests_applied_state_check
        CHECK (applied_at IS NULL OR status IN ('approved', 'applied'));

ALTER TABLE organization.member_change_request_events
    DROP CONSTRAINT member_change_request_events_to_status_check,
    ADD CONSTRAINT member_change_request_events_to_status_check
        CHECK (to_status IN (
            'draft',
            'submitted',
            'needs_revision',
            'awaiting_approval',
            'approved',
            'rejected',
            'cancelled',
            'applied'
        ));

-- +goose Down
ALTER TABLE organization.member_change_request_events
    DROP CONSTRAINT member_change_request_events_to_status_check,
    ADD CONSTRAINT member_change_request_events_to_status_check
        CHECK (to_status IN (
            'draft',
            'submitted',
            'needs_revision',
            'awaiting_approval',
            'approved',
            'rejected',
            'cancelled'
        ));

ALTER TABLE organization.member_change_requests
    DROP CONSTRAINT member_change_requests_applied_state_check,
    ADD CONSTRAINT member_change_requests_applied_state_check
        CHECK (applied_at IS NULL OR status = 'approved'),
    DROP CONSTRAINT member_change_requests_status_check,
    ADD CONSTRAINT member_change_requests_status_check
        CHECK (status IN (
            'draft',
            'submitted',
            'needs_revision',
            'awaiting_approval',
            'approved',
            'rejected',
            'cancelled'
        ));
