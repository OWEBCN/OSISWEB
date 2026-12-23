package authz

import (
	"context"
	"testing"
)

func TestMemberReadGrantMatchesApprovedRolesOnly(t *testing.T) {
	f := newFixture(t)
	rows, err := f.db.QueryContext(context.Background(), `
		SELECT role.role_code
		FROM access.role_permissions AS mapping
		INNER JOIN access.roles AS role ON role.id = mapping.role_id
		INNER JOIN access.permissions AS permission ON permission.id = mapping.permission_id
		WHERE permission.permission_code = 'member.read'
		ORDER BY role.role_code
	`)
	if err != nil {
		t.Fatalf("query member.read grants: %v", err)
	}
	defer rows.Close()

	var got []string
	for rows.Next() {
		var roleCode string
		if err := rows.Scan(&roleCode); err != nil {
			t.Fatal(err)
		}
		got = append(got, roleCode)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	want := []string{"ketua_osis", "pembina"}
	if len(got) != len(want) {
		t.Fatalf("member.read grants=%v, want exactly %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("member.read grants=%v, want exactly %v", got, want)
		}
	}
}

func TestMemberReadPermissionIsNotGrantedToMutationOrTechnicalRoles(t *testing.T) {
	f := newFixture(t)
	var count int
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COUNT(*)
		FROM access.role_permissions AS mapping
		INNER JOIN access.roles AS role ON role.id = mapping.role_id
		INNER JOIN access.permissions AS permission ON permission.id = mapping.permission_id
		WHERE permission.permission_code IN ('member.manage', 'organization.division.manage')
		  AND role.role_code IN (
		      'admin', 'sekretaris', 'bendahara', 'anggota',
		      'calon_anggota', 'wakil_ketua_osis'
		  )
	`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("found %d unapproved member/division grants, want 0", count)
	}
}
