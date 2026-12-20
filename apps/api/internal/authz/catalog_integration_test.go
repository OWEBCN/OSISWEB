package authz

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
)

func TestCanonicalRoleAndPermissionCatalogSeed(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("OWEB_TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("set OWEB_TEST_DATABASE_URL to a dedicated PostgreSQL database ending in _test to run catalog tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open authorization catalog test database: %v", err)
	}
	defer db.Close()

	var databaseName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(databaseName, "_test") {
		t.Fatalf("refusing to run authorization catalog tests against database %q", databaseName)
	}

	roleNames := map[string]string{
		"admin": "Admin",
		"pembina": "Pembina",
		"ketua_osis": "Ketua OSIS",
		"wakil_ketua_osis": "Wakil Ketua OSIS",
		"sekretaris": "Sekretaris",
		"bendahara": "Bendahara",
		"anggota": "Anggota",
		"calon_anggota": "Calon Anggota",
	}
	for roleCode, expectedName := range roleNames {
		var name string
		var system bool
		if err := db.QueryRowContext(ctx, `
			SELECT name, is_system
			FROM access.roles
			WHERE role_code = $1
		`, roleCode).Scan(&name, &system); err != nil {
			t.Errorf("role %q missing: %v", roleCode, err)
			continue
		}
		if name != expectedName || !system {
			t.Errorf("role %q name=%q is_system=%v, want name=%q and system=true",
				roleCode, name, system, expectedName)
		}
	}

	delegable := map[string]bool{
		"proposal.approve.stage": true,
		"proposal.approve.final": false,
		"finance.approve.final": false,
		"finance.disburse": false,
		"account.recover": false,
		"access.role_assignment.manage": false,
	}
	for permissionCode, expectedDelegable := range delegable {
		var isDelegable bool
		if err := db.QueryRowContext(ctx, `
			SELECT is_delegable
			FROM access.permissions
			WHERE permission_code = $1
		`, permissionCode).Scan(&isDelegable); err != nil {
			t.Errorf("permission %q missing: %v", permissionCode, err)
			continue
		}
		if isDelegable != expectedDelegable {
			t.Errorf("permission %q is_delegable=%v, want %v", permissionCode, isDelegable, expectedDelegable)
		}
	}

	var linkedCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM access.role_permissions AS mapping
		INNER JOIN access.roles AS role ON role.id = mapping.role_id
		WHERE role.role_code IN (
			'admin', 'pembina', 'ketua_osis', 'wakil_ketua_osis',
			'sekretaris', 'bendahara', 'anggota', 'calon_anggota'
		)
	`).Scan(&linkedCount); err != nil {
		t.Fatal(err)
	}
	if linkedCount != 0 {
		t.Fatalf("catalog seed unexpectedly granted %d role-permission mappings; grants require a separately reviewed matrix", linkedCount)
	}

	var invalidDelegableCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM access.permissions
		WHERE permission_code IN ('proposal.approve.final', 'finance.approve.final')
		  AND is_delegable = TRUE
	`).Scan(&invalidDelegableCount); err != nil {
		t.Fatal(err)
	}
	if invalidDelegableCount != 0 {
		t.Fatalf("found %d final approval permissions incorrectly marked delegable", invalidDelegableCount)
	}

	var permissionCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM access.permissions
		WHERE permission_code IN (
			'proposal.read', 'finance.read', 'member.read',
			'recruitment.apply', 'audit.read'
		)
	`).Scan(&permissionCount); err != nil {
		t.Fatal(err)
	}
	if permissionCount != 5 {
		t.Fatalf("core permission catalog entries = %d, want 5", permissionCount)
	}
}
