-- +goose Up
-- Committee history must never associate an event with a member or section
-- belonging to a different Proker. The handler already scopes these writes;
-- enforce the same invariant at the database boundary as well.
ALTER TABLE operations.committee_members
    ADD CONSTRAINT committee_members_id_proker_unique
    UNIQUE (id, proker_id);

ALTER TABLE operations.committee_events
    ADD CONSTRAINT committee_events_member_proker_fk
    FOREIGN KEY (committee_member_id, proker_id)
    REFERENCES operations.committee_members (id, proker_id)
    ON DELETE RESTRICT;

ALTER TABLE operations.committee_events
    ADD CONSTRAINT committee_events_section_proker_fk
    FOREIGN KEY (section_id, proker_id)
    REFERENCES operations.committee_sections (id, proker_id)
    ON DELETE RESTRICT;


-- Proker role history carries both the parent Proker and the role row; bind
-- those identifiers together instead of relying on the writer to keep them aligned.
ALTER TABLE operations.proker_roles
    ADD CONSTRAINT proker_roles_id_proker_unique
    UNIQUE (id, proker_id);

ALTER TABLE operations.proker_role_events
    ADD CONSTRAINT proker_role_events_role_proker_fk
    FOREIGN KEY (proker_role_id, proker_id)
    REFERENCES operations.proker_roles (id, proker_id)
    ON DELETE RESTRICT;

-- +goose Down

ALTER TABLE operations.proker_role_events
    DROP CONSTRAINT IF EXISTS proker_role_events_role_proker_fk;

ALTER TABLE operations.proker_roles
    DROP CONSTRAINT IF EXISTS proker_roles_id_proker_unique;
ALTER TABLE operations.committee_events
    DROP CONSTRAINT IF EXISTS committee_events_section_proker_fk;

ALTER TABLE operations.committee_events
    DROP CONSTRAINT IF EXISTS committee_events_member_proker_fk;

ALTER TABLE operations.committee_members
    DROP CONSTRAINT IF EXISTS committee_members_id_proker_unique;
