-- +goose Up
-- Optional milestone start date enables honest, date-scaled timeline rendering.
ALTER TABLE operations.proker_milestones
    ADD COLUMN starts_on DATE;

ALTER TABLE operations.proker_milestones
    ADD CONSTRAINT proker_milestones_date_range_check
    CHECK (due_on IS NULL OR starts_on IS NULL OR due_on >= starts_on);

CREATE INDEX proker_milestones_timeline_idx
    ON operations.proker_milestones(proker_id, starts_on, due_on, sort_order);

-- +goose Down
DROP INDEX IF EXISTS operations.proker_milestones_timeline_idx;
ALTER TABLE operations.proker_milestones
    DROP CONSTRAINT IF EXISTS proker_milestones_date_range_check;
ALTER TABLE operations.proker_milestones
    DROP COLUMN IF EXISTS starts_on;
