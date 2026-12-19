// ============================================================
// File      : dashboard_http_test.go
// Proyek    : ContentHub (apps/api-go/internal/httpapi)
// Deskripsi : Integration test endpoint GET /api/v1/dashboard/summary
//             (tanpa menyentuh DATABASE_URL atau Google Drive asli)
// ============================================================

package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/drive"
	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
	"github.com/contenthub/monorepo/apps/api-go/internal/httpapi"
	"github.com/contenthub/monorepo/apps/api-go/internal/library"
)

func TestDashboardSummaryHTTPFlowStatusesAndEmptyState(t *testing.T) {
	repo := newInMemoryStore()
	runner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		t.Fatalf("NewRunnerFromEnv failed: %v", err)
	}

	videoSize := int64(8_000_000)
	now := time.Now().UTC()
	fakeDrive := &fakeDriveService{
		listFn: func(ctx context.Context) ([]drive.VideoFileMetadata, error) {
			return nil, nil
		},
		getFn: func(ctx context.Context, fileID string) (drive.VerifiedFileMetadata, error) {
			return drive.VerifiedFileMetadata{
				VideoFileMetadata: drive.VideoFileMetadata{
					ID:           fileID,
					Name:         fileID + ".mp4",
					SizeBytes:    &videoSize,
					MimeType:     "video/mp4",
					ModifiedTime: now,
				},
			}, nil
		},
	}

	srv := httptest.NewServer(httpapi.NewRouter(repo, runner, newTestAuthController(), fakeDrive))
	defer srv.Close()
	client := srv.Client()
	baseURL := srv.URL

	// 1. Unauthenticated request MUST return 401
	unauthRes, err := client.Get(baseURL + "/api/v1/dashboard/summary")
	if err != nil {
		t.Fatalf("unauth GET /dashboard/summary failed: %v", err)
	}
	unauthRes.Body.Close()
	if unauthRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without login, got %d", unauthRes.StatusCode)
	}

	cookiePair, csrfToken := mustAuthSession(t, baseURL, client)

	getSummary := func(query string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/dashboard/summary"+query, nil)
		// Sengaja tanpa X-CSRF-Token untuk memastikan GET tidak butuh CSRF
		req.Header.Set("Cookie", cookiePair)
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET /dashboard/summary failed: %v", err)
		}
		return res
	}

	writeReq := func(method, path string, body any) *http.Response {
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, baseURL+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookiePair)
		req.Header.Set("Origin", baseURL)
		req.Header.Set("X-CSRF-Token", csrfToken)
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		return res
	}

	// 2. Workspace kosong -> 200 tanpa error, average_validation_score null, slice kosong
	emptyRes := getSummary("")
	var emptySummary library.DashboardSummary
	_ = json.NewDecoder(emptyRes.Body).Decode(&emptySummary)
	emptyRes.Body.Close()
	if emptyRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on empty dashboard summary, got %d", emptyRes.StatusCode)
	}
	if emptySummary.TotalContents != 0 || emptySummary.ActiveValidatedCount != 0 || emptySummary.AverageValidationScore != nil {
		t.Fatalf("unexpected empty dashboard totals: %+v", emptySummary)
	}
	if len(emptySummary.BySeries) != 0 || len(emptySummary.RecentContents) != 0 {
		t.Fatalf("expected empty by_series and recent_contents, got %+v", emptySummary)
	}

	// 3. Invalid workspace_id -> 400
	badWSRes := getSummary("?workspace_id=not-a-uuid")
	badWSRes.Body.Close()
	if badWSRes.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid workspace_id, got %d", badWSRes.StatusCode)
	}

	// 4. Seed 2 seri (1 berisi naskah, 1 kosong) + 6 naskah yang mencakup 4 status + skor tidak berlaku
	s1Res := writeReq(http.MethodPost, "/api/v1/series", map[string]any{"name": "Seri Backend"})
	var series1 library.Series
	_ = json.NewDecoder(s1Res.Body).Decode(&series1)
	s1Res.Body.Close()

	sEmptyRes := writeReq(http.MethodPost, "/api/v1/series", map[string]any{"name": "Seri Kosong"})
	sEmptyRes.Body.Close()

	createContent := func(title string, seriesID *string, script string) library.MasterContent {
		payload := map[string]any{
			"title":        title,
			"content_type": "education",
			"script_dsl":   script,
		}
		if seriesID != nil {
			payload["series_id"] = *seriesID
		}
		res := writeReq(http.MethodPost, "/api/v1/contents", payload)
		var c library.MasterContent
		_ = json.NewDecoder(res.Body).Decode(&c)
		res.Body.Close()
		return c
	}

	validateContent := func(id string, version int) library.ValidationRunResult {
		res := writeReq(http.MethodPost, "/api/v1/contents/"+id+"/validate", map[string]any{
			"default_platform": "tiktok",
			"version":          version,
		})
		var run library.ValidationRunResult
		_ = json.NewDecoder(res.Body).Decode(&run)
		res.Body.Close()
		return run
	}

	// (a) Draft murni tanpa seri
	_ = createContent("Draft Ide Baru", nil, "")

	// (b) Pernah lulus validasi, lalu diedit -> harus kembali menjadi draft & skor lamanya diabaikan
	editedAfterPass := createContent("Diedit Setelah Lulus", &series1.ID, testCompliantScript)
	oldPassRun := validateContent(editedAfterPass.ID, editedAfterPass.Version)
	if !oldPassRun.Passed {
		t.Fatalf("expected compliant script to pass")
	}
	patchRes := writeReq(http.MethodPatch, "/api/v1/contents/"+editedAfterPass.ID, map[string]any{
		"version":    editedAfterPass.Version,
		"script_dsl": testCompliantScript + "\n# diedit setelah validasi",
	})
	patchRes.Body.Close()

	// (c) Perlu perbaikan (gagal validasi)
	failedContent := createContent("Naskah Perlu Perbaikan", &series1.ID, testNonCompliantScript)
	failRun := validateContent(failedContent.ID, failedContent.Version)
	if failRun.Passed {
		t.Fatalf("expected non-compliant script to fail")
	}

	// (d) Tervalidasi (lolos validasi, tanpa video Drive)
	validatedContent := createContent("Naskah Tervalidasi", &series1.ID, testCompliantScript)
	passRun1 := validateContent(validatedContent.ID, validatedContent.Version)
	if !passRun1.Passed {
		t.Fatalf("expected compliant script to pass")
	}

	// (e) Siap unggah (lolos validasi + minimal 1 video Drive)
	readyContent := createContent("Naskah Siap Unggah", &series1.ID, testCompliantScript)
	passRun2 := validateContent(readyContent.ID, readyContent.Version)
	if !passRun2.Passed {
		t.Fatalf("expected compliant script to pass")
	}
	linkRes := writeReq(http.MethodPost, "/api/v1/contents/"+readyContent.ID+"/assets", map[string]any{
		"drive_file_id": "vid_ready_1",
		"version":       readyContent.Version,
	})
	linkRes.Body.Close()
	if linkRes.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 linking ready video, got %d", linkRes.StatusCode)
	}

	// (f) Naskah draft ke-6 untuk menguji limit 5 pada recent_contents
	sixthContent := createContent("Naskah Paling Baru", &series1.ID, "")

	// 5. Ambil ringkasan dashboard
	res := getSummary("")
	var summary library.DashboardSummary
	_ = json.NewDecoder(res.Body).Decode(&summary)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on dashboard summary, got %d", res.StatusCode)
	}

	if summary.TotalContents != 6 {
		t.Fatalf("expected total_contents=6, got %d", summary.TotalContents)
	}
	if summary.StatusCounts.Draft != 3 ||
		summary.StatusCounts.PerluPerbaikan != 1 ||
		summary.StatusCounts.Tervalidasi != 1 ||
		summary.StatusCounts.SiapUnggah != 1 {
		t.Fatalf("unexpected status_counts: %+v", summary.StatusCounts)
	}

	// Rata-rata skor hanya dari 3 naskah bervalidasi aktif (failRun, passRun1, passRun2),
	// mengabaikan oldPassRun yang sudah tidak berlaku karena naskah diedit.
	expectedAvg := math.Round((float64(failRun.Score+passRun1.Score+passRun2.Score)/3.0)*10) / 10
	if summary.ActiveValidatedCount != 3 || summary.AverageValidationScore == nil || *summary.AverageValidationScore != expectedAvg {
		t.Fatalf("expected active_validated_count=3 avg=%.1f, got count=%d avg=%v", expectedAvg, summary.ActiveValidatedCount, summary.AverageValidationScore)
	}

	// by_series mencakup Seri Backend (5), Seri Kosong (0), dan Tanpa Seri (1)
	if len(summary.BySeries) != 3 {
		t.Fatalf("expected 3 series rows (including empty series & Tanpa Seri), got %+v", summary.BySeries)
	}
	if summary.BySeries[0].SeriesName != "Seri Backend" || summary.BySeries[0].TotalContents != 5 {
		t.Fatalf("unexpected first series row: %+v", summary.BySeries[0])
	}
	if summary.BySeries[1].SeriesName != "Seri Kosong" || summary.BySeries[1].TotalContents != 0 {
		t.Fatalf("unexpected empty series row: %+v", summary.BySeries[1])
	}
	if summary.BySeries[2].SeriesName != "Tanpa Seri" || summary.BySeries[2].SeriesID != nil || summary.BySeries[2].TotalContents != 1 {
		t.Fatalf("unexpected Tanpa Seri row: %+v", summary.BySeries[2])
	}

	// recent_contents dibatasi 5 dan urut dari terbaru
	if len(summary.RecentContents) != 5 {
		t.Fatalf("expected 5 recent contents, got %d", len(summary.RecentContents))
	}
	if summary.RecentContents[0].ID != sixthContent.ID {
		t.Fatalf("expected newest content %s first, got %s", sixthContent.ID, summary.RecentContents[0].ID)
	}

	// 6. Simulasi DB tidak tersedia -> 503 DATABASE_UNAVAILABLE
	repo.mu.Lock()
	repo.failWithDBUnavailable = true
	repo.mu.Unlock()
	outageRes := getSummary("")
	var outageBody map[string]string
	_ = json.NewDecoder(outageRes.Body).Decode(&outageBody)
	outageRes.Body.Close()
	if outageRes.StatusCode != http.StatusServiceUnavailable || outageBody["code"] != "DATABASE_UNAVAILABLE" {
		t.Fatalf("expected 503 DATABASE_UNAVAILABLE, got status=%d body=%+v", outageRes.StatusCode, outageBody)
	}
}
