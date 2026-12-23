-- +goose Up
-- M2.4 third slice: append-only, period-scoped cashbook foundation.
-- Permission catalog only; no production role grants are created here.

CREATE TABLE finance.cashbook_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_id UUID NOT NULL REFERENCES organization.periods(id) ON DELETE RESTRICT,
    transaction_number BIGINT GENERATED ALWAYS AS IDENTITY,
    transaction_type VARCHAR(24) NOT NULL,
    direction VARCHAR(8) NOT NULL,
    amount BIGINT NOT NULL,
    currency_code VARCHAR(3) NOT NULL DEFAULT 'IDR',
    account_code VARCHAR(48) NOT NULL,
    category_code VARCHAR(48) NOT NULL,
    description TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    idempotency_key VARCHAR(120) NOT NULL,
    source_fund_request_id UUID,
    reverses_transaction_id UUID,
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT cashbook_type_check CHECK (transaction_type IN ('fund_disbursement','income','adjustment','reversal')),
    CONSTRAINT cashbook_direction_check CHECK (direction IN ('in','out')),
    CONSTRAINT cashbook_amount_check CHECK (amount > 0),
    CONSTRAINT cashbook_currency_check CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT cashbook_account_check CHECK (length(trim(account_code)) BETWEEN 1 AND 48),
    CONSTRAINT cashbook_category_check CHECK (length(trim(category_code)) BETWEEN 1 AND 48),
    CONSTRAINT cashbook_description_check CHECK (length(trim(description)) BETWEEN 1 AND 2000),
    CONSTRAINT cashbook_idempotency_check CHECK (length(trim(idempotency_key)) BETWEEN 1 AND 120),
    CONSTRAINT cashbook_source_shape_check CHECK (
      (transaction_type='fund_disbursement' AND direction='out' AND source_fund_request_id IS NOT NULL AND reverses_transaction_id IS NULL)
      OR (transaction_type='income' AND direction='in' AND source_fund_request_id IS NULL AND reverses_transaction_id IS NULL)
      OR (transaction_type='adjustment' AND reverses_transaction_id IS NULL AND source_fund_request_id IS NULL)
      OR (transaction_type='reversal' AND reverses_transaction_id IS NOT NULL AND source_fund_request_id IS NULL)
    ),
    CONSTRAINT cashbook_period_id_unique UNIQUE (id,period_id),
    CONSTRAINT cashbook_reversal_period_fk FOREIGN KEY (reverses_transaction_id,period_id)
      REFERENCES finance.cashbook_transactions(id,period_id) ON DELETE RESTRICT,
    CONSTRAINT cashbook_fund_request_fk FOREIGN KEY (source_fund_request_id,period_id)
      REFERENCES finance.fund_requests(id,period_id) ON DELETE RESTRICT,
    CONSTRAINT cashbook_idempotency_unique UNIQUE (period_id,idempotency_key),
    CONSTRAINT cashbook_source_request_unique UNIQUE (source_fund_request_id),
    CONSTRAINT cashbook_single_reversal_unique UNIQUE (reverses_transaction_id)
);
CREATE INDEX cashbook_period_occurred_idx
  ON finance.cashbook_transactions(period_id,occurred_at DESC,transaction_number DESC);
CREATE INDEX cashbook_period_type_idx
  ON finance.cashbook_transactions(period_id,transaction_type,occurred_at DESC);

-- A disbursement can be posted exactly once, and only after the request has
-- completed approval, verification, and evidence checks in the fund workflow.
-- Corrections are separate reversal/adjustment rows, never updates/deletes.
-- +goose StatementBegin
CREATE FUNCTION finance.guard_cashbook_transaction()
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

-- +goose StatementBegin
CREATE FUNCTION finance.reject_cashbook_mutation()
RETURNS trigger LANGUAGE plpgsql AS $cashbook_reject$
BEGIN
  RAISE EXCEPTION 'cashbook history is append-only';
END;
$cashbook_reject$;
-- +goose StatementEnd

CREATE TRIGGER cashbook_insert_guard
BEFORE INSERT OR UPDATE OR DELETE ON finance.cashbook_transactions
FOR EACH ROW EXECUTE FUNCTION finance.guard_cashbook_transaction();
CREATE TRIGGER cashbook_no_truncate
BEFORE TRUNCATE ON finance.cashbook_transactions
FOR EACH STATEMENT EXECUTE FUNCTION finance.reject_cashbook_mutation();

INSERT INTO access.permissions(permission_code,resource,action,description,is_delegable)
VALUES
 ('finance.cashbook.read','finance_cashbook','read','Read period-scoped cashbook and running balance.',FALSE),
 ('finance.cashbook.post','finance_cashbook','post','Post period-scoped cashbook transactions.',FALSE),
 ('finance.cashbook.adjust','finance_cashbook','adjust','Create auditable cashbook adjustments and reversals.',FALSE)
ON CONFLICT (permission_code) DO UPDATE SET
 resource=EXCLUDED.resource,action=EXCLUDED.action,
 description=EXCLUDED.description,is_delegable=FALSE;

-- +goose Down
-- +goose StatementBegin
DO $cashbook_rollback_guard$
BEGIN
  IF EXISTS (SELECT 1 FROM finance.cashbook_transactions) THEN
    RAISE EXCEPTION 'cannot roll back cashbook migration after financial history exists';
  END IF;
END;
$cashbook_rollback_guard$;
-- +goose StatementEnd

DELETE FROM access.permissions p
WHERE p.permission_code IN ('finance.cashbook.read','finance.cashbook.post','finance.cashbook.adjust')
AND NOT EXISTS (SELECT 1 FROM access.role_permissions rp WHERE rp.permission_id=p.id)
AND NOT EXISTS (SELECT 1 FROM access.delegation_permissions dp WHERE dp.permission_id=p.id);

DROP TRIGGER IF EXISTS cashbook_no_truncate ON finance.cashbook_transactions;
DROP TRIGGER IF EXISTS cashbook_insert_guard ON finance.cashbook_transactions;
DROP FUNCTION IF EXISTS finance.reject_cashbook_mutation();
DROP FUNCTION IF EXISTS finance.guard_cashbook_transaction();
DROP TABLE IF EXISTS finance.cashbook_transactions;
