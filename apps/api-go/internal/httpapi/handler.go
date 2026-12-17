// ============================================================
// File      : handler.go
// Proyek    : ContentHub (apps/api-go/internal/httpapi)
// Deskripsi : HTTP router & handler OpenAPI v1.1.0 untuk Series, MasterContent, dan Validasi Rust DSL
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
	"github.com/contenthub/monorepo/apps/api-go/internal/library"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

type ScriptValidator interface {
	ValidateScript(ctx context.Context, scriptDSL string, contentType string, defaultPlatform string) (dsl.Report, error)
}

type Handler struct {
	repo      *library.Repository
	validator ScriptValidator
}

func NewRouter(repo *library.Repository, validator ScriptValidator) http.Handler {
	h := &Handler{
		repo:      repo,
		validator: validator,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.handleHealth)
	mux.HandleFunc("GET /api/v1/series", h.handleListSeries)
	mux.HandleFunc("POST /api/v1/series", h.handleCreateSeries)
	mux.HandleFunc("GET /api/v1/contents", h.handleListContents)
	mux.HandleFunc("POST /api/v1/contents", h.handleCreateContent)
	mux.HandleFunc("GET /api/v1/contents/{id}", h.handleGetContent)
	mux.HandleFunc("PATCH /api/v1/contents/{id}", h.handleUpdateContent)
	mux.HandleFunc("POST /api/v1/contents/{id}/validate", h.handleValidateContent)
	mux.HandleFunc("GET /api/v1/contents/{id}/validations", h.handleListValidations)

	return withLocalCORS(mux)
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	dbStatus := "ok"
	if err := h.repo.Ping(r.Context()); err != nil {
		log.Printf("healthz database ping failed: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"service":  "contenthub-api-go",
			"status":   "degraded",
			"database": "unreachable",
			"code":     "DATABASE_UNAVAILABLE",
			"error":    "Database PostgreSQL tidak dapat dijangkau. Pastikan layanan PostgreSQL aktif.",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"service":  "contenthub-api-go",
		"version":  "1.1.0",
		"status":   "ok",
		"database": dbStatus,
	})
}

func (h *Handler) handleListSeries(w http.ResponseWriter, r *http.Request) {
	wsID, err := library.ResolveWorkspaceID(r.URL.Query().Get("workspace_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "workspace_id harus berformat UUID yang valid")
		return
	}

	items, err := h.repo.ListSeries(r.Context(), wsID)
	if err != nil {
		log.Printf("list series failed: %v", err)
		writeDBError(w, err, "Gagal mengambil daftar seri dari database")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *Handler) handleCreateSeries(w http.ResponseWriter, r *http.Request) {
	var payload library.CreateSeriesInput
	if err := decodeJSONBody(w, r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "Format JSON permintaan tidak valid")
		return
	}

	created, err := h.repo.CreateSeries(r.Context(), payload)
	if err != nil {
		if errors.Is(err, library.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("create series failed: %v", err)
		writeDBError(w, err, "Gagal menyimpan seri ke database")
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleListContents(w http.ResponseWriter, r *http.Request) {
	wsID, err := library.ResolveWorkspaceID(r.URL.Query().Get("workspace_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "workspace_id harus berformat UUID yang valid")
		return
	}

	seriesID := r.URL.Query().Get("series_id")
	status := r.URL.Query().Get("status")

	items, err := h.repo.ListContents(r.Context(), wsID, seriesID, status)
	if err != nil {
		if errors.Is(err, library.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("list contents failed: %v", err)
		writeDBError(w, err, "Gagal mengambil daftar naskah konten dari database")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *Handler) handleCreateContent(w http.ResponseWriter, r *http.Request) {
	var payload library.CreateContentInput
	if err := decodeJSONBody(w, r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "Format JSON permintaan tidak valid")
		return
	}

	created, err := h.repo.CreateContent(r.Context(), payload)
	if err != nil {
		if errors.Is(err, library.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("create content failed: %v", err)
		writeDBError(w, err, "Gagal menyimpan naskah konten ke database")
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleGetContent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	item, err := h.repo.GetContent(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, library.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, library.ErrNotFound):
			writeError(w, http.StatusNotFound, "Naskah konten tidak ditemukan")
		default:
			log.Printf("get content failed: %v", err)
			writeDBError(w, err, "Gagal memuat detail naskah konten")
		}
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) handleUpdateContent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	rawBytes, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Gagal membaca body permintaan")
		return
	}

	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal(rawBytes, &rawFields); err != nil {
		writeError(w, http.StatusBadRequest, "Format JSON permintaan tidak valid")
		return
	}

	var payload library.UpdateContentInput
	if err := json.Unmarshal(rawBytes, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "Field pembaruan konten tidak valid")
		return
	}
	_, payload.HasSeriesID = rawFields["series_id"]

	updated, err := h.repo.UpdateContent(r.Context(), id, payload)
	if err != nil {
		switch {
		case errors.Is(err, library.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, library.ErrNotFound):
			writeError(w, http.StatusNotFound, "Naskah konten tidak ditemukan")
		default:
			log.Printf("update content failed: %v", err)
			writeDBError(w, err, "Gagal memperbarui naskah konten")
		}
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleValidateContent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	content, err := h.repo.GetContent(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, library.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, library.ErrNotFound):
			writeError(w, http.StatusNotFound, "Naskah konten tidak ditemukan")
		default:
			log.Printf("validate load content failed: %v", err)
			writeDBError(w, err, "Gagal membaca naskah dari database")
		}
		return
	}

	var opts struct {
		DefaultPlatform string `json:"default_platform"`
	}
	if r.Body != nil {
		_ = decodeOptionalJSONBody(w, r, &opts)
	}

	platform, err := library.ValidatePlatform(opts.DefaultPlatform)
	if err != nil {
		writeError(w, http.StatusBadRequest, "default_platform harus tiktok, youtube_shorts, atau instagram_reels")
		return
	}

	report, err := h.validator.ValidateScript(r.Context(), content.ScriptDSL, content.ContentType, platform)
	if err != nil {
		log.Printf("rust dsl execution failed: %v", err)
		writeError(w, http.StatusInternalServerError, "Gagal mengeksekusi validator packages/dsl-rust")
		return
	}

	saved, err := h.repo.SaveValidationRun(
		r.Context(),
		content.ID,
		report.RulesetVersion,
		report.Score,
		report.Passed,
		report.HardFailureCount,
		report.GuidelineCount,
		report.EvaluatedRuleCount,
		report.ParseDiagnostics,
		report.Issues,
	)
	if err != nil {
		log.Printf("save validation run failed: %v", err)
		writeDBError(w, err, "Gagal menyimpan hasil validasi ke PostgreSQL")
		return
	}

	writeJSON(w, http.StatusOK, saved)
}

func (h *Handler) handleListValidations(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	runs, err := h.repo.ListValidationRuns(r.Context(), id)
	if err != nil {
		if errors.Is(err, library.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("list validations failed: %v", err)
		writeDBError(w, err, "Gagal mengambil riwayat validasi dari database")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": runs})
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func decodeOptionalJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, statusCode int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, statusCode int, message string) {
	writeJSON(w, statusCode, map[string]string{"error": message})
}

func writeDBError(w http.ResponseWriter, err error, fallbackMessage string) {
	if isDatabaseConnectivityError(err) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"code":  "DATABASE_UNAVAILABLE",
			"error": "Database PostgreSQL tidak dapat dijangkau. Pastikan layanan PostgreSQL aktif.",
		})
		return
	}
	writeError(w, http.StatusInternalServerError, fallbackMessage)
}

func isDatabaseConnectivityError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "failed to connect") ||
		strings.Contains(msg, "dial error") ||
		strings.Contains(msg, "i/o timeout") ||
		strings.Contains(msg, "deadline exceeded") ||
		strings.Contains(msg, "connection reset")
}

func withLocalCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (strings.HasPrefix(origin, "http://localhost:") || strings.HasPrefix(origin, "http://127.0.0.1:")) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
