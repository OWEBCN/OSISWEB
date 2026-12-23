-- +goose Up
-- Task lifecycle history is append-only; permissions remain catalog-only/default-deny.
CREATE TRIGGER task_events_immutable
BEFORE UPDATE OR DELETE ON operations.task_events
FOR EACH ROW EXECUTE FUNCTION operations.reject_immutable_history_mutation();

-- +goose Down
DROP TRIGGER IF EXISTS task_events_immutable ON operations.task_events;
