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
	}
	if databaseURL == "" || plainPassword == "" || usernames[0] == "" || usernames[1] == "" || usernames[2] == "" || usernames[3] == "" || usernames[4] == "" {
		return errors.New("DATABASE_URL, all five E2E usernames, and E2E_TEST_PASSWORD are required")
	}
	seen := make(map[string]struct{}, len(usernames))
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
		if index >= 3 {
			roleCode := "admin"
			if index == 4 {
				roleCode = "pembina"
			}
			_, err = db.ExecContext(ctx, `
				INSERT INTO access.user_role_assignments (user_id, role_id, scope_type)
				SELECT $1::uuid, role.id, 'global'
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
