package authz

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
)

func TestConfirmedRolePermissionGrantsMatchApprovedBaseline(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("OWEB_TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("set OWEB_TEST_DATABASE_URL to a dedicated PostgreSQL database ending in _test to run role-permission integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open role-permission test database: %v", err)
	}
	defer db.Close()

	var databaseName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(databaseName, "_test") {
		t.Fatalf("refusing role-permission tests against database %q", databaseName)
	}

	approved := [][2]string{
		{"pembina", "proposal.read"},
		{"pembina", "proposal.approve.final"},
		{"pembina", "finance.read"},
		{"pembina", "finance.approve.final"},
		{"ketua_osis", "proposal.read"},
		{"ketua_osis", "proposal.approve.stage"},
		{"ketua_osis", PermissionRoleAssignmentManage},
		{"wakil_ketua_osis", "proposal.read"},
		{"bendahara", "finance.read"},
		{"bendahara", "finance.record"},
		{"bendahara", "finance.disburse"},
		{"calon_anggota", "recruitment.apply"},
	}
	for _, pair := range approved {
		var exists bool
		if err := db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM access.role_permissions AS mapping
				INNER JOIN access.roles AS role ON role.id = mapping.role_id
				INNER JOIN access.permissions AS permission ON permission.id = mapping.permission_id
				WHERE role.role_code = $1
				  AND permission.permission_code = $2
			)
		`, pair[0], pair[1]).Scan(&exists); err != nil {
			t.Fatalf("check mapping %s -> %s: %v", pair[0], pair[1], err)
		}
		if !exists {
			t.Errorf("approved mapping %s -> %s is missing", pair[0], pair[1])
		}
	}

	forbidden := [][2]string{
		{"admin", "proposal.approve.final"},
		{"admin", PermissionRoleAssignmentManage},
		{"wakil_ketua_osis", PermissionRoleAssignmentManage},
		{"pembina", PermissionRoleAssignmentManage},
		{"sekretaris", PermissionRoleAssignmentManage},
		{"bendahara", PermissionRoleAssignmentManage},
		{"anggota", PermissionRoleAssignmentManage},
		{"admin", "finance.approve.final"},
		{"wakil_ketua_osis", "proposal.approve.stage"},
		{"ketua_osis", "proposal.approve.final"},
		{"ketua_osis", "finance.approve.final"},
		{"bendahara", "finance.approve.final"},
		{"sekretaris", "proposal.approve.final"},
		{"sekretaris", "finance.approve.final"},
		{"anggota", "proposal.approve.stage"},
	}
	for _, pair := range forbidden {
		var exists bool
		if err := db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM access.role_permissions AS mapping
				INNER JOIN access.roles AS role ON role.id = mapping.role_id
				INNER JOIN access.permissions AS permission ON permission.id = mapping.permission_id
				WHERE role.role_code = $1
				  AND permission.permission_code = $2
			)
		`, pair[0], pair[1]).Scan(&exists); err != nil {
			t.Fatalf("check forbidden mapping %s -> %s: %v", pair[0], pair[1], err)
		}
		if exists {
			t.Errorf("forbidden direct mapping %s -> %s unexpectedly exists", pair[0], pair[1])
		}
	}

	// New Finance Core permissions are catalog entries only until a reviewed
	// role/action matrix explicitly approves direct grants. Keep them default-deny
	// for every seeded role; legacy finance.disburse is a distinct permission.
	unapprovedFinancePermissions := []string{
		"finance.fund_request.create",
		"finance.fund_request.read",
		"finance.fund_request.review",
		"finance.fund_request.decide",
		"finance.fund_request.verify",
		"finance.fund_request.disburse",
		"finance.cashbook.post",
		"finance.cashbook.adjust",
	}
	seededRoles := []string{
		"admin",
		"pembina",
		"ketua_osis",
		"wakil_ketua_osis",
		"sekretaris",
		"bendahara",
		"anggota",
		"calon_anggota",
	}
	for _, permissionCode := range unapprovedFinancePermissions {
		var permissionExists bool
		if err := db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM access.permissions WHERE permission_code = $1
			)
		`, permissionCode).Scan(&permissionExists); err != nil {
			t.Fatalf("check Finance Core permission %s exists: %v", permissionCode, err)
		}
		if !permissionExists {
			t.Errorf("Finance Core permission %s is missing from the catalog", permissionCode)
			continue
		}
		var delegable bool
		if err := db.QueryRowContext(ctx, `
			SELECT is_delegable
			FROM access.permissions
			WHERE permission_code = $1
		`, permissionCode).Scan(&delegable); err != nil {
			t.Fatalf("check Finance Core permission %s delegability: %v", permissionCode, err)
		}
		if delegable {
			t.Errorf("Finance Core permission %s must remain non-delegable", permissionCode)
		}
		for _, roleCode := range seededRoles {
			var exists bool
			if err := db.QueryRowContext(ctx, `
				SELECT EXISTS (
					SELECT 1
					FROM access.role_permissions AS mapping
					INNER JOIN access.roles AS role ON role.id = mapping.role_id
					INNER JOIN access.permissions AS permission ON permission.id = mapping.permission_id
					WHERE role.role_code = $1
					  AND permission.permission_code = $2
				)
			`, roleCode, permissionCode).Scan(&exists); err != nil {
				t.Fatalf("check unapproved mapping %s -> %s: %v", roleCode, permissionCode, err)
			}
			if exists {
				t.Errorf("unapproved Finance Core mapping %s -> %s unexpectedly exists", roleCode, permissionCode)
			}
		}
	}

	var pembinaFinalDelegable bool
	if err := db.QueryRowContext(ctx, `
		SELECT is_delegable FROM access.permissions
		WHERE permission_code='proposal.approve.final'
	`).Scan(&pembinaFinalDelegable); err != nil {
		t.Fatal(err)
	}
	if pembinaFinalDelegable {
		t.Fatal("Pembina final proposal approval must never be delegable")
	}
	var financeFinalDelegable bool
	if err := db.QueryRowContext(ctx, `
		SELECT is_delegable FROM access.permissions
		WHERE permission_code='finance.approve.final'
	`).Scan(&financeFinalDelegable); err != nil {
		t.Fatal(err)
	}
	if financeFinalDelegable {
		t.Fatal("Pembina final finance approval must never be delegable")
	}
}
