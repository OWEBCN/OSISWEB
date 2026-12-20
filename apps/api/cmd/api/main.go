package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authn"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/challenge"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/mfa"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		slog.Error("OWEB API stopped", "error", err)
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

	startupCtx, startupCancel := context.WithTimeout(context.Background(), 10*time.Second)
	db, err := database.Open(startupCtx, databaseURL)
	startupCancel()
	if err != nil {
		return errors.New("connect to PostgreSQL: " + err.Error())
	}
	defer db.Close()

	mfaKey, err := mfa.DecodeEncryptionKey(os.Getenv("MFA_ENCRYPTION_KEY"))
	if err != nil {
		return errors.New("MFA_ENCRYPTION_KEY must be set to a base64-encoded 32-byte key; generate a local value with openssl rand -base64 32")
	}
	mfaService, err := mfa.NewService(db, mfaKey, "OWEB")
	if err != nil {
		return err
	}
	environment := strings.TrimSpace(os.Getenv("APP_ENV"))
	if environment == "" {
		environment = "development"
	}
	trustedOrigins := strings.Split(os.Getenv("TRUSTED_ORIGINS"), ",")
	authHandler, err := authn.NewHandler(
		db,
		session.NewService(db),
		mfaService,
		challenge.NewService(db),
		trustedOrigins,
		environment,
	)
	if err != nil {
		return fmt.Errorf("configure authentication: %w", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           requestLogger(auditlog.HTTPMiddleware(authHandler.Middleware(newRouter(db, authHandler)))),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErrors := make(chan error, 1)
	go func() {
		slog.Info("starting OWEB API", "port", port, "database", "connected")
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	select {
	case <-ctx.Done():
		slog.Info("shutdown signal received")
	case err := <-serverErrors:
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}

	return nil
}

type databasePinger interface {
	PingContext(context.Context) error
}

func newRouter(db databasePinger, authHandlers ...*authn.Handler) http.Handler {
	mux := http.NewServeMux()

	// Liveness reports whether the HTTP process is running.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Readiness reports whether the API can reach its required database.
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if db == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_ready"})
			return
		}

		pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.PingContext(pingCtx); err != nil {
			slog.Warn("database readiness check failed", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_ready"})
			return
		}

		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	mux.HandleFunc("GET /api/v1", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"service": "oweb-api",
			"version": "v1",
		})
	})

	for _, authHandler := range authHandlers {
		if authHandler != nil {
			authHandler.Register(mux)
		}
	}

	return mux
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := jsonEncode(w, value); err != nil {
		slog.Error("failed to write JSON response", "error", err)
	}
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		next.ServeHTTP(w, r)
		slog.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"duration_ms", time.Since(startedAt).Milliseconds(),
		)
	})
}
