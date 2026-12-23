package authz

import (
	"context"
	"testing"
)

func TestDelegationHistoryExcludesLegacyRowsWithoutGrantPeriod(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	if _, err := f.db.ExecContext(context.Background(), `
		UPDATE access.permissions SET is_delegable=TRUE WHERE permission_code=$1
	`, f.permissionCode); err != nil {
		t.Fatalf("enable approved test permission: %v", err)
	}

	// Simulate a pre-migration legacy row. Disable only user triggers inside
	// this isolated integration-test database transaction; production code
	// never disables or bypasses these guards.
	tx, err := f.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin legacy fixture transaction: %v", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(context.Background(), "ALTER TABLE access.delegations DISABLE TRIGGER USER"); err != nil {
		t.Fatalf("temporarily disable delegation guards for legacy fixture: %v", err)
	}
	if _, err := tx.ExecContext(context.Background(), `
		UPDATE access.delegations SET grant_period_id=NULL WHERE id=$1::uuid
	`, executive.delegationID); err != nil {
		t.Fatalf("mark delegation as legacy: %v", err)
	}
	if _, err := tx.ExecContext(context.Background(), "ALTER TABLE access.delegations ENABLE TRIGGER USER"); err != nil {
		t.Fatalf("restore delegation guards: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit legacy fixture: %v", err)
	}

	history, err := NewDelegationHistoryService(f.db, executive.config)
	if err != nil {
		t.Fatalf("NewDelegationHistoryService: %v", err)
	}
	for _, actorID := range []string{executive.grantorID, executive.delegateID} {
		page, err := history.ListVisible(context.Background(), actorID, DelegationHistoryFilter{Status: "all"})
		if err != nil {
			t.Fatalf("ListVisible for legacy grantor/delegate: %v", err)
		}
		if len(page.Items) != 0 {
			t.Fatalf("legacy NULL-period delegation must not appear in ordinary history for %s: %+v", actorID, page.Items)
		}
	}

	var periodID *string
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT grant_period_id::text FROM access.delegations WHERE id=$1::uuid
	`, executive.delegationID).Scan(&periodID); err != nil {
		t.Fatalf("verify legacy period remains unresolved: %v", err)
	}
	if periodID != nil {
		t.Fatalf("legacy grant period must remain NULL, got %v", *periodID)
	}
}
