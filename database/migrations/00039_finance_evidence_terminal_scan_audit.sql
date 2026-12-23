-- +goose Up
-- Couple every terminal evidence scan transition to its immutable audit event
-- inside PostgreSQL. This covers both the Go service path and direct SQL
-- updates made by a runtime role that is allowed to update evidence rows.
--
-- The audit INSERT is part of the UPDATE statement's transaction: if it fails,
-- the scan transition fails as well. Runtime roles must not own these tables,
-- disable triggers, or alter this function.

-- +goose StatementBegin
CREATE FUNCTION finance.audit_terminal_evidence_scan()
RETURNS trigger
LANGUAGE plpgsql
AS $evidence_scan_audit$
BEGIN
  IF OLD.scan_status='pending'
     AND NEW.scan_status IN ('clean','rejected') THEN
    INSERT INTO audit.events (
      actor_user_id,
      actor_type,
      actor_label,
      action,
      entity_type,
      entity_id,
      outcome
    ) VALUES (
      NULL,
      'system',
      'finance-evidence-scanner',
      'finance.evidence.scan.' || NEW.scan_status,
      'finance_evidence_version',
      NEW.id,
      'success'
    );
  END IF;
  RETURN NEW;
END;
$evidence_scan_audit$;
-- +goose StatementEnd

CREATE TRIGGER fund_request_evidence_terminal_scan_audit
AFTER UPDATE OF scan_status ON finance.fund_request_evidence_versions
FOR EACH ROW
WHEN (OLD.scan_status='pending' AND NEW.scan_status IN ('clean','rejected'))
EXECUTE FUNCTION finance.audit_terminal_evidence_scan();

-- +goose Down
DROP TRIGGER IF EXISTS fund_request_evidence_terminal_scan_audit
  ON finance.fund_request_evidence_versions;
DROP FUNCTION IF EXISTS finance.audit_terminal_evidence_scan();
