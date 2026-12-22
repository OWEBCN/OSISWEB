-- +goose Up
-- M2.4 first slice: versioned, period-scoped budget plans.
-- This migration adds catalog entries only; it does not grant any role new access.
CREATE SCHEMA IF NOT EXISTS finance;
COMMENT ON SCHEMA finance IS 'Private, period-scoped financial planning, transactions, ledger and archive records.';

CREATE TABLE finance.budget_plans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_id UUID NOT NULL REFERENCES organization.periods(id) ON DELETE RESTRICT,
    scope_type VARCHAR(16) NOT NULL,
    division_id UUID,
    proker_id UUID,
    plan_key VARCHAR(64) NOT NULL,
    title VARCHAR(180) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT budget_plans_scope_check CHECK (
      (scope_type='organization' AND division_id IS NULL AND proker_id IS NULL)
      OR (scope_type='division' AND division_id IS NOT NULL AND proker_id IS NULL)
      OR (scope_type='psdm' AND division_id IS NULL AND proker_id IS NULL)
      OR (scope_type='proker' AND division_id IS NULL AND proker_id IS NOT NULL)
    ),
    CONSTRAINT budget_plans_division_period_fk FOREIGN KEY (division_id,period_id)
      REFERENCES organization.divisions(id,period_id) ON DELETE RESTRICT,
    CONSTRAINT budget_plans_proker_period_fk FOREIGN KEY (proker_id,period_id)
      REFERENCES operations.prokers(id,period_id) ON DELETE RESTRICT,
    CONSTRAINT budget_plans_key_nonempty CHECK (length(trim(plan_key)) BETWEEN 1 AND 64),
    CONSTRAINT budget_plans_title_nonempty CHECK (length(trim(title)) BETWEEN 1 AND 180),
    CONSTRAINT budget_plans_id_period_unique UNIQUE (id,period_id)
);

CREATE UNIQUE INDEX budget_plans_org_key_unique
  ON finance.budget_plans(period_id,plan_key) WHERE scope_type='organization';
CREATE UNIQUE INDEX budget_plans_division_key_unique
  ON finance.budget_plans(period_id,division_id,plan_key) WHERE scope_type='division';
CREATE UNIQUE INDEX budget_plans_psdm_key_unique
  ON finance.budget_plans(period_id,plan_key) WHERE scope_type='psdm';
CREATE UNIQUE INDEX budget_plans_proker_key_unique
  ON finance.budget_plans(period_id,proker_id,plan_key) WHERE scope_type='proker';
CREATE INDEX budget_plans_period_scope_idx
  ON finance.budget_plans(period_id,scope_type,created_at DESC);

CREATE TABLE finance.budget_revisions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_plan_id UUID NOT NULL,
    period_id UUID NOT NULL,
    revision_number INTEGER NOT NULL,
    currency_code VARCHAR(3) NOT NULL DEFAULT 'IDR',
    status VARCHAR(24) NOT NULL DEFAULT 'draft',
    change_reason TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    submitted_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    submitted_at TIMESTAMPTZ,
    reviewed_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    decided_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    decided_at TIMESTAMPTZ,
    CONSTRAINT budget_revisions_plan_period_fk FOREIGN KEY (budget_plan_id,period_id)
      REFERENCES finance.budget_plans(id,period_id) ON DELETE RESTRICT,
    CONSTRAINT budget_revisions_number_positive CHECK (revision_number > 0),
    CONSTRAINT budget_revisions_currency_check CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT budget_revisions_status_check CHECK (status IN ('draft','submitted','revision_required','approved','rejected')),
    CONSTRAINT budget_revisions_submit_pair CHECK ((submitted_by IS NULL)=(submitted_at IS NULL)),
    CONSTRAINT budget_revisions_review_pair CHECK ((reviewed_by IS NULL)=(reviewed_at IS NULL)),
    CONSTRAINT budget_revisions_decision_pair CHECK ((decided_by IS NULL)=(decided_at IS NULL)),
    CONSTRAINT budget_revisions_unique UNIQUE (budget_plan_id,revision_number),
    CONSTRAINT budget_revisions_id_plan_period_unique UNIQUE (id,budget_plan_id,period_id)
);
CREATE INDEX budget_revisions_plan_history_idx
  ON finance.budget_revisions(budget_plan_id,revision_number DESC);
CREATE INDEX budget_revisions_period_status_idx
  ON finance.budget_revisions(period_id,status,created_at DESC);

CREATE TABLE finance.budget_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_revision_id UUID NOT NULL,
    budget_plan_id UUID NOT NULL,
    period_id UUID NOT NULL,
    line_key VARCHAR(64) NOT NULL,
    category_code VARCHAR(48) NOT NULL,
    description TEXT NOT NULL,
    planned_amount BIGINT NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT budget_lines_revision_fk FOREIGN KEY (budget_revision_id,budget_plan_id,period_id)
      REFERENCES finance.budget_revisions(id,budget_plan_id,period_id) ON DELETE RESTRICT,
    CONSTRAINT budget_lines_key_nonempty CHECK (length(trim(line_key)) BETWEEN 1 AND 64),
    CONSTRAINT budget_lines_category_nonempty CHECK (length(trim(category_code)) BETWEEN 1 AND 48),
    CONSTRAINT budget_lines_description_nonempty CHECK (length(trim(description)) > 0),
    CONSTRAINT budget_lines_amount_positive CHECK (planned_amount > 0),
    CONSTRAINT budget_lines_sort_order_check CHECK (sort_order BETWEEN 0 AND 1000000),
    CONSTRAINT budget_lines_revision_key_unique UNIQUE (budget_revision_id,line_key)
);
CREATE INDEX budget_lines_revision_order_idx
  ON finance.budget_lines(budget_revision_id,sort_order,line_key);

CREATE TABLE finance.budget_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_plan_id UUID NOT NULL,
    budget_revision_id UUID NOT NULL,
    period_id UUID NOT NULL,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    event_type VARCHAR(32) NOT NULL CHECK (event_type IN (
      'created','line_added','line_updated','line_removed','submitted',
      'revision_requested','reviewed','approved','rejected','revision_created'
    )),
    before_state JSONB,
    after_state JSONB NOT NULL CHECK (jsonb_typeof(after_state)='object'),
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT budget_events_revision_fk FOREIGN KEY (budget_revision_id,budget_plan_id,period_id)
      REFERENCES finance.budget_revisions(id,budget_plan_id,period_id) ON DELETE RESTRICT
);
CREATE INDEX budget_events_history_idx
  ON finance.budget_events(budget_plan_id,budget_revision_id,created_at,id);

-- Budget plan identity/scope is permanent; retain plans rather than deleting them.
-- +goose StatementBegin
CREATE FUNCTION finance.guard_budget_plan_identity()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='DELETE' THEN
    RAISE EXCEPTION 'budget plans are retained as financial history';
  END IF;
  IF NEW.id IS DISTINCT FROM OLD.id
     OR NEW.period_id IS DISTINCT FROM OLD.period_id
     OR NEW.scope_type IS DISTINCT FROM OLD.scope_type
     OR NEW.division_id IS DISTINCT FROM OLD.division_id
     OR NEW.proker_id IS DISTINCT FROM OLD.proker_id
     OR NEW.plan_key IS DISTINCT FROM OLD.plan_key
     OR NEW.created_by IS DISTINCT FROM OLD.created_by
     OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
    RAISE EXCEPTION 'budget plan identity and scope are immutable';
  END IF;
  RETURN NEW;
END;
$$;

CREATE FUNCTION finance.guard_budget_revision()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='DELETE' THEN
    RAISE EXCEPTION 'budget revisions are retained as financial history';
  END IF;

  IF NOT (
    (OLD.status='draft' AND NEW.status IN ('draft','submitted'))
    OR (OLD.status='submitted' AND NEW.status IN ('submitted','revision_required','approved','rejected'))
    OR (OLD.status='revision_required' AND NEW.status IN ('revision_required','submitted'))
    OR (OLD.status IN ('approved','rejected') AND NEW.status=OLD.status)
  ) THEN
    RAISE EXCEPTION 'invalid budget revision status transition';
  END IF;

  IF OLD.status NOT IN ('draft','revision_required') AND (
    NEW.budget_plan_id IS DISTINCT FROM OLD.budget_plan_id
    OR NEW.period_id IS DISTINCT FROM OLD.period_id
    OR NEW.revision_number IS DISTINCT FROM OLD.revision_number
    OR NEW.currency_code IS DISTINCT FROM OLD.currency_code
    OR NEW.change_reason IS DISTINCT FROM OLD.change_reason
    OR NEW.created_by IS DISTINCT FROM OLD.created_by
    OR NEW.created_at IS DISTINCT FROM OLD.created_at
  ) THEN
    RAISE EXCEPTION 'submitted budget revision content is immutable';
  END IF;

  IF NEW.status='submitted' AND NEW.status IS DISTINCT FROM OLD.status
     AND (NEW.submitted_by IS NULL OR NEW.submitted_at IS NULL) THEN
    RAISE EXCEPTION 'submitted budget revision requires submitter and timestamp';
  END IF;
  IF NEW.status='revision_required' AND NEW.status IS DISTINCT FROM OLD.status
     AND (NEW.reviewed_by IS NULL OR NEW.reviewed_at IS NULL) THEN
    RAISE EXCEPTION 'revision request requires reviewer and timestamp';
  END IF;
  IF NEW.status IN ('approved','rejected') AND NEW.status IS DISTINCT FROM OLD.status
     AND (NEW.reviewed_by IS NULL OR NEW.reviewed_at IS NULL OR NEW.decided_by IS NULL OR NEW.decided_at IS NULL) THEN
    RAISE EXCEPTION 'budget decision requires review and final decision metadata';
  END IF;

  -- Chair review is a separate, recorded step while the visible workflow
  -- status remains "submitted". It may be recorded exactly once per submission.
  IF NEW.reviewed_by IS DISTINCT FROM OLD.reviewed_by
     OR NEW.reviewed_at IS DISTINCT FROM OLD.reviewed_at THEN
    IF NOT (
      (OLD.status='submitted' AND NEW.status='submitted'
       AND OLD.reviewed_by IS NULL AND OLD.reviewed_at IS NULL
       AND NEW.reviewed_by IS NOT NULL AND NEW.reviewed_at IS NOT NULL)
      OR (OLD.status='submitted' AND NEW.status='revision_required'
       AND OLD.reviewed_by IS NULL AND OLD.reviewed_at IS NULL
       AND NEW.reviewed_by IS NOT NULL AND NEW.reviewed_at IS NOT NULL)
      OR (OLD.status='revision_required' AND NEW.status='submitted'
       AND NEW.reviewed_by IS NULL AND NEW.reviewed_at IS NULL)
    ) THEN
      RAISE EXCEPTION 'budget review metadata can only be recorded once per submission';
    END IF;
  END IF;

  IF NEW.submitted_by IS DISTINCT FROM OLD.submitted_by
     OR NEW.submitted_at IS DISTINCT FROM OLD.submitted_at THEN
    IF NOT (
      (NEW.status='submitted' AND NEW.status IS DISTINCT FROM OLD.status
       AND NEW.submitted_by IS NOT NULL AND NEW.submitted_at IS NOT NULL)
      OR (OLD.status='revision_required' AND NEW.status='submitted'
       AND NEW.submitted_by IS NOT NULL AND NEW.submitted_at IS NOT NULL
       AND NEW.reviewed_by IS NULL AND NEW.reviewed_at IS NULL)
    ) THEN
      RAISE EXCEPTION 'submission metadata can only change on initial submission or resubmission';
    END IF;
  END IF;

  IF NEW.decided_by IS DISTINCT FROM OLD.decided_by
     OR NEW.decided_at IS DISTINCT FROM OLD.decided_at THEN
    IF NOT (NEW.status IN ('approved','rejected') AND NEW.status IS DISTINCT FROM OLD.status
      AND NEW.decided_by IS NOT NULL AND NEW.decided_at IS NOT NULL) THEN
      RAISE EXCEPTION 'final decision metadata can only be recorded with a final decision';
    END IF;
  END IF;

  RETURN NEW;
END;
$$;

CREATE FUNCTION finance.guard_budget_line_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  revision_status VARCHAR(24);
  revision_id UUID;
BEGIN
  revision_id := CASE WHEN TG_OP='DELETE' THEN OLD.budget_revision_id ELSE NEW.budget_revision_id END;
  SELECT status INTO revision_status
    FROM finance.budget_revisions WHERE id=revision_id FOR UPDATE;
  IF revision_status IS NULL OR revision_status NOT IN ('draft','revision_required') THEN
    RAISE EXCEPTION 'budget lines can only change in editable revisions';
  END IF;
  IF TG_OP='UPDATE' AND (
    NEW.budget_revision_id IS DISTINCT FROM OLD.budget_revision_id
    OR NEW.budget_plan_id IS DISTINCT FROM OLD.budget_plan_id
    OR NEW.period_id IS DISTINCT FROM OLD.period_id
    OR NEW.created_at IS DISTINCT FROM OLD.created_at
  ) THEN
    RAISE EXCEPTION 'budget line parent and identity are immutable';
  END IF;
  IF TG_OP='DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END;
$$;

CREATE FUNCTION finance.reject_budget_event_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'budget event history is append-only';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER budget_plans_identity_guard
BEFORE UPDATE OR DELETE ON finance.budget_plans
FOR EACH ROW EXECUTE FUNCTION finance.guard_budget_plan_identity();
CREATE TRIGGER budget_revisions_state_guard
BEFORE UPDATE OR DELETE ON finance.budget_revisions
FOR EACH ROW EXECUTE FUNCTION finance.guard_budget_revision();
CREATE TRIGGER budget_lines_editable_guard
BEFORE INSERT OR UPDATE OR DELETE ON finance.budget_lines
FOR EACH ROW EXECUTE FUNCTION finance.guard_budget_line_mutation();
CREATE TRIGGER budget_events_immutable
BEFORE UPDATE OR DELETE ON finance.budget_events
FOR EACH ROW EXECUTE FUNCTION finance.reject_budget_event_mutation();
CREATE TRIGGER budget_events_no_truncate
BEFORE TRUNCATE ON finance.budget_events
FOR EACH STATEMENT EXECUTE FUNCTION finance.reject_budget_event_mutation();

INSERT INTO access.permissions(permission_code,resource,action,description,is_delegable)
VALUES
 ('finance.budget.manage','finance_budget','manage','Create and author period-scoped budget plans and draft revisions.',FALSE),
 ('finance.budget.review','finance_budget','review','Review submitted budget revisions and request changes.',FALSE),
 ('finance.budget.decide','finance_budget','decide','Give final Pembina decision on reviewed budget revisions.',FALSE),
 ('finance.budget.read','finance_budget','read','Read period-scoped budget plans, revisions and lines.',FALSE)
ON CONFLICT (permission_code) DO UPDATE SET
 resource=EXCLUDED.resource,action=EXCLUDED.action,
 description=EXCLUDED.description,is_delegable=FALSE;

-- +goose Down
-- Refuse rollback if financial budget history has been recorded.
-- +goose StatementBegin
DO $budget_rollback_guard$
BEGIN
  IF EXISTS (SELECT 1 FROM finance.budget_plans)
     OR EXISTS (SELECT 1 FROM finance.budget_revisions)
     OR EXISTS (SELECT 1 FROM finance.budget_lines)
     OR EXISTS (SELECT 1 FROM finance.budget_events)
  THEN
    RAISE EXCEPTION 'cannot roll back finance budget migration after workflow history exists';
  END IF;
END;
$budget_rollback_guard$;
-- +goose StatementEnd

DELETE FROM access.permissions p
WHERE p.permission_code IN ('finance.budget.manage','finance.budget.review','finance.budget.decide','finance.budget.read')
  AND NOT EXISTS (SELECT 1 FROM access.role_permissions rp WHERE rp.permission_id=p.id)
  AND NOT EXISTS (SELECT 1 FROM access.delegation_permissions dp WHERE dp.permission_id=p.id);

DROP TRIGGER IF EXISTS budget_events_no_truncate ON finance.budget_events;
DROP TRIGGER IF EXISTS budget_events_immutable ON finance.budget_events;
DROP TRIGGER IF EXISTS budget_lines_editable_guard ON finance.budget_lines;
DROP TRIGGER IF EXISTS budget_revisions_state_guard ON finance.budget_revisions;
DROP TRIGGER IF EXISTS budget_plans_identity_guard ON finance.budget_plans;
DROP FUNCTION IF EXISTS finance.reject_budget_event_mutation();
DROP FUNCTION IF EXISTS finance.guard_budget_line_mutation();
DROP FUNCTION IF EXISTS finance.guard_budget_revision();
DROP FUNCTION IF EXISTS finance.guard_budget_plan_identity();
DROP TABLE IF EXISTS finance.budget_events;
DROP TABLE IF EXISTS finance.budget_lines;
DROP TABLE IF EXISTS finance.budget_revisions;
DROP TABLE IF EXISTS finance.budget_plans;
DROP SCHEMA IF EXISTS finance;
