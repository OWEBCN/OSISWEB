-- +goose Up

-- A member change request is scoped to one concrete membership in one period.
-- requested_changes is a bounded change-set envelope; the API must enforce the
-- entity-specific field allowlist before accepting or applying any key.
CREATE TABLE organization.member_change_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    membership_id UUID NOT NULL,
    period_id UUID NOT NULL,
    submitted_by UUID NOT NULL REFERENCES identity.users (id) ON DELETE RESTRICT,
    requested_changes JSONB NOT NULL,
    reason TEXT NOT NULL,
    requires_approval BOOLEAN NOT NULL DEFAULT TRUE,
    status VARCHAR(24) NOT NULL DEFAULT 'draft',
    decision_by UUID REFERENCES identity.users (id) ON DELETE RESTRICT,
    decision_reason TEXT,
    submitted_at TIMESTAMPTZ,
    decided_at TIMESTAMPTZ,
    applied_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT member_change_requests_membership_period_fk
        FOREIGN KEY (membership_id, period_id)
        REFERENCES organization.memberships (id, period_id) ON DELETE RESTRICT,
    CONSTRAINT member_change_requests_changes_object_check
        CHECK (
            jsonb_typeof(requested_changes) = 'object'
            AND requested_changes <> '{}'::jsonb
            AND octet_length(requested_changes::text) <= 16384
        ),
    CONSTRAINT member_change_requests_reason_check
        CHECK (length(trim(reason)) BETWEEN 10 AND 500),
    CONSTRAINT member_change_requests_status_check
        CHECK (status IN (
            'draft',
            'submitted',
            'needs_revision',
            'awaiting_approval',
            'approved',
            'rejected',
            'cancelled'
        )),
    CONSTRAINT member_change_requests_decision_pair_check
        CHECK (
            (decision_by IS NULL AND decided_at IS NULL)
            OR (decision_by IS NOT NULL AND decided_at IS NOT NULL)
        ),
    CONSTRAINT member_change_requests_approval_separation_check
        CHECK (
            status <> 'approved'
            OR (decision_by IS NOT NULL AND decision_by <> submitted_by)
        ),
    CONSTRAINT member_change_requests_applied_state_check
        CHECK (applied_at IS NULL OR status = 'approved'),
    CONSTRAINT member_change_requests_cancelled_state_check
        CHECK (cancelled_at IS NULL OR status = 'cancelled')
);

CREATE INDEX member_change_requests_membership_created_idx
    ON organization.member_change_requests (membership_id, created_at DESC);
CREATE INDEX member_change_requests_period_status_created_idx
    ON organization.member_change_requests (period_id, status, created_at DESC);
CREATE INDEX member_change_requests_submitter_created_idx
    ON organization.member_change_requests (submitted_by, created_at DESC);

-- Immutable transition history is retained separately from the current request
-- snapshot. The service writes each event in the same transaction as a status
-- transition and, for an applied change, the member mutation and audit event.
CREATE TABLE organization.member_change_request_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id UUID NOT NULL REFERENCES organization.member_change_requests (id) ON DELETE RESTRICT,
    actor_user_id UUID NOT NULL REFERENCES identity.users (id) ON DELETE RESTRICT,
    event_type VARCHAR(32) NOT NULL,
    from_status VARCHAR(24),
    to_status VARCHAR(24) NOT NULL,
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT member_change_request_events_type_check
        CHECK (event_type IN (
            'created',
            'submitted',
            'revision_requested',
            'changes_updated',
            'resubmitted',
            'approved',
            'rejected',
            'cancelled',
            'applied'
        )),
    CONSTRAINT member_change_request_events_from_status_check
        CHECK (
            from_status IS NULL
            OR from_status IN (
                'draft',
                'submitted',
                'needs_revision',
                'awaiting_approval',
                'approved',
                'rejected',
                'cancelled'
            )
        ),
    CONSTRAINT member_change_request_events_to_status_check
        CHECK (to_status IN (
            'draft',
            'submitted',
            'needs_revision',
            'awaiting_approval',
            'approved',
            'rejected',
            'cancelled'
        )),
    CONSTRAINT member_change_request_events_reason_check
        CHECK (reason IS NULL OR length(trim(reason)) BETWEEN 10 AND 500)
);

CREATE INDEX member_change_request_events_request_created_idx
    ON organization.member_change_request_events (request_id, created_at, id);

-- History must be append-only, including against accidental application writes.
-- +goose StatementBegin
CREATE FUNCTION organization.reject_member_change_event_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'member change request events are append-only';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER member_change_request_events_no_update_delete
BEFORE UPDATE OR DELETE ON organization.member_change_request_events
FOR EACH ROW EXECUTE FUNCTION organization.reject_member_change_event_mutation();

CREATE TRIGGER member_change_request_events_no_truncate
BEFORE TRUNCATE ON organization.member_change_request_events
FOR EACH STATEMENT EXECUTE FUNCTION organization.reject_member_change_event_mutation();

REVOKE UPDATE, DELETE, TRUNCATE
    ON TABLE organization.member_change_request_events FROM PUBLIC;

-- +goose Down
DROP TRIGGER IF EXISTS member_change_request_events_no_truncate
    ON organization.member_change_request_events;
DROP TRIGGER IF EXISTS member_change_request_events_no_update_delete
    ON organization.member_change_request_events;
DROP FUNCTION IF EXISTS organization.reject_member_change_event_mutation();
DROP TABLE IF EXISTS organization.member_change_request_events;
DROP TABLE IF EXISTS organization.member_change_requests;
