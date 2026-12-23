-- +goose Up
-- M2.2 Operational Core. All records are period-bound and retain history.
CREATE SCHEMA IF NOT EXISTS operations;
COMMENT ON SCHEMA operations IS 'Period-bound Proker, committee, task, timeline, activity, and issue operations.';

CREATE TABLE operations.prokers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_id UUID NOT NULL REFERENCES organization.periods(id) ON DELETE RESTRICT,
    division_id UUID,
    code VARCHAR(40) NOT NULL,
    title VARCHAR(180) NOT NULL,
    purpose TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    starts_on DATE,
    ends_on DATE,
    status VARCHAR(16) NOT NULL DEFAULT 'draft',
    progress_percent SMALLINT NOT NULL DEFAULT 0,
    outcome TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT prokers_division_period_fk FOREIGN KEY (division_id, period_id)
        REFERENCES organization.divisions(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT prokers_code_nonempty CHECK (length(trim(code)) > 0),
    CONSTRAINT prokers_title_nonempty CHECK (length(trim(title)) > 0),
    CONSTRAINT prokers_status_check CHECK (status IN ('draft','planned','active','completed','cancelled')),
    CONSTRAINT prokers_progress_check CHECK (progress_percent BETWEEN 0 AND 100),
    CONSTRAINT prokers_date_range_check CHECK (ends_on IS NULL OR starts_on IS NULL OR ends_on >= starts_on),
    CONSTRAINT prokers_period_code_unique UNIQUE (period_id, code),
    CONSTRAINT prokers_id_period_unique UNIQUE (id, period_id)
);
CREATE INDEX prokers_period_status_idx ON operations.prokers(period_id, status, starts_on);
CREATE INDEX prokers_division_idx ON operations.prokers(division_id, status) WHERE division_id IS NOT NULL;

CREATE TABLE operations.proker_roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL,
    period_id UUID NOT NULL,
    membership_id UUID NOT NULL,
    role_code VARCHAR(32) NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ends_at TIMESTAMPTZ,
    assigned_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    ended_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    ended_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT proker_roles_proker_period_fk FOREIGN KEY (proker_id, period_id)
        REFERENCES operations.prokers(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT proker_roles_membership_period_fk FOREIGN KEY (membership_id, period_id)
        REFERENCES organization.memberships(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT proker_roles_code_check CHECK (role_code IN ('ketua_pelaksana','wakil_pelaksana','sekretaris_proker')),
    CONSTRAINT proker_roles_end_check CHECK (ends_at IS NULL OR ends_at >= starts_at),
    CONSTRAINT proker_roles_end_actor_check CHECK ((ends_at IS NULL AND ended_by IS NULL) OR (ends_at IS NOT NULL AND ended_by IS NOT NULL))
);
CREATE UNIQUE INDEX proker_roles_one_active_role_idx ON operations.proker_roles(proker_id, role_code) WHERE ends_at IS NULL;
CREATE INDEX proker_roles_membership_idx ON operations.proker_roles(membership_id, ends_at);

CREATE TABLE operations.committee_sections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL REFERENCES operations.prokers(id) ON DELETE RESTRICT,
    name VARCHAR(120) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT committee_sections_name_nonempty CHECK (length(trim(name)) > 0),
    CONSTRAINT committee_sections_proker_name_unique UNIQUE (proker_id, name),
    CONSTRAINT committee_sections_id_proker_unique UNIQUE (id, proker_id)
);

CREATE TABLE operations.committee_members (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL,
    period_id UUID NOT NULL,
    membership_id UUID NOT NULL,
    section_id UUID,
    role_label VARCHAR(100) NOT NULL DEFAULT 'Anggota',
    is_person_in_charge BOOLEAN NOT NULL DEFAULT FALSE,
    starts_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ends_at TIMESTAMPTZ,
    assigned_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT committee_members_proker_period_fk FOREIGN KEY (proker_id, period_id)
        REFERENCES operations.prokers(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT committee_members_membership_period_fk FOREIGN KEY (membership_id, period_id)
        REFERENCES organization.memberships(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT committee_members_section_proker_fk FOREIGN KEY (section_id, proker_id)
        REFERENCES operations.committee_sections(id, proker_id) ON DELETE RESTRICT,
    CONSTRAINT committee_members_role_nonempty CHECK (length(trim(role_label)) > 0),
    CONSTRAINT committee_members_end_check CHECK (ends_at IS NULL OR ends_at >= starts_at)
);
CREATE INDEX committee_members_proker_active_idx ON operations.committee_members(proker_id, section_id) WHERE ends_at IS NULL;
CREATE INDEX committee_members_membership_idx ON operations.committee_members(membership_id, ends_at);

CREATE TABLE operations.tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL,
    period_id UUID NOT NULL,
    title VARCHAR(180) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    assignee_membership_id UUID,
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    priority VARCHAR(12) NOT NULL DEFAULT 'normal',
    status VARCHAR(16) NOT NULL DEFAULT 'todo',
    progress_percent SMALLINT NOT NULL DEFAULT 0,
    due_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT tasks_proker_period_fk FOREIGN KEY (proker_id, period_id) REFERENCES operations.prokers(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT tasks_assignee_period_fk FOREIGN KEY (assignee_membership_id, period_id) REFERENCES organization.memberships(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT tasks_title_nonempty CHECK (length(trim(title)) > 0),
    CONSTRAINT tasks_priority_check CHECK (priority IN ('low','normal','high','urgent')),
    CONSTRAINT tasks_status_check CHECK (status IN ('todo','in_progress','blocked','done','cancelled')),
    CONSTRAINT tasks_progress_check CHECK (progress_percent BETWEEN 0 AND 100),
    CONSTRAINT tasks_completion_check CHECK ((status = 'done' AND completed_at IS NOT NULL) OR (status <> 'done' AND completed_at IS NULL))
);
CREATE INDEX tasks_proker_status_due_idx ON operations.tasks(proker_id, status, due_at);
CREATE INDEX tasks_assignee_idx ON operations.tasks(assignee_membership_id, status) WHERE assignee_membership_id IS NOT NULL;

CREATE TABLE operations.task_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id UUID NOT NULL REFERENCES operations.tasks(id) ON DELETE RESTRICT,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    event_type VARCHAR(32) NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    before_state JSONB,
    after_state JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT task_events_type_nonempty CHECK (length(trim(event_type)) > 0)
);
CREATE INDEX task_events_task_created_idx ON operations.task_events(task_id, created_at DESC);

CREATE TABLE operations.proker_milestones (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL REFERENCES operations.prokers(id) ON DELETE RESTRICT,
    title VARCHAR(180) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    due_on DATE,
    status VARCHAR(16) NOT NULL DEFAULT 'pending',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT proker_milestones_title_nonempty CHECK (length(trim(title)) > 0),
    CONSTRAINT proker_milestones_status_check CHECK (status IN ('pending','in_progress','done','cancelled')),
    CONSTRAINT proker_milestones_completion_check CHECK ((status = 'done' AND completed_at IS NOT NULL) OR (status <> 'done' AND completed_at IS NULL))
);
CREATE INDEX proker_milestones_due_idx ON operations.proker_milestones(proker_id, due_on, sort_order);

CREATE TABLE operations.milestone_dependencies (
    milestone_id UUID NOT NULL REFERENCES operations.proker_milestones(id) ON DELETE RESTRICT,
    depends_on_milestone_id UUID NOT NULL REFERENCES operations.proker_milestones(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (milestone_id, depends_on_milestone_id),
    CONSTRAINT milestone_dependencies_no_self CHECK (milestone_id <> depends_on_milestone_id)
);

CREATE TABLE operations.activities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL,
    period_id UUID NOT NULL,
    title VARCHAR(180) NOT NULL,
    concept TEXT NOT NULL DEFAULT '',
    starts_at TIMESTAMPTZ,
    ends_at TIMESTAMPTZ,
    venue TEXT NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'planned',
    readiness_percent SMALLINT NOT NULL DEFAULT 0,
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT activities_proker_period_fk FOREIGN KEY (proker_id, period_id) REFERENCES operations.prokers(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT activities_id_proker_unique UNIQUE (id, proker_id),
    CONSTRAINT activities_id_period_unique UNIQUE (id, period_id),
    CONSTRAINT activities_title_nonempty CHECK (length(trim(title)) > 0),
    CONSTRAINT activities_status_check CHECK (status IN ('planned','preparing','ready','running','completed','cancelled')),
    CONSTRAINT activities_readiness_check CHECK (readiness_percent BETWEEN 0 AND 100),
    CONSTRAINT activities_time_range_check CHECK (ends_at IS NULL OR starts_at IS NULL OR ends_at >= starts_at)
);
CREATE INDEX activities_proker_start_idx ON operations.activities(proker_id, starts_at);

CREATE TABLE operations.activity_needs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    activity_id UUID NOT NULL,
    period_id UUID NOT NULL,
    item_name VARCHAR(160) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    quantity NUMERIC(12,2),
    unit VARCHAR(32),
    status VARCHAR(16) NOT NULL DEFAULT 'needed',
    responsible_membership_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT activity_needs_activity_period_fk FOREIGN KEY (activity_id, period_id) REFERENCES operations.activities(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT activity_needs_responsible_period_fk FOREIGN KEY (responsible_membership_id, period_id) REFERENCES organization.memberships(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT activity_needs_name_nonempty CHECK (length(trim(item_name)) > 0),
    CONSTRAINT activity_needs_quantity_positive CHECK (quantity IS NULL OR quantity > 0),
    CONSTRAINT activity_needs_status_check CHECK (status IN ('needed','requested','available','fulfilled','cancelled'))
);
CREATE INDEX activity_needs_activity_status_idx ON operations.activity_needs(activity_id, status);

CREATE TABLE operations.issues (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL,
    period_id UUID NOT NULL,
    activity_id UUID,
    title VARCHAR(180) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    severity VARCHAR(12) NOT NULL DEFAULT 'medium',
    status VARCHAR(16) NOT NULL DEFAULT 'open',
    owner_membership_id UUID,
    follow_up TEXT NOT NULL DEFAULT '',
    reported_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT issues_proker_period_fk FOREIGN KEY (proker_id, period_id) REFERENCES operations.prokers(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT issues_activity_proker_fk FOREIGN KEY (activity_id, proker_id) REFERENCES operations.activities(id, proker_id) ON DELETE RESTRICT,
    CONSTRAINT issues_owner_period_fk FOREIGN KEY (owner_membership_id, period_id) REFERENCES organization.memberships(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT issues_title_nonempty CHECK (length(trim(title)) > 0),
    CONSTRAINT issues_severity_check CHECK (severity IN ('low','medium','high','critical')),
    CONSTRAINT issues_status_check CHECK (status IN ('open','in_progress','escalated','resolved','closed')),
    CONSTRAINT issues_resolution_check CHECK ((status IN ('resolved','closed') AND resolved_at IS NOT NULL) OR (status NOT IN ('resolved','closed') AND resolved_at IS NULL))
);
CREATE INDEX issues_proker_status_idx ON operations.issues(proker_id, status, severity);

-- Catalog only: no role_permissions are granted in this migration.
INSERT INTO access.permissions(permission_code, resource, action, description, is_delegable)
VALUES
 ('proker.read','proker','read','Read Proker records within server-resolved period/division scope.',FALSE),
 ('proker.create','proker','create','Create a Proker within an authorized period/division scope.',FALSE),
 ('proker.update','proker','update','Update an editable Proker within its persisted scope.',FALSE),
 ('proker.manage_roles','proker','manage_roles','Assign and end project-scoped Proker roles.',FALSE),
 ('committee.manage','committee','manage','Manage committee sections and membership within a Proker.',FALSE),
 ('task.read','task','read','Read tasks within the parent Proker scope.',FALSE),
 ('task.manage','task','manage','Create and update tasks within the parent Proker scope.',FALSE),
 ('activity.manage','activity','manage','Manage activities, rundown and needs within a Proker.',FALSE),
 ('issue.manage','issue','manage','Report and follow up issues within a Proker.',FALSE)
ON CONFLICT (permission_code) DO UPDATE SET
 resource=EXCLUDED.resource, action=EXCLUDED.action,
 description=EXCLUDED.description, is_delegable=FALSE;

-- +goose Down
DELETE FROM access.permissions p
WHERE p.permission_code IN ('proker.read','proker.create','proker.update','proker.manage_roles','committee.manage','task.read','task.manage','activity.manage','issue.manage')
AND NOT EXISTS (SELECT 1 FROM access.role_permissions rp WHERE rp.permission_id=p.id)
AND NOT EXISTS (SELECT 1 FROM access.delegation_permissions dp WHERE dp.permission_id=p.id);
DROP SCHEMA IF EXISTS operations CASCADE;
