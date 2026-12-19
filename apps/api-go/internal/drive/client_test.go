// ============================================================
// File      : client_test.go
// Proyek    : ContentHub (apps/api-go/internal/drive)
// Deskripsi : Unit test klien Google Drive read-only (service account JWT,
//             fail closed, scope drive.readonly, & penolakan file di luar folder)
//             tanpa menyentuh Google Drive asli.
// ============================================================

package drive_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/drive"
)

func writeTempServiceAccountKey(t *testing.T, tokenURI string) (*rsa.PrivateKey, string) {
	t.Helper()
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(privKey)
	if err != nil {
		t.Fatalf("marshal pkcs8: %v", err)
	}
	pemBlock := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})

	keyPath := filepath.Join(t.TempDir(), "sa-key.json")
	doc := map[string]string{
		"type":           "service_account",
		"client_email":   "drive-reader@contenthub-test.iam.gserviceaccount.com",
		"private_key":    string(pemBlock),
		"private_key_id": "test-sa-key-1",
		"token_uri":      tokenURI,
	}
	raw, _ := json.Marshal(doc)
	if err := os.WriteFile(keyPath, raw, 0o600); err != nil {
		t.Fatalf("write temp key file: %v", err)
	}
	return privKey, keyPath
}

func TestDriveClientFailClosedConfig(t *testing.T) {
	ctx := context.Background()

	// 1. Both envs empty
	c1 := drive.NewClient(drive.Options{Getenv: func(string) string { return "" }})
	if _, err := c1.ListVideoFiles(ctx); !errors.Is(err, drive.ErrDriveNotConfigured) {
		t.Fatalf("expected ErrDriveNotConfigured on empty env, got %v", err)
	}

	// 2. Non-existent credentials file
	c2 := drive.NewClient(drive.Options{Getenv: func(k string) string {
		if k == "GOOGLE_APPLICATION_CREDENTIALS" {
			return filepath.Join(t.TempDir(), "missing.json")
		}
		if k == "GOOGLE_DRIVE_FOLDER_ID" {
			return "folder-123"
		}
		return ""
	}})
	if _, err := c2.ListVideoFiles(ctx); !errors.Is(err, drive.ErrDriveNotConfigured) {
		t.Fatalf("expected ErrDriveNotConfigured for missing file, got %v", err)
	}

	// 3. Corrupt JSON / invalid key must fail closed and never leak file contents
	badPath := filepath.Join(t.TempDir(), "bad.json")
	secretMarker := "SUPER_SECRET_KEY_MATERIAL_DO_NOT_LEAK"
	_ = os.WriteFile(badPath, []byte(`{"type":"authorized_user","private_key":"`+secretMarker+`"}`), 0o600)
	c3 := drive.NewClient(drive.Options{Getenv: func(k string) string {
		if k == "GOOGLE_APPLICATION_CREDENTIALS" {
			return badPath
		}
		if k == "GOOGLE_DRIVE_FOLDER_ID" {
			return "folder-123"
		}
		return ""
	}})
	_, err := c3.GetFileInFolder(ctx, "valid_file_1")
	if !errors.Is(err, drive.ErrDriveNotConfigured) {
		t.Fatalf("expected ErrDriveNotConfigured for invalid SA JSON, got %v", err)
	}
	if strings.Contains(err.Error(), secretMarker) {
		t.Fatalf("error leaked secret material: %s", err.Error())
	}
}

func TestDriveClientServiceAccountJWTAndReadOnlyAPI(t *testing.T) {
	const allowedFolderID = "folder_allowed_abc123"
	var tokenCalls atomic.Int32
	var privKey *rsa.PrivateKey

	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		tokenCalls.Add(1)
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
			t.Fatalf("unexpected grant_type: %s", r.Form.Get("grant_type"))
		}
		assertion := r.Form.Get("assertion")
		parts := strings.Split(assertion, ".")
		if len(parts) != 3 {
			t.Fatalf("invalid JWT assertion format")
		}
		digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
		if err != nil {
			t.Fatalf("decode signature: %v", err)
		}
		if err := rsa.VerifyPKCS1v15(&privKey.PublicKey, crypto.SHA256, digest[:], sigBytes); err != nil {
			t.Fatalf("JWT signature invalid: %v", err)
		}
		claimsBytes, _ := base64.RawURLEncoding.DecodeString(parts[1])
		var claims map[string]any
		_ = json.Unmarshal(claimsBytes, &claims)
		if claims["scope"] != drive.ScopeDriveReadOnly {
			t.Fatalf("expected exact scope %s, got %v", drive.ScopeDriveReadOnly, claims["scope"])
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "mock-drive-readonly-token",
			"expires_in":   3600,
			"token_type":   "Bearer",
		})
	})

	mux.HandleFunc("GET /drive/v3/files", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer mock-drive-readonly-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		q := r.URL.Query().Get("q")
		if !strings.Contains(q, "'"+allowedFolderID+"' in parents") || !strings.Contains(q, "mimeType contains 'video/'") {
			t.Fatalf("unexpected drive list query q=%q", q)
		}
		if r.URL.Query().Get("fields") != "files(id,name,size,mimeType,modifiedTime)" {
			t.Fatalf("unexpected fields query: %s", r.URL.Query().Get("fields"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"files": []map[string]any{
				{
					"id":           "vid_in_folder_1",
					"name":         "pool-postgres-final.mp4",
					"size":         "10485760",
					"mimeType":     "video/mp4",
					"modifiedTime": "2026-12-18T08:00:00Z",
				},
				{
					"id":           "ignored_doc_1",
					"name":         "notes.txt",
					"size":         "120",
					"mimeType":     "text/plain",
					"modifiedTime": "2026-12-18T07:00:00Z",
				},
			},
		})
	})

	mux.HandleFunc("GET /drive/v3/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer mock-drive-readonly-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.PathValue("id") {
		case "vid_in_folder_1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":            "vid_in_folder_1",
				"name":          "pool-postgres-final.mp4",
				"size":          "10485760",
				"mimeType":      "video/mp4",
				"modifiedTime":  "2026-12-18T08:00:00Z",
				"parents":       []string{allowedFolderID},
				"trashed":       false,
				"thumbnailLink": "https://drive.google.com/thumb/1",
				"md5Checksum":   "d41d8cd98f00b204e9800998ecf8427e",
			})
		case "vid_outside_folder":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":           "vid_outside_folder",
				"name":         "secret-other-folder.mp4",
				"size":         "2048",
				"mimeType":     "video/mp4",
				"modifiedTime": "2026-12-18T08:00:00Z",
				"parents":      []string{"other_folder_xyz"},
				"trashed":      false,
			})
		case "vid_trashed":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":           "vid_trashed",
				"name":         "deleted.mp4",
				"size":         "1024",
				"mimeType":     "video/mp4",
				"modifiedTime": "2026-12-18T08:00:00Z",
				"parents":      []string{allowedFolderID},
				"trashed":      true,
			})
		case "subfolder_item":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":           "subfolder_item",
				"name":         "Subfolder",
				"mimeType":     "application/vnd.google-apps.folder",
				"modifiedTime": "2026-12-18T08:00:00Z",
				"parents":      []string{allowedFolderID},
				"trashed":      false,
			})
		case "pdf_in_folder":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":           "pdf_in_folder",
				"name":         "script-notes.pdf",
				"size":         "4096",
				"mimeType":     "application/pdf",
				"modifiedTime": "2026-12-18T08:00:00Z",
				"parents":      []string{allowedFolderID},
				"trashed":      false,
			})
		case "image_in_folder":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":           "image_in_folder",
				"name":         "thumbnail.png",
				"size":         "2048",
				"mimeType":     "image/png",
				"modifiedTime": "2026-12-18T08:00:00Z",
				"parents":      []string{allowedFolderID},
				"trashed":      false,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	var keyPath string
	privKey, keyPath = writeTempServiceAccountKey(t, srv.URL+"/token")

	now := time.Unix(1_800_000_000, 0)
	client := drive.NewClient(drive.Options{
		Getenv: func(k string) string {
			switch k {
			case "GOOGLE_APPLICATION_CREDENTIALS":
				return keyPath
			case "GOOGLE_DRIVE_FOLDER_ID":
				return allowedFolderID
			default:
				return ""
			}
		},
		HTTPClient: srv.Client(),
		APIBaseURL: srv.URL,
		Now:        func() time.Time { return now },
	})

	ctx := context.Background()

	// 1. ListVideoFiles returns only video metadata
	files, err := client.ListVideoFiles(ctx)
	if err != nil {
		t.Fatalf("ListVideoFiles failed: %v", err)
	}
	if len(files) != 1 || files[0].ID != "vid_in_folder_1" || files[0].Name != "pool-postgres-final.mp4" ||
		files[0].SizeBytes == nil || *files[0].SizeBytes != 10485760 || files[0].MimeType != "video/mp4" {
		t.Fatalf("unexpected listed video files: %+v", files)
	}

	// 2. GetFileInFolder succeeds for file inside allowed folder & reuses cached token
	verified, err := client.GetFileInFolder(ctx, "vid_in_folder_1")
	if err != nil {
		t.Fatalf("GetFileInFolder failed: %v", err)
	}
	if verified.Name != "pool-postgres-final.mp4" || verified.ThumbnailURL == nil || *verified.ThumbnailURL != "https://drive.google.com/thumb/1" {
		t.Fatalf("unexpected verified metadata: %+v", verified)
	}
	if tokenCalls.Load() != 1 {
		t.Fatalf("expected OAuth2 token endpoint to be cached (1 call), got %d", tokenCalls.Load())
	}

	// 3. File outside allowed folder MUST be rejected
	if _, err := client.GetFileInFolder(ctx, "vid_outside_folder"); !errors.Is(err, drive.ErrDriveFileOutsideFolder) {
		t.Fatalf("expected ErrDriveFileOutsideFolder, got %v", err)
	}

	// 4. Trashed / non-video / folder / missing / invalid ID must be rejected
	if _, err := client.GetFileInFolder(ctx, "vid_trashed"); !errors.Is(err, drive.ErrDriveFileNotFound) {
		t.Fatalf("expected ErrDriveFileNotFound for trashed file, got %v", err)
	}
	if _, err := client.GetFileInFolder(ctx, "subfolder_item"); !errors.Is(err, drive.ErrDriveNonVideoFile) {
		t.Fatalf("expected ErrDriveNonVideoFile for folder mime type, got %v", err)
	}
	if _, err := client.GetFileInFolder(ctx, "pdf_in_folder"); !errors.Is(err, drive.ErrDriveNonVideoFile) {
		t.Fatalf("expected ErrDriveNonVideoFile for PDF inside folder, got %v", err)
	}
	if _, err := client.GetFileInFolder(ctx, "image_in_folder"); !errors.Is(err, drive.ErrDriveNonVideoFile) {
		t.Fatalf("expected ErrDriveNonVideoFile for PNG inside folder, got %v", err)
	}
	if _, err := client.GetFileInFolder(ctx, "missing_id"); !errors.Is(err, drive.ErrDriveFileNotFound) {
		t.Fatalf("expected ErrDriveFileNotFound for 404, got %v", err)
	}
	if _, err := client.GetFileInFolder(ctx, "../escape"); !errors.Is(err, drive.ErrDriveInvalidFile) {
		t.Fatalf("expected ErrDriveInvalidFile for path traversal ID, got %v", err)
	}
}

func TestDriveClientLogsFailureMetadataWithoutSecrets(t *testing.T) {
	const (
		secretFolderID   = "folder_secret_do_not_log_999"
		secretToken      = "ya29.super_secret_access_token_xyz"
		secretEmail      = "drive-reader@contenthub-test.iam.gserviceaccount.com"
		privKeyPEMMarker = "PRIVATE KEY"
	)

	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() {
		log.SetOutput(origOut)
	})

	var failToken bool
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if failToken {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":             "invalid_grant",
				"error_description": "Invalid JWT for " + secretEmail + " with " + secretFolderID,
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": secretToken,
			"expires_in":   3600,
			"token_type":   "Bearer",
		})
	})
	mux.HandleFunc("GET /drive/v3/files", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":    403,
				"status":  "PERMISSION_DENIED",
				"message": "Drive API disabled for folder " + secretFolderID + " by " + secretEmail,
				"errors": []map[string]string{
					{"reason": "accessNotConfigured"},
				},
			},
		})
	})
	mux.HandleFunc("GET /drive/v3/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":    403,
				"status":  "PERMISSION_DENIED",
				"message": "Forbidden on folder " + secretFolderID,
				"errors": []map[string]string{
					{"reason": "insufficientPermissions"},
				},
			},
		})
	})

	srv := httptest.NewServer(mux)
	_, keyPath := writeTempServiceAccountKey(t, srv.URL+"/token")

	newClient := func(baseURL string) *drive.Client {
		return drive.NewClient(drive.Options{
			Getenv: func(k string) string {
				switch k {
				case "GOOGLE_APPLICATION_CREDENTIALS":
					return keyPath
				case "GOOGLE_DRIVE_FOLDER_ID":
					return secretFolderID
				default:
					return ""
				}
			},
			HTTPClient: srv.Client(),
			APIBaseURL: baseURL,
			Now:        func() time.Time { return time.Unix(1_800_000_000, 0) },
		})
	}

	ctx := context.Background()

	// 1. Token failure logs step=token, http_status=400, error_status="invalid_grant"
	failToken = true
	tokenClient := newClient(srv.URL)
	if _, err := tokenClient.ListVideoFiles(ctx); !errors.Is(err, drive.ErrDriveUnavailable) {
		t.Fatalf("expected ErrDriveUnavailable on token error, got %v", err)
	}

	// 2. List files failure logs step=list files, http_status=403, PERMISSION_DENIED, accessNotConfigured
	failToken = false
	apiClient := newClient(srv.URL)
	if _, err := apiClient.ListVideoFiles(ctx); !errors.Is(err, drive.ErrDriveUnavailable) {
		t.Fatalf("expected ErrDriveUnavailable on list error, got %v", err)
	}

	// 3. Get file failure logs step=get file, http_status=403, PERMISSION_DENIED, insufficientPermissions
	if _, err := apiClient.GetFileInFolder(ctx, "vid_123"); !errors.Is(err, drive.ErrDriveUnavailable) {
		t.Fatalf("expected ErrDriveUnavailable on get error, got %v", err)
	}

	// 4. Transport failure on list files must NOT log URL query containing folder ID
	srvURL := srv.URL
	srv.Close()
	if _, err := apiClient.ListVideoFiles(ctx); !errors.Is(err, drive.ErrDriveUnavailable) {
		t.Fatalf("expected ErrDriveUnavailable on transport error, got %v", err)
	}
	_ = srvURL

	logged := logBuf.String()
	for _, mustContain := range []string{
		"step=token http_status=400 error_status=\"invalid_grant\"",
		"step=list files http_status=403 error_status=\"PERMISSION_DENIED\" reasons=[accessNotConfigured]",
		"step=get file http_status=403 error_status=\"PERMISSION_DENIED\" reasons=[insufficientPermissions]",
		"step=list files transport_error=",
	} {
		if !strings.Contains(logged, mustContain) {
			t.Fatalf("expected log to contain %q, got:\n%s", mustContain, logged)
		}
	}

	for _, mustNotContain := range []string{
		secretFolderID,
		secretToken,
		secretEmail,
		privKeyPEMMarker,
	} {
		if strings.Contains(logged, mustNotContain) {
			t.Fatalf("log leaked sensitive value %q:\n%s", mustNotContain, logged)
		}
	}
}

func TestDriveClientOpenFileMediaStreaming(t *testing.T) {
	const allowedFolderID = "folder_stream_123"
	const secretToken = "mock-stream-token-xyz"
	videoPayload := []byte("fake-mp4-binary-stream-payload-0123456789")

	var privKey *rsa.PrivateKey
	var sawAltMedia atomic.Bool

	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": secretToken,
			"expires_in":   3600,
			"token_type":   "Bearer",
		})
	})
	mux.HandleFunc("GET /drive/v3/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secretToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("alt") == "media" {
			sawAltMedia.Store(true)
			if r.PathValue("id") != "vid_stream_ok" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(videoPayload)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		switch r.PathValue("id") {
		case "vid_stream_ok":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":           "vid_stream_ok",
				"name":         "reel.mp4",
				"size":         "41",
				"mimeType":     "video/mp4",
				"modifiedTime": "2026-12-18T08:00:00Z",
				"parents":      []string{allowedFolderID},
				"trashed":      false,
			})
		case "vid_outside":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":           "vid_outside",
				"name":         "outside.mp4",
				"size":         "10",
				"mimeType":     "video/mp4",
				"modifiedTime": "2026-12-18T08:00:00Z",
				"parents":      []string{"other_folder"},
				"trashed":      false,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	var keyPath string
	privKey, keyPath = writeTempServiceAccountKey(t, srv.URL+"/token")
	_ = privKey

	client := drive.NewClient(drive.Options{
		APIBaseURL: srv.URL,
		Getenv: func(k string) string {
			switch k {
			case "GOOGLE_APPLICATION_CREDENTIALS":
				return keyPath
			case "GOOGLE_DRIVE_FOLDER_ID":
				return allowedFolderID
			default:
				return ""
			}
		},
	})

	// 1. Happy path streaming
	stream, sizeBytes, err := client.OpenFileMedia(context.Background(), "vid_stream_ok")
	if err != nil {
		t.Fatalf("expected OpenFileMedia success, got %v", err)
	}
	defer stream.Close()

	gotBytes, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read stream: %v", err)
	}
	if !sawAltMedia.Load() {
		t.Fatalf("expected Drive API request with alt=media")
	}
	if !bytes.Equal(gotBytes, videoPayload) {
		t.Fatalf("stream mismatch: got %q, want %q", gotBytes, videoPayload)
	}
	if sizeBytes != int64(len(videoPayload)) {
		t.Fatalf("expected sizeBytes=%d, got %d", len(videoPayload), sizeBytes)
	}

	// 2. Outside folder rejected before downloading
	if _, _, err := client.OpenFileMedia(context.Background(), "vid_outside"); !errors.Is(err, drive.ErrDriveFileOutsideFolder) {
		t.Fatalf("expected ErrDriveFileOutsideFolder, got %v", err)
	}
}
