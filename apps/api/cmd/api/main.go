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
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/challenge"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/evidenceupload"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/evidencescan"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/mfa"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/member"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/operations"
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
	sessionService := session.NewService(db)
	authHandler, err := authn.NewHandler(
		db,
		sessionService,
		mfaService,
		challenge.NewService(db),
		trustedOrigins,
		environment,
	)
	if err != nil {
		return fmt.Errorf("configure authentication: %w", err)
	}

	authorizationService, err := authz.NewServiceWithConfig(db, authz.Config{
		KetuaPositionCode: os.Getenv("AUTHZ_KETUA_POSITION_CODE"),
		WakilPositionCode: os.Getenv("AUTHZ_WAKIL_POSITION_CODE"),
	})
	if err != nil {
		return fmt.Errorf("configure authorization: %w", err)
	}
	assignmentService, err := authz.NewAssignmentService(db, authorizationService)
	if err != nil {
		return fmt.Errorf("configure role assignment service: %w", err)
	}
	originGuard, err := authn.NewOriginGuard(trustedOrigins, environment)
	if err != nil {
		return fmt.Errorf("configure role assignment origin guard: %w", err)
	}
	assignmentHandler, err := authz.NewAssignmentHTTPHandler(
		assignmentService, sessionService, originGuard.Wrap,
	)
	if err != nil {
		return fmt.Errorf("configure role assignment HTTP handler: %w", err)
	}

	memberHandler, err := member.NewHandler(db, sessionService, authorizationService, originGuard.Wrap)
	if err != nil {
		return fmt.Errorf("configure member directory HTTP handler: %w", err)
	}

	operationsHandler, err := operations.NewHandler(db, sessionService, authorizationService, originGuard.Wrap)
	if err != nil {
		return fmt.Errorf("configure operational core HTTP handler: %w", err)
	}

	r2AccountID := strings.TrimSpace(os.Getenv("R2_ACCOUNT_ID"))
	r2Bucket := strings.TrimSpace(os.Getenv("R2_BUCKET"))
	r2AccessKeyID := strings.TrimSpace(os.Getenv("R2_ACCESS_KEY_ID"))
	r2SecretAccessKey := strings.TrimSpace(os.Getenv("R2_SECRET_ACCESS_KEY"))
	r2Endpoint := strings.TrimSpace(os.Getenv("R2_ENDPOINT"))
	r2Configured := 0
	for _, value := range []string{r2AccountID, r2Bucket, r2AccessKeyID, r2SecretAccessKey} {
		if value != "" { r2Configured++ }
	}
	var r2Presigner *objectstorage.R2Presigner
	if r2Configured != 0 && r2Configured != 4 {
		return errors.New("R2_ACCOUNT_ID, R2_BUCKET, R2_ACCESS_KEY_ID, and R2_SECRET_ACCESS_KEY must be configured together")
	}
	if r2Configured == 4 {
		r2Presigner, err = objectstorage.NewR2Presigner(objectstorage.R2Config{
			AccountID: r2AccountID, Endpoint: r2Endpoint, Bucket: r2Bucket,
			AccessKeyID: r2AccessKeyID, SecretAccessKey: r2SecretAccessKey,
		})
		if err != nil { return fmt.Errorf("configure private evidence object storage: %w", err) }
	}
	// The scanner remains unavailable by default. Setting CLAMAV_ADDRESS opts
	// into a private clamd endpoint; there is deliberately no clean fallback.
	var evidenceScanner evidencescan.Scanner
	clamAVAddress := strings.TrimSpace(os.Getenv("CLAMAV_ADDRESS"))
	if clamAVAddress != "" {
		clamAVScanner, scannerErr := evidencescan.NewClamAVScanner(
			clamAVAddress, objectstorage.MaxEvidenceFileBytes, 2*time.Minute,
		)
		if scannerErr != nil { return fmt.Errorf("configure ClamAV evidence scanner: %w", scannerErr) }
		evidenceScanner = clamAVScanner
	}
	evidenceUploadHandler, err := evidenceupload.NewHandler(db, sessionService, authorizationService, originGuard.Wrap, r2Presigner, evidenceScanner)
	if err != nil { return fmt.Errorf("configure evidence upload HTTP handler: %w", err) }

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           requestLogger(auditlog.HTTPMiddleware(authHandler.Middleware(newRouter(db, authHandler, assignmentHandler, memberHandler, operationsHandler, evidenceUploadHandler)))),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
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

type routeRegistrar interface {
	Register(*http.ServeMux)
}

func newRouter(db databasePinger, handlers ...routeRegistrar) http.Handler {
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

	for _, handler := range handlers {
		if handler != nil {
			handler.Register(mux)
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
