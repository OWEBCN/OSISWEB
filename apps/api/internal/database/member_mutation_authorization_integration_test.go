package database

import (
	"context"
	"testing"
	"time"
)

func TestMemberMutationRoleCatalogUsesNarrowApprovedGrants(t *testing.T) {
	db := openAuditIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	expected := []struct {
		role       string
		permission string
	}{
		{"ketua_osis", "member.profile.manage"},
		{"ketua_osis", "member.number.manage"},
		{"ketua_psdm", "member.profile.manage"},
		{"ketua_psdm", "member.coaching.manage"},
		{"sekretaris_bph", "member.number.manage"},
		{"sekretaris_bph", "membership.administer"},
		{"pembina", "member.change.approve"},
	}

	for _, item := range expected {
		var granted bool
		err := db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM access.roles AS role
				JOIN access.role_permissions AS mapping ON mapping.role_id = role.id
				JOIN access.permissions AS permission ON permission.id = mapping.permission_id
				WHERE role.role_code = $1
				  AND permission.permission_code = $2
			)
		`, item.role, item.permission).Scan(&granted)
		if err != nil {
			t.Fatalf("check %s -> %s grant: %v", item.role, item.permission, err)
		}
		if !granted {
			t.Errorf("expected approved grant %s -> %s is missing", item.role, item.permission)
		}
	}

	for _, roleCode := range []string{"ketua_psdm", "sekretaris_bph"} {
		var roleExists bool
		if err := db.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM access.roles WHERE role_code = $1)
		`, roleCode).Scan(&roleExists); err != nil {
			t.Fatalf("check role %s: %v", roleCode, err)
		}
		if !roleExists {
			t.Errorf("expected role %s is missing", roleCode)
		}
	}

	var broadManageGrants int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM access.role_permissions AS mapping
		JOIN access.permissions AS permission ON permission.id = mapping.permission_id
		WHERE permission.permission_code = 'member.manage'
	`).Scan(&broadManageGrants); err != nil {
		t.Fatalf("count broad member.manage grants: %v", err)
	}
	if broadManageGrants != 0 {
		t.Errorf("member.manage must remain default-deny; found %d grants", broadManageGrants)
	}

	var unexpectedReadGrants int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM access.role_permissions AS mapping
		JOIN access.roles AS role ON role.id = mapping.role_id
		JOIN access.permissions AS permission ON permission.id = mapping.permission_id
		WHERE role.role_code IN ('ketua_psdm', 'sekretaris_bph')
		  AND permission.permission_code = 'member.read'
	`).Scan(&unexpectedReadGrants); err != nil {
		t.Fatalf("count unexpected directory read grants: %v", err)
	}
	if unexpectedReadGrants != 0 {
		t.Errorf("PSDM chair and BPH secretary must not receive implicit directory read; found %d grants", unexpectedReadGrants)
	}
}
