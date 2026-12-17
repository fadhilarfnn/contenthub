// ============================================================
// File      : db.go
// Proyek    : ContentHub (apps/api-go/internal/db)
// Deskripsi : Koneksi PostgreSQL online lewat DATABASE_URL + runner migrasi SQL idempoten
// ============================================================

package db

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	DefaultWorkspaceID      = "00000000-0000-0000-0000-000000000001"
	migrationAdvisoryLockID = int64(84729103)
)

var (
	ErrDatabaseUnavailable = errors.New("database unavailable")
	dsnCredentialsPattern  = regexp.MustCompile(`(?i)postgres(?:ql)?://\S+`)
	localHostnames         = map[string]bool{
		"localhost": true,
		"127.0.0.1": true,
		"::1":       true,
		"postgres":  true,
	}
	connectivitySQLStates = map[string]bool{
		"57P01": true,
		"57P03": true,
		"08001": true,
		"08006": true,
		"28P01": true,
		"3D000": true,
	}
)

type UnavailableError struct {
	Message string
	Details string
	Cause   error
}

func (e *UnavailableError) Error() string {
	return e.Message
}

func (e *UnavailableError) Unwrap() error {
	if e.Cause != nil {
		return e.Cause
	}
	return ErrDatabaseUnavailable
}

func (e *UnavailableError) Is(target error) bool {
	return target == ErrDatabaseUnavailable
}

func NewUnavailableError(message string, details string, cause error) error {
	return &UnavailableError{
		Message: message,
		Details: details,
		Cause:   cause,
	}
}

func SanitizeDBErrorDetails(err error) string {
	if err == nil {
		return ""
	}
	var unavail *UnavailableError
	if errors.As(err, &unavail) && unavail.Details != "" {
		return unavail.Details
	}
	return dsnCredentialsPattern.ReplaceAllString(err.Error(), "postgresql://[REDACTED]")
}

func IsDatabaseConnectivityError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrDatabaseUnavailable) {
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && connectivitySQLStates[pgErr.Code] {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{
		"connection refused",
		"failed to connect",
		"timeout expired",
		"connection terminated",
		"getaddrinfo",
		"no pg_hba.conf entry",
		"ssl",
		"dial error",
		"i/o timeout",
		"deadline exceeded",
		"connection reset",
		"no such host",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

func BuildPoolConfig(databaseURL string, rejectUnauthorized bool) (*pgxpool.Config, error) {
	trimmed := strings.TrimSpace(databaseURL)
	if trimmed == "" {
		return nil, NewUnavailableError(
			"Variabel lingkungan DATABASE_URL belum diatur. Atur DATABASE_URL ke PostgreSQL online Anda untuk menyimpan dan memuat data Pustaka Konten.",
			"",
			nil,
		)
	}

	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return nil, NewUnavailableError(
			"Format variabel lingkungan DATABASE_URL tidak valid. Pastikan menggunakan URL PostgreSQL yang benar.",
			SanitizeDBErrorDetails(err),
			err,
		)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "postgres" && scheme != "postgresql" {
		return nil, NewUnavailableError(
			"DATABASE_URL harus menggunakan skema postgres:// atau postgresql://.",
			"",
			nil,
		)
	}

	cfg, err := pgxpool.ParseConfig(trimmed)
	if err != nil {
		return nil, NewUnavailableError(
			"Format variabel lingkungan DATABASE_URL tidak valid. Pastikan menggunakan URL PostgreSQL yang benar.",
			SanitizeDBErrorDetails(err),
			err,
		)
	}

	sslMode := strings.ToLower(parsed.Query().Get("sslmode"))
	hostname := strings.ToLower(parsed.Hostname())
	isLocalHost := localHostnames[hostname]

	if sslMode == "disable" {
		cfg.ConnConfig.TLSConfig = nil
	} else if sslMode == "require" ||
		sslMode == "prefer" ||
		sslMode == "verify-ca" ||
		sslMode == "verify-full" ||
		!isLocalHost {
		cfg.ConnConfig.TLSConfig = &tls.Config{
			MinVersion:         tls.VersionTLS12,
			ServerName:         parsed.Hostname(),
			InsecureSkipVerify: !rejectUnauthorized && sslMode != "verify-full",
		}
	}

	cfg.MaxConns = 10
	cfg.MaxConnIdleTime = 30 * time.Second
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second

	return cfg, nil
}

type Options struct {
	MigrationsDir      string
	GetDatabaseURL     func() string
	RejectUnauthorized func() bool
}

type Manager struct {
	migrationsDir      string
	getDatabaseURL     func() string
	rejectUnauthorized func() bool

	mu                     sync.Mutex
	pool                   *pgxpool.Pool
	activeConnectionString string
	migrationReady         bool
	migrationCond          *sync.Cond
	migrationInFlight      bool
}

func NewManager(opts Options) *Manager {
	migrationsDir := strings.TrimSpace(opts.MigrationsDir)
	if migrationsDir == "" {
		migrationsDir = resolveDefaultMigrationsDir()
	} else if abs, err := filepath.Abs(migrationsDir); err == nil {
		migrationsDir = abs
	}

	getDatabaseURL := opts.GetDatabaseURL
	if getDatabaseURL == nil {
		getDatabaseURL = func() string { return os.Getenv("DATABASE_URL") }
	}

	rejectUnauthorized := opts.RejectUnauthorized
	if rejectUnauthorized == nil {
		rejectUnauthorized = func() bool {
			return strings.EqualFold(strings.TrimSpace(os.Getenv("PGSSLREJECTUNAUTHORIZED")), "true")
		}
	}

	m := &Manager{
		migrationsDir:      migrationsDir,
		getDatabaseURL:     getDatabaseURL,
		rejectUnauthorized: rejectUnauthorized,
	}
	m.migrationCond = sync.NewCond(&m.mu)
	return m
}

func resolveDefaultMigrationsDir() string {
	candidates := []string{
		"apps/api-go/internal/db/migrations",
		"internal/db/migrations",
	}
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for depth := 0; depth < 6; depth++ {
			for _, rel := range candidates {
				candidate := filepath.Join(dir, rel)
				if info, statErr := os.Stat(candidate); statErr == nil && info.IsDir() {
					if abs, absErr := filepath.Abs(candidate); absErr == nil {
						return abs
					}
					return candidate
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "internal/db/migrations"
}

func (m *Manager) resolvePool() (*pgxpool.Pool, error) {
	rawURL := strings.TrimSpace(m.getDatabaseURL())
	if rawURL == "" {
		return nil, NewUnavailableError(
			"Variabel lingkungan DATABASE_URL belum diatur. Atur DATABASE_URL ke PostgreSQL online Anda untuk menyimpan dan memuat data Pustaka Konten.",
			"",
			nil,
		)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.pool != nil && m.activeConnectionString == rawURL {
		return m.pool, nil
	}

	if m.pool != nil {
		m.pool.Close()
		m.pool = nil
		m.activeConnectionString = ""
		m.migrationReady = false
	}

	cfg, err := BuildPoolConfig(rawURL, m.rejectUnauthorized())
	if err != nil {
		return nil, err
	}

	nextPool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		return nil, NewUnavailableError(
			"Database PostgreSQL tidak dapat dijangkau melalui DATABASE_URL. Periksa apakah PostgreSQL online aktif dan kredensial benar.",
			SanitizeDBErrorDetails(err),
			err,
		)
	}

	m.pool = nextPool
	m.activeConnectionString = rawURL
	m.migrationReady = false
	return nextPool, nil
}

func (m *Manager) GetReadyPool(ctx context.Context) (*pgxpool.Pool, error) {
	pool, err := m.resolvePool()
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	for m.migrationInFlight {
		m.migrationCond.Wait()
	}
	if m.migrationReady && m.pool == pool {
		m.mu.Unlock()
		return pool, nil
	}
	m.migrationInFlight = true
	m.mu.Unlock()

	migErr := m.runMigrations(ctx, pool)

	m.mu.Lock()
	m.migrationInFlight = false
	if migErr == nil && m.pool == pool {
		m.migrationReady = true
	} else {
		m.migrationReady = false
	}
	m.migrationCond.Broadcast()
	m.mu.Unlock()

	if migErr != nil {
		return nil, migErr
	}
	return pool, nil
}

func (m *Manager) Ping(ctx context.Context) error {
	pool, err := m.GetReadyPool(ctx)
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, "SELECT 1"); err != nil {
		if IsDatabaseConnectivityError(err) {
			return NewUnavailableError(
				"Database PostgreSQL tidak dapat dijangkau melalui DATABASE_URL. Periksa status server PostgreSQL online dan kredensial koneksi.",
				SanitizeDBErrorDetails(err),
				err,
			)
		}
		return err
	}
	return nil
}

func (m *Manager) WarmUp(ctx context.Context) {
	if strings.TrimSpace(m.getDatabaseURL()) == "" {
		log.Println("[contenthub-db] DATABASE_URL belum diatur — server tetap berjalan dalam mode tanpa database sampai DATABASE_URL tersedia.")
		return
	}
	if _, err := m.GetReadyPool(ctx); err != nil {
		log.Printf(
			"[contenthub-db] Gagal terhubung/migrasi PostgreSQL saat startup (server tetap menyala): %s",
			SanitizeDBErrorDetails(err),
		)
		return
	}
	log.Println("[contenthub-db] PostgreSQL terhubung dan migrasi skema siap.")
}

func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pool != nil {
		m.pool.Close()
		m.pool = nil
		m.activeConnectionString = ""
		m.migrationReady = false
	}
}

func (m *Manager) runMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return NewUnavailableError(
			"Database PostgreSQL tidak dapat dijangkau melalui DATABASE_URL. Periksa apakah PostgreSQL online aktif dan kredensial benar.",
			SanitizeDBErrorDetails(err),
			err,
		)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationAdvisoryLockID); err != nil {
		if IsDatabaseConnectivityError(err) {
			return NewUnavailableError(
				"Database PostgreSQL tidak dapat dijangkau melalui DATABASE_URL.",
				SanitizeDBErrorDetails(err),
				err,
			)
		}
		return err
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = conn.Exec(unlockCtx, "SELECT pg_advisory_unlock($1)", migrationAdvisoryLockID)
	}()

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			filename TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		return err
	}

	applied := make(map[string]bool)
	rows, err := conn.Query(ctx, "SELECT filename FROM schema_migrations")
	if err != nil {
		return err
	}
	for rows.Next() {
		var name string
		if scanErr := rows.Scan(&name); scanErr != nil {
			rows.Close()
			return scanErr
		}
		applied[name] = true
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		rows.Close()
		return rowsErr
	}
	rows.Close()

	entries, err := os.ReadDir(m.migrationsDir)
	if err != nil {
		return fmt.Errorf("db.runMigrations.ReadDir(%s): %w", m.migrationsDir, err)
	}
	sqlFiles := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			sqlFiles = append(sqlFiles, entry.Name())
		}
	}
	sort.Strings(sqlFiles)

	if !applied["000001_init.sql"] {
		var exists bool
		if err := conn.QueryRow(ctx, "SELECT to_regclass('public.master_contents') IS NOT NULL AS exists").Scan(&exists); err != nil {
			return err
		}
		if exists {
			if _, err := conn.Exec(
				ctx,
				"INSERT INTO schema_migrations (filename) VALUES ($1) ON CONFLICT (filename) DO NOTHING",
				"000001_init.sql",
			); err != nil {
				return err
			}
			applied["000001_init.sql"] = true
		}
	}

	absBase := filepath.Clean(m.migrationsDir) + string(filepath.Separator)
	for _, file := range sqlFiles {
		if applied[file] {
			continue
		}
		fullPath := filepath.Clean(filepath.Join(m.migrationsDir, file))
		if !strings.HasPrefix(fullPath, absBase) {
			return fmt.Errorf("path migrasi tidak valid: %s", file)
		}
		sqlBytes, err := os.ReadFile(fullPath)
		if err != nil {
			return err
		}

		tx, err := conn.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("migrasi %s gagal: %w", file, err)
		}
		if _, err := tx.Exec(
			ctx,
			"INSERT INTO schema_migrations (filename) VALUES ($1) ON CONFLICT (filename) DO NOTHING",
			file,
		); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}

	_, err = conn.Exec(
		ctx,
		`INSERT INTO workspaces (id, name) VALUES ($1::uuid, $2) ON CONFLICT (id) DO NOTHING`,
		DefaultWorkspaceID,
		"ContentHub Default Workspace",
	)
	return err
}
