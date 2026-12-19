// ============================================================
// File      : main.go (cmd/api)
// Proyek    : ContentHub
// Deskripsi : HTTP API Server Go terhubung ke PostgreSQL (DATABASE_URL),
//             Google Identity Services auth, dan binary packages/dsl-rust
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
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/auth"
	"github.com/contenthub/monorepo/apps/api-go/internal/db"
	"github.com/contenthub/monorepo/apps/api-go/internal/drive"
	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
	"github.com/contenthub/monorepo/apps/api-go/internal/httpapi"
	"github.com/contenthub/monorepo/apps/api-go/internal/instagram"
	"github.com/contenthub/monorepo/apps/api-go/internal/library"
	"github.com/contenthub/monorepo/apps/api-go/internal/secrets"
	"github.com/joho/godotenv"
)

func loadDotEnvIfPresent() {
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	dir := cwd
	for depth := 0; depth < 6; depth++ {
		envPath := filepath.Join(dir, ".env")
		if info, statErr := os.Stat(envPath); statErr == nil && !info.IsDir() {
			// godotenv.Load tidak menimpa variabel OS yang sudah disetel
			_ = godotenv.Load(envPath)
			return
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
}

func main() {
	loadDotEnvIfPresent()

	port := strings.TrimSpace(os.Getenv("API_PORT"))
	if port == "" {
		port = "8080"
	}
	host := strings.TrimSpace(os.Getenv("API_HOST"))
	addr := host + ":" + port

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dbMgr := db.NewManager(db.Options{})
	defer dbMgr.Close()

	repo := library.NewRepository(dbMgr)

	dslRunner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		log.Fatalf("[contenthub-api-go] gagal menginisialisasi packages/dsl-rust runner: %v", err)
	}

	authCtrl := auth.NewController(auth.Options{})
	driveClient := drive.NewClient(drive.Options{})
	igClient := instagram.NewClient(instagram.Options{})
	secretCipher := secrets.NewCipher(secrets.Options{})

	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.NewRouterWithServices(repo, dslRunner, authCtrl, driveClient, igClient, secretCipher),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("[contenthub-api-go] Express-parity Go API aktif di http://%s", addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[contenthub-api-go] server listen failed: %v", fmt.Errorf("api.ListenAndServe: %w", err))
		}
	}()

	// Jalankan koneksi + migrasi PostgreSQL secara non-blocking agar web tetap terbuka
	// walaupun DATABASE_URL belum diatur atau database sedang tidak dapat dijangkau.
	go func() {
		warmCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		dbMgr.WarmUp(warmCtx)

		cleaned, cleanErr := repo.FailStaleActivePublications(warmCtx, library.StalePublicationThreshold)
		if cleanErr != nil {
			if !errors.Is(cleanErr, db.ErrDatabaseUnavailable) {
				log.Printf("[contenthub-api-go] gagal membersihkan publikasi menggantung saat startup: %s", db.SanitizeDBErrorDetails(cleanErr))
			}
			return
		}
		if cleaned > 0 {
			log.Printf("[contenthub-api-go] pembersihan startup: %d publikasi menggantung ditandai failed (%s).", cleaned, library.PublicationErrorCodeInterrupted)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("[contenthub-api-go] graceful shutdown error: %v", fmt.Errorf("api.Shutdown: %w", err))
	}
}
