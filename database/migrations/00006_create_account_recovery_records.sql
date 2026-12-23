-- +goose Up

CREATE TABLE identity.account_recovery_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    operator_user_id UUID NOT NULL REFERENCES identity.users (id) ON DELETE RESTRICT,
    target_user_id UUID NOT NULL REFERENCES identity.users (id) ON DELETE RESTRICT,
    recovery_type VARCHAR(24) NOT NULL,
    verification_method VARCHAR(24) NOT NULL,
    reason TEXT NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'pending',
    expires_at TIMESTAMPTZ,
    reviewed_by_user_id UUID REFERENCES identity.users (id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    review_reason TEXT,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT account_recovery_distinct_users CHECK (operator_user_id <> target_user_id),
    CONSTRAINT account_recovery_type_check CHECK (recovery_type IN ('password_reset', 'mfa_reset')),
    CONSTRAINT account_recovery_method_check CHECK (
        verification_method IN ('in_person', 'phone', 'school_admin', 'other')
    ),
    CONSTRAINT account_recovery_reason_length CHECK (
        length(trim(reason)) BETWEEN 10 AND 500
    ),
    CONSTRAINT account_recovery_status_check CHECK (
        status IN ('pending', 'completed', 'rejected', 'expired')
    ),
    CONSTRAINT account_recovery_reviewer_distinct CHECK (
        reviewed_by_user_id IS NULL OR (
            reviewed_by_user_id <> operator_user_id
            AND reviewed_by_user_id <> target_user_id
        )
    ),
    CONSTRAINT account_recovery_review_reason_length CHECK (
        review_reason IS NULL OR length(trim(review_reason)) BETWEEN 10 AND 500
    ),
    CONSTRAINT account_recovery_state_check CHECK (
        (
            recovery_type = 'password_reset'
            AND status = 'completed'
            AND expires_at IS NULL
            AND reviewed_by_user_id IS NULL
            AND reviewed_at IS NULL
            AND review_reason IS NULL
            AND completed_at IS NOT NULL
        )
        OR
        (
            recovery_type = 'mfa_reset'
            AND status = 'pending'
            AND expires_at IS NOT NULL
            AND expires_at > created_at
            AND reviewed_by_user_id IS NULL
            AND reviewed_at IS NULL
            AND review_reason IS NULL
            AND completed_at IS NULL
        )
        OR
        (
            recovery_type = 'mfa_reset'
            AND status = 'completed'
            AND expires_at IS NOT NULL
            AND reviewed_by_user_id IS NOT NULL
            AND reviewed_at IS NOT NULL
            AND review_reason IS NOT NULL
            AND completed_at IS NOT NULL
        )
        OR
        (
            recovery_type = 'mfa_reset'
            AND status = 'rejected'
            AND expires_at IS NOT NULL
            AND reviewed_by_user_id IS NOT NULL
            AND reviewed_at IS NOT NULL
            AND review_reason IS NOT NULL
            AND completed_at IS NULL
        )
        OR
        (
            recovery_type = 'mfa_reset'
            AND status = 'expired'
            AND expires_at IS NOT NULL
            AND reviewed_by_user_id IS NULL
            AND reviewed_at IS NULL
            AND review_reason IS NULL
            AND completed_at IS NULL
        )
    )
);

CREATE INDEX account_recovery_target_created_idx
    ON identity.account_recovery_records (target_user_id, created_at DESC);
CREATE INDEX account_recovery_operator_created_idx
    ON identity.account_recovery_records (operator_user_id, created_at DESC);
CREATE INDEX account_recovery_status_expiry_idx
    ON identity.account_recovery_records (status, expires_at)
    WHERE status = 'pending';
CREATE UNIQUE INDEX account_recovery_one_pending_mfa_reset_idx
    ON identity.account_recovery_records (target_user_id)
    WHERE recovery_type = 'mfa_reset' AND status = 'pending';

-- +goose Down
DROP TABLE IF EXISTS identity.account_recovery_records;
