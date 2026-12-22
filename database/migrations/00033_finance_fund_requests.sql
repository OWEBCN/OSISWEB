-- +goose Up
-- M2.4 second slice: controlled fund requests against approved budget lines.
-- Catalog-only permissions; no role grants are created here.

CREATE TABLE finance.fund_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_id UUID NOT NULL,
    budget_plan_id UUID NOT NULL,
    budget_revision_id UUID NOT NULL,
    budget_line_id UUID NOT NULL,
    purpose TEXT NOT NULL,
    category_code VARCHAR(48) NOT NULL,
    requested_amount BIGINT NOT NULL,
    evidence_status VARCHAR(24) NOT NULL DEFAULT 'waiting_for_evidence',
    status VARCHAR(24) NOT NULL DEFAULT 'draft',
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    submitted_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    submitted_at TIMESTAMPTZ,
    reviewed_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    decided_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    decided_at TIMESTAMPTZ,
    verified_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    verified_at TIMESTAMPTZ,
    disbursed_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    disbursed_at TIMESTAMPTZ,
    disbursement_reference VARCHAR(120),
    CONSTRAINT fund_requests_revision_fk FOREIGN KEY (budget_revision_id,budget_plan_id,period_id)
      REFERENCES finance.budget_revisions(id,budget_plan_id,period_id) ON DELETE RESTRICT,
    CONSTRAINT fund_requests_plan_period_fk FOREIGN KEY (budget_plan_id,period_id)
      REFERENCES finance.budget_plans(id,period_id) ON DELETE RESTRICT,
    CONSTRAINT fund_requests_purpose_check CHECK (length(trim(purpose)) BETWEEN 1 AND 4000),
    CONSTRAINT fund_requests_category_check CHECK (length(trim(category_code)) BETWEEN 1 AND 48),
    CONSTRAINT fund_requests_amount_check CHECK (requested_amount > 0),
    CONSTRAINT fund_requests_evidence_check CHECK (evidence_status IN ('waiting_for_evidence','provided')),
    CONSTRAINT fund_requests_status_check CHECK (status IN ('draft','submitted','revision_required','approved','rejected','cancelled','verified','disbursed')),
    CONSTRAINT fund_requests_submit_pair CHECK ((submitted_by IS NULL)=(submitted_at IS NULL)),
    CONSTRAINT fund_requests_review_pair CHECK ((reviewed_by IS NULL)=(reviewed_at IS NULL)),
    CONSTRAINT fund_requests_decision_pair CHECK ((decided_by IS NULL)=(decided_at IS NULL)),
    CONSTRAINT fund_requests_verify_pair CHECK ((verified_by IS NULL)=(verified_at IS NULL)),
    CONSTRAINT fund_requests_disburse_pair CHECK ((disbursed_by IS NULL)=(disbursed_at IS NULL)),
    CONSTRAINT fund_requests_disbursement_reference_check CHECK (
      (status='disbursed' AND disbursement_reference IS NOT NULL AND length(trim(disbursement_reference)) BETWEEN 1 AND 120)
      OR (status<>'disbursed' AND disbursement_reference IS NULL)
    ),
    CONSTRAINT fund_requests_id_period_unique UNIQUE (id,period_id)
);
CREATE INDEX fund_requests_period_status_idx ON finance.fund_requests(period_id,status,created_at DESC);
CREATE INDEX fund_requests_budget_line_reservation_idx ON finance.fund_requests(budget_line_id,status);

CREATE TABLE finance.fund_request_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    fund_request_id UUID NOT NULL,
    period_id UUID NOT NULL,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    event_type VARCHAR(32) NOT NULL CHECK (event_type IN (
      'created','updated','submitted','reviewed','revision_requested','approved','rejected',
      'cancelled','verified','disbursed','evidence_status_changed'
    )),
    before_state JSONB,
    after_state JSONB NOT NULL CHECK (jsonb_typeof(after_state)='object'),
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT fund_request_events_request_period_fk FOREIGN KEY (fund_request_id,period_id)
      REFERENCES finance.fund_requests(id,period_id) ON DELETE RESTRICT
);
CREATE INDEX fund_request_events_history_idx ON finance.fund_request_events(fund_request_id,created_at,id);

-- Prevent direct insertion of a pre-approved budget revision. Every revision
-- must begin as a draft and pass the recorded submit/review/decision workflow.
-- +goose StatementBegin
CREATE FUNCTION finance.guard_budget_revision_insert()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.status<>'draft'
     OR NEW.submitted_by IS NOT NULL OR NEW.submitted_at IS NOT NULL
     OR NEW.reviewed_by IS NOT NULL OR NEW.reviewed_at IS NOT NULL
     OR NEW.decided_by IS NOT NULL OR NEW.decided_at IS NOT NULL THEN
    RAISE EXCEPTION 'budget revisions must be created as clean drafts';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER budget_revisions_insert_guard
BEFORE INSERT ON finance.budget_revisions
FOR EACH ROW EXECUTE FUNCTION finance.guard_budget_revision_insert();

-- Request content can change only while editable. State transitions, actor separation,
-- and budget-line reservations are enforced in the database as well as in the API.
-- +goose StatementBegin
CREATE FUNCTION finance.guard_fund_request()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  line_amount BIGINT;
  reserved_amount BIGINT;
BEGIN
  IF TG_OP='DELETE' THEN
    RAISE EXCEPTION 'fund requests are retained as financial history';
  END IF;

  IF TG_OP='INSERT' THEN
    IF NEW.status<>'draft' OR NEW.evidence_status<>'waiting_for_evidence'
       OR NEW.submitted_by IS NOT NULL OR NEW.submitted_at IS NOT NULL
       OR NEW.reviewed_by IS NOT NULL OR NEW.reviewed_at IS NOT NULL
       OR NEW.decided_by IS NOT NULL OR NEW.decided_at IS NOT NULL
       OR NEW.verified_by IS NOT NULL OR NEW.verified_at IS NOT NULL
       OR NEW.disbursed_by IS NOT NULL OR NEW.disbursed_at IS NOT NULL
       OR NEW.disbursement_reference IS NOT NULL THEN
      RAISE EXCEPTION 'fund requests must be created as clean drafts waiting for evidence';
    END IF;
    SELECT planned_amount INTO line_amount
      FROM finance.budget_lines
      WHERE id=NEW.budget_line_id
        AND budget_revision_id=NEW.budget_revision_id
        AND budget_plan_id=NEW.budget_plan_id
        AND period_id=NEW.period_id;
    IF line_amount IS NULL THEN
      RAISE EXCEPTION 'fund request budget line does not match the selected revision and period';
    END IF;
    IF NOT EXISTS (
      SELECT 1 FROM finance.budget_revisions
      WHERE id=NEW.budget_revision_id AND status='approved'
    ) THEN
      RAISE EXCEPTION 'fund requests require an approved budget revision';
    END IF;
    RETURN NEW;
  END IF;

  IF NEW.id IS DISTINCT FROM OLD.id
     OR NEW.period_id IS DISTINCT FROM OLD.period_id
     OR NEW.budget_plan_id IS DISTINCT FROM OLD.budget_plan_id
     OR NEW.budget_revision_id IS DISTINCT FROM OLD.budget_revision_id
     OR NEW.budget_line_id IS DISTINCT FROM OLD.budget_line_id
     OR NEW.created_by IS DISTINCT FROM OLD.created_by
     OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
    RAISE EXCEPTION 'fund request identity and budget binding are immutable';
  END IF;

  IF OLD.status IN ('rejected','cancelled','disbursed') THEN
    RAISE EXCEPTION 'final fund request history is immutable';
  END IF;

  IF OLD.status NOT IN ('draft','revision_required') AND (
    NEW.purpose IS DISTINCT FROM OLD.purpose
    OR NEW.category_code IS DISTINCT FROM OLD.category_code
    OR NEW.requested_amount IS DISTINCT FROM OLD.requested_amount
    OR NEW.evidence_status IS DISTINCT FROM OLD.evidence_status
  ) THEN
    RAISE EXCEPTION 'submitted fund request content is immutable';
  END IF;

  IF NOT (
    (OLD.status='draft' AND NEW.status IN ('draft','submitted','cancelled'))
    OR (OLD.status='submitted' AND NEW.status IN ('submitted','revision_required','approved','rejected'))
    OR (OLD.status='revision_required' AND NEW.status IN ('revision_required','submitted','cancelled'))
    OR (OLD.status='approved' AND NEW.status IN ('approved','verified'))
    OR (OLD.status='verified' AND NEW.status IN ('verified','disbursed'))
  ) THEN
    RAISE EXCEPTION 'invalid fund request status transition';
  END IF;

  IF NEW.status='submitted' AND NEW.status IS DISTINCT FROM OLD.status THEN
    IF NEW.submitted_by IS NULL OR NEW.submitted_at IS NULL THEN
      RAISE EXCEPTION 'submitted fund request requires submitter and timestamp';
    END IF;
    SELECT planned_amount INTO line_amount FROM finance.budget_lines
      WHERE id=NEW.budget_line_id FOR UPDATE;
    SELECT COALESCE(sum(requested_amount),0) INTO reserved_amount
      FROM finance.fund_requests
      WHERE budget_line_id=NEW.budget_line_id
        AND id<>NEW.id
        AND status IN ('submitted','revision_required','approved','verified','disbursed');
    IF reserved_amount + NEW.requested_amount > line_amount THEN
      RAISE EXCEPTION 'fund request exceeds the remaining approved budget line amount';
    END IF;
  END IF;

  IF NEW.reviewed_by IS DISTINCT FROM OLD.reviewed_by OR NEW.reviewed_at IS DISTINCT FROM OLD.reviewed_at THEN
    IF NOT (
      (OLD.status='submitted' AND NEW.status='submitted'
       AND OLD.reviewed_by IS NULL AND OLD.reviewed_at IS NULL
       AND NEW.reviewed_by IS NOT NULL AND NEW.reviewed_at IS NOT NULL
       AND NEW.reviewed_by<>NEW.submitted_by AND NEW.reviewed_by<>NEW.created_by)
      OR (OLD.status='submitted' AND NEW.status='revision_required'
       AND OLD.reviewed_by IS NULL AND OLD.reviewed_at IS NULL
       AND NEW.reviewed_by IS NOT NULL AND NEW.reviewed_at IS NOT NULL
       AND NEW.reviewed_by<>NEW.submitted_by AND NEW.reviewed_by<>NEW.created_by)
      OR (OLD.status='revision_required' AND NEW.status='submitted'
       AND NEW.reviewed_by IS NULL AND NEW.reviewed_at IS NULL)
    ) THEN
      RAISE EXCEPTION 'fund request review must be a separate, single recorded step';
    END IF;
  END IF;

  IF NEW.decided_by IS DISTINCT FROM OLD.decided_by OR NEW.decided_at IS DISTINCT FROM OLD.decided_at THEN
    IF NOT (OLD.status='submitted' AND NEW.status IN ('approved','rejected')
      AND NEW.reviewed_by IS NOT NULL AND NEW.reviewed_at IS NOT NULL
      AND NEW.decided_by IS NOT NULL AND NEW.decided_at IS NOT NULL
      AND NEW.decided_by<>NEW.submitted_by AND NEW.decided_by<>NEW.reviewed_by AND NEW.decided_by<>NEW.created_by) THEN
      RAISE EXCEPTION 'Pembina decision requires prior review and a distinct decision actor';
    END IF;
  END IF;

  IF NEW.status='verified' AND NEW.status IS DISTINCT FROM OLD.status THEN
    IF OLD.status<>'approved' OR NEW.verified_by IS NULL OR NEW.verified_at IS NULL
      OR NEW.verified_by=NEW.created_by OR NEW.verified_by=NEW.submitted_by
      OR NEW.verified_by=NEW.reviewed_by OR NEW.verified_by=NEW.decided_by THEN
      RAISE EXCEPTION 'verification requires approval and a separate Treasurer actor';
    END IF;
  END IF;

  IF NEW.status='disbursed' AND NEW.status IS DISTINCT FROM OLD.status THEN
    IF OLD.status<>'verified' OR OLD.evidence_status<>'provided' OR NEW.disbursed_by IS NULL OR NEW.disbursed_at IS NULL
      OR NEW.disbursement_reference IS NULL OR NEW.disbursed_by=NEW.created_by OR NEW.disbursed_by=NEW.submitted_by
      OR NEW.disbursed_by=NEW.reviewed_by OR NEW.disbursed_by=NEW.decided_by
      OR NEW.disbursed_by=NEW.verified_by THEN
      RAISE EXCEPTION 'disbursement requires verified approval and a separate Treasurer actor';
    END IF;
  END IF;

  IF OLD.status='revision_required' AND NEW.status='submitted' THEN
    IF NEW.submitted_by IS NULL OR NEW.submitted_at IS NULL
      OR NEW.reviewed_by IS NOT NULL OR NEW.reviewed_at IS NOT NULL
      OR NEW.decided_by IS NOT NULL OR NEW.decided_at IS NOT NULL THEN
      RAISE EXCEPTION 'resubmission must reset review and decision metadata';
    END IF;
  END IF;

  RETURN NEW;
END;
$$;

CREATE FUNCTION finance.reject_fund_request_event_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'fund request event history is append-only';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER fund_requests_state_guard
BEFORE INSERT OR UPDATE OR DELETE ON finance.fund_requests
FOR EACH ROW EXECUTE FUNCTION finance.guard_fund_request();
CREATE TRIGGER fund_request_events_immutable
BEFORE UPDATE OR DELETE ON finance.fund_request_events
FOR EACH ROW EXECUTE FUNCTION finance.reject_fund_request_event_mutation();
CREATE TRIGGER fund_request_events_no_truncate
BEFORE TRUNCATE ON finance.fund_request_events
FOR EACH STATEMENT EXECUTE FUNCTION finance.reject_fund_request_event_mutation();

INSERT INTO access.permissions(permission_code,resource,action,description,is_delegable)
VALUES
 ('finance.fund_request.create','finance_fund_request','create','Create period-scoped requests against approved budget lines.',FALSE),
 ('finance.fund_request.read','finance_fund_request','read','Read period-scoped fund requests and history.',FALSE),
 ('finance.fund_request.review','finance_fund_request','review','Review submitted fund requests and request changes.',FALSE),
 ('finance.fund_request.decide','finance_fund_request','decide','Give the final Pembina decision on fund requests.',FALSE),
 ('finance.fund_request.verify','finance_fund_request','verify','Verify approved requests administratively before disbursement.',FALSE),
 ('finance.fund_request.disburse','finance_fund_request','disburse','Record disbursement after approval and verification.',FALSE)
ON CONFLICT (permission_code) DO UPDATE SET
 resource=EXCLUDED.resource,action=EXCLUDED.action,
 description=EXCLUDED.description,is_delegable=FALSE;

-- +goose Down
-- +goose StatementBegin
DO $fund_request_rollback_guard$
BEGIN
  IF EXISTS (SELECT 1 FROM finance.fund_requests)
     OR EXISTS (SELECT 1 FROM finance.fund_request_events)
  THEN
    RAISE EXCEPTION 'cannot roll back fund request migration after workflow history exists';
  END IF;
END;
$fund_request_rollback_guard$;
-- +goose StatementEnd

DELETE FROM access.permissions p
WHERE p.permission_code IN (
  'finance.fund_request.create','finance.fund_request.read','finance.fund_request.review',
  'finance.fund_request.decide','finance.fund_request.verify','finance.fund_request.disburse'
)
AND NOT EXISTS (SELECT 1 FROM access.role_permissions rp WHERE rp.permission_id=p.id)
AND NOT EXISTS (SELECT 1 FROM access.delegation_permissions dp WHERE dp.permission_id=p.id);

DROP TRIGGER IF EXISTS fund_request_events_no_truncate ON finance.fund_request_events;
DROP TRIGGER IF EXISTS budget_revisions_insert_guard ON finance.budget_revisions;
DROP FUNCTION IF EXISTS finance.guard_budget_revision_insert();
DROP TRIGGER IF EXISTS fund_request_events_immutable ON finance.fund_request_events;
DROP TRIGGER IF EXISTS fund_requests_state_guard ON finance.fund_requests;
DROP FUNCTION IF EXISTS finance.reject_fund_request_event_mutation();
DROP FUNCTION IF EXISTS finance.guard_fund_request();
DROP TABLE IF EXISTS finance.fund_request_events;
DROP TABLE IF EXISTS finance.fund_requests;
