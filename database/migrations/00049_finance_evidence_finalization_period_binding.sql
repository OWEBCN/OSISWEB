-- +goose Up
-- Bind a finalization lease to the writable-period window in which it was
-- acquired. A scanner result may finish after archival only for this exact
-- in-flight lease; a new finalization cannot start once the period is archived.
ALTER TABLE finance.fund_request_evidence_upload_sessions
  ADD COLUMN finalization_started_at TIMESTAMPTZ;

-- Legacy finalizing rows may have NULL here. They remain usable while their
-- period is writable, but cannot claim the post-archive in-flight exception.
-- +goose StatementBegin
CREATE FUNCTION finance.guard_evidence_finalization_period_binding()
RETURNS trigger
LANGUAGE plpgsql
AS $evidence_finalization_period_binding$
BEGIN
  IF NEW.state='finalizing' THEN
    IF NEW.finalization_started_at IS NULL THEN
      RAISE EXCEPTION 'finalizing evidence upload session requires a period-bound start timestamp';
    END IF;
    IF OLD.state='finalizing'
       AND OLD.finalization_token=NEW.finalization_token
       AND NEW.finalization_started_at IS DISTINCT FROM OLD.finalization_started_at THEN
      RAISE EXCEPTION 'evidence finalization start timestamp is immutable for a lease';
    END IF;
  ELSIF NEW.finalization_started_at IS NOT NULL THEN
    RAISE EXCEPTION 'only finalizing evidence upload sessions may retain a start timestamp';
  END IF;
  RETURN NEW;
END;
$evidence_finalization_period_binding$;
-- +goose StatementEnd

CREATE TRIGGER evidence_upload_session_finalization_period_binding
BEFORE INSERT OR UPDATE ON finance.fund_request_evidence_upload_sessions
FOR EACH ROW EXECUTE FUNCTION finance.guard_evidence_finalization_period_binding();

-- +goose Down
DO $evidence_finalization_period_binding_rollback_guard$
BEGIN
  IF EXISTS (
    SELECT 1 FROM finance.fund_request_evidence_upload_sessions
    WHERE finalization_started_at IS NOT NULL
  ) THEN
    RAISE EXCEPTION 'cannot roll back period-bound evidence finalization history';
  END IF;
END;
$evidence_finalization_period_binding_rollback_guard$;

DROP TRIGGER IF EXISTS evidence_upload_session_finalization_period_binding
  ON finance.fund_request_evidence_upload_sessions;
DROP FUNCTION IF EXISTS finance.guard_evidence_finalization_period_binding();
ALTER TABLE finance.fund_request_evidence_upload_sessions
  DROP COLUMN IF EXISTS finalization_started_at;
