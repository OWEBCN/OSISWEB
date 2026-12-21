package main

import (
	"context"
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
	}
	if databaseURL == "" || plainPassword == "" {
		return errors.New("DATABASE_URL and E2E_TEST_PASSWORD are required")
	}
	for _, username := range usernames {
		if username == "" {
			return errors.New("all seven E2E usernames are required")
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
	fmt.Println("isolated browser test accounts and recovery operator roles prepared")
	return nil
}
