-- +goose Up
-- M2.4: versioned Finance report workflow.
-- Catalog entries are intentionally not assigned to any production role.
CREATE TABLE finance.reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_id UUID NOT NULL REFERENCES organization.periods(id) ON DELETE RESTRICT,
    report_key VARCHAR(64) NOT NULL,
    title VARCHAR(180) NOT NULL,
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT finance_reports_key_check CHECK (length(trim(report_key)) BETWEEN 1 AND 64),
    CONSTRAINT finance_reports_title_check CHECK (length(trim(title)) BETWEEN 1 AND 180),
    CONSTRAINT finance_reports_period_key_unique UNIQUE (period_id, report_key),
    CONSTRAINT finance_reports_id_period_unique UNIQUE (id, period_id)
);
CREATE INDEX finance_reports_period_created_idx
  ON finance.reports(period_id, created_at DESC, id);

CREATE TABLE finance.report_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    report_id UUID NOT NULL,
    period_id UUID NOT NULL,
    version_number INTEGER NOT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'draft',
    report_data JSONB NOT NULL,
    change_reason TEXT NOT NULL DEFAULT '',
    transition_reason TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    submitted_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    submitted_at TIMESTAMPTZ,
    reviewed_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    decided_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    decided_at TIMESTAMPTZ,
    last_actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT finance_report_versions_report_fk
      FOREIGN KEY (report_id, period_id) REFERENCES finance.reports(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT finance_report_versions_number_positive CHECK (version_number > 0),
    CONSTRAINT finance_report_versions_status_check
      CHECK (status IN ('draft','submitted','reviewed','revision_required','approved','rejected')),
    CONSTRAINT finance_report_versions_data_check CHECK (jsonb_typeof(report_data) = 'object'),
    CONSTRAINT finance_report_versions_submit_pair CHECK ((submitted_by IS NULL) = (submitted_at IS NULL)),
    CONSTRAINT finance_report_versions_review_pair CHECK ((reviewed_by IS NULL) = (reviewed_at IS NULL)),
    CONSTRAINT finance_report_versions_decision_pair CHECK ((decided_by IS NULL) = (decided_at IS NULL)),
    CONSTRAINT finance_report_versions_unique UNIQUE (report_id, version_number),
    CONSTRAINT finance_report_versions_id_report_period_unique UNIQUE (id, report_id, period_id)
);
CREATE INDEX finance_report_versions_history_idx
  ON finance.report_versions(report_id, version_number DESC);
CREATE INDEX finance_report_versions_period_status_idx
  ON finance.report_versions(period_id, status, created_at DESC);

CREATE TABLE finance.report_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    report_id UUID NOT NULL,
    report_version_id UUID NOT NULL,
    period_id UUID NOT NULL,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    event_type VARCHAR(32) NOT NULL CHECK (event_type IN (
      'version_created','submitted','reviewed','revision_requested','approved','rejected'
    )),
    before_state JSONB,
    after_state JSONB NOT NULL CHECK (jsonb_typeof(after_state) = 'object'),
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT finance_report_events_version_fk
      FOREIGN KEY (report_version_id, report_id, period_id)
      REFERENCES finance.report_versions(id, report_id, period_id) ON DELETE RESTRICT
);
CREATE INDEX finance_report_events_history_idx
  ON finance.report_events(report_id, report_version_id, created_at, id);

-- Parent report identity is permanent; financial report records are retained.
-- +goose StatementBegin
CREATE FUNCTION finance.guard_report_identity()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'finance reports are retained as financial history';
  END IF;
  IF NEW.id IS DISTINCT FROM OLD.id
     OR NEW.period_id IS DISTINCT FROM OLD.period_id
     OR NEW.report_key IS DISTINCT FROM OLD.report_key
     OR NEW.title IS DISTINCT FROM OLD.title
     OR NEW.created_by IS DISTINCT FROM OLD.created_by
     OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
    RAISE EXCEPTION 'finance report identity is immutable';
  END IF;
  RETURN NEW;
END;
$$;

CREATE FUNCTION finance.guard_report_version()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'finance report versions are retained as financial history';
  END IF;
  IF NEW.status IS NOT DISTINCT FROM OLD.status THEN
    RAISE EXCEPTION 'finance report version updates must be valid state transitions';
  END IF;
  IF OLD.submitted_by IS NOT NULL AND (
       NEW.submitted_by IS DISTINCT FROM OLD.submitted_by
       OR NEW.submitted_at IS DISTINCT FROM OLD.submitted_at
     ) THEN
    RAISE EXCEPTION 'finance report submitter provenance is immutable';
  END IF;
  IF OLD.reviewed_by IS NOT NULL AND (
       NEW.reviewed_by IS DISTINCT FROM OLD.reviewed_by
       OR NEW.reviewed_at IS DISTINCT FROM OLD.reviewed_at
     ) THEN
    RAISE EXCEPTION 'finance report reviewer provenance is immutable';
  END IF;
  IF OLD.decided_by IS NOT NULL AND (
       NEW.decided_by IS DISTINCT FROM OLD.decided_by
       OR NEW.decided_at IS DISTINCT FROM OLD.decided_at
     ) THEN
    RAISE EXCEPTION 'finance report decision provenance is immutable';
  END IF;
  IF NEW.id IS DISTINCT FROM OLD.id
     OR NEW.report_id IS DISTINCT FROM OLD.report_id
     OR NEW.period_id IS DISTINCT FROM OLD.period_id
     OR NEW.version_number IS DISTINCT FROM OLD.version_number
     OR NEW.report_data IS DISTINCT FROM OLD.report_data
     OR NEW.change_reason IS DISTINCT FROM OLD.change_reason
     OR NEW.created_by IS DISTINCT FROM OLD.created_by
     OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
    RAISE EXCEPTION 'finance report version content is immutable';
  END IF;
  IF NOT (
    (OLD.status = 'draft' AND NEW.status IN ('draft','submitted'))
    OR (OLD.status = 'submitted' AND NEW.status IN ('submitted','reviewed','revision_required'))
    OR (OLD.status = 'reviewed' AND NEW.status IN ('reviewed','approved','rejected','revision_required'))
    OR (OLD.status IN ('revision_required','approved','rejected') AND NEW.status = OLD.status)
  ) THEN
    RAISE EXCEPTION 'invalid finance report status transition';
  END IF;
  IF NEW.status = 'submitted' AND NEW.status IS DISTINCT FROM OLD.status THEN
    IF NEW.submitted_by IS NULL OR NEW.submitted_at IS NULL
       OR NEW.submitted_by IS DISTINCT FROM NEW.created_by
       OR NEW.last_actor_user_id IS DISTINCT FROM NEW.submitted_by THEN
      RAISE EXCEPTION 'submitted report requires its preparer and timestamp';
    END IF;
  END IF;
  IF NEW.status = 'reviewed' AND NEW.status IS DISTINCT FROM OLD.status THEN
    IF NEW.reviewed_by IS NULL OR NEW.reviewed_at IS NULL
       OR NEW.reviewed_by IS NOT DISTINCT FROM NEW.submitted_by
       OR NEW.last_actor_user_id IS DISTINCT FROM NEW.reviewed_by THEN
      RAISE EXCEPTION 'report review requires a distinct reviewer and timestamp';
    END IF;
  END IF;
  IF NEW.status = 'revision_required' AND NEW.status IS DISTINCT FROM OLD.status THEN
    IF OLD.status = 'submitted' THEN
      IF NEW.reviewed_by IS NULL OR NEW.reviewed_at IS NULL
         OR NEW.reviewed_by IS NOT DISTINCT FROM NEW.submitted_by
         OR NEW.last_actor_user_id IS DISTINCT FROM NEW.reviewed_by THEN
        RAISE EXCEPTION 'Chair revision request requires a distinct reviewer and timestamp';
      END IF;
    ELSE
      IF NEW.decided_by IS NULL OR NEW.decided_at IS NULL
         OR NEW.decided_by IS NOT DISTINCT FROM NEW.submitted_by
         OR NEW.decided_by IS NOT DISTINCT FROM NEW.reviewed_by
         OR NEW.last_actor_user_id IS DISTINCT FROM NEW.decided_by THEN
        RAISE EXCEPTION 'Pembina revision request requires a distinct decision-maker and timestamp';
      END IF;
    END IF;
  END IF;
  IF NEW.status IN ('approved','rejected') AND NEW.status IS DISTINCT FROM OLD.status THEN
    IF NEW.decided_by IS NULL OR NEW.decided_at IS NULL
       OR NEW.decided_by IS NOT DISTINCT FROM NEW.submitted_by
       OR NEW.decided_by IS NOT DISTINCT FROM NEW.reviewed_by
       OR NEW.last_actor_user_id IS DISTINCT FROM NEW.decided_by THEN
      RAISE EXCEPTION 'final report decision requires Pembina distinct from preparer and reviewer';
    END IF;
  END IF;
  NEW.updated_at := CURRENT_TIMESTAMP;
  RETURN NEW;
END;
$$;

CREATE FUNCTION finance.record_report_version_event()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  v_actor UUID;
  v_type VARCHAR(32);
  v_before JSONB;
  v_after JSONB;
  v_reason TEXT;
BEGIN
  IF TG_OP = 'INSERT' THEN
    v_actor := NEW.created_by;
    v_type := 'version_created';
    v_before := NULL;
    v_after := jsonb_build_object('version_number', NEW.version_number, 'status', NEW.status);
    v_reason := COALESCE(NULLIF(NEW.transition_reason,''),NEW.change_reason);
  ELSE
    IF NEW.status IS NOT DISTINCT FROM OLD.status THEN
      RETURN NEW;
    END IF;
    v_actor := NEW.last_actor_user_id;
    v_type := CASE NEW.status
      WHEN 'submitted' THEN 'submitted'
      WHEN 'reviewed' THEN 'reviewed'
      WHEN 'revision_required' THEN 'revision_requested'
      WHEN 'approved' THEN 'approved'
      WHEN 'rejected' THEN 'rejected'
    END;
    v_before := jsonb_build_object('status', OLD.status);
    v_after := jsonb_build_object('status', NEW.status, 'version_number', NEW.version_number);
    v_reason := COALESCE(NULLIF(NEW.transition_reason,''),NEW.change_reason);
  END IF;
  INSERT INTO finance.report_events(
    report_id, report_version_id, period_id, actor_user_id, event_type,
    before_state, after_state, reason
  ) VALUES (
    NEW.report_id, NEW.id, NEW.period_id, v_actor, v_type,
    v_before, v_after, v_reason
  );
  RETURN NEW;
END;
$$;

CREATE FUNCTION finance.reject_report_event_mutation()
RETURNS trigger LANGUAGE plpgsql AS $
BEGIN
  RAISE EXCEPTION 'finance report events are append-only';
END;
$;

CREATE FUNCTION finance.reject_report_history_truncate()
RETURNS trigger LANGUAGE plpgsql AS $
BEGIN
  RAISE EXCEPTION 'finance report history cannot be truncated';
END;
$;
-- +goose StatementEnd

CREATE TRIGGER finance_reports_identity_guard
BEFORE UPDATE OR DELETE ON finance.reports
FOR EACH ROW EXECUTE FUNCTION finance.guard_report_identity();
CREATE TRIGGER finance_report_versions_guard
BEFORE UPDATE OR DELETE ON finance.report_versions
FOR EACH ROW EXECUTE FUNCTION finance.guard_report_version();
CREATE TRIGGER finance_report_versions_event
AFTER INSERT OR UPDATE ON finance.report_versions
FOR EACH ROW EXECUTE FUNCTION finance.record_report_version_event();
CREATE TRIGGER finance_report_events_no_update_delete
BEFORE UPDATE OR DELETE ON finance.report_events
FOR EACH ROW EXECUTE FUNCTION finance.reject_report_event_mutation();
CREATE TRIGGER finance_reports_no_truncate
BEFORE TRUNCATE ON finance.reports
FOR EACH STATEMENT EXECUTE FUNCTION finance.reject_report_history_truncate();
CREATE TRIGGER finance_report_versions_no_truncate
BEFORE TRUNCATE ON finance.report_versions
FOR EACH STATEMENT EXECUTE FUNCTION finance.reject_report_history_truncate();
CREATE TRIGGER finance_report_events_no_truncate
BEFORE TRUNCATE ON finance.report_events
FOR EACH STATEMENT EXECUTE FUNCTION finance.reject_report_history_truncate();

INSERT INTO access.permissions(permission_code, resource, action, description, is_delegable)
VALUES
 ('finance.report.read','finance_report','read','Read period-scoped versioned Finance reports and immutable history.',FALSE),
 ('finance.report.prepare','finance_report','prepare','Prepare a new immutable Finance report version.',FALSE),
 ('finance.report.review','finance_report','review','Review a submitted Finance report as Chair.',FALSE),
 ('finance.report.approve','finance_report','approve','Approve or reject a reviewed Finance report as Pembina.',FALSE)
ON CONFLICT (permission_code) DO UPDATE SET
 resource=EXCLUDED.resource, action=EXCLUDED.action,
 description=EXCLUDED.description, is_delegable=FALSE;

-- +goose Down
-- +goose StatementBegin
DO $finance_report_rollback_guard$
BEGIN
  IF EXISTS (SELECT 1 FROM finance.reports)
     OR EXISTS (SELECT 1 FROM finance.report_versions)
     OR EXISTS (SELECT 1 FROM finance.report_events) THEN
    RAISE EXCEPTION 'cannot roll back Finance report workflow after report history exists';
  END IF;
END;
$finance_report_rollback_guard$;
-- +goose StatementEnd
DELETE FROM access.permissions p
WHERE p.permission_code IN ('finance.report.read','finance.report.prepare','finance.report.review','finance.report.approve')
  AND NOT EXISTS (SELECT 1 FROM access.role_permissions rp WHERE rp.permission_id=p.id)
  AND NOT EXISTS (SELECT 1 FROM access.delegation_permissions dp WHERE dp.permission_id=p.id);
DROP TRIGGER IF EXISTS finance_report_events_no_truncate ON finance.report_events;
DROP TRIGGER IF EXISTS finance_report_versions_no_truncate ON finance.report_versions;
DROP TRIGGER IF EXISTS finance_reports_no_truncate ON finance.reports;
DROP TRIGGER IF EXISTS finance_report_events_no_update_delete ON finance.report_events;
DROP TRIGGER IF EXISTS finance_report_versions_event ON finance.report_versions;
DROP TRIGGER IF EXISTS finance_report_versions_guard ON finance.report_versions;
DROP TRIGGER IF EXISTS finance_reports_identity_guard ON finance.reports;
DROP FUNCTION IF EXISTS finance.reject_report_history_truncate();
DROP FUNCTION IF EXISTS finance.reject_report_event_mutation();
DROP FUNCTION IF EXISTS finance.record_report_version_event();
DROP FUNCTION IF EXISTS finance.guard_report_version();
DROP FUNCTION IF EXISTS finance.guard_report_identity();
DROP TABLE IF EXISTS finance.report_events;
DROP TABLE IF EXISTS finance.report_versions;
DROP TABLE IF EXISTS finance.reports;
