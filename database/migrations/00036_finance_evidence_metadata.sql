-- +goose Up
-- M2.4 evidence metadata foundation. This migration stores private object
-- references only; it does not expose upload/download or choose a storage vendor.

CREATE TABLE finance.fund_request_evidence (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    fund_request_id UUID NOT NULL,
    period_id UUID NOT NULL,
    label VARCHAR(240) NOT NULL,
    created_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT fund_request_evidence_label_check CHECK (length(trim(label)) BETWEEN 1 AND 240),
    CONSTRAINT fund_request_evidence_scope_unique UNIQUE (id,fund_request_id,period_id),
    CONSTRAINT fund_request_evidence_request_fk
      FOREIGN KEY (fund_request_id,period_id)
      REFERENCES finance.fund_requests(id,period_id) ON DELETE RESTRICT
);
CREATE INDEX fund_request_evidence_request_idx
  ON finance.fund_request_evidence(period_id,fund_request_id,created_at,id);

CREATE TABLE finance.fund_request_evidence_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    evidence_id UUID NOT NULL,
    fund_request_id UUID NOT NULL,
    period_id UUID NOT NULL,
    version_number INTEGER NOT NULL,
    storage_object_id UUID NOT NULL UNIQUE,
    original_file_name VARCHAR(255) NOT NULL,
    media_type VARCHAR(160) NOT NULL,
    byte_size BIGINT NOT NULL,
    checksum_sha256 CHAR(64) NOT NULL,
    scan_status VARCHAR(16) NOT NULL DEFAULT 'pending',
    uploaded_by UUID NOT NULL REFERENCES identity.users(id) ON DELETE RESTRICT,
    uploaded_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    scanned_by UUID REFERENCES identity.users(id) ON DELETE RESTRICT,
    scanned_at TIMESTAMPTZ,
    CONSTRAINT fund_request_evidence_version_number_check CHECK (version_number > 0),
    CONSTRAINT fund_request_evidence_file_name_check CHECK (
      length(trim(original_file_name)) BETWEEN 1 AND 255
      AND position('/' in original_file_name)=0
      AND position(chr(92) in original_file_name)=0
    ),
    CONSTRAINT fund_request_evidence_media_type_check CHECK (length(trim(media_type)) BETWEEN 1 AND 160),
    CONSTRAINT fund_request_evidence_byte_size_check CHECK (byte_size > 0),
    CONSTRAINT fund_request_evidence_checksum_check CHECK (checksum_sha256 ~ '^[0-9a-f]{64}$'),
    CONSTRAINT fund_request_evidence_scan_status_check CHECK (scan_status IN ('pending','clean','rejected')),
    CONSTRAINT fund_request_evidence_scan_pair CHECK (
      (scan_status='pending' AND scanned_by IS NULL AND scanned_at IS NULL)
      OR (scan_status IN ('clean','rejected') AND scanned_by IS NOT NULL AND scanned_at IS NOT NULL)
    ),
    CONSTRAINT fund_request_evidence_version_unique UNIQUE (evidence_id,version_number),
    CONSTRAINT fund_request_evidence_object_fk FOREIGN KEY (evidence_id,fund_request_id,period_id)
      REFERENCES finance.fund_request_evidence(id,fund_request_id,period_id) ON DELETE RESTRICT
);
CREATE INDEX fund_request_evidence_versions_latest_idx
  ON finance.fund_request_evidence_versions(evidence_id,version_number DESC);

-- Evidence labels and version contents are retained. A scanner may record one
-- terminal result for a pending object; it cannot rewrite the object metadata.
-- +goose StatementBegin
CREATE FUNCTION finance.guard_fund_request_evidence()
RETURNS trigger LANGUAGE plpgsql AS $evidence_guard$
BEGIN
  RAISE EXCEPTION 'fund request evidence metadata is append-only';
END;
$evidence_guard$;

CREATE FUNCTION finance.guard_fund_request_evidence_version()
RETURNS trigger LANGUAGE plpgsql AS $evidence_version_guard$
BEGIN
  IF TG_OP='DELETE' THEN
    RAISE EXCEPTION 'fund request evidence versions are retained';
  END IF;
  IF TG_OP='INSERT' THEN
    IF NEW.scan_status<>'pending' OR NEW.scanned_by IS NOT NULL OR NEW.scanned_at IS NOT NULL THEN
      RAISE EXCEPTION 'new evidence versions must await malware scanning';
    END IF;
    RETURN NEW;
  END IF;
  IF NEW.id IS DISTINCT FROM OLD.id
     OR NEW.evidence_id IS DISTINCT FROM OLD.evidence_id
     OR NEW.fund_request_id IS DISTINCT FROM OLD.fund_request_id
     OR NEW.period_id IS DISTINCT FROM OLD.period_id
     OR NEW.version_number IS DISTINCT FROM OLD.version_number
     OR NEW.storage_object_id IS DISTINCT FROM OLD.storage_object_id
     OR NEW.original_file_name IS DISTINCT FROM OLD.original_file_name
     OR NEW.media_type IS DISTINCT FROM OLD.media_type
     OR NEW.byte_size IS DISTINCT FROM OLD.byte_size
     OR NEW.checksum_sha256 IS DISTINCT FROM OLD.checksum_sha256
     OR NEW.uploaded_by IS DISTINCT FROM OLD.uploaded_by
     OR NEW.uploaded_at IS DISTINCT FROM OLD.uploaded_at
     OR OLD.scan_status<>'pending'
     OR NEW.scan_status NOT IN ('clean','rejected')
     OR NEW.scanned_by IS NULL OR NEW.scanned_at IS NULL THEN
    RAISE EXCEPTION 'evidence version metadata is immutable; only one scan result may be recorded';
  END IF;
  RETURN NEW;
END;
$evidence_version_guard$;

CREATE FUNCTION finance.guard_fund_request_evidence_status()
RETURNS trigger LANGUAGE plpgsql AS $evidence_status_guard$
BEGIN
  IF NEW.evidence_status='provided' AND OLD.evidence_status<>'provided' THEN
    IF NOT EXISTS (
      SELECT 1 FROM finance.fund_request_evidence e
      WHERE e.fund_request_id=NEW.id AND e.period_id=NEW.period_id
    ) OR EXISTS (
      SELECT 1
      FROM finance.fund_request_evidence e
      LEFT JOIN LATERAL (
        SELECT v.scan_status
        FROM finance.fund_request_evidence_versions v
        WHERE v.evidence_id=e.id
        ORDER BY v.version_number DESC
        LIMIT 1
      ) latest ON TRUE
      WHERE e.fund_request_id=NEW.id AND e.period_id=NEW.period_id
        AND latest.scan_status IS DISTINCT FROM 'clean'
    ) THEN
      RAISE EXCEPTION 'fund request evidence must have a latest clean scanned version before being marked provided';
    END IF;
  END IF;
  RETURN NEW;
END;
$evidence_status_guard$;
-- +goose StatementEnd

CREATE TRIGGER fund_request_evidence_immutable
BEFORE UPDATE OR DELETE ON finance.fund_request_evidence
FOR EACH ROW EXECUTE FUNCTION finance.guard_fund_request_evidence();
CREATE TRIGGER fund_request_evidence_no_truncate
BEFORE TRUNCATE ON finance.fund_request_evidence
FOR EACH STATEMENT EXECUTE FUNCTION finance.guard_fund_request_evidence();
CREATE TRIGGER fund_request_evidence_version_guard
BEFORE INSERT OR UPDATE OR DELETE ON finance.fund_request_evidence_versions
FOR EACH ROW EXECUTE FUNCTION finance.guard_fund_request_evidence_version();
CREATE TRIGGER fund_request_evidence_versions_no_truncate
BEFORE TRUNCATE ON finance.fund_request_evidence_versions
FOR EACH STATEMENT EXECUTE FUNCTION finance.guard_fund_request_evidence();
CREATE TRIGGER fund_request_evidence_status_guard
BEFORE UPDATE OF evidence_status ON finance.fund_requests
FOR EACH ROW EXECUTE FUNCTION finance.guard_fund_request_evidence_status();

-- +goose Down
-- +goose StatementBegin
DO $finance_evidence_rollback_guard$
BEGIN
  IF EXISTS (SELECT 1 FROM finance.fund_request_evidence)
     OR EXISTS (SELECT 1 FROM finance.fund_request_evidence_versions) THEN
    RAISE EXCEPTION 'cannot roll back finance evidence metadata after evidence history exists';
  END IF;
END;
$finance_evidence_rollback_guard$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS fund_request_evidence_status_guard ON finance.fund_requests;
DROP TRIGGER IF EXISTS fund_request_evidence_versions_no_truncate ON finance.fund_request_evidence_versions;
DROP TRIGGER IF EXISTS fund_request_evidence_version_guard ON finance.fund_request_evidence_versions;
DROP TRIGGER IF EXISTS fund_request_evidence_no_truncate ON finance.fund_request_evidence;
DROP TRIGGER IF EXISTS fund_request_evidence_immutable ON finance.fund_request_evidence;
DROP FUNCTION IF EXISTS finance.guard_fund_request_evidence_status();
DROP FUNCTION IF EXISTS finance.guard_fund_request_evidence_version();
DROP FUNCTION IF EXISTS finance.guard_fund_request_evidence();
DROP TABLE IF EXISTS finance.fund_request_evidence_versions;
DROP TABLE IF EXISTS finance.fund_request_evidence;
