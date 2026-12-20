// ============================================================
// File      : handler.go
// Proyek    : ContentHub (apps/api-go/internal/httpapi)
// Deskripsi : HTTP router & handler OpenAPI v1.2.0 dengan autentikasi Google,
//             CSRF, optimistic locking, dan eksekusi validator packages/dsl-rust
// ============================================================

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/contenthub/monorepo/apps/api-go/internal/auth"
	"github.com/contenthub/monorepo/apps/api-go/internal/db"
	"github.com/contenthub/monorepo/apps/api-go/internal/drive"
	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
	"github.com/contenthub/monorepo/apps/api-go/internal/instagram"
	"github.com/contenthub/monorepo/apps/api-go/internal/library"
	"github.com/contenthub/monorepo/apps/api-go/internal/secrets"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

var errBodyTooLarge = errors.New("request body exceeds 1 MiB limit")

type ScriptValidator interface {
	ValidateScript(ctx context.Context, scriptDSL string, contentType string, defaultPlatform string) (dsl.Report, error)
}

type Handler struct {
	repo      library.Store
	validator ScriptValidator
	auth      *auth.Controller
	drive     drive.Service
	instagram instagram.Publisher
	secrets   secrets.Cipher
}

func NewRouter(
	repo library.Store,
	validator ScriptValidator,
	authCtrl *auth.Controller,
	driveClient drive.Service,
) http.Handler {
	return NewRouterWithServices(repo, validator, authCtrl, driveClient, nil, nil)
}

func NewRouterWithInstagram(
	repo library.Store,
	validator ScriptValidator,
	authCtrl *auth.Controller,
	driveClient drive.Service,
	igClient instagram.Publisher,
) http.Handler {
	return NewRouterWithServices(repo, validator, authCtrl, driveClient, igClient, nil)
}

func NewRouterWithServices(
	repo library.Store,
	validator ScriptValidator,
	authCtrl *auth.Controller,
	driveClient drive.Service,
	igClient instagram.Publisher,
	secretCipher secrets.Cipher,
) http.Handler {
	if authCtrl == nil {
		authCtrl = auth.NewController(auth.Options{})
	}
	if driveClient == nil {
		driveClient = drive.NewClient(drive.Options{Getenv: func(string) string { return "" }})
	}
	if igClient == nil {
		igClient = instagram.NewClient(instagram.Options{})
	}
	if secretCipher == nil {
		secretCipher = secrets.NewCipher(secrets.Options{Getenv: func(string) string { return "" }})
	}
	h := &Handler{
		repo:      repo,
		validator: validator,
		auth:      authCtrl,
		drive:     driveClient,
		instagram: igClient,
		secrets:   secretCipher,
	}

	rootMux := http.NewServeMux()
	rootMux.HandleFunc("GET /healthz", h.handleHealth)

	// Endpoint autentikasi Google Identity Services (/api/auth/*)
	authMux := http.NewServeMux()
	authMux.HandleFunc("GET /api/auth/config", h.handleAuthConfig)
	authMux.HandleFunc("GET /api/auth/me", h.handleAuthMe)
	authMux.HandleFunc("POST /api/auth/google", h.handleAuthGoogle)
	authMux.HandleFunc("POST /api/auth/logout", h.handleAuthLogout)
	authMux.HandleFunc("/api/auth/", h.handleAPINotFound)
	authHandler := withNoStore(authMux)
	rootMux.Handle("/api/auth/", authHandler)
	rootMux.Handle("/api/auth", authHandler)

	// Semua endpoint /api/v1/* wajib login (401) dan mutasi dilindungi CSRF (403)
	v1Mux := http.NewServeMux()
	v1Mux.HandleFunc("GET /api/v1/dashboard/summary", h.handleGetDashboardSummary)
	v1Mux.HandleFunc("GET /api/v1/social-accounts", h.handleListSocialAccounts)
	v1Mux.HandleFunc("POST /api/v1/social-accounts", h.handleCreateSocialAccount)
	v1Mux.HandleFunc("DELETE /api/v1/social-accounts/{id}", h.handleDisableSocialAccount)
	v1Mux.HandleFunc("GET /api/v1/series", h.handleListSeries)
	v1Mux.HandleFunc("POST /api/v1/series", h.handleCreateSeries)
	v1Mux.HandleFunc("GET /api/v1/contents", h.handleListContents)
	v1Mux.HandleFunc("POST /api/v1/contents", h.handleCreateContent)
	v1Mux.HandleFunc("GET /api/v1/contents/{id}", h.handleGetContent)
	v1Mux.HandleFunc("PATCH /api/v1/contents/{id}", h.handleUpdateContent)
	v1Mux.HandleFunc("POST /api/v1/contents/{id}/validate", h.handleValidateContent)
	v1Mux.HandleFunc("GET /api/v1/contents/{id}/validations", h.handleListValidations)
	v1Mux.HandleFunc("GET /api/v1/contents/{id}/assets", h.handleListContentAssets)
	v1Mux.HandleFunc("POST /api/v1/contents/{id}/assets", h.handleLinkContentAsset)
	v1Mux.HandleFunc("POST /api/v1/contents/{id}/publications", h.handleCreatePublication)
	v1Mux.HandleFunc("GET /api/v1/publications/{id}", h.handleGetPublication)
	v1Mux.HandleFunc("GET /api/v1/drive/files", h.handleListDriveFiles)
	v1Mux.HandleFunc("/api/v1/", h.handleAPINotFound)
	v1Protected := authCtrl.RequireSession(authCtrl.RequireCSRF(v1Mux))
	rootMux.Handle("/api/v1/", v1Protected)
	rootMux.Handle("/api/v1", v1Protected)

	// Pastikan path /api/* yang tidak dikenal selalu mengembalikan JSON 404
	rootMux.HandleFunc("/api/", h.handleAPINotFound)
	rootMux.HandleFunc("/api", h.handleAPINotFound)

	return rootMux
}

func withNoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) handleAPINotFound(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotFound, map[string]string{
		"error": "Endpoint API tidak ditemukan",
	})
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.Ping(r.Context()); err != nil {
		msg := "Database PostgreSQL tidak dapat dijangkau melalui DATABASE_URL."
		var unavail *db.UnavailableError
		if errors.As(err, &unavail) {
			msg = unavail.Message
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"service":   "contenthub-api-go",
			"version":   "1.6.0",
			"status":    "degraded",
			"database":  "unreachable",
			"validator": "rust-cli",
			"code":      "DATABASE_UNAVAILABLE",
			"error":     msg,
			"details":   db.SanitizeDBErrorDetails(err),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"service":   "contenthub-api-go",
		"version":   "1.6.0",
		"status":    "ok",
		"database":  "ok",
		"validator": "rust-cli",
	})
}

func (h *Handler) handleAuthConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.auth.GetPublicConfig())
}

func (h *Handler) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	session := h.auth.GetActiveSession(r)
	if session == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated": false,
			"user":          nil,
			"csrf_token":    nil,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"user":          h.auth.ToAuthUser(session),
		"csrf_token":    session.CSRF,
	})
}

func (h *Handler) handleAuthGoogle(w http.ResponseWriter, r *http.Request) {
	obj, err := readStrictJSONObject(w, r, false)
	if err != nil {
		if errors.Is(err, errBodyTooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{
				"error": "Ukuran body permintaan melebihi batas 1 MB",
			})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code":  "INVALID_INPUT",
			"error": "Body permintaan login harus berupa JSON.",
		})
		return
	}

	for key := range obj {
		if key != "credential" {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"code":  "INVALID_INPUT",
				"error": "Field permintaan login tidak dikenali.",
			})
			return
		}
	}

	rawCred, ok := obj["credential"]
	var credential string
	if !ok || json.Unmarshal(rawCred, &credential) != nil || len(strings.TrimSpace(credential)) < 10 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code":  "INVALID_INPUT",
			"error": "ID token Google (credential) wajib diisi.",
		})
		return
	}

	result, err := h.auth.AuthenticateGoogleCredential(r.Context(), r, credential)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrAuthConfiguration):
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"code":  "AUTH_NOT_CONFIGURED",
				"error": auth.ErrAuthConfiguration.Error(),
			})
		case errors.Is(err, auth.ErrEmailNotAllowed):
			writeJSON(w, http.StatusForbidden, map[string]string{
				"code":  "EMAIL_NOT_ALLOWED",
				"error": "Email ini belum terdaftar",
			})
		case errors.Is(err, auth.ErrCSRFValidation):
			writeJSON(w, http.StatusForbidden, map[string]string{
				"code":  "CSRF_ERROR",
				"error": "Origin permintaan login tidak diizinkan.",
			})
		case errors.Is(err, auth.ErrInvalidGoogleToken):
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"code":  "INVALID_GOOGLE_TOKEN",
				"error": auth.ErrInvalidGoogleToken.Error(),
			})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "Gagal memproses autentikasi Google.",
			})
		}
		return
	}

	w.Header().Set("Set-Cookie", result.SetCookieHeader)
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"user":          result.User,
		"csrf_token":    result.CSRFToken,
	})
}

func (h *Handler) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if err := h.auth.ValidateLogoutCSRF(r); err != nil {
		if errors.Is(err, auth.ErrCSRFValidation) {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"code":  "CSRF_ERROR",
				"error": "Permintaan logout ditolak karena validasi CSRF gagal.",
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Gagal memproses logout.",
		})
		return
	}
	w.Header().Set("Set-Cookie", auth.BuildClearSessionCookieHeader())
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) handleGetDashboardSummary(w http.ResponseWriter, r *http.Request) {
	wsID, err := library.ResolveWorkspaceID(r.URL.Query().Get("workspace_id"))
	if err != nil {
		handleRouteError(w, err, "Gagal memuat ringkasan progres dashboard")
		return
	}

	summary, err := h.repo.GetDashboardSummary(r.Context(), wsID)
	if err != nil {
		handleRouteError(w, err, "Gagal memuat ringkasan progres dashboard")
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (h *Handler) handleListSeries(w http.ResponseWriter, r *http.Request) {
	wsID, err := library.ResolveWorkspaceID(r.URL.Query().Get("workspace_id"))
	if err != nil {
		handleRouteError(w, err, "Gagal mengambil daftar seri dari database")
		return
	}

	items, err := h.repo.ListSeries(r.Context(), wsID)
	if err != nil {
		handleRouteError(w, err, "Gagal mengambil daftar seri dari database")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *Handler) handleCreateSeries(w http.ResponseWriter, r *http.Request) {
	obj, err := readStrictJSONObject(w, r, false)
	if err != nil {
		handleBodyDecodeError(w, err)
		return
	}

	input, err := parseCreateSeriesInput(obj)
	if err != nil {
		handleRouteError(w, err, "Gagal menyimpan seri ke database")
		return
	}

	created, err := h.repo.CreateSeries(r.Context(), input)
	if err != nil {
		handleRouteError(w, err, "Gagal menyimpan seri ke database")
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleListContents(w http.ResponseWriter, r *http.Request) {
	wsID, err := library.ResolveWorkspaceID(r.URL.Query().Get("workspace_id"))
	if err != nil {
		handleRouteError(w, err, "Gagal mengambil daftar naskah konten dari database")
		return
	}

	seriesID := r.URL.Query().Get("series_id")
	status := r.URL.Query().Get("status")

	items, err := h.repo.ListContents(r.Context(), wsID, seriesID, status)
	if err != nil {
		handleRouteError(w, err, "Gagal mengambil daftar naskah konten dari database")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *Handler) handleCreateContent(w http.ResponseWriter, r *http.Request) {
	obj, err := readStrictJSONObject(w, r, false)
	if err != nil {
		handleBodyDecodeError(w, err)
		return
	}

	input, err := parseCreateContentInput(obj)
	if err != nil {
		handleRouteError(w, err, "Gagal menyimpan naskah konten ke database")
		return
	}

	created, err := h.repo.CreateContent(r.Context(), input)
	if err != nil {
		handleRouteError(w, err, "Gagal menyimpan naskah konten ke database")
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleGetContent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	item, err := h.repo.GetContent(r.Context(), id)
	if err != nil {
		handleRouteError(w, err, "Gagal memuat detail naskah konten")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) handleUpdateContent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	obj, err := readStrictJSONObject(w, r, false)
	if err != nil {
		handleBodyDecodeError(w, err)
		return
	}

	input, err := parseUpdateContentInput(obj)
	if err != nil {
		handleRouteError(w, err, "Gagal memperbarui naskah konten")
		return
	}

	updated, err := h.repo.UpdateContent(r.Context(), id, input)
	if err != nil {
		handleRouteError(w, err, "Gagal memperbarui naskah konten")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleValidateContent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	obj, err := readStrictJSONObject(w, r, true)
	if err != nil {
		handleBodyDecodeError(w, err)
		return
	}

	validateInput, err := parseValidateContentInput(obj)
	if err != nil {
		handleRouteError(w, err, "Gagal memvalidasi naskah dengan packages/dsl-rust")
		return
	}

	content, err := h.repo.GetContent(r.Context(), id)
	if err != nil {
		handleRouteError(w, err, "Gagal memvalidasi naskah dengan packages/dsl-rust")
		return
	}
	if validateInput.Version != nil && content.Version != *validateInput.Version {
		handleRouteError(w, library.ErrConflict, "Gagal memvalidasi naskah dengan packages/dsl-rust")
		return
	}

	report, err := h.validator.ValidateScript(r.Context(), content.ScriptDSL, content.ContentType, validateInput.DefaultPlatform)
	if err != nil {
		handleRouteError(w, err, "Gagal memvalidasi naskah dengan packages/dsl-rust")
		return
	}

	saved, err := h.repo.SaveValidationRun(r.Context(), content.ID, library.SaveValidationInput{
		RulesetVersion:     report.RulesetVersion,
		Score:              report.Score,
		Passed:             report.Passed,
		HardFailureCount:   report.HardFailureCount,
		GuidelineCount:     report.GuidelineCount,
		EvaluatedRuleCount: report.EvaluatedRuleCount,
		ParseDiagnostics:   report.ParseDiagnostics,
		Issues:             report.Issues,
	}, content.Version)
	if err != nil {
		handleRouteError(w, err, "Gagal memvalidasi naskah dengan packages/dsl-rust")
		return
	}

	writeJSON(w, http.StatusOK, saved)
}

func (h *Handler) handleListValidations(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	runs, err := h.repo.ListValidationRuns(r.Context(), id)
	if err != nil {
		handleRouteError(w, err, "Gagal mengambil riwayat validasi dari database")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": runs})
}

func (h *Handler) handleListDriveFiles(w http.ResponseWriter, r *http.Request) {
	files, err := h.drive.ListVideoFiles(r.Context())
	if err != nil {
		handleDriveError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": files})
}

func (h *Handler) handleListContentAssets(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	assets, err := h.repo.ListContentAssets(r.Context(), id)
	if err != nil {
		handleRouteError(w, err, "Gagal mengambil daftar aset Google Drive dari database")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": assets})
}

func (h *Handler) handleLinkContentAsset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	obj, err := readStrictJSONObject(w, r, false)
	if err != nil {
		handleBodyDecodeError(w, err)
		return
	}

	reqInput, err := parseLinkDriveAssetRequest(obj)
	if err != nil {
		handleRouteError(w, err, "Gagal menautkan aset Google Drive")
		return
	}

	content, err := h.repo.GetContent(r.Context(), id)
	if err != nil {
		handleRouteError(w, err, "Gagal memuat naskah konten")
		return
	}
	if content.Version != reqInput.Version {
		handleRouteError(w, library.ErrConflict, "Gagal menautkan aset Google Drive")
		return
	}

	meta, err := h.drive.GetFileInFolder(r.Context(), reqInput.DriveFileID)
	if err != nil {
		handleDriveError(w, err)
		return
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(meta.MimeType)), "video/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code":  "DRIVE_NON_VIDEO_FILE",
			"error": "Hanya file bertipe video (video/*) yang dapat ditautkan.",
		})
		return
	}

	linked, err := h.repo.LinkContentAsset(r.Context(), content.ID, library.LinkDriveAssetInput{
		DriveFileID:   meta.ID,
		FileName:      meta.Name,
		AssetRole:     reqInput.AssetRole,
		MimeType:      meta.MimeType,
		FileSizeBytes: meta.SizeBytes,
		ThumbnailURL:  meta.ThumbnailURL,
		ChecksumMD5:   meta.ChecksumMD5,
	}, reqInput.Version)
	if err != nil {
		handleRouteError(w, err, "Gagal menyimpan tautan aset Google Drive ke database")
		return
	}

	writeJSON(w, http.StatusCreated, linked)
}

func (h *Handler) ensureSecretsConfigured(w http.ResponseWriter) bool {
	if err := h.secrets.EnsureConfigured(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"code":  "SOCIAL_ACCOUNTS_NOT_CONFIGURED",
			"error": secrets.ErrNotConfigured.Error(),
		})
		return false
	}
	return true
}

func (h *Handler) handleListSocialAccounts(w http.ResponseWriter, r *http.Request) {
	if !h.ensureSecretsConfigured(w) {
		return
	}
	items, err := h.repo.ListSocialAccounts(r.Context())
	if err != nil {
		handleRouteError(w, err, "Gagal memuat daftar akun sosial media")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": items,
	})
}

func (h *Handler) handleCreateSocialAccount(w http.ResponseWriter, r *http.Request) {
	if !h.ensureSecretsConfigured(w) {
		return
	}

	obj, err := readStrictJSONObject(w, r, false)
	if err != nil {
		handleBodyDecodeError(w, err)
		return
	}
	reqInput, err := parseCreateSocialAccountRequest(obj)
	if err != nil {
		handleRouteError(w, err, "Gagal memvalidasi data akun sosial media")
		return
	}

	profile, err := h.instagram.ValidateAccount(r.Context(), instagram.Credentials{
		AccountID:   reqInput.ExternalAccountID,
		AccessToken: reqInput.AccessToken,
	})
	if err != nil {
		msg := "Gagal memvalidasi akun Instagram dengan token tersebut."
		var pubErr *instagram.PublishError
		if errors.As(err, &pubErr) && strings.TrimSpace(pubErr.Message) != "" {
			msg = pubErr.Message
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code":  "INSTAGRAM_ACCOUNT_VALIDATION_FAILED",
			"error": msg,
		})
		return
	}

	ciphertext, nonce, err := h.secrets.Encrypt(reqInput.AccessToken)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"code":  "SOCIAL_ACCOUNTS_NOT_CONFIGURED",
			"error": secrets.ErrNotConfigured.Error(),
		})
		return
	}

	displayName := strings.TrimSpace(profile.Username)
	var warningPtr *string
	if displayName == "" {
		if reqInput.Label != "" {
			displayName = reqInput.Label
			warn := "Akun tersimpan menggunakan label karena username Instagram tidak dapat diambil otomatis."
			warningPtr = &warn
		} else {
			suffix := reqInput.ExternalAccountID
			if len(suffix) > 4 {
				suffix = suffix[len(suffix)-4:]
			}
			displayName = "Instagram " + suffix
			warn := "Akun tersimpan dengan nama sementara karena username Instagram tidak dapat diambil otomatis."
			warningPtr = &warn
		}
	}

	saved, err := h.repo.CreateSocialAccount(r.Context(), library.CreateSocialAccountInput{
		Platform:          reqInput.Platform,
		ExternalAccountID: profile.ExternalAccountID,
		DisplayName:       displayName,
		TokenCiphertext:   ciphertext,
		TokenNonce:        nonce,
	})
	if err != nil {
		handleRouteError(w, err, "Gagal menyimpan akun sosial media")
		return
	}
	saved.Warning = warningPtr

	writeJSON(w, http.StatusCreated, saved)
}

func (h *Handler) handleDisableSocialAccount(w http.ResponseWriter, r *http.Request) {
	if !h.ensureSecretsConfigured(w) {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if !library.IsValidUUID(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "id akun sosial media tidak valid",
		})
		return
	}
	disabled, err := h.repo.DisableSocialAccount(r.Context(), id)
	if err != nil {
		handleRouteError(w, err, "Gagal menonaktifkan akun sosial media")
		return
	}
	writeJSON(w, http.StatusOK, disabled)
}

func (h *Handler) handleCreatePublication(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if !library.IsValidUUID(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "id konten tidak valid",
		})
		return
	}

	obj, err := readStrictJSONObject(w, r, false)
	if err != nil {
		handleBodyDecodeError(w, err)
		return
	}

	reqInput, err := parseCreatePublicationRequest(obj)
	if err != nil {
		handleRouteError(w, err, "Gagal memvalidasi permintaan publikasi")
		return
	}

	// Fail closed bila kunci enkripsi TOKEN_ENCRYPTION_KEY belum valid.
	if !h.ensureSecretsConfigured(w) {
		return
	}

	queued, err := h.repo.CreatePublication(r.Context(), id, reqInput)
	if err != nil {
		handleRouteError(w, err, "Gagal membuat antrean publikasi Instagram")
		return
	}

	go h.runInstagramPublication(queued, reqInput.Caption)

	writeJSON(w, http.StatusAccepted, queued.Publication)
}

func (h *Handler) handleGetPublication(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if !library.IsValidUUID(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "id publikasi tidak valid",
		})
		return
	}

	pub, err := h.repo.GetPublication(r.Context(), id)
	if err != nil {
		handleRouteError(w, err, "Gagal memuat status publikasi")
		return
	}
	writeJSON(w, http.StatusOK, pub)
}

func (h *Handler) runInstagramPublication(queued library.QueuedPublicationContext, caption string) {
	pubID := queued.Publication.ID
	bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	updateStatus := func(input library.UpdatePublicationStatusInput) {
		updCtx, updCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer updCancel()
		if err := h.repo.UpdatePublicationStatus(updCtx, pubID, input); err != nil {
			log.Printf("[contenthub-api] gagal memperbarui status publikasi id=%s: %s", pubID, db.SanitizeDBErrorDetails(err))
		}
	}

	failPub := func(code string, message string, containerID string) {
		var containerPtr *string
		if strings.TrimSpace(containerID) != "" {
			c := strings.TrimSpace(containerID)
			containerPtr = &c
		}
		codeCopy := code
		msgCopy := message
		updateStatus(library.UpdatePublicationStatusInput{
			Status:       library.PublicationStatusFailed,
			ContainerID:  containerPtr,
			ErrorCode:    &codeCopy,
			ErrorMessage: &msgCopy,
		})
	}

	updateStatus(library.UpdatePublicationStatusInput{
		Status: library.PublicationStatusProcessing,
	})

	stream, sizeBytes, err := h.drive.OpenFileMedia(bgCtx, queued.DriveFileID)
	if err != nil {
		code := "DRIVE_DOWNLOAD_FAILED"
		msg := "Gagal mengunduh stream video dari Google Drive."
		switch {
		case errors.Is(err, drive.ErrDriveNotConfigured):
			code = "DRIVE_NOT_CONFIGURED"
			msg = drive.ErrDriveNotConfigured.Error()
		case errors.Is(err, drive.ErrDriveFileOutsideFolder):
			code = "DRIVE_FILE_OUTSIDE_FOLDER"
			msg = drive.ErrDriveFileOutsideFolder.Error()
		case errors.Is(err, drive.ErrDriveFileNotFound):
			code = "DRIVE_FILE_NOT_FOUND"
			msg = drive.ErrDriveFileNotFound.Error()
		case errors.Is(err, drive.ErrDriveNonVideoFile):
			code = "DRIVE_NON_VIDEO_FILE"
			msg = drive.ErrDriveNonVideoFile.Error()
		}
		failPub(code, msg, "")
		return
	}
	defer stream.Close()

	if sizeBytes <= 0 && queued.FileSizeBytes != nil && *queued.FileSizeBytes > 0 {
		sizeBytes = *queued.FileSizeBytes
	}
	if sizeBytes <= 0 {
		failPub("INVALID_FILE_SIZE", "Ukuran file video tidak diketahui sehingga tidak dapat diunggah ke Instagram.", "")
		return
	}

	// Dekripsi token di memori hanya saat dipakai untuk mengunggah ke Instagram.
	accessToken, err := h.secrets.Decrypt(queued.TokenCiphertext, queued.TokenNonce)
	if err != nil {
		failPub("TOKEN_DECRYPT_FAILED", "Gagal mendekripsi token akun Instagram yang tersimpan.", "")
		return
	}

	res, err := h.instagram.PublishReel(
		bgCtx,
		instagram.Credentials{
			AccountID:   queued.ExternalAccountID,
			AccessToken: accessToken,
		},
		instagram.PublishReelInput{
			VideoStream: stream,
			FileSize:    sizeBytes,
			Caption:     caption,
		},
		func(containerID string) {
			c := containerID
			updateStatus(library.UpdatePublicationStatusInput{
				Status:      library.PublicationStatusProcessing,
				ContainerID: &c,
			})
		},
	)
	if err != nil {
		if errors.Is(err, instagram.ErrNotConfigured) {
			failPub("INSTAGRAM_NOT_CONFIGURED", instagram.ErrNotConfigured.Error(), res.ContainerID)
			return
		}
		var pubErr *instagram.PublishError
		if errors.As(err, &pubErr) {
			containerID := pubErr.ContainerID
			if containerID == "" {
				containerID = res.ContainerID
			}
			failPub(pubErr.Code, pubErr.Message, containerID)
			return
		}
		failPub("INSTAGRAM_PUBLISH_FAILED", "Publikasi ke Instagram Reels gagal.", res.ContainerID)
		return
	}

	containerCopy := res.ContainerID
	mediaCopy := res.MediaID
	updateStatus(library.UpdatePublicationStatusInput{
		Status:      library.PublicationStatusPublished,
		ContainerID: &containerCopy,
		MediaID:     &mediaCopy,
	})
}

func handleDriveError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, drive.ErrDriveNotConfigured):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"code":  "DRIVE_NOT_CONFIGURED",
			"error": drive.ErrDriveNotConfigured.Error(),
		})
	case errors.Is(err, drive.ErrDriveFileOutsideFolder):
		writeJSON(w, http.StatusForbidden, map[string]string{
			"code":  "DRIVE_FILE_OUTSIDE_FOLDER",
			"error": drive.ErrDriveFileOutsideFolder.Error(),
		})
	case errors.Is(err, drive.ErrDriveFileNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{
			"code":  "DRIVE_FILE_NOT_FOUND",
			"error": drive.ErrDriveFileNotFound.Error(),
		})
	case errors.Is(err, drive.ErrDriveNonVideoFile):
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code":  "DRIVE_NON_VIDEO_FILE",
			"error": drive.ErrDriveNonVideoFile.Error(),
		})
	case errors.Is(err, drive.ErrDriveInvalidFile):
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": drive.ErrDriveInvalidFile.Error(),
		})
	case errors.Is(err, drive.ErrDriveUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"code":  "DRIVE_UNAVAILABLE",
			"error": drive.ErrDriveUnavailable.Error(),
		})
	default:
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"code":  "DRIVE_UNAVAILABLE",
			"error": drive.ErrDriveUnavailable.Error(),
		})
	}
}

func handleBodyDecodeError(w http.ResponseWriter, err error) {
	if errors.Is(err, errBodyTooLarge) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{
			"error": "Ukuran body permintaan melebihi batas 1 MB",
		})
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{
		"error": "Format JSON permintaan tidak valid",
	})
}

func handleRouteError(w http.ResponseWriter, err error, fallbackMessage string) {
	switch {
	case errors.Is(err, library.ErrInvalidInput):
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": unwrapLeafMessage(err),
		})
	case errors.Is(err, library.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "Naskah konten tidak ditemukan",
		})
	case errors.Is(err, library.ErrPublicationNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{
			"code":  "PUBLICATION_NOT_FOUND",
			"error": library.ErrPublicationNotFound.Error(),
		})
	case errors.Is(err, library.ErrSocialAccountNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{
			"code":  "SOCIAL_ACCOUNT_NOT_FOUND",
			"error": library.ErrSocialAccountNotFound.Error(),
		})
	case errors.Is(err, library.ErrSocialAccountAlreadyExists):
		writeJSON(w, http.StatusConflict, map[string]string{
			"code":  "SOCIAL_ACCOUNT_ALREADY_EXISTS",
			"error": library.ErrSocialAccountAlreadyExists.Error(),
		})
	case errors.Is(err, library.ErrSocialAccountDisabled):
		writeJSON(w, http.StatusConflict, map[string]string{
			"code":  "SOCIAL_ACCOUNT_DISABLED",
			"error": library.ErrSocialAccountDisabled.Error(),
		})
	case errors.Is(err, library.ErrAssetNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{
			"code":  "ASSET_NOT_FOUND",
			"error": library.ErrAssetNotFound.Error(),
		})
	case errors.Is(err, library.ErrAssetNotVideo):
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code":  "INVALID_ASSET_TYPE",
			"error": library.ErrAssetNotVideo.Error(),
		})
	case errors.Is(err, library.ErrContentNotReadyToPublish):
		writeJSON(w, http.StatusConflict, map[string]string{
			"code":  "CONTENT_NOT_READY_TO_PUBLISH",
			"error": library.ErrContentNotReadyToPublish.Error(),
		})
	case errors.Is(err, library.ErrPublicationActiveConflict):
		writeJSON(w, http.StatusConflict, map[string]string{
			"code":  "PUBLICATION_ALREADY_ACTIVE",
			"error": library.ErrPublicationActiveConflict.Error(),
		})
	case errors.Is(err, library.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{
			"code":  "VERSION_CONFLICT",
			"error": "Naskah ini sudah diubah orang lain",
		})
	case errors.Is(err, library.ErrAssetConflict):
		writeJSON(w, http.StatusConflict, map[string]string{
			"code":  "ASSET_ALREADY_LINKED",
			"error": library.ErrAssetConflict.Error(),
		})
	case errors.Is(err, db.ErrDatabaseUnavailable) || db.IsDatabaseConnectivityError(err):
		msg := "Database PostgreSQL tidak dapat dijangkau melalui DATABASE_URL. Periksa status server PostgreSQL online dan kredensial koneksi."
		var unavail *db.UnavailableError
		if errors.As(err, &unavail) {
			msg = unavail.Message
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"code":    "DATABASE_UNAVAILABLE",
			"error":   msg,
			"details": db.SanitizeDBErrorDetails(err),
		})
	default:
		log.Printf("[contenthub-api] %s: %s", fallbackMessage, db.SanitizeDBErrorDetails(err))
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": fallbackMessage,
		})
	}
}

func unwrapLeafMessage(err error) string {
	type multiUnwrapper interface {
		Unwrap() []error
	}
	if multi, ok := err.(multiUnwrapper); ok {
		parts := multi.Unwrap()
		if len(parts) > 1 {
			return parts[len(parts)-1].Error()
		}
	}
	msg := err.Error()
	const prefix = "invalid input: "
	if idx := strings.Index(msg, prefix); idx >= 0 {
		return strings.TrimSpace(msg[idx+len(prefix):])
	}
	return msg
}

func readStrictJSONObject(w http.ResponseWriter, r *http.Request, allowEmpty bool) (map[string]json.RawMessage, error) {
	if r.Body == nil {
		if allowEmpty {
			return nil, nil
		}
		return nil, errors.New("empty body")
	}

	limited := http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	rawBytes, err := io.ReadAll(limited)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return nil, errBodyTooLarge
		}
		return nil, err
	}

	trimmed := bytes.TrimSpace(rawBytes)
	if len(trimmed) == 0 {
		if allowEmpty {
			return nil, nil
		}
		return nil, errors.New("empty body")
	}
	if bytes.Equal(trimmed, []byte("null")) {
		if allowEmpty {
			return nil, nil
		}
		return nil, errors.New("null body")
	}
	if trimmed[0] != '{' {
		return nil, errors.New("body must be a JSON object")
	}

	var obj map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	if err := dec.Decode(&obj); err != nil {
		return nil, err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, errors.New("unexpected trailing JSON token")
	}
	if obj == nil {
		return nil, errors.New("body must be a JSON object")
	}
	return obj, nil
}

func checkAllowedKeys(obj map[string]json.RawMessage, allowed map[string]bool) error {
	for key := range obj {
		if !allowed[key] {
			return errors.Join(library.ErrInvalidInput, fmt.Errorf("Field tidak dikenal pada permintaan: %s", key))
		}
	}
	return nil
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func parseJSONString(raw json.RawMessage) (string, bool) {
	if isJSONNull(raw) {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

func parseJSONStrictInt(raw json.RawMessage) (int, bool) {
	if isJSONNull(raw) {
		return 0, false
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return 0, false
	}
	var f float64
	if err := json.Unmarshal(trimmed, &f); err != nil {
		return 0, false
	}
	if math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f {
		return 0, false
	}
	if f < 1 || f > 2_147_483_647 {
		return 0, false
	}
	return int(f), true
}

func parseOptionalUUIDField(raw json.RawMessage, fieldName string) (*string, error) {
	if isJSONNull(raw) {
		return nil, nil
	}
	str, ok := parseJSONString(raw)
	if !ok {
		return nil, errors.Join(library.ErrInvalidInput, fmt.Errorf("%s tidak valid", fieldName))
	}
	trimmed := strings.TrimSpace(str)
	if trimmed == "" {
		return nil, nil
	}
	if !library.IsValidUUID(trimmed) {
		return nil, errors.Join(library.ErrInvalidInput, fmt.Errorf("%s tidak valid", fieldName))
	}
	return &trimmed, nil
}

func parseCreateSeriesInput(obj map[string]json.RawMessage) (library.CreateSeriesInput, error) {
	if err := checkAllowedKeys(obj, map[string]bool{
		"workspace_id": true,
		"name":         true,
		"description":  true,
	}); err != nil {
		return library.CreateSeriesInput{}, err
	}

	rawName, hasName := obj["name"]
	nameStr, ok := parseJSONString(rawName)
	if !hasName || !ok {
		return library.CreateSeriesInput{}, errors.Join(library.ErrInvalidInput, errors.New("nama seri harus 2–150 karakter"))
	}
	name := strings.TrimSpace(nameStr)
	if len(name) < 2 || len(name) > 150 {
		return library.CreateSeriesInput{}, errors.Join(library.ErrInvalidInput, errors.New("nama seri harus 2–150 karakter"))
	}

	description := ""
	if rawDesc, exists := obj["description"]; exists && !isJSONNull(rawDesc) {
		descStr, ok := parseJSONString(rawDesc)
		if !ok {
			return library.CreateSeriesInput{}, errors.Join(library.ErrInvalidInput, errors.New("description harus berupa teks"))
		}
		description = strings.TrimSpace(descStr)
	}

	wsID := library.DefaultWorkspaceID
	if rawWS, exists := obj["workspace_id"]; exists && !isJSONNull(rawWS) {
		wsStr, ok := parseJSONString(rawWS)
		if !ok {
			return library.CreateSeriesInput{}, errors.Join(library.ErrInvalidInput, errors.New("workspace_id harus berformat UUID yang valid"))
		}
		resolved, err := library.ResolveWorkspaceID(wsStr)
		if err != nil {
			return library.CreateSeriesInput{}, err
		}
		wsID = resolved
	}

	return library.CreateSeriesInput{
		WorkspaceID: wsID,
		Name:        name,
		Description: description,
	}, nil
}

func parseCreateContentInput(obj map[string]json.RawMessage) (library.CreateContentInput, error) {
	if err := checkAllowedKeys(obj, map[string]bool{
		"workspace_id":      true,
		"series_id":         true,
		"parent_content_id": true,
		"title":             true,
		"content_type":      true,
		"hook_type":         true,
		"script_dsl":        true,
	}); err != nil {
		return library.CreateContentInput{}, err
	}

	rawTitle, hasTitle := obj["title"]
	titleStr, ok := parseJSONString(rawTitle)
	if !hasTitle || !ok {
		return library.CreateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("judul konten harus 3–200 karakter"))
	}
	title := strings.TrimSpace(titleStr)
	if len(title) < 3 || len(title) > 200 {
		return library.CreateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("judul konten harus 3–200 karakter"))
	}

	wsID := library.DefaultWorkspaceID
	if rawWS, exists := obj["workspace_id"]; exists && !isJSONNull(rawWS) {
		wsStr, ok := parseJSONString(rawWS)
		if !ok {
			return library.CreateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("workspace_id harus berformat UUID yang valid"))
		}
		resolved, err := library.ResolveWorkspaceID(wsStr)
		if err != nil {
			return library.CreateContentInput{}, err
		}
		wsID = resolved
	}

	var seriesID *string
	if rawSeries, exists := obj["series_id"]; exists {
		parsed, err := parseOptionalUUIDField(rawSeries, "series_id")
		if err != nil {
			return library.CreateContentInput{}, err
		}
		seriesID = parsed
	}

	var parentID *string
	if rawParent, exists := obj["parent_content_id"]; exists {
		parsed, err := parseOptionalUUIDField(rawParent, "parent_content_id")
		if err != nil {
			return library.CreateContentInput{}, err
		}
		parentID = parsed
	}

	contentType := "education"
	if rawCT, exists := obj["content_type"]; exists && !isJSONNull(rawCT) {
		ctStr, ok := parseJSONString(rawCT)
		if !ok {
			return library.CreateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("content_type harus education, general, atau viral"))
		}
		validated, err := library.ValidateContentType(ctStr)
		if err != nil {
			return library.CreateContentInput{}, err
		}
		contentType = validated
	}

	var hookType *string
	if rawHT, exists := obj["hook_type"]; exists && !isJSONNull(rawHT) {
		htStr, ok := parseJSONString(rawHT)
		if !ok {
			return library.CreateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("hook_type harus berupa teks"))
		}
		if trimmed := strings.TrimSpace(htStr); trimmed != "" {
			hookType = &trimmed
		}
	}

	scriptDSL := ""
	if rawScript, exists := obj["script_dsl"]; exists && !isJSONNull(rawScript) {
		scriptStr, ok := parseJSONString(rawScript)
		if !ok {
			return library.CreateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("script_dsl harus berupa teks"))
		}
		scriptDSL = scriptStr
	}

	return library.CreateContentInput{
		WorkspaceID:     wsID,
		SeriesID:        seriesID,
		ParentContentID: parentID,
		Title:           title,
		ContentType:     contentType,
		HookType:        hookType,
		ScriptDSL:       scriptDSL,
	}, nil
}

func parseUpdateContentInput(obj map[string]json.RawMessage) (library.UpdateContentInput, error) {
	if err := checkAllowedKeys(obj, map[string]bool{
		"version":      true,
		"series_id":    true,
		"title":        true,
		"content_type": true,
		"hook_type":    true,
		"script_dsl":   true,
		"status":       true,
	}); err != nil {
		return library.UpdateContentInput{}, err
	}

	rawVer, hasVer := obj["version"]
	version, ok := parseJSONStrictInt(rawVer)
	if !hasVer || !ok {
		return library.UpdateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("version wajib berupa bilangan bulat >= 1"))
	}

	result := library.UpdateContentInput{
		Version: version,
	}

	if rawSeries, exists := obj["series_id"]; exists {
		result.HasSeriesID = true
		parsed, err := parseOptionalUUIDField(rawSeries, "series_id")
		if err != nil {
			return library.UpdateContentInput{}, err
		}
		result.SeriesID = parsed
	}

	if rawTitle, exists := obj["title"]; exists {
		titleStr, ok := parseJSONString(rawTitle)
		if !ok {
			return library.UpdateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("judul konten harus 3–200 karakter"))
		}
		trimmed := strings.TrimSpace(titleStr)
		if len(trimmed) < 3 || len(trimmed) > 200 {
			return library.UpdateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("judul konten harus 3–200 karakter"))
		}
		result.Title = &trimmed
	}

	if rawCT, exists := obj["content_type"]; exists {
		ctStr, ok := parseJSONString(rawCT)
		if !ok {
			return library.UpdateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("content_type harus education, general, atau viral"))
		}
		validated, err := library.ValidateContentType(ctStr)
		if err != nil {
			return library.UpdateContentInput{}, err
		}
		result.ContentType = &validated
	}

	if rawHT, exists := obj["hook_type"]; exists {
		result.HasHookType = true
		if isJSONNull(rawHT) {
			result.HookType = nil
		} else {
			htStr, ok := parseJSONString(rawHT)
			if !ok {
				return library.UpdateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("hook_type harus berupa teks"))
			}
			if trimmed := strings.TrimSpace(htStr); trimmed != "" {
				result.HookType = &trimmed
			}
		}
	}

	if rawScript, exists := obj["script_dsl"]; exists {
		scriptStr, ok := parseJSONString(rawScript)
		if !ok {
			return library.UpdateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("script_dsl harus berupa teks"))
		}
		result.ScriptDSL = &scriptStr
	}

	if rawStatus, exists := obj["status"]; exists {
		statusStr, ok := parseJSONString(rawStatus)
		if !ok {
			return library.UpdateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("status konten tidak valid"))
		}
		validated, err := library.ValidateStatus(statusStr)
		if err != nil {
			return library.UpdateContentInput{}, err
		}
		result.Status = &validated
	}

	return result, nil
}

func parseValidateContentInput(obj map[string]json.RawMessage) (library.ValidateContentInput, error) {
	if obj == nil {
		return library.ValidateContentInput{DefaultPlatform: "tiktok"}, nil
	}
	if err := checkAllowedKeys(obj, map[string]bool{
		"default_platform": true,
		"version":          true,
	}); err != nil {
		return library.ValidateContentInput{}, err
	}

	platform := "tiktok"
	if rawPlat, exists := obj["default_platform"]; exists && !isJSONNull(rawPlat) {
		platStr, ok := parseJSONString(rawPlat)
		if !ok {
			return library.ValidateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("default_platform harus tiktok, youtube_shorts, atau instagram_reels"))
		}
		validated, err := library.ValidatePlatform(platStr)
		if err != nil {
			return library.ValidateContentInput{}, err
		}
		platform = validated
	}

	result := library.ValidateContentInput{
		DefaultPlatform: platform,
	}
	if rawVer, exists := obj["version"]; exists {
		ver, ok := parseJSONStrictInt(rawVer)
		if !ok {
			return library.ValidateContentInput{}, errors.Join(library.ErrInvalidInput, errors.New("version wajib berupa bilangan bulat >= 1"))
		}
		result.Version = &ver
	}

	return result, nil
}

type linkDriveAssetRequestInput struct {
	DriveFileID string
	Version     int
	AssetRole   string
}

func parseLinkDriveAssetRequest(obj map[string]json.RawMessage) (linkDriveAssetRequestInput, error) {
	if err := checkAllowedKeys(obj, map[string]bool{
		"drive_file_id": true,
		"version":       true,
		"asset_role":    true,
	}); err != nil {
		return linkDriveAssetRequestInput{}, err
	}

	rawFileID, hasFileID := obj["drive_file_id"]
	fileIDStr, ok := parseJSONString(rawFileID)
	if !hasFileID || !ok {
		return linkDriveAssetRequestInput{}, errors.Join(library.ErrInvalidInput, errors.New("drive_file_id wajib diisi"))
	}
	trimmedID := strings.TrimSpace(fileIDStr)
	if trimmedID == "" || len(trimmedID) > 128 {
		return linkDriveAssetRequestInput{}, errors.Join(library.ErrInvalidInput, errors.New("drive_file_id wajib diisi (1–128 karakter)"))
	}

	rawVer, hasVer := obj["version"]
	version, ok := parseJSONStrictInt(rawVer)
	if !hasVer || !ok {
		return linkDriveAssetRequestInput{}, errors.Join(library.ErrInvalidInput, errors.New("version wajib berupa bilangan bulat >= 1"))
	}

	assetRole := "raw_video"
	if rawRole, exists := obj["asset_role"]; exists && !isJSONNull(rawRole) {
		roleStr, ok := parseJSONString(rawRole)
		if !ok {
			return linkDriveAssetRequestInput{}, errors.Join(library.ErrInvalidInput, errors.New("asset_role harus script_md, raw_video, final_vertical, atau thumbnail"))
		}
		validated, err := library.ValidateAssetRole(roleStr)
		if err != nil {
			return linkDriveAssetRequestInput{}, err
		}
		assetRole = validated
	}

	return linkDriveAssetRequestInput{
		DriveFileID: trimmedID,
		Version:     version,
		AssetRole:   assetRole,
	}, nil
}

type createSocialAccountRequestInput struct {
	Platform          string
	ExternalAccountID string
	AccessToken       string
	Label             string
}

func parseCreateSocialAccountRequest(obj map[string]json.RawMessage) (createSocialAccountRequestInput, error) {
	if err := checkAllowedKeys(obj, map[string]bool{
		"platform":            true,
		"external_account_id": true,
		"access_token":        true,
		"label":               true,
	}); err != nil {
		return createSocialAccountRequestInput{}, err
	}

	rawPlatform, hasPlatform := obj["platform"]
	platformStr, ok := parseJSONString(rawPlatform)
	if !hasPlatform || !ok {
		return createSocialAccountRequestInput{}, errors.Join(library.ErrInvalidInput, errors.New("platform harus instagram"))
	}
	platform, err := library.ValidatePublicationPlatform(platformStr)
	if err != nil {
		return createSocialAccountRequestInput{}, err
	}

	rawExtID, hasExtID := obj["external_account_id"]
	extIDStr, ok := parseJSONString(rawExtID)
	if !hasExtID || !ok {
		return createSocialAccountRequestInput{}, errors.Join(library.ErrInvalidInput, errors.New("external_account_id wajib diisi"))
	}
	trimmedExtID := strings.TrimSpace(extIDStr)
	if trimmedExtID == "" || len(trimmedExtID) > 128 {
		return createSocialAccountRequestInput{}, errors.Join(library.ErrInvalidInput, errors.New("external_account_id harus 1–128 karakter"))
	}

	rawToken, hasToken := obj["access_token"]
	tokenStr, ok := parseJSONString(rawToken)
	if !hasToken || !ok {
		return createSocialAccountRequestInput{}, errors.Join(library.ErrInvalidInput, errors.New("access_token wajib diisi"))
	}
	trimmedToken := strings.TrimSpace(tokenStr)
	if trimmedToken == "" {
		return createSocialAccountRequestInput{}, errors.Join(library.ErrInvalidInput, errors.New("access_token wajib diisi"))
	}

	label := ""
	if rawLabel, exists := obj["label"]; exists && !isJSONNull(rawLabel) {
		labelStr, ok := parseJSONString(rawLabel)
		if !ok {
			return createSocialAccountRequestInput{}, errors.Join(library.ErrInvalidInput, errors.New("label harus berupa teks"))
		}
		trimmedLabel := strings.TrimSpace(labelStr)
		if utf8.RuneCountInString(trimmedLabel) > 100 {
			return createSocialAccountRequestInput{}, errors.Join(library.ErrInvalidInput, errors.New("label maksimal 100 karakter"))
		}
		label = trimmedLabel
	}

	return createSocialAccountRequestInput{
		Platform:          platform,
		ExternalAccountID: trimmedExtID,
		AccessToken:       trimmedToken,
		Label:             label,
	}, nil
}

func parseCreatePublicationRequest(obj map[string]json.RawMessage) (library.CreatePublicationInput, error) {
	if err := checkAllowedKeys(obj, map[string]bool{
		"platform":   true,
		"asset_id":   true,
		"account_id": true,
		"caption":    true,
	}); err != nil {
		return library.CreatePublicationInput{}, err
	}

	rawPlatform, hasPlatform := obj["platform"]
	platformStr, ok := parseJSONString(rawPlatform)
	if !hasPlatform || !ok {
		return library.CreatePublicationInput{}, errors.Join(library.ErrInvalidInput, errors.New("platform harus instagram"))
	}
	platform, err := library.ValidatePublicationPlatform(platformStr)
	if err != nil {
		return library.CreatePublicationInput{}, err
	}

	rawAssetID, hasAssetID := obj["asset_id"]
	assetIDStr, ok := parseJSONString(rawAssetID)
	if !hasAssetID || !ok || !library.IsValidUUID(assetIDStr) {
		return library.CreatePublicationInput{}, errors.Join(library.ErrInvalidInput, errors.New("asset_id harus berformat UUID yang valid"))
	}

	rawAccountID, hasAccountID := obj["account_id"]
	accountIDStr, ok := parseJSONString(rawAccountID)
	if !hasAccountID || !ok || !library.IsValidUUID(accountIDStr) {
		return library.CreatePublicationInput{}, errors.Join(library.ErrInvalidInput, errors.New("account_id harus berformat UUID yang valid"))
	}

	caption := ""
	if rawCaption, exists := obj["caption"]; exists && !isJSONNull(rawCaption) {
		captionStr, ok := parseJSONString(rawCaption)
		if !ok {
			return library.CreatePublicationInput{}, errors.Join(library.ErrInvalidInput, errors.New("caption harus berupa teks"))
		}
		trimmed := strings.TrimSpace(captionStr)
		if utf8.RuneCountInString(trimmed) > 2200 {
			return library.CreatePublicationInput{}, errors.Join(library.ErrInvalidInput, errors.New("caption maksimal 2200 karakter"))
		}
		caption = trimmed
	}

	return library.CreatePublicationInput{
		Platform:  platform,
		AssetID:   strings.TrimSpace(assetIDStr),
		AccountID: strings.TrimSpace(accountIDStr),
		Caption:   caption,
	}, nil
}

func writeJSON(w http.ResponseWriter, statusCode int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(body)
}
