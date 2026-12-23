package operations

import (
	"context"
	"strings"
	"testing"
)

func TestMilestoneDependencyCompositeProjectConstraints(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	tests := []struct {
		name       string
		table      string
		constraint string
		kind       string
		fragments  []string
	}{
		{
			name: "milestone composite key",
			table: "operations.proker_milestones",
			constraint: "proker_milestones_id_proker_unique",
			kind: "u",
			fragments: []string{"(id, proker_id)"},
		},
		{
			name: "dependency source belongs to parent Proker",
			table: "operations.milestone_dependencies",
			constraint: "milestone_dependencies_source_project_fk",
			kind: "f",
			fragments: []string{"(milestone_id, proker_id)", "operations.proker_milestones", "(id, proker_id)"},
		},
		{
			name: "dependency target belongs to parent Proker",
			table: "operations.milestone_dependencies",
			constraint: "milestone_dependencies_target_project_fk",
			kind: "f",
			fragments: []string{"(depends_on_milestone_id, proker_id)", "operations.proker_milestones", "(id, proker_id)"},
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
