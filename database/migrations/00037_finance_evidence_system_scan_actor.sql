-- +goose Up
-- Allow the approved evidence scanner service to record a terminal verdict
-- without impersonating a human identity. The immutable audit event is written
-- in the same database transaction by internal/evidencescan.

ALTER TABLE finance.fund_request_evidence_versions
  ADD COLUMN scanned_actor_type VARCHAR(16),
  ADD COLUMN scanned_actor_label VARCHAR(160);

-- Preserve the provenance of any existing human-recorded terminal scans.
UPDATE finance.fund_request_evidence_versions
SET scanned_actor_type='user'
WHERE scan_status IN ('clean','rejected');

ALTER TABLE finance.fund_request_evidence_versions
  DROP CONSTRAINT fund_request_evidence_scan_pair,
  ADD CONSTRAINT fund_request_evidence_scan_pair CHECK (
    (scan_status='pending'
      AND scanned_by IS NULL AND scanned_at IS NULL
      AND scanned_actor_type IS NULL AND scanned_actor_label IS NULL)
    OR
    (scan_status IN ('clean','rejected') AND scanned_at IS NOT NULL AND scanned_actor_type IS NOT NULL AND (
      (scanned_actor_type='user' AND scanned_by IS NOT NULL AND scanned_actor_label IS NULL)
      OR
      (scanned_actor_type='system' AND scanned_by IS NULL
        AND scanned_actor_label IS NOT NULL AND scanned_actor_label='finance-evidence-scanner')
    ))
  );

-- Keep the transition one-way and all uploaded object metadata immutable.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION finance.guard_fund_request_evidence_version()
RETURNS trigger LANGUAGE plpgsql AS $evidence_version_guard$
BEGIN
  IF TG_OP='DELETE' THEN
    RAISE EXCEPTION 'fund request evidence versions are retained';
  END IF;
  IF TG_OP='INSERT' THEN
    IF NEW.scan_status<>'pending'
       OR NEW.scanned_by IS NOT NULL OR NEW.scanned_at IS NOT NULL
       OR NEW.scanned_actor_type IS NOT NULL OR NEW.scanned_actor_label IS NOT NULL THEN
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
     OR NEW.scanned_by IS NOT NULL
     OR NEW.scanned_actor_type IS DISTINCT FROM 'system'
     OR NEW.scanned_actor_label IS DISTINCT FROM 'finance-evidence-scanner'
     OR NEW.scanned_at IS NULL THEN
    RAISE EXCEPTION 'evidence version metadata is immutable; only the approved system scanner may record one terminal result';
  END IF;
  RETURN NEW;
END;
$evidence_version_guard$;
-- +goose StatementEnd

-- +goose Down
-- System scan rows cannot be represented by the previous scanned_by-only
-- constraint. Refuse rollback rather than discarding scanner provenance.
-- +goose StatementBegin
DO $evidence_scan_rollback_guard$
BEGIN
  IF EXISTS (
    SELECT 1 FROM finance.fund_request_evidence_versions
    WHERE scanned_actor_type='system'
  ) THEN
    RAISE EXCEPTION 'cannot roll back system-scanned evidence while its audit provenance exists';
  END IF;
END;
$evidence_scan_rollback_guard$;
-- +goose StatementEnd

ALTER TABLE finance.fund_request_evidence_versions
  DROP CONSTRAINT fund_request_evidence_scan_pair,
  ADD CONSTRAINT fund_request_evidence_scan_pair CHECK (
    (scan_status='pending' AND scanned_by IS NULL AND scanned_at IS NULL)
    OR (scan_status IN ('clean','rejected') AND scanned_by IS NOT NULL AND scanned_at IS NOT NULL)
  );

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION finance.guard_fund_request_evidence_version()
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
-- +goose StatementEnd

ALTER TABLE finance.fund_request_evidence_versions
  DROP COLUMN scanned_actor_label,
  DROP COLUMN scanned_actor_type;
