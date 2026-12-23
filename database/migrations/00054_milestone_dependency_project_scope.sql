-- +goose Up
-- A dependency edge is meaningful only when both milestones belong to the
-- same Proker. Persist the parent key and enforce both endpoints together.
ALTER TABLE operations.proker_milestones
    ADD CONSTRAINT proker_milestones_id_proker_unique
    UNIQUE (id, proker_id);

ALTER TABLE operations.milestone_dependencies
    ADD COLUMN proker_id UUID;

UPDATE operations.milestone_dependencies d
SET proker_id = m.proker_id
FROM operations.proker_milestones m
WHERE m.id = d.milestone_id;

ALTER TABLE operations.milestone_dependencies
    ALTER COLUMN proker_id SET NOT NULL;

ALTER TABLE operations.milestone_dependencies
    ADD CONSTRAINT milestone_dependencies_source_project_fk
    FOREIGN KEY (milestone_id, proker_id)
    REFERENCES operations.proker_milestones (id, proker_id)
    ON DELETE RESTRICT;

ALTER TABLE operations.milestone_dependencies
    ADD CONSTRAINT milestone_dependencies_target_project_fk
    FOREIGN KEY (depends_on_milestone_id, proker_id)
    REFERENCES operations.proker_milestones (id, proker_id)
    ON DELETE RESTRICT;

CREATE INDEX milestone_dependencies_project_active_idx
    ON operations.milestone_dependencies(proker_id, milestone_id, depends_on_milestone_id)
    WHERE removed_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS operations.milestone_dependencies_project_active_idx;

ALTER TABLE operations.milestone_dependencies
    DROP CONSTRAINT IF EXISTS milestone_dependencies_target_project_fk;

ALTER TABLE operations.milestone_dependencies
    DROP CONSTRAINT IF EXISTS milestone_dependencies_source_project_fk;

ALTER TABLE operations.milestone_dependencies
    DROP COLUMN IF EXISTS proker_id;

ALTER TABLE operations.proker_milestones
    DROP CONSTRAINT IF EXISTS proker_milestones_id_proker_unique;
