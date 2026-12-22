package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/password"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "e2e fixture setup failed:", err)
		os.Exit(1)
	}
}

func run() error {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	plainPassword := os.Getenv("E2E_TEST_PASSWORD")
	usernames := []string{
		strings.TrimSpace(os.Getenv("E2E_TEST_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_MFA_TEST_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_PASSWORD_CHANGE_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_ADMIN_RECOVERY_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_PEMBINA_REVIEW_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_MFA_RESET_TARGET_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_LOGIN_TEST_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_OPERATIONS_TEST_USERNAME")),
	}
	if databaseURL == "" || plainPassword == "" {
		return errors.New("DATABASE_URL and E2E_TEST_PASSWORD are required")
	}
	for _, username := range usernames {
		if username == "" {
			return errors.New("all eight E2E usernames are required")
		}
	}
	seen := make(map[string]struct{}, len(usernames))
	for _, username := range usernames {
		if _, exists := seen[username]; exists {
			return errors.New("all real API browser test accounts must be distinct")
		}
		seen[username] = struct{}{}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect to test database: %w", err)
	}
	defer db.Close()

	var databaseName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		return fmt.Errorf("verify test database: %w", err)
	}
	if !strings.HasSuffix(databaseName, "_test") {
		return fmt.Errorf("refusing to seed database %q: test database name must end in _test", databaseName)
	}

	hash, err := password.Hash(plainPassword)
	if err != nil {
		return fmt.Errorf("hash test password: %w", err)
	}
	for index, username := range usernames {
		var userID string
		err = db.QueryRowContext(ctx, `
			INSERT INTO identity.users (username, password_hash, status)
			VALUES ($1, $2, 'active')
			ON CONFLICT (username) DO UPDATE
			SET password_hash = EXCLUDED.password_hash,
			    status = 'active',
			    must_change_password = FALSE,
			    updated_at = clock_timestamp()
			RETURNING id::text
		`, username, hash).Scan(&userID)
		if err != nil {
			return fmt.Errorf("create isolated browser test account: %w", err)
		}

		// Only the three dedicated recovery actors receive privileged roles.
		// The standalone login account at index 6 must remain a regular user.
		if index >= 3 && index <= 5 {
			roleCode := "admin"
			if index == 4 {
				roleCode = "pembina"
			}
			_, err = db.ExecContext(ctx, `
				INSERT INTO access.user_role_assignments (user_id, role_id, scope_type, reason)
				SELECT $1::uuid, role.id, 'global', 'Isolated role fixture for ephemeral browser E2E'
				FROM access.roles AS role
				WHERE role.role_code = $2
				  AND NOT EXISTS (
				    SELECT 1 FROM access.user_role_assignments AS assignment
				    WHERE assignment.user_id = $1::uuid
				      AND assignment.role_id = role.id
				      AND assignment.scope_type = 'global'
				      AND assignment.revoked_at IS NULL
				  )
			`, userID, roleCode)
			if err != nil {
				return fmt.Errorf("assign isolated %s test role: %w", roleCode, err)
			}
		}
	}
	// Persist a real Proker so project-scope authorization tests cannot pass
	// merely because the requested project ID does not exist.
	var ordinaryUserID string
	if err := db.QueryRowContext(ctx, "SELECT id::text FROM identity.users WHERE username=$1", usernames[6]).Scan(&ordinaryUserID); err != nil {
		return fmt.Errorf("resolve ordinary E2E account: %w", err)
	}
	var activePeriodID string
	err = db.QueryRowContext(ctx, "SELECT id::text FROM organization.periods WHERE status='active'").Scan(&activePeriodID)
	if errors.Is(err, sql.ErrNoRows) {
		err = db.QueryRowContext(ctx, "INSERT INTO organization.periods(period_code,name,starts_on,status) VALUES('E2E-OPERATIONS','Ephemeral Operational E2E',CURRENT_DATE,'active') RETURNING id::text").Scan(&activePeriodID)
	}
	if err != nil {
		return fmt.Errorf("prepare active period for operational E2E: %w", err)
	}
	// A separate test-only actor receives only the workflow permissions needed
	// for the positive Proker lifecycle E2E. This role exists only in the
	// disposable *_test database and is never granted in product migrations.
	var operationsUserID string
	if err := db.QueryRowContext(ctx, "SELECT id::text FROM identity.users WHERE username=$1", usernames[7]).Scan(&operationsUserID); err != nil {
		return fmt.Errorf("resolve operational workflow E2E account: %w", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.roles(role_code,name,description,is_system)
		VALUES('e2e_operations_workflow','E2E Operational Workflow','Test-only role in disposable E2E database.',FALSE)
		ON CONFLICT(role_code) DO UPDATE SET name=EXCLUDED.name,description=EXCLUDED.description
	`); err != nil {
		return fmt.Errorf("prepare test-only operational role: %w", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id)
		SELECT role.id, permission.id
		FROM access.roles role
		CROSS JOIN access.permissions permission
		WHERE role.role_code='e2e_operations_workflow'
		  AND permission.permission_code IN ('proker.create','proker.read','proker.update','proker.submit','proker.admin_review','proker.approve')
		ON CONFLICT DO NOTHING
	`); err != nil {
		return fmt.Errorf("grant test-only operational workflow permissions: %w", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id,reason)
		SELECT $1::uuid,role.id,'period',$2::uuid,'Test-only scoped grant for disposable Operational Core E2E'
		FROM access.roles role WHERE role.role_code='e2e_operations_workflow'
		  AND NOT EXISTS (
		    SELECT 1 FROM access.user_role_assignments assignment
		    WHERE assignment.user_id=$1::uuid AND assignment.role_id=role.id
		      AND assignment.scope_type='period' AND assignment.period_id=$2::uuid
		      AND assignment.revoked_at IS NULL
		  )
	`, operationsUserID, activePeriodID); err != nil {
		return fmt.Errorf("assign test-only operational workflow permissions: %w", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO operations.prokers(id,period_id,code,title,purpose,description,status,created_by)
		VALUES('77777777-7777-4777-8777-777777777777'::uuid,$1::uuid,
		       'E2E-OPS-DEFAULT-DENY','Operational E2E authorization fixture',
		       'Synthetic project for real API authorization regression tests.',
		       'Ephemeral fixture only; no production records or grants.',
		       'draft',$2::uuid)
		ON CONFLICT (id) DO UPDATE
		SET period_id=EXCLUDED.period_id, code=EXCLUDED.code, title=EXCLUDED.title,
		    purpose=EXCLUDED.purpose, description=EXCLUDED.description,
		    status='draft', updated_at=CURRENT_TIMESTAMP
	`, activePeriodID, ordinaryUserID); err != nil {
		return fmt.Errorf("prepare synthetic Operational Core Proker: %w", err)
	}
	fmt.Println("isolated browser accounts, test-only workflow actor, and default-deny Proker fixture prepared")
	return nil
}
