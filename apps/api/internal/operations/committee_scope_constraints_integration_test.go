package operations

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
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

func TestOperationalHistoryRejectsCrossProjectTargets(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)

	var periodID, membershipID, actorID string
	err := db.QueryRowContext(context.Background(), `
		SELECT ms.period_id::text, ms.id::text, u.id::text
		FROM organization.memberships ms
		CROSS JOIN LATERAL (SELECT id FROM identity.users ORDER BY id LIMIT 1) u
		ORDER BY ms.id
		LIMIT 1
	`).Scan(&periodID, &membershipID, &actorID)
	if err != nil {
		t.Skipf("integration database has no membership/user fixture: %v", err)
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

	projectA := createProject(fmt.Sprintf("hist_a_%d", time.Now().UnixNano()))
	projectB := createProject(fmt.Sprintf("hist_b_%d", time.Now().UnixNano()))

	var committeeMemberID, sectionID, roleID string
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO operations.committee_members
			(proker_id, period_id, membership_id, role_label, assigned_by)
		VALUES($1::uuid, $2::uuid, $3::uuid, 'Test role', $4::uuid)
		RETURNING id::text
	`, projectB, periodID, membershipID, actorID).Scan(&committeeMemberID); err != nil {
		t.Fatalf("create committee member fixture: %v", err)
	}
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO operations.committee_sections(proker_id, name)
		VALUES($1::uuid, 'Foreign section')
		RETURNING id::text
	`, projectB).Scan(&sectionID); err != nil {
		t.Fatalf("create committee section fixture: %v", err)
	}
	if err := db.QueryRowContext(context.Background(), `
		INSERT INTO operations.proker_roles
			(proker_id, period_id, membership_id, role_code, assigned_by)
		VALUES($1::uuid, $2::uuid, $3::uuid, 'ketua_pelaksana', $4::uuid)
		RETURNING id::text
	`, projectB, periodID, membershipID, actorID).Scan(&roleID); err != nil {
		t.Fatalf("create Proker role fixture: %v", err)
	}

	attempts := []struct {
		name string
		query string
		args []any
	}{
		{
			name: "committee member belongs to another Proker",
			query: `INSERT INTO operations.committee_events
				(proker_id, committee_member_id, actor_user_id, event_type, after_state)
				VALUES($1::uuid, $2::uuid, $3::uuid, 'member_assigned', '{}'::jsonb)`,
			args: []any{projectA, committeeMemberID, actorID},
		},
		{
			name: "committee section belongs to another Proker",
			query: `INSERT INTO operations.committee_events
				(proker_id, section_id, actor_user_id, event_type, after_state)
				VALUES($1::uuid, $2::uuid, $3::uuid, 'section_created', '{}'::jsonb)`,
			args: []any{projectA, sectionID, actorID},
		},
		{
			name: "Proker role belongs to another Proker",
			query: `INSERT INTO operations.proker_role_events
				(proker_id, proker_role_id, actor_user_id, event_type, after_state)
				VALUES($1::uuid, $2::uuid, $3::uuid, 'assigned', '{}'::jsonb)`,
			args: []any{projectA, roleID, actorID},
		},
	}

	for _, tc := range attempts {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := db.BeginTx(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err := tx.ExecContext(context.Background(), tc.query, tc.args...); err == nil {
				t.Fatal("cross-project history target was accepted")
			}
		})
	}
}
