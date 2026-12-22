-- +goose Up
-- New evidence must not invalidate a request after submission or leave a
-- previously "provided" request with a newer pending version. Lock the owning
-- request so evidence inserts serialize with fund-request state transitions.

-- +goose StatementBegin
CREATE FUNCTION finance.guard_fund_request_evidence_insert_lifecycle()
RETURNS trigger LANGUAGE plpgsql AS $evidence_insert_guard$
DECLARE
  request_status VARCHAR(24);
  request_evidence_status VARCHAR(24);
BEGIN
  SELECT status,evidence_status
    INTO request_status,request_evidence_status
    FROM finance.fund_requests
    WHERE id=NEW.fund_request_id AND period_id=NEW.period_id
    FOR UPDATE;

  IF NOT FOUND THEN
    RAISE EXCEPTION 'fund request for evidence does not exist in the selected period';
  END IF;

  IF request_status NOT IN ('draft','revision_required')
     OR request_evidence_status<>'waiting_for_evidence' THEN
    RAISE EXCEPTION 'new evidence may only be added to an editable fund request waiting for evidence';
  END IF;

  RETURN NEW;
END;
$evidence_insert_guard$;

CREATE TRIGGER fund_request_evidence_insert_lifecycle_guard
BEFORE INSERT ON finance.fund_request_evidence
FOR EACH ROW EXECUTE FUNCTION finance.guard_fund_request_evidence_insert_lifecycle();

CREATE TRIGGER fund_request_evidence_version_insert_lifecycle_guard
BEFORE INSERT ON finance.fund_request_evidence_versions
FOR EACH ROW EXECUTE FUNCTION finance.guard_fund_request_evidence_insert_lifecycle();
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER IF EXISTS fund_request_evidence_version_insert_lifecycle_guard
  ON finance.fund_request_evidence_versions;
DROP TRIGGER IF EXISTS fund_request_evidence_insert_lifecycle_guard
  ON finance.fund_request_evidence;
DROP FUNCTION IF EXISTS finance.guard_fund_request_evidence_insert_lifecycle();
