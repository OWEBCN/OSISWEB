-- +goose Up

-- Short-lived, purpose-bound challenges are distinct from authenticated sessions.
CREATE TABLE identity.auth_challenges (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
    token_hash BYTEA NOT NULL,
    purpose VARCHAR(24) NOT NULL,
    attempts SMALLINT NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT auth_challenges_token_hash_length CHECK (octet_length(token_hash) = 32),
    CONSTRAINT auth_challenges_token_hash_unique UNIQUE (token_hash),
    CONSTRAINT auth_challenges_purpose_check CHECK (purpose IN ('login_mfa', 'mfa_enroll')),
    CONSTRAINT auth_challenges_attempts_check CHECK (attempts BETWEEN 0 AND 5),
    CONSTRAINT auth_challenges_expiry_check CHECK (expires_at > created_at)
);

CREATE INDEX auth_challenges_user_active_idx
    ON identity.auth_challenges (user_id, expires_at)
    WHERE consumed_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS identity.auth_challenges;
