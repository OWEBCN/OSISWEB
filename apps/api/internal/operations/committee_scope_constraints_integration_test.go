package operations

import (
	"context"
	"strings"
	"testing"
)

func TestCommitteeAndProjectRoleHistoryCompositeScopeConstraints(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)

	tests := []struct {
		name       string
		table      string
		constraint string
		kind       string
		fragments  []string
	}{
		{
			name: "committee member composite key",
			table: "operations.committee_members",
			constraint: "committee_members_id_proker_unique",
			kind: "u",
			fragments: []string{"(id, proker_id)"},
		},
		{
			name: "committee event member project binding",
			table: "operations.committee_events",
			constraint: "committee_events_member_proker_fk",
			kind: "f",
			fragments: []string{"(committee_member_id, proker_id)", "operations.committee_members", "(id, proker_id)"},
		},
		{
			name: "committee event section project binding",
			table: "operations.committee_events",
			constraint: "committee_events_section_proker_fk",
			kind: "f",
			fragments: []string{"(section_id, proker_id)", "operations.committee_sections", "(id, proker_id)"},
		},
		{
			name: "project role composite key",
			table: "operations.proker_roles",
			constraint: "proker_roles_id_proker_unique",
			kind: "u",
			fragments: []string{"(id, proker_id)"},
		},
		{
			name: "project role event project binding",
			table: "operations.proker_role_events",
			constraint: "proker_role_events_role_proker_fk",
			kind: "f",
			fragments: []string{"(proker_role_id, proker_id)", "operations.proker_roles", "(id, proker_id)"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var kind string
			var validated bool
			var definition string
			err := db.QueryRowContext(context.Background(), `
				SELECT c.contype::text, c.convalidated, pg_get_constraintdef(c.oid)
				FROM pg_constraint c
				WHERE c.conrelid = $1::regclass AND c.conname = $2
			`, tc.table, tc.constraint).Scan(&kind, &validated, &definition)
			if err != nil {
				t.Fatalf("read constraint %s: %v", tc.constraint, err)
			}
			if kind != tc.kind {
				t.Fatalf("constraint %s type=%q, want %q", tc.constraint, kind, tc.kind)
			}
			if !validated {
				t.Fatalf("constraint %s is not validated", tc.constraint)
			}
			for _, fragment := range tc.fragments {
				if !strings.Contains(definition, fragment) {
					t.Errorf("constraint %s definition %q does not contain %q", tc.constraint, definition, fragment)
				}
			}
		})
	}
}
