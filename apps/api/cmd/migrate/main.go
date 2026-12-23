package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"github.com/pressly/goose/v3"
)

const migrationDirectory = "database/migrations"

func main() {
	if err := run(); err != nil {
		slog.Error("database migration command failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required; copy .env.example to .env and configure it")
	}

	command := "up"
	if len(os.Args) > 1 {
		command = strings.ToLower(strings.TrimSpace(os.Args[1]))
	}
	if len(os.Args) > 2 {
		return fmt.Errorf("usage: go run ./apps/api/cmd/migrate [up|status|version|down]")
	}

	switch command {
	case "up", "status", "version", "down":
	default:
		return fmt.Errorf("unsupported migration command %q; use up, status, version, or down", command)
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open PostgreSQL connection: %w", err)
	}
	defer db.Close()

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("configure Goose dialect: %w", err)
	}

	slog.Info("running database migration command", "command", command, "directory", migrationDirectory)
	if err := goose.RunContext(ctx, command, db, migrationDirectory); err != nil {
		return err
	}

	return nil
}
