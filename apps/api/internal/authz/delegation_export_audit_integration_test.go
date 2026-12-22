package authz

import (
	"context"
	"testing"
)

func TestDelegationExportAuditIsStructuredAndAppendOnly(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)

	id, err := RecordDelegationExportAttempt(context.Background(), f.db, DelegationExportAuditRecord{
		ActorUserID: executive.grantorID,
		GrantPeriodID: executive.periodID,
		StatusFilter: "period_closed",
		Outcome: "success",
		ResultCount: 3,
		RequestID: "delegation-export-test",
	})
	if err != nil {
		t.Fatalf("RecordDelegationExportAttempt: %v", err)
	}
	var actorID, periodID, status, outcome, requestID string
	var count int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT actor_user_id::text, grant_period_id::text, status_filter,
		       outcome, result_count, request_id
		FROM audit.delegation_export_events WHERE id=$1::uuid
	`, id).Scan(&actorID, &periodID, &status, &outcome, &count, &requestID); err != nil {
		t.Fatalf("read structured export audit event: %v", err)
	}
	if actorID != executive.grantorID || periodID != executive.periodID ||
		status != "period_closed" || outcome != "success" || count != 3 ||
		requestID != "delegation-export-test" {
		t.Fatalf("unexpected export audit record: actor=%s period=%s status=%s outcome=%s count=%d request=%s",
			actorID, periodID, status, outcome, count, requestID)
	}
	if _, err := f.db.ExecContext(context.Background(),
		"UPDATE audit.delegation_export_events SET result_count=99 WHERE id=$1::uuid", id); err == nil {
		t.Fatal("export audit events must reject updates")
	}
	if _, err := f.db.ExecContext(context.Background(),
		"DELETE FROM audit.delegation_export_events WHERE id=$1::uuid", id); err == nil {
		t.Fatal("export audit events must reject deletes")
	}
}

func TestDelegationExportAuditRejectsInvalidOrSensitiveShape(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	_, err := RecordDelegationExportAttempt(context.Background(), f.db, DelegationExportAuditRecord{
		ActorUserID: executive.grantorID,
		GrantPeriodID: executive.periodID,
		StatusFilter: "all",
		Outcome: "failure",
		ResultCount: 1,
	})
	if err != ErrInvalidDelegationExportAudit {
		t.Fatalf("expected invalid failure count to be rejected, got %v", err)
	}
	_, err = RecordDelegationExportAttempt(context.Background(), f.db, DelegationExportAuditRecord{
		ActorUserID: executive.grantorID,
		GrantPeriodID: executive.periodID,
		StatusFilter: "all",
		Outcome: "success",
		ResultCount: -1,
	})
	if err != ErrInvalidDelegationExportAudit {
		t.Fatalf("expected negative count to be rejected, got %v", err)
	}
}

func TestDelegationExportAuditRejectsCountsAbovePDFLimit(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	_, err := RecordDelegationExportAttempt(context.Background(), f.db, DelegationExportAuditRecord{
		ActorUserID: executive.grantorID,
		GrantPeriodID: executive.periodID,
		StatusFilter: "all",
		Outcome: "success",
		ResultCount: MaxDelegationPDFExportRecords + 1,
	})
	if err != ErrInvalidDelegationExportAudit {
		t.Fatalf("expected export audit count above PDF limit to be rejected, got %v", err)
	}
}


func TestDelegationExportAuditDatabaseRejectsCountsAbovePDFLimit(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	_, err := f.db.ExecContext(context.Background(), `
		INSERT INTO audit.delegation_export_events
			(actor_user_id, grant_period_id, status_filter, outcome, result_count)
		VALUES ($1::uuid, $2::uuid, 'all', 'success', $3)
	`, executive.grantorID, executive.periodID, MaxDelegationPDFExportRecords+1)
	if err == nil {
		t.Fatal("database must reject export audit counts above the PDF limit")
	}
}
