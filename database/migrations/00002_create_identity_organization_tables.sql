-- +goose Up
-- Identity credentials and sessions
CREATE TABLE organization.periods (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_code VARCHAR(32) NOT NULL,
    name VARCHAR(120) NOT NULL,
    starts_on DATE NOT NULL,
    ends_on DATE,
    status VARCHAR(16) NOT NULL DEFAULT 'draft',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT periods_code_nonempty CHECK (length(trim(period_code)) > 0),
    CONSTRAINT periods_name_nonempty CHECK (length(trim(name)) > 0),
    CONSTRAINT periods_status_check CHECK (status IN ('draft', 'active', 'archived')),
    CONSTRAINT periods_date_range_check CHECK (ends_on IS NULL OR ends_on >= starts_on),
    CONSTRAINT periods_id_period_unique UNIQUE (id)
);

CREATE UNIQUE INDEX periods_one_active_idx
    ON organization.periods (status)
    WHERE status = 'active';

CREATE TABLE organization.divisions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_id UUID NOT NULL REFERENCES organization.periods (id) ON DELETE RESTRICT,
    division_code VARCHAR(32) NOT NULL,
    name VARCHAR(120) NOT NULL,
    description TEXT,
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT divisions_code_nonempty CHECK (length(trim(division_code)) > 0),
    CONSTRAINT divisions_name_nonempty CHECK (length(trim(name)) > 0),
    CONSTRAINT divisions_status_check CHECK (status IN ('active', 'inactive')),
    CONSTRAINT divisions_period_code_unique UNIQUE (period_id, division_code),
    CONSTRAINT divisions_id_period_unique UNIQUE (id, period_id)
);

CREATE TABLE organization.positions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_id UUID NOT NULL REFERENCES organization.periods (id) ON DELETE RESTRICT,
    position_code VARCHAR(32) NOT NULL,
    name VARCHAR(120) NOT NULL,
    description TEXT,
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT positions_code_nonempty CHECK (length(trim(position_code)) > 0),
    CONSTRAINT positions_name_nonempty CHECK (length(trim(name)) > 0),
    CONSTRAINT positions_status_check CHECK (status IN ('active', 'inactive')),
    CONSTRAINT positions_period_code_unique UNIQUE (period_id, position_code),
    CONSTRAINT positions_id_period_unique UNIQUE (id, period_id)
);

CREATE TABLE organization.members (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    member_number VARCHAR(50),
    full_name VARCHAR(160) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    joined_at DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT members_name_nonempty CHECK (length(trim(full_name)) > 0),
    CONSTRAINT members_status_check CHECK (status IN ('active', 'inactive', 'alumni', 'removed'))
);

CREATE INDEX members_member_number_idx
    ON organization.members (member_number)
    WHERE member_number IS NOT NULL;

CREATE INDEX members_full_name_idx
    ON organization.members (full_name);

CREATE TABLE organization.memberships (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    member_id UUID NOT NULL REFERENCES organization.members (id) ON DELETE RESTRICT,
    period_id UUID NOT NULL REFERENCES organization.periods (id) ON DELETE RESTRICT,
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    starts_on DATE,
    ends_on DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT memberships_status_check CHECK (status IN ('active', 'inactive', 'completed')),
    CONSTRAINT memberships_date_range_check CHECK (
        starts_on IS NULL OR ends_on IS NULL OR ends_on >= starts_on
    ),
    CONSTRAINT memberships_member_period_unique UNIQUE (member_id, period_id),
    CONSTRAINT memberships_id_period_unique UNIQUE (id, period_id)
);

CREATE INDEX memberships_period_status_idx
    ON organization.memberships (period_id, status);

CREATE TABLE organization.member_appointments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    membership_id UUID NOT NULL,
    period_id UUID NOT NULL,
    division_id UUID,
    position_id UUID NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    starts_on DATE,
    ends_on DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT member_appointments_membership_period_fk
        FOREIGN KEY (membership_id, period_id)
        REFERENCES organization.memberships (id, period_id)
        ON DELETE RESTRICT,
    CONSTRAINT member_appointments_division_period_fk
        FOREIGN KEY (division_id, period_id)
        REFERENCES organization.divisions (id, period_id)
        ON DELETE RESTRICT,
    CONSTRAINT member_appointments_position_period_fk
        FOREIGN KEY (position_id, period_id)
        REFERENCES organization.positions (id, period_id)
        ON DELETE RESTRICT,
    CONSTRAINT member_appointments_status_check CHECK (status IN ('active', 'ended', 'cancelled')),
    CONSTRAINT member_appointments_date_range_check CHECK (
        starts_on IS NULL OR ends_on IS NULL OR ends_on >= starts_on
    )
);

CREATE INDEX member_appointments_membership_status_idx
    ON organization.member_appointments (membership_id, status);

CREATE INDEX member_appointments_division_idx
    ON organization.member_appointments (division_id)
    WHERE division_id IS NOT NULL;

-- User accounts remain separate from organization roles and positions.
CREATE TABLE identity.users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    member_id UUID,
    username VARCHAR(64) NOT NULL,
    password_hash TEXT NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'pending',
    must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
    password_changed_at TIMESTAMPTZ,
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT users_username_format CHECK (
        username = lower(username)
        AND username ~ '^[a-z0-9][a-z0-9._-]{2,63}$'
    ),
    CONSTRAINT users_password_hash_nonempty CHECK (length(trim(password_hash)) > 0),
    CONSTRAINT users_status_check CHECK (status IN ('pending', 'active', 'locked', 'disabled')),
    CONSTRAINT users_member_fk
        FOREIGN KEY (member_id)
        REFERENCES organization.members (id)
        ON DELETE RESTRICT
);

CREATE UNIQUE INDEX users_username_unique_idx
    ON identity.users (username);

CREATE UNIQUE INDEX users_member_unique_idx
    ON identity.users (member_id)
    WHERE member_id IS NOT NULL;

CREATE TABLE identity.sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
    token_hash BYTEA NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    idle_expires_at TIMESTAMPTZ NOT NULL,
    absolute_expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    user_agent TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT sessions_token_hash_length CHECK (octet_length(token_hash) = 32),
    CONSTRAINT sessions_expiry_order_check CHECK (
        idle_expires_at <= absolute_expires_at
        AND absolute_expires_at > created_at
    ),
    CONSTRAINT sessions_token_hash_unique UNIQUE (token_hash)
);

CREATE INDEX sessions_user_active_idx
    ON identity.sessions (user_id, idle_expires_at)
    WHERE revoked_at IS NULL;

CREATE TABLE identity.mfa_factors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
    factor_type VARCHAR(16) NOT NULL DEFAULT 'totp',
    secret_ciphertext BYTEA NOT NULL,
    confirmed_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    disabled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT mfa_factors_type_check CHECK (factor_type = 'totp'),
    CONSTRAINT mfa_factors_ciphertext_nonempty CHECK (octet_length(secret_ciphertext) > 0)
);

CREATE UNIQUE INDEX mfa_factors_one_confirmed_active_idx
    ON identity.mfa_factors (user_id)
    WHERE confirmed_at IS NOT NULL AND disabled_at IS NULL;

CREATE TABLE identity.mfa_recovery_codes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    factor_id UUID NOT NULL REFERENCES identity.mfa_factors (id) ON DELETE CASCADE,
    code_hash BYTEA NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT mfa_recovery_code_hash_length CHECK (octet_length(code_hash) = 32),
    CONSTRAINT mfa_recovery_codes_factor_hash_unique UNIQUE (factor_id, code_hash)
);

CREATE INDEX mfa_recovery_codes_unused_idx
    ON identity.mfa_recovery_codes (factor_id)
    WHERE used_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS identity.mfa_recovery_codes;
DROP TABLE IF EXISTS identity.mfa_factors;
DROP TABLE IF EXISTS identity.sessions;
DROP TABLE IF EXISTS identity.users;
DROP TABLE IF EXISTS organization.member_appointments;
DROP TABLE IF EXISTS organization.memberships;
DROP TABLE IF EXISTS organization.members;
DROP TABLE IF EXISTS organization.positions;
DROP TABLE IF EXISTS organization.divisions;
DROP TABLE IF EXISTS organization.periods;
