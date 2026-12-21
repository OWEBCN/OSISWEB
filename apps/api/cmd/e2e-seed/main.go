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
	username := strings.TrimSpace(os.Getenv("E2E_TEST_USERNAME"))
	plainPassword := os.Getenv("E2E_TEST_PASSWORD")
	if databaseURL == "" || username == "" || plainPassword == "" {
		return errors.New("DATABASE_URL, E2E_TEST_USERNAME, and E2E_TEST_PASSWORD are required")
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
	_, err = db.ExecContext(ctx, `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, $2, 'active')
		ON CONFLICT (username) DO UPDATE
		SET password_hash = EXCLUDED.password_hash,
		    status = 'active',
		    must_change_password = FALSE,
		    updated_at = clock_timestamp()
	`, username, hash)
	if err != nil {
		return fmt.Errorf("create isolated browser test account: %w", err)
	}
	fmt.Println("isolated browser test account prepared")
	return nil
}
