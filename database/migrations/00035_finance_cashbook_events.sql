-- +goose Up
-- M2.4 fourth slice: immutable, transaction-scoped cashbook history.
-- Every ledger insert receives a history event in the same database transaction.

CREATE TABLE finance.cashbook_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id UUID NOT NULL,
    period_id UUID NOT NULL REFERENCES organization.periods(id) ON DELETE RESTRICT,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    event_type VARCHAR(24) NOT NULL,
    after_state JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT cashbook_event_type_check CHECK (event_type IN ('posted','reversed')),
    CONSTRAINT cashbook_event_state_check CHECK (jsonb_typeof(after_state)='object'),
    CONSTRAINT cashbook_event_transaction_fk
      FOREIGN KEY (transaction_id,period_id)
      REFERENCES finance.cashbook_transactions(id,period_id) ON DELETE RESTRICT,
    CONSTRAINT cashbook_event_once UNIQUE (transaction_id)
);
CREATE INDEX cashbook_events_period_transaction_idx
  ON finance.cashbook_events(period_id,transaction_id,created_at DESC);

-- The event is generated from the inserted ledger row. Clients cannot supply
-- a different snapshot or omit the history record.
-- +goose StatementBegin
CREATE FUNCTION finance.record_cashbook_event()
RETURNS trigger LANGUAGE plpgsql AS $cashbook_event$
BEGIN
  INSERT INTO finance.cashbook_events(
    transaction_id,period_id,actor_user_id,event_type,after_state
  ) VALUES (
    NEW.id,
    NEW.period_id,
    NEW.created_by,
    CASE WHEN NEW.transaction_type='reversal' THEN 'reversed' ELSE 'posted' END,
    jsonb_build_object(
      'transaction_number',NEW.transaction_number::text,
      'transaction_type',NEW.transaction_type,
      'direction',NEW.direction,
      'amount',NEW.amount::text,
      'currency_code',NEW.currency_code,
      'account_code',NEW.account_code,
      'category_code',NEW.category_code,
      'description',NEW.description,
      'occurred_at',NEW.occurred_at,
      'source_fund_request_id',NEW.source_fund_request_id,
      'reverses_transaction_id',NEW.reverses_transaction_id
    )
  );
  RETURN NEW;
END;
$cashbook_event$;
-- +goose StatementEnd

-- Reuse the cashbook's append-only rejection function for event history.
CREATE TRIGGER cashbook_event_record_insert
AFTER INSERT ON finance.cashbook_transactions
FOR EACH ROW EXECUTE FUNCTION finance.record_cashbook_event();
CREATE TRIGGER cashbook_events_no_update_delete
BEFORE UPDATE OR DELETE ON finance.cashbook_events
FOR EACH ROW EXECUTE FUNCTION finance.reject_cashbook_mutation();
CREATE TRIGGER cashbook_events_no_truncate
BEFORE TRUNCATE ON finance.cashbook_events
FOR EACH STATEMENT EXECUTE FUNCTION finance.reject_cashbook_mutation();

-- +goose Down
-- +goose StatementBegin
DO $cashbook_event_rollback_guard$
BEGIN
  IF EXISTS (SELECT 1 FROM finance.cashbook_events) THEN
    RAISE EXCEPTION 'cannot roll back cashbook event history after ledger history exists';
  END IF;
END;
$cashbook_event_rollback_guard$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS cashbook_events_no_truncate ON finance.cashbook_events;
DROP TRIGGER IF EXISTS cashbook_events_no_update_delete ON finance.cashbook_events;
DROP TRIGGER IF EXISTS cashbook_event_record_insert ON finance.cashbook_transactions;
DROP FUNCTION IF EXISTS finance.record_cashbook_event();
DROP TABLE IF EXISTS finance.cashbook_events;
