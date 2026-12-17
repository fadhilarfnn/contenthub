// ============================================================
// File      : db_test.go
// Proyek    : ContentHub (apps/api-go/internal/db)
// Deskripsi : Unit test konfigurasi pool SSL dan sanitasi kredensial PostgreSQL
//             tanpa menyentuh DATABASE_URL nyata.
// ============================================================

package db_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/contenthub/monorepo/apps/api-go/internal/db"
)

func TestBuildPoolConfigSSLAndSanitization(t *testing.T) {
	remoteCfg, err := db.BuildPoolConfig("postgresql://user:supersecret@db.neon.tech:5432/contenthub", false)
	if err != nil {
		t.Fatalf("expected valid remote DSN, got error: %v", err)
	}
	if remoteCfg.ConnConfig.TLSConfig == nil {
		t.Fatalf("expected TLSConfig to be enabled for online remote host")
	}
	if !remoteCfg.ConnConfig.TLSConfig.InsecureSkipVerify {
		t.Fatalf("expected InsecureSkipVerify=true when PGSSLREJECTUNAUTHORIZED is false")
	}

	strictCfg, err := db.BuildPoolConfig("postgresql://user:supersecret@db.neon.tech:5432/contenthub", true)
	if err != nil {
		t.Fatalf("expected valid remote DSN with strict TLS, got error: %v", err)
	}
	if strictCfg.ConnConfig.TLSConfig == nil || strictCfg.ConnConfig.TLSConfig.InsecureSkipVerify {
		t.Fatalf("expected InsecureSkipVerify=false when rejectUnauthorized is true")
	}

	disabledCfg, err := db.BuildPoolConfig("postgresql://user:supersecret@localhost:5432/contenthub?sslmode=disable", false)
	if err != nil {
		t.Fatalf("expected valid localhost DSN with sslmode=disable, got error: %v", err)
	}
	if disabledCfg.ConnConfig.TLSConfig != nil {
		t.Fatalf("expected TLSConfig=nil when sslmode=disable")
	}

	if _, err := db.BuildPoolConfig("not-a-valid-url", false); !errors.Is(err, db.ErrDatabaseUnavailable) {
		t.Fatalf("expected ErrDatabaseUnavailable for invalid URL, got %v", err)
	}

	if _, err := db.BuildPoolConfig("", false); !errors.Is(err, db.ErrDatabaseUnavailable) {
		t.Fatalf("expected ErrDatabaseUnavailable for empty URL, got %v", err)
	}

	sanitized := db.SanitizeDBErrorDetails(errors.New("connect failed for postgresql://admin:secret123@db.example.com:5432/prod"))
	if strings.Contains(sanitized, "secret123") {
		t.Fatalf("expected secret123 to be redacted, got: %s", sanitized)
	}
	if !strings.Contains(sanitized, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] placeholder in sanitized error, got: %s", sanitized)
	}
}
