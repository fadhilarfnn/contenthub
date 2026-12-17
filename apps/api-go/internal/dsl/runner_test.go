// ============================================================
// File      : runner_test.go
// Proyek    : ContentHub (apps/api-go/internal/dsl)
// Deskripsi : Unit test runner packages/dsl-rust CLI terhadap contracts/dsl-rules/*.json
// ============================================================

package dsl_test

import (
	"context"
	"testing"

	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
)

const compliantEducationScript = `[HOOK 0.0-3.0s]
visual: Close-up diagram antrean paket data memerah
verbal: Kenapa server API tiba-tiba lambat saat trafik naik?
context: Rahasianya ada di ukuran connection pool database.

[KONSEP_INTI 3.0-12.0s]
Connection pool membatasi jumlah koneksi aktif ke PostgreSQL agar CPU database tidak habis oleh context switching.

[ANALOGI 12.0-22.0s]
Bayangkan kasir minimarket: membuka 200 meja kasir di toko sempit justru membuat antrean macet dibanding 8 kasir cepat yang teratur.

[NARASI 22.0-35.0s]
Gunakan rumus jumlah core CPU dikali dua ditambah satu spindle efektif untuk menentukan batas koneksi optimal pada pool aplikasi Anda.

[VISUAL_TEXT 22.0-35.0s]
Rumus Pool: (2 x Core CPU) + 1

[VISUAL_CUE 22.0-35.0s]
Tampilkan highlight hijau dan panah fokus pada grafik throughput di titik 17 koneksi.

[RECAP/CTA 35.0-42.0s]
Simpan rumus pool ini dan tulis ukuran pool produksi Anda di kolom komentar.`

const nonCompliantEducationScript = `[HOOK 0.0-3.0s]
Sebelum kita mulai jangan lupa tekan tombol ikuti dulu ya teman-teman!

[KONSEP_INTI 3.0-12.0s]
Indeks B-Tree mempercepat pencarian baris pada tabel besar dalam kompleksitas logaritmik.

[NARASI 12.0-24.0s]
Indeks B-Tree menjaga kunci tetap terurut pada struktur pohon berimbang sehingga mesin database tidak perlu memindai seluruh halaman tabel satu per satu.

[VISUAL_TEXT 12.0-24.0s]
Indeks B-Tree menjaga kunci tetap terurut pada struktur pohon berimbang sehingga mesin database tidak perlu memindai seluruh halaman tabel satu per satu.

[VISUAL_CUE 30.0-36.0s]
Tampilkan cuplikan layar terminal berjalan biasa.`

func TestRustDSLRunnerEvaluatesContractsAccurately(t *testing.T) {
	runner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		t.Fatalf("NewRunnerFromEnv failed: %v", err)
	}

	passReport, err := runner.ValidateScript(context.Background(), compliantEducationScript, "education", "tiktok")
	if err != nil {
		t.Fatalf("ValidateScript compliant failed: %v", err)
	}
	if !passReport.Passed || passReport.Score != 100 || len(passReport.Issues) != 0 {
		t.Fatalf("expected compliant script score=100 passed=true issues=0, got %+v", passReport)
	}

	failReport, err := runner.ValidateScript(context.Background(), nonCompliantEducationScript, "education", "tiktok")
	if err != nil {
		t.Fatalf("ValidateScript non-compliant failed: %v", err)
	}
	if failReport.Passed {
		t.Fatalf("expected non-compliant script to fail, got passed=true score=%d", failReport.Score)
	}
	if failReport.HardFailureCount < 1 {
		t.Fatalf("expected at least 1 hard failure, got %d", failReport.HardFailureCount)
	}

	foundEdu001 := false
	for _, issue := range failReport.Issues {
		if issue.RuleID == "RULE-EDU-001" {
			foundEdu001 = true
		}
		if issue.Citation == "" || issue.ReferencePath == "" {
			t.Fatalf("expected every issue to include citation and reference_path, got %+v", issue)
		}
	}
	if !foundEdu001 {
		t.Fatalf("expected RULE-EDU-001 in issues, got %+v", failReport.Issues)
	}
}
