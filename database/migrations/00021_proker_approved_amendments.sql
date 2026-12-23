-- +goose Up
-- Significant changes to approved Prokers are staged as amendments. The live
-- Proker row remains untouched until the amendment receives final approval.
CREATE TABLE operations.proker_amendments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL REFERENCES operations.prokers(id) ON DELETE RESTRICT,
    base_version_id UUID NOT NULL,
    proposed_snapshot JSONB NOT NULL CHECK (jsonb_typeof(proposed_snapshot) = 'object'),
    reason TEXT NOT NULL CHECK (length(trim(reason)) > 0),
    status VARCHAR(24) NOT NULL DEFAULT 'submitted'
      CHECK (status IN ('submitted','admin_reviewed','changes_requested','approved','rejected')),
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    reviewed_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    decided_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT proker_amendments_base_version_fk
      FOREIGN KEY (base_version_id, proker_id)
      REFERENCES operations.proker_versions(id, proker_id) ON DELETE RESTRICT,
    CONSTRAINT proker_amendments_review_pair_check
      CHECK ((reviewed_by IS NULL AND reviewed_at IS NULL) OR (reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL)),
    CONSTRAINT proker_amendments_decision_pair_check
      CHECK ((decided_by IS NULL AND decided_at IS NULL) OR (decided_by IS NOT NULL AND decided_at IS NOT NULL))
);
CREATE INDEX proker_amendments_history_idx
    ON operations.proker_amendments(proker_id, created_at DESC, id);
CREATE UNIQUE INDEX proker_amendments_one_pending_idx
    ON operations.proker_amendments(proker_id)
    WHERE status IN ('submitted','admin_reviewed');

ALTER TABLE operations.proker_workflow_events
    DROP CONSTRAINT proker_workflow_action_check,
    ADD CONSTRAINT proker_workflow_action_check
      CHECK (action IN (
        'submitted','admin_reviewed','changes_requested','approved','rejected','cancelled',
        'amendment_submitted','amendment_admin_reviewed','amendment_changes_requested',
        'amendment_approved','amendment_rejected'
      ));

-- Amendment contents and origin are immutable even while the workflow status changes.
-- +goose StatementBegin
CREATE FUNCTION operations.proker_amendment_immutable_fields()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'Proker amendments are retained as history';
    END IF;
    IF NEW.status IS DISTINCT FROM OLD.status
       AND NOT (
         (OLD.status = 'submitted' AND NEW.status IN ('admin_reviewed','changes_requested'))
         OR (OLD.status = 'admin_reviewed' AND NEW.status IN ('approved','rejected','changes_requested'))
       ) THEN
        RAISE EXCEPTION 'invalid Proker amendment status transition';
    END IF;
    IF NEW.proker_id IS DISTINCT FROM OLD.proker_id
       OR NEW.base_version_id IS DISTINCT FROM OLD.base_version_id
       OR NEW.proposed_snapshot IS DISTINCT FROM OLD.proposed_snapshot
       OR NEW.reason IS DISTINCT FROM OLD.reason
       OR NEW.created_by IS DISTINCT FROM OLD.created_by
       OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
        RAISE EXCEPTION 'Proker amendment content is immutable';
    END IF;
    IF NEW.status IS NOT DISTINCT FROM OLD.status
       AND (
         NEW.reviewed_by IS DISTINCT FROM OLD.reviewed_by
         OR NEW.reviewed_at IS DISTINCT FROM OLD.reviewed_at
         OR NEW.decided_by IS DISTINCT FROM OLD.decided_by
         OR NEW.decided_at IS DISTINCT FROM OLD.decided_at
       ) THEN
        RAISE EXCEPTION 'Proker amendment decision metadata is immutable';
    END IF;
    IF NEW.status IN ('admin_reviewed','changes_requested')
       AND (NEW.reviewed_by IS NULL OR NEW.reviewed_at IS NULL
         OR NEW.decided_by IS DISTINCT FROM OLD.decided_by
         OR NEW.decided_at IS DISTINCT FROM OLD.decided_at) THEN
        RAISE EXCEPTION 'invalid Proker amendment review metadata';
    END IF;
    IF NEW.status IN ('approved','rejected')
       AND (NEW.decided_by IS NULL OR NEW.decided_at IS NULL
         OR NEW.reviewed_by IS DISTINCT FROM OLD.reviewed_by
         OR NEW.reviewed_at IS DISTINCT FROM OLD.reviewed_at) THEN
        RAISE EXCEPTION 'invalid Proker amendment decision metadata';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER proker_amendments_content_immutable
BEFORE UPDATE OR DELETE ON operations.proker_amendments
FOR EACH ROW EXECUTE FUNCTION operations.proker_amendment_immutable_fields();

INSERT INTO access.permissions(permission_code, resource, action, description, is_delegable)
VALUES ('proker.amend','proker','amend','Submit a staged amendment to an approved Proker; live data changes only after approval.',FALSE)
ON CONFLICT (permission_code) DO UPDATE SET
 resource=EXCLUDED.resource, action=EXCLUDED.action,
 description=EXCLUDED.description, is_delegable=EXCLUDED.is_delegable;

-- +goose Down
-- Once amendment decisions are recorded, their append-only workflow events
-- make this migration intentionally irreversible without a separate archival
-- procedure. Refuse rollback rather than rewriting approved history.
-- +goose StatementBegin
DO $amendment_rollback_guard$
BEGIN
    IF EXISTS (
        SELECT 1 FROM operations.proker_workflow_events
        WHERE action LIKE 'amendment_%'
    ) THEN
        RAISE EXCEPTION 'cannot roll back Proker amendment workflow after amendment history exists';
    END IF;
END;
$amendment_rollback_guard$;
-- +goose StatementEnd
DELETE FROM access.permissions
WHERE permission_code='proker.amend'
AND NOT EXISTS (SELECT 1 FROM access.role_permissions rp WHERE rp.permission_id=access.permissions.id)
AND NOT EXISTS (SELECT 1 FROM access.delegation_permissions dp WHERE dp.permission_id=access.permissions.id);
DROP TRIGGER IF EXISTS proker_amendments_content_immutable ON operations.proker_amendments;
DROP FUNCTION IF EXISTS operations.proker_amendment_immutable_fields();
ALTER TABLE operations.proker_workflow_events
    DROP CONSTRAINT proker_workflow_action_check,
    ADD CONSTRAINT proker_workflow_action_check
      CHECK (action IN ('submitted','admin_reviewed','changes_requested','approved','rejected','cancelled'));
DROP TABLE IF EXISTS operations.proker_amendments;
