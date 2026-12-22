-- +goose Up
-- M2.2 Proker proposal workflow and immutable version/decision history.
ALTER TABLE operations.prokers
    ADD COLUMN workflow_status VARCHAR(24) NOT NULL DEFAULT 'draft',
    ADD CONSTRAINT prokers_workflow_status_check
      CHECK (workflow_status IN ('draft','submitted','admin_reviewed','changes_requested','approved','rejected','cancelled'));

CREATE TABLE operations.proker_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL REFERENCES operations.prokers(id) ON DELETE RESTRICT,
    version_number INTEGER NOT NULL CHECK (version_number > 0),
    snapshot JSONB NOT NULL CHECK (jsonb_typeof(snapshot) = 'object'),
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT proker_versions_number_unique UNIQUE (proker_id, version_number),
    CONSTRAINT proker_versions_id_proker_unique UNIQUE (id, proker_id)
);

CREATE TABLE operations.proker_workflow_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proker_id UUID NOT NULL REFERENCES operations.prokers(id) ON DELETE RESTRICT,
    version_id UUID,
    action VARCHAR(32) NOT NULL,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    reason TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(metadata) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT proker_workflow_version_proker_fk FOREIGN KEY (version_id, proker_id)
      REFERENCES operations.proker_versions(id, proker_id) ON DELETE RESTRICT,
    CONSTRAINT proker_workflow_action_check CHECK (action IN ('submitted','admin_reviewed','changes_requested','approved','rejected','cancelled'))
);
CREATE INDEX proker_workflow_events_history_idx
    ON operations.proker_workflow_events(proker_id, created_at DESC, id);

-- +goose StatementBegin
CREATE FUNCTION operations.reject_immutable_history_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'operational history is immutable';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER proker_versions_immutable
BEFORE UPDATE OR DELETE ON operations.proker_versions
FOR EACH ROW EXECUTE FUNCTION operations.reject_immutable_history_mutation();

CREATE TRIGGER proker_workflow_events_immutable
BEFORE UPDATE OR DELETE ON operations.proker_workflow_events
FOR EACH ROW EXECUTE FUNCTION operations.reject_immutable_history_mutation();

INSERT INTO access.permissions(permission_code, resource, action, description, is_delegable)
VALUES
 ('proker.submit','proker','submit','Submit a draft Proker version for administrative review.',FALSE),
 ('proker.admin_review','proker','admin_review','Perform the non-delegable administrative review of a submitted Proker.',FALSE),
 ('proker.approve','proker','approve','Approve or reject an administratively reviewed Proker; may be explicitly delegated by Ketua OSIS.',TRUE),
 ('proker.cancel','proker','cancel','Cancel a Proker with a mandatory reason.',FALSE)
ON CONFLICT (permission_code) DO UPDATE SET
 resource=EXCLUDED.resource, action=EXCLUDED.action,
 description=EXCLUDED.description, is_delegable=EXCLUDED.is_delegable;

-- +goose Down
DELETE FROM access.permissions
WHERE permission_code IN ('proker.submit','proker.admin_review','proker.approve','proker.cancel')
AND NOT EXISTS (SELECT 1 FROM access.role_permissions rp WHERE rp.permission_id=access.permissions.id)
AND NOT EXISTS (SELECT 1 FROM access.delegation_permissions dp WHERE dp.permission_id=access.permissions.id);
DROP TRIGGER IF EXISTS proker_workflow_events_immutable ON operations.proker_workflow_events;
DROP TRIGGER IF EXISTS proker_versions_immutable ON operations.proker_versions;
DROP FUNCTION IF EXISTS operations.reject_immutable_history_mutation();
DROP TABLE IF EXISTS operations.proker_workflow_events;
DROP TABLE IF EXISTS operations.proker_versions;
ALTER TABLE operations.prokers DROP CONSTRAINT IF EXISTS prokers_workflow_status_check;
ALTER TABLE operations.prokers DROP COLUMN IF EXISTS workflow_status;
