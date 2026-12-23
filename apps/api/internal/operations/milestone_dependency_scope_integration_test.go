package operations

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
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

func TestMilestoneDependencyRejectsCrossProjectEndpoints(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	periodID := createPeriodLockFixture(t, db, "draft")

	var actorID string
	if err := db.QueryRowContext(context.Background(), `
		SELECT id::text FROM identity.users ORDER BY id LIMIT 1
	`).Scan(&actorID); err != nil {
		t.Skipf("integration database has no identity user fixture: %v", err)
	}

	createProject := func(code string) string {
		t.Helper()
		var id string
		err := db.QueryRowContext(context.Background(), `
			INSERT INTO operations.prokers(period_id, code, title, created_by)
			VALUES($1::uuid, $2, $2, $3::uuid)
			RETURNING id::text
		`, periodID, code, actorID).Scan(&id)
		if err != nil {
			t.Fatalf("create project %s: %v", code, err)
		}
		return id
	}
	createMilestone := func(projectID, title string) string {
		t.Helper()
		var id string
		err := db.QueryRowContext(context.Background(), `
			INSERT INTO operations.proker_milestones(proker_id, title, created_by)
			VALUES($1::uuid, $2, $3::uuid)
			RETURNING id::text
		`, projectID, title, actorID).Scan(&id)
		if err != nil {
			t.Fatalf("create milestone %s: %v", title, err)
		}
		return id
	}

	projectA := createProject(fmt.Sprintf("mdscope_a_%d", time.Now().UnixNano()))
	projectB := createProject(fmt.Sprintf("mdscope_b_%d", time.Now().UnixNano()))
	milestoneA := createMilestone(projectA, "Source milestone")
	milestoneB := createMilestone(projectB, "Foreign target milestone")

	for _, tc := range []struct {
		name    string
		project string
		source  string
		target  string
	}{
		{name: "foreign target", project: projectA, source: milestoneA, target: milestoneB},
		{name: "foreign source", project: projectB, source: milestoneA, target: milestoneB},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := db.BeginTx(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			_, err = tx.ExecContext(context.Background(), `
				INSERT INTO operations.milestone_dependencies
					(milestone_id, depends_on_milestone_id, proker_id, created_by)
				VALUES($1::uuid, $2::uuid, $3::uuid, $4::uuid)
			`, tc.source, tc.target, tc.project, actorID)
			if err == nil {
				t.Fatal("cross-project milestone dependency was accepted")
			}
		})
	}
}
