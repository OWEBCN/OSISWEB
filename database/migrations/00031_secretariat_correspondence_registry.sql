-- +goose Up
-- M2.3 metadata-only correspondence and document register.
-- This migration deliberately does not create binary storage or generate letter numbers.
CREATE TABLE operations.correspondence_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_id UUID NOT NULL REFERENCES organization.periods(id) ON DELETE RESTRICT,
    direction VARCHAR(12) NOT NULL,
    reference_number VARCHAR(100),
    subject VARCHAR(240) NOT NULL,
    counterparty_name VARCHAR(180) NOT NULL DEFAULT '',
    correspondence_date DATE,
    received_at DATE,
    sent_at DATE,
    status VARCHAR(16) NOT NULL DEFAULT 'registered',
    notes TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT correspondence_direction_check CHECK (direction IN ('incoming','outgoing')),
    CONSTRAINT correspondence_status_check CHECK (status IN ('registered','in_progress','completed','archived')),
    CONSTRAINT correspondence_subject_nonempty CHECK (length(trim(subject)) > 0),
    CONSTRAINT correspondence_reference_nonempty CHECK (reference_number IS NULL OR length(trim(reference_number)) > 0),
    CONSTRAINT correspondence_direction_dates_check CHECK (
      (direction='incoming' AND sent_at IS NULL) OR
      (direction='outgoing' AND received_at IS NULL)
    ),
    CONSTRAINT correspondence_id_period_unique UNIQUE (id, period_id)
);
CREATE INDEX correspondence_period_direction_date_idx
  ON operations.correspondence_records(period_id, direction, correspondence_date DESC, created_at DESC);
CREATE UNIQUE INDEX correspondence_period_reference_unique_idx
  ON operations.correspondence_records(period_id, direction, lower(reference_number))
  WHERE reference_number IS NOT NULL;

CREATE TABLE operations.correspondence_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    correspondence_id UUID NOT NULL REFERENCES operations.correspondence_records(id) ON DELETE RESTRICT,
    actor_user_id UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    event_type VARCHAR(20) NOT NULL CHECK (event_type IN ('created','updated')),
    before_state JSONB,
    after_state JSONB NOT NULL CHECK (jsonb_typeof(after_state)='object'),
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX correspondence_events_history_idx
  ON operations.correspondence_events(correspondence_id, created_at, id);
CREATE TRIGGER correspondence_events_immutable
BEFORE UPDATE OR DELETE ON operations.correspondence_events
FOR EACH ROW EXECUTE FUNCTION operations.reject_immutable_history_mutation();

-- A logical document and its metadata-only versions. Binary upload is intentionally absent.
CREATE TABLE operations.document_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_id UUID NOT NULL REFERENCES organization.periods(id) ON DELETE RESTRICT,
    correspondence_id UUID,
    title VARCHAR(240) NOT NULL,
    category VARCHAR(48) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT document_title_nonempty CHECK (length(trim(title)) > 0),
    CONSTRAINT document_category_nonempty CHECK (length(trim(category)) > 0),
    CONSTRAINT document_correspondence_period_fk FOREIGN KEY (correspondence_id, period_id)
      REFERENCES operations.correspondence_records(id, period_id) ON DELETE RESTRICT,
    CONSTRAINT document_id_period_unique UNIQUE (id, period_id)
);
CREATE INDEX document_records_period_category_idx
  ON operations.document_records(period_id, category, created_at DESC);

CREATE TABLE operations.document_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id UUID NOT NULL REFERENCES operations.document_records(id) ON DELETE RESTRICT,
    version_number INTEGER NOT NULL,
    file_name VARCHAR(240) NOT NULL,
    media_type VARCHAR(120) NOT NULL,
    byte_size BIGINT,
    checksum_sha256 CHAR(64),
    metadata_note TEXT NOT NULL DEFAULT '',
    recorded_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT document_version_positive CHECK (version_number > 0),
    CONSTRAINT document_version_filename_nonempty CHECK (length(trim(file_name)) > 0),
    CONSTRAINT document_version_media_type_nonempty CHECK (length(trim(media_type)) > 0),
    CONSTRAINT document_version_size_check CHECK (byte_size IS NULL OR byte_size >= 0),
    CONSTRAINT document_version_checksum_check CHECK (checksum_sha256 IS NULL OR checksum_sha256 ~ '^[0-9a-f]{64}$'),
    CONSTRAINT document_version_unique UNIQUE (document_id, version_number)
);
CREATE INDEX document_versions_history_idx
  ON operations.document_versions(document_id, version_number DESC);

CREATE TRIGGER document_versions_immutable
BEFORE UPDATE OR DELETE ON operations.document_versions
FOR EACH ROW EXECUTE FUNCTION operations.reject_immutable_history_mutation();

INSERT INTO access.permissions(permission_code, resource, action, description, is_delegable)
VALUES
 ('secretariat.correspondence.read','correspondence','read','Read period-scoped incoming and outgoing correspondence register.',FALSE),
 ('secretariat.correspondence.manage','correspondence','manage','Create and update period-scoped correspondence metadata.',FALSE),
 ('secretariat.documents.read','document_register','read','Read period-scoped document metadata and version register.',FALSE),
 ('secretariat.documents.manage','document_register','manage','Create and record metadata-only document versions.',FALSE)
ON CONFLICT (permission_code) DO UPDATE SET
 resource=EXCLUDED.resource, action=EXCLUDED.action,
 description=EXCLUDED.description, is_delegable=FALSE;

-- +goose Down
DELETE FROM access.permissions p
WHERE p.permission_code IN ('secretariat.correspondence.read','secretariat.correspondence.manage','secretariat.documents.read','secretariat.documents.manage')
AND NOT EXISTS (SELECT 1 FROM access.role_permissions rp WHERE rp.permission_id=p.id)
AND NOT EXISTS (SELECT 1 FROM access.delegation_permissions dp WHERE dp.permission_id=p.id);
DROP TRIGGER IF EXISTS correspondence_events_immutable ON operations.correspondence_events;
DROP TRIGGER IF EXISTS document_versions_immutable ON operations.document_versions;
DROP TABLE IF EXISTS operations.document_versions;
DROP TABLE IF EXISTS operations.document_records;
DROP TABLE IF EXISTS operations.correspondence_events;
DROP TABLE IF EXISTS operations.correspondence_records;
