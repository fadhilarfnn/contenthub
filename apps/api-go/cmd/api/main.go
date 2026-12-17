// ============================================================
// File      : main.go (cmd/api)
// Proyek    : ContentHub
// Deskripsi : Stateless HTTP API Server terhubung ke PostgreSQL & binary packages/dsl-rust
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
	"github.com/contenthub/monorepo/apps/api-go/internal/httpapi"
	"github.com/contenthub/monorepo/apps/api-go/internal/library"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8080"
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = buildFallbackDSN()
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatalf("invalid DATABASE_URL: %v", err)
	}
	poolConfig.MaxConns = 10
	poolConfig.MinConns = 1
	poolConfig.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		log.Fatalf("failed to create pgx pool: %v", err)
	}
	defer pool.Close()

	repo := library.NewRepository(pool)
	initCtx, initCancel := context.WithTimeout(ctx, 5*time.Second)
	if err := repo.EnsureDefaultWorkspace(initCtx); err != nil {
		log.Printf("warning: PostgreSQL unavailable during startup (running in degraded mode): %v", err)
	}
	initCancel()

	dslRunner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		log.Fatalf("failed to initialize packages/dsl-rust runner: %v", err)
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           httpapi.NewRouter(repo, dslRunner),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("contenthub api-go listening on :%s", port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server listen failed: %v", fmt.Errorf("api.ListenAndServe: %w", err))
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", fmt.Errorf("api.Shutdown: %w", err))
	}
}

func buildFallbackDSN() string {
	host := getenvOrDefault("POSTGRES_HOST", "127.0.0.1")
	port := getenvOrDefault("POSTGRES_PORT", "5432")
	user := getenvOrDefault("POSTGRES_USER", "contenthub")
	pass := getenvOrDefault("POSTGRES_PASSWORD", "change-me-db-password")
	db := getenvOrDefault("POSTGRES_DB", "contenthub_db")
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, pass, host, port, db)
}

func getenvOrDefault(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
