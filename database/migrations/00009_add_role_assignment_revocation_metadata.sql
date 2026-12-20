-- +goose Up

ALTER TABLE access.user_role_assignments
    ADD COLUMN revoked_by UUID REFERENCES identity.users (id) ON DELETE RESTRICT,
    ADD COLUMN revocation_reason TEXT;

-- Legacy rows that were revoked before this migration may have no actor/reason.
-- New revocation-service writes always populate both fields together.
ALTER TABLE access.user_role_assignments
    ADD CONSTRAINT user_role_assignments_revocation_pair_check CHECK (
        (revoked_by IS NULL AND revocation_reason IS NULL)
        OR (
            revoked_by IS NOT NULL
            AND length(trim(revocation_reason)) BETWEEN 10 AND 500
        )
    ),
    ADD CONSTRAINT user_role_assignments_revocation_state_check CHECK (
        revoked_at IS NOT NULL OR revoked_by IS NULL
    );

CREATE INDEX user_role_assignments_revoked_by_idx
    ON access.user_role_assignments (revoked_by, revoked_at)
    WHERE revoked_at IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS access.user_role_assignments_revoked_by_idx;
ALTER TABLE access.user_role_assignments
    DROP CONSTRAINT IF EXISTS user_role_assignments_revocation_state_check,
    DROP CONSTRAINT IF EXISTS user_role_assignments_revocation_pair_check,
    DROP COLUMN IF EXISTS revocation_reason,
    DROP COLUMN IF EXISTS revoked_by;
