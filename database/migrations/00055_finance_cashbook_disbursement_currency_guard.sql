-- +goose Up
-- Enforce that a Cashbook disbursement keeps the currency of its approved
-- budget revision, even when a writer bypasses the application handler.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION finance.guard_cashbook_transaction()
RETURNS trigger LANGUAGE plpgsql AS $cashbook_guard$
DECLARE
  request_status VARCHAR(24);
  request_amount BIGINT;
  request_currency VARCHAR(3);
  original_direction VARCHAR(8);
  original_amount BIGINT;
  original_currency VARCHAR(3);
BEGIN
  IF TG_OP <> 'INSERT' THEN
    RAISE EXCEPTION 'cashbook transactions are append-only';
  END IF;

  IF NEW.transaction_type='fund_disbursement' THEN
    SELECT fr.status,fr.requested_amount,br.currency_code
      INTO request_status,request_amount,request_currency
      FROM finance.fund_requests fr
      INNER JOIN finance.budget_revisions br
        ON br.id=fr.budget_revision_id AND br.period_id=fr.period_id
      WHERE fr.id=NEW.source_fund_request_id AND fr.period_id=NEW.period_id
      FOR UPDATE OF fr;
    IF request_status IS DISTINCT FROM 'disbursed'
       OR request_amount IS DISTINCT FROM NEW.amount
       OR request_currency IS DISTINCT FROM NEW.currency_code THEN
      RAISE EXCEPTION 'cashbook disbursement must match a completed fund request and its budget currency';
    END IF;
  END IF;

  IF NEW.transaction_type='reversal' THEN
    SELECT direction,amount,currency_code INTO original_direction,original_amount,original_currency
      FROM finance.cashbook_transactions
      WHERE id=NEW.reverses_transaction_id AND period_id=NEW.period_id
      FOR UPDATE;
    IF original_amount IS NULL
       OR NEW.amount<>original_amount
       OR NEW.currency_code<>original_currency
       OR NEW.direction<>(CASE WHEN original_direction='in' THEN 'out' ELSE 'in' END) THEN
      RAISE EXCEPTION 'cashbook reversal must exactly offset one original transaction';
    END IF;
  END IF;

  IF NEW.transaction_type='adjustment' AND NEW.direction NOT IN ('in','out') THEN
    RAISE EXCEPTION 'adjustment direction is required';
  END IF;

  RETURN NEW;
END;
$cashbook_guard$;
-- +goose StatementEnd

-- +goose Down
-- Restore the original trigger contract from migration 00034.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION finance.guard_cashbook_transaction()
RETURNS trigger LANGUAGE plpgsql AS $cashbook_guard$
DECLARE
  request_status VARCHAR(24);
  request_amount BIGINT;
  original_direction VARCHAR(8);
  original_amount BIGINT;
  original_currency VARCHAR(3);
BEGIN
  IF TG_OP <> 'INSERT' THEN
    RAISE EXCEPTION 'cashbook transactions are append-only';
  END IF;

  IF NEW.transaction_type='fund_disbursement' THEN
    SELECT status,requested_amount INTO request_status,request_amount
      FROM finance.fund_requests
      WHERE id=NEW.source_fund_request_id AND period_id=NEW.period_id
      FOR UPDATE;
    IF request_status IS DISTINCT FROM 'disbursed'
       OR request_amount IS DISTINCT FROM NEW.amount THEN
      RAISE EXCEPTION 'cashbook disbursement must match a completed fund request';
    END IF;
  END IF;

  IF NEW.transaction_type='reversal' THEN
    SELECT direction,amount,currency_code INTO original_direction,original_amount,original_currency
      FROM finance.cashbook_transactions
      WHERE id=NEW.reverses_transaction_id AND period_id=NEW.period_id
      FOR UPDATE;
    IF original_amount IS NULL
       OR NEW.amount<>original_amount
       OR NEW.currency_code<>original_currency
       OR NEW.direction<>(CASE WHEN original_direction='in' THEN 'out' ELSE 'in' END) THEN
      RAISE EXCEPTION 'cashbook reversal must exactly offset one original transaction';
    END IF;
  END IF;

  IF NEW.transaction_type='adjustment' AND NEW.direction NOT IN ('in','out') THEN
    RAISE EXCEPTION 'adjustment direction is required';
  END IF;

  RETURN NEW;
END;
$cashbook_guard$;
-- +goose StatementEnd
