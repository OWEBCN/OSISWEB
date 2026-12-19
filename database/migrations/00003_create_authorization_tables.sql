-- +goose Up
-- Authorization baseline: RBAC catalog, scoped assignments, and bounded delegation.

CREATE TABLE access.roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    role_code VARCHAR(64) NOT NULL UNIQUE,
    name VARCHAR(120) NOT NULL,
    description TEXT,
    is_system BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT roles_code_format CHECK (role_code ~ '^[a-z][a-z0-9_]*$'),
    CONSTRAINT roles_name_nonempty CHECK (length(trim(name)) > 0)
);

CREATE TABLE access.permissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    permission_code VARCHAR(120) NOT NULL UNIQUE,
    resource VARCHAR(80) NOT NULL,
    action VARCHAR(40) NOT NULL,
    description TEXT,
    is_delegable BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT permissions_code_format CHECK (permission_code ~ '^[a-z][a-z0-9_.:-]*$'),
    CONSTRAINT permissions_resource_nonempty CHECK (length(trim(resource)) > 0),
    CONSTRAINT permissions_action_nonempty CHECK (length(trim(action)) > 0),
    CONSTRAINT permissions_resource_action_unique UNIQUE (resource, action)
);

CREATE TABLE access.role_permissions (
    role_id UUID NOT NULL REFERENCES access.roles (id) ON DELETE RESTRICT,
    permission_id UUID NOT NULL REFERENCES access.permissions (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE access.user_role_assignments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES identity.users (id) ON DELETE RESTRICT,
    role_id UUID NOT NULL REFERENCES access.roles (id) ON DELETE RESTRICT,
    scope_type VARCHAR(16) NOT NULL DEFAULT 'global',
    period_id UUID,
    division_id UUID,
    -- Project scope is reserved until the project domain migration introduces its FK target.
    project_id UUID,
    starts_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ends_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    assigned_by UUID REFERENCES identity.users (id) ON DELETE RESTRICT,
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT user_role_assignments_scope_check CHECK (
        (scope_type = 'global' AND period_id IS NULL AND division_id IS NULL AND project_id IS NULL)
        OR (scope_type = 'period' AND period_id IS NOT NULL AND division_id IS NULL AND project_id IS NULL)
        OR (scope_type = 'division' AND period_id IS NOT NULL AND division_id IS NOT NULL AND project_id IS NULL)
        OR (scope_type = 'project' AND project_id IS NOT NULL AND period_id IS NULL AND division_id IS NULL)
    ),
    CONSTRAINT user_role_assignments_division_period_fk
        FOREIGN KEY (division_id, period_id)
        REFERENCES organization.divisions (id, period_id) ON DELETE RESTRICT,
    CONSTRAINT user_role_assignments_time_check CHECK (ends_at IS NULL OR ends_at > starts_at)
);

CREATE INDEX user_role_assignments_user_active_idx
    ON access.user_role_assignments (user_id, starts_at, ends_at)
    WHERE revoked_at IS NULL;

CREATE INDEX user_role_assignments_scope_idx
    ON access.user_role_assignments (scope_type, period_id, division_id, project_id);

CREATE TABLE access.delegations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    grantor_user_id UUID NOT NULL REFERENCES identity.users (id) ON DELETE RESTRICT,
    delegate_user_id UUID NOT NULL REFERENCES identity.users (id) ON DELETE RESTRICT,
    scope_type VARCHAR(16) NOT NULL,
    period_id UUID,
    division_id UUID,
    project_id UUID,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_by UUID NOT NULL REFERENCES identity.users (id) ON DELETE RESTRICT,
    reason TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT delegations_distinct_users CHECK (grantor_user_id <> delegate_user_id),
    CONSTRAINT delegations_scope_check CHECK (
        (scope_type = 'global' AND period_id IS NULL AND division_id IS NULL AND project_id IS NULL)
        OR (scope_type = 'period' AND period_id IS NOT NULL AND division_id IS NULL AND project_id IS NULL)
        OR (scope_type = 'division' AND period_id IS NOT NULL AND division_id IS NOT NULL AND project_id IS NULL)
        OR (scope_type = 'project' AND project_id IS NOT NULL AND period_id IS NULL AND division_id IS NULL)
    ),
    CONSTRAINT delegations_division_period_fk
        FOREIGN KEY (division_id, period_id)
        REFERENCES organization.divisions (id, period_id) ON DELETE RESTRICT,
    CONSTRAINT delegations_time_check CHECK (ends_at > starts_at),
    CONSTRAINT delegations_reason_nonempty CHECK (length(trim(reason)) > 0)
);

CREATE INDEX delegations_grantor_active_idx
    ON access.delegations (grantor_user_id, starts_at, ends_at)
    WHERE revoked_at IS NULL;

CREATE INDEX delegations_delegate_active_idx
    ON access.delegations (delegate_user_id, starts_at, ends_at)
    WHERE revoked_at IS NULL;

CREATE TABLE access.delegation_permissions (
    delegation_id UUID NOT NULL REFERENCES access.delegations (id) ON DELETE RESTRICT,
    permission_id UUID NOT NULL REFERENCES access.permissions (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (delegation_id, permission_id)
);

-- A delegation may only contain permissions explicitly marked delegable.
-- +goose StatementBegin
CREATE FUNCTION access.enforce_delegable_permission()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM access.permissions
        WHERE id = NEW.permission_id AND is_delegable = TRUE
    ) THEN
        RAISE EXCEPTION 'permission is not delegable';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER delegation_permissions_delegable_guard
BEFORE INSERT OR UPDATE OF permission_id ON access.delegation_permissions
FOR EACH ROW EXECUTE FUNCTION access.enforce_delegable_permission();

-- +goose Down
DROP TRIGGER IF EXISTS delegation_permissions_delegable_guard ON access.delegation_permissions;
DROP FUNCTION IF EXISTS access.enforce_delegable_permission();
DROP TABLE IF EXISTS access.delegation_permissions;
DROP TABLE IF EXISTS access.delegations;
DROP TABLE IF EXISTS access.user_role_assignments;
DROP TABLE IF EXISTS access.role_permissions;
DROP TABLE IF EXISTS access.permissions;
DROP TABLE IF EXISTS access.roles;
