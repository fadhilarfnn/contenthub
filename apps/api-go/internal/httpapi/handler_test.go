// ============================================================
// File      : handler_test.go
// Proyek    : ContentHub (apps/api-go/internal/httpapi)
// Deskripsi : Integration test end-to-end (Go HTTP API -> PostgreSQL -> packages/dsl-rust CLI)
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
	"github.com/contenthub/monorepo/apps/api-go/internal/httpapi"
	"github.com/contenthub/monorepo/apps/api-go/internal/library"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testCompliantScript = `[HOOK 0.0-3.0s]
visual: Close-up diagram antrean paket data memerah
verbal: Kenapa server API tiba-tiba lambat saat trafik naik?
context: Rahasianya ada di ukuran connection pool database.

[KONSEP_INTI 3.0-12.0s]
Connection pool membatasi jumlah koneksi aktif ke PostgreSQL agar CPU database tidak habis oleh context switching.

[ANALOGI 12.0-22.0s]
Bayangkan kasir minimarket: membuka 200 meja kasir di toko sempit justru membuat antrean macet dibanding 8 kasir cepat yang teratur.

[NARASI 22.0-35.0s]
Gunakan rumus jumlah core CPU dikali dua ditambah satu spindle efektif untuk menentukan batas koneksi optimal pada pool aplikasi Go Anda.

[VISUAL_TEXT 22.0-35.0s]
Rumus Pool: (2 x Core CPU) + 1

[VISUAL_CUE 22.0-35.0s]
Tampilkan highlight hijau dan panah fokus pada grafik throughput di titik 17 koneksi.

[RECAP/CTA 35.0-42.0s]
Simpan rumus pool ini dan tulis ukuran pool produksi Anda di kolom komentar.`

const testFlawedScript = `[HOOK 0.0-3.0s]
Sebelum kita mulai jangan lupa tekan tombol ikuti dulu ya!

[KONSEP_INTI 3.0-12.0s]
Indeks B-Tree mempercepat pencarian baris pada tabel besar.

[NARASI 12.0-24.0s]
Indeks B-Tree menjaga kunci tetap terurut pada struktur pohon berimbang.

[VISUAL_TEXT 12.0-24.0s]
Indeks B-Tree menjaga kunci tetap terurut pada struktur pohon berimbang.

[VISUAL_CUE 30.0-36.0s]
Tampilkan layar terminal biasa.`

func TestSeriesContentAndRustValidationEndToEnd(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://contenthub:change-me-db-password@127.0.0.1:5432/contenthub_db?sslmode=disable"
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("skipping postgres integration test: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("postgres not reachable: %v", err)
	}

	repo := library.NewRepository(pool)
	if err := repo.EnsureDefaultWorkspace(ctx); err != nil {
		t.Fatalf("EnsureDefaultWorkspace failed: %v", err)
	}

	runner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		t.Fatalf("NewRunnerFromEnv failed: %v", err)
	}

	router := httpapi.NewRouter(repo, runner)

	// 1. Create Series
	createSeriesReq := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/series",
		bytes.NewBufferString(`{"name":"Test Seri Go Rust","description":"Uji integrasi PostgreSQL"}`),
	)
	createSeriesRes := httptest.NewRecorder()
	router.ServeHTTP(createSeriesRes, createSeriesReq)
	if createSeriesRes.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating series, got %d: %s", createSeriesRes.Code, createSeriesRes.Body.String())
	}
	var series library.Series
	if err := json.Unmarshal(createSeriesRes.Body.Bytes(), &series); err != nil {
		t.Fatalf("decode series failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM series WHERE id = $1::uuid", series.ID)
	})

	// 2. Create MasterContent with flawed script
	createContentBody, _ := json.Marshal(map[string]any{
		"series_id":    series.ID,
		"title":        "Episode 1: Uji Validasi B-Tree",
		"content_type": "education",
		"script_dsl":   testFlawedScript,
	})
	createContentReq := httptest.NewRequest(http.MethodPost, "/api/v1/contents", bytes.NewReader(createContentBody))
	createContentRes := httptest.NewRecorder()
	router.ServeHTTP(createContentRes, createContentReq)
	if createContentRes.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating content, got %d: %s", createContentRes.Code, createContentRes.Body.String())
	}
	var content library.MasterContent
	if err := json.Unmarshal(createContentRes.Body.Bytes(), &content); err != nil {
		t.Fatalf("decode content failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM master_contents WHERE id = $1::uuid", content.ID)
	})

	// 3. Validate flawed script via packages/dsl-rust -> persists failure run
	valFailReq := httptest.NewRequest(http.MethodPost, "/api/v1/contents/"+content.ID+"/validate", bytes.NewBufferString(`{"default_platform":"tiktok"}`))
	valFailRes := httptest.NewRecorder()
	router.ServeHTTP(valFailRes, valFailReq)
	if valFailRes.Code != http.StatusOK {
		t.Fatalf("expected 200 on validation, got %d: %s", valFailRes.Code, valFailRes.Body.String())
	}
	var failRun library.ValidationRunResult
	if err := json.Unmarshal(valFailRes.Body.Bytes(), &failRun); err != nil {
		t.Fatalf("decode fail run: %v", err)
	}
	if failRun.Passed {
		t.Fatalf("expected flawed script to fail validation, got score=%d passed=true", failRun.Score)
	}
	if len(failRun.Issues) == 0 {
		t.Fatalf("expected validation issues from Rust DSL")
	}

	// 4. PATCH content with compliant CTML Mayer script
	patchBody, _ := json.Marshal(map[string]any{
		"script_dsl": testCompliantScript,
	})
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/contents/"+content.ID, bytes.NewReader(patchBody))
	patchRes := httptest.NewRecorder()
	router.ServeHTTP(patchRes, patchReq)
	if patchRes.Code != http.StatusOK {
		t.Fatalf("expected 200 patching content, got %d: %s", patchRes.Code, patchRes.Body.String())
	}

	// 5. Re-validate -> passes with score 100 & updates status to validation_passed
	valPassReq := httptest.NewRequest(http.MethodPost, "/api/v1/contents/"+content.ID+"/validate", nil)
	valPassRes := httptest.NewRecorder()
	router.ServeHTTP(valPassRes, valPassReq)
	if valPassRes.Code != http.StatusOK {
		t.Fatalf("expected 200 on passing validation, got %d: %s", valPassRes.Code, valPassRes.Body.String())
	}
	var passRun library.ValidationRunResult
	if err := json.Unmarshal(valPassRes.Body.Bytes(), &passRun); err != nil {
		t.Fatalf("decode pass run: %v", err)
	}
	if !passRun.Passed || passRun.Score != 100 {
		t.Fatalf("expected passed=true score=100, got passed=%v score=%d", passRun.Passed, passRun.Score)
	}

	// 6. Verify validation history persisted in PostgreSQL (2 runs)
	histReq := httptest.NewRequest(http.MethodGet, "/api/v1/contents/"+content.ID+"/validations", nil)
	histRes := httptest.NewRecorder()
	router.ServeHTTP(histRes, histReq)
	if histRes.Code != http.StatusOK {
		t.Fatalf("expected 200 listing validations, got %d", histRes.Code)
	}
	var histPayload struct {
		Data []library.ValidationRunResult `json:"data"`
	}
	if err := json.Unmarshal(histRes.Body.Bytes(), &histPayload); err != nil {
		t.Fatalf("decode validation history: %v", err)
	}
	if len(histPayload.Data) != 2 {
		t.Fatalf("expected 2 persisted validation runs, got %d", len(histPayload.Data))
	}
	if !histPayload.Data[0].Passed || histPayload.Data[0].Score != 100 {
		t.Fatalf("expected newest run to be passing 100, got %+v", histPayload.Data[0])
	}
}
