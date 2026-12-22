-- +goose Up
-- M2.4 Stage B: persisted, single-object evidence upload sessions.
-- A session is an opaque locator, never a bearer authorization capability.

CREATE TABLE finance.fund_request_evidence_upload_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    evidence_id UUID NOT NULL,
    fund_request_id UUID NOT NULL,
    period_id UUID NOT NULL,
    storage_object_id UUID NOT NULL UNIQUE,
    original_file_name VARCHAR(255) NOT NULL,
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    state VARCHAR(16) NOT NULL DEFAULT 'created',
    expires_at TIMESTAMPTZ NOT NULL,
    uploaded_at TIMESTAMPTZ,
    finalization_token UUID,
    finalization_lease_until TIMESTAMPTZ,
    completed_version_id UUID,
    failure_code VARCHAR(64),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT evidence_upload_session_file_name_check CHECK (
      length(trim(original_file_name)) BETWEEN 1 AND 255
      AND position('/' in original_file_name)=0
      AND position(chr(92) in original_file_name)=0
    ),
    CONSTRAINT evidence_upload_session_state_check CHECK (
      state IN ('created','uploaded','finalizing','completed','rejected','expired')
    ),
    CONSTRAINT evidence_upload_session_expiry_check CHECK (expires_at > created_at),
    CONSTRAINT evidence_upload_session_uploaded_at_check CHECK (
      (state='created' AND uploaded_at IS NULL)
      OR (state IN ('uploaded','finalizing','completed','rejected') AND uploaded_at IS NOT NULL)
      OR state='expired'
    ),
    CONSTRAINT evidence_upload_session_lease_check CHECK (
      (state='finalizing' AND finalization_token IS NOT NULL AND finalization_lease_until IS NOT NULL)
      OR (state<>'finalizing' AND finalization_token IS NULL AND finalization_lease_until IS NULL)
    ),
    CONSTRAINT evidence_upload_session_completed_check CHECK (
      (state='completed' AND completed_version_id IS NOT NULL AND failure_code IS NULL)
      OR (state<>'completed' AND completed_version_id IS NULL)
    ),
    CONSTRAINT evidence_upload_session_failure_check CHECK (
      (state IN ('rejected','expired') AND failure_code IS NOT NULL)
      OR (state NOT IN ('rejected','expired') AND failure_code IS NULL)
    ),
    CONSTRAINT evidence_upload_session_scope_fk
      FOREIGN KEY (evidence_id,fund_request_id,period_id)
      REFERENCES finance.fund_request_evidence(id,fund_request_id,period_id) ON DELETE RESTRICT,
    CONSTRAINT evidence_upload_session_completed_version_fk
      FOREIGN KEY (completed_version_id)
      REFERENCES finance.fund_request_evidence_versions(id) ON DELETE RESTRICT
);

CREATE INDEX evidence_upload_sessions_actor_idx
  ON finance.fund_request_evidence_upload_sessions(created_by,created_at DESC);
CREATE INDEX evidence_upload_sessions_expiry_idx
  ON finance.fund_request_evidence_upload_sessions(expires_at)
  WHERE state IN ('created','uploaded','finalizing');
CREATE INDEX evidence_upload_sessions_request_idx
  ON finance.fund_request_evidence_upload_sessions(period_id,fund_request_id,created_at DESC);

-- Serialize session creation with request lifecycle transitions. The session
-- must be attached to the authoritative request period and only exist while
-- the request is editable and waiting for evidence.
-- +goose StatementBegin
CREATE FUNCTION finance.guard_evidence_upload_session_insert()
RETURNS trigger LANGUAGE plpgsql AS $upload_session_insert_guard$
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
    RAISE EXCEPTION 'fund request for upload session does not exist in the selected period';
  END IF;

  IF request_status NOT IN ('draft','revision_required')
     OR request_evidence_status<>'waiting_for_evidence' THEN
    RAISE EXCEPTION 'upload session requires an editable fund request waiting for evidence';
  END IF;

  IF NEW.state<>'created' OR NEW.uploaded_at IS NOT NULL
     OR NEW.finalization_token IS NOT NULL OR NEW.finalization_lease_until IS NOT NULL
     OR NEW.completed_version_id IS NOT NULL OR NEW.failure_code IS NOT NULL THEN
    RAISE EXCEPTION 'new upload sessions must start in created state';
  END IF;

  RETURN NEW;
END;
$upload_session_insert_guard$;

CREATE FUNCTION finance.guard_evidence_upload_session_update()
RETURNS trigger LANGUAGE plpgsql AS $upload_session_update_guard$
BEGIN
  IF NEW.id IS DISTINCT FROM OLD.id
     OR NEW.evidence_id IS DISTINCT FROM OLD.evidence_id
     OR NEW.fund_request_id IS DISTINCT FROM OLD.fund_request_id
     OR NEW.period_id IS DISTINCT FROM OLD.period_id
     OR NEW.storage_object_id IS DISTINCT FROM OLD.storage_object_id
     OR NEW.original_file_name IS DISTINCT FROM OLD.original_file_name
     OR NEW.created_by IS DISTINCT FROM OLD.created_by
     OR NEW.expires_at IS DISTINCT FROM OLD.expires_at
     OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
    RAISE EXCEPTION 'evidence upload session identity and scope are immutable';
  END IF;

  IF NEW.state IS DISTINCT FROM OLD.state AND NOT (
       (OLD.state='created' AND NEW.state IN ('uploaded','rejected','expired'))
    OR (OLD.state='uploaded' AND NEW.state IN ('finalizing','rejected','expired'))
    OR (OLD.state='finalizing' AND NEW.state IN ('completed','rejected','uploaded','expired'))
  ) THEN
    RAISE EXCEPTION 'invalid evidence upload session state transition';
  END IF;

  IF OLD.state IN ('completed','rejected','expired') AND NEW IS DISTINCT FROM OLD THEN
    RAISE EXCEPTION 'terminal evidence upload sessions are immutable';
  END IF;

  IF NEW.state='finalizing' AND (NEW.finalization_token IS NULL OR NEW.finalization_lease_until IS NULL) THEN
    RAISE EXCEPTION 'finalizing evidence upload session requires a lease token and expiry';
  END IF;
  IF NEW.state<>'finalizing' AND (NEW.finalization_token IS NOT NULL OR NEW.finalization_lease_until IS NOT NULL) THEN
    RAISE EXCEPTION 'only finalizing evidence upload sessions may hold a lease';
  END IF;
  IF NEW.state='completed' AND NEW.completed_version_id IS NULL THEN
    RAISE EXCEPTION 'completed evidence upload session requires a persisted evidence version';
  END IF;
  IF NEW.state='completed' AND NOT EXISTS (
    SELECT 1
    FROM finance.fund_request_evidence_versions version
    WHERE version.id=NEW.completed_version_id
      AND version.evidence_id=NEW.evidence_id
      AND version.fund_request_id=NEW.fund_request_id
      AND version.period_id=NEW.period_id
      AND version.storage_object_id=NEW.storage_object_id
  ) THEN
    RAISE EXCEPTION 'completed evidence version must match the upload session identity and scope';
  END IF;
  IF NEW.state<>'completed' AND NEW.completed_version_id IS NOT NULL THEN
    RAISE EXCEPTION 'only completed evidence upload sessions may reference a persisted version';
  END IF;
  IF NEW.state IN ('rejected','expired') AND NULLIF(trim(NEW.failure_code),'') IS NULL THEN
    RAISE EXCEPTION 'rejected or expired evidence upload session requires a failure code';
  END IF;
  IF NEW.state NOT IN ('rejected','expired') AND NEW.failure_code IS NOT NULL THEN
    RAISE EXCEPTION 'non-terminal evidence upload session cannot contain a failure code';
  END IF;
  IF NEW.state IN ('uploaded','finalizing','completed','rejected') AND NEW.uploaded_at IS NULL THEN
    RAISE EXCEPTION 'uploaded evidence upload session requires uploaded_at';
  END IF;

  NEW.updated_at := clock_timestamp();
  RETURN NEW;
END;
$upload_session_update_guard$;

CREATE FUNCTION finance.guard_evidence_upload_session_delete()
RETURNS trigger LANGUAGE plpgsql AS $upload_session_delete_guard$
BEGIN
  RAISE EXCEPTION 'evidence upload sessions are retained for audit and replay protection';
END;
$upload_session_delete_guard$;
-- +goose StatementEnd

CREATE TRIGGER evidence_upload_session_insert_guard
BEFORE INSERT ON finance.fund_request_evidence_upload_sessions
FOR EACH ROW EXECUTE FUNCTION finance.guard_evidence_upload_session_insert();
CREATE TRIGGER evidence_upload_session_update_guard
BEFORE UPDATE ON finance.fund_request_evidence_upload_sessions
FOR EACH ROW EXECUTE FUNCTION finance.guard_evidence_upload_session_update();
CREATE TRIGGER evidence_upload_session_no_delete
BEFORE DELETE ON finance.fund_request_evidence_upload_sessions
FOR EACH ROW EXECUTE FUNCTION finance.guard_evidence_upload_session_delete();
CREATE TRIGGER evidence_upload_session_no_truncate
BEFORE TRUNCATE ON finance.fund_request_evidence_upload_sessions
FOR EACH STATEMENT EXECUTE FUNCTION finance.guard_evidence_upload_session_delete();

-- +goose Down
DO $evidence_upload_session_rollback_guard$
BEGIN
  IF EXISTS (SELECT 1 FROM finance.fund_request_evidence_upload_sessions) THEN
    RAISE EXCEPTION 'cannot roll back evidence upload sessions after session history exists';
  END IF;
END;
$evidence_upload_session_rollback_guard$;

DROP TRIGGER IF EXISTS evidence_upload_session_no_truncate ON finance.fund_request_evidence_upload_sessions;
DROP TRIGGER IF EXISTS evidence_upload_session_no_delete ON finance.fund_request_evidence_upload_sessions;
DROP TRIGGER IF EXISTS evidence_upload_session_update_guard ON finance.fund_request_evidence_upload_sessions;
DROP TRIGGER IF EXISTS evidence_upload_session_insert_guard ON finance.fund_request_evidence_upload_sessions;
DROP FUNCTION IF EXISTS finance.guard_evidence_upload_session_delete();
DROP FUNCTION IF EXISTS finance.guard_evidence_upload_session_update();
DROP FUNCTION IF EXISTS finance.guard_evidence_upload_session_insert();
DROP TABLE IF EXISTS finance.fund_request_evidence_upload_sessions;
