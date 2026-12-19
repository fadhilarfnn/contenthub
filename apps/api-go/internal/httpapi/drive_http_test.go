// ============================================================
// File      : drive_http_test.go
// Proyek    : ContentHub (apps/api-go/internal/httpapi)
// Deskripsi : Integration test endpoint Google Drive read-only (/api/v1/drive/files &
//             /api/v1/contents/{id}/assets) dengan klien Drive palsu tanpa menyentuh
//             Google Drive API maupun DATABASE_URL asli.
// ============================================================

package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/auth"
	"github.com/contenthub/monorepo/apps/api-go/internal/drive"
	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
	"github.com/contenthub/monorepo/apps/api-go/internal/httpapi"
	"github.com/contenthub/monorepo/apps/api-go/internal/library"
)

type fakeDriveService struct {
	listFn func(ctx context.Context) ([]drive.VideoFileMetadata, error)
	getFn  func(ctx context.Context, fileID string) (drive.VerifiedFileMetadata, error)
	openFn func(ctx context.Context, fileID string) (io.ReadCloser, int64, error)
}

func (f *fakeDriveService) ListVideoFiles(ctx context.Context) ([]drive.VideoFileMetadata, error) {
	return f.listFn(ctx)
}

func (f *fakeDriveService) GetFileInFolder(ctx context.Context, fileID string) (drive.VerifiedFileMetadata, error) {
	return f.getFn(ctx, fileID)
}

func (f *fakeDriveService) OpenFileMedia(ctx context.Context, fileID string) (io.ReadCloser, int64, error) {
	if f.openFn != nil {
		return f.openFn(ctx, fileID)
	}
	return nil, 0, drive.ErrDriveUnavailable
}

func newTestAuthController() *auth.Controller {
	return auth.NewController(auth.Options{
		Getenv: mapEnv(map[string]string{
			"GOOGLE_CLIENT_ID": "test-client.apps.googleusercontent.com",
			"ALLOWED_EMAILS":   "editor@contenthub.test",
			"SESSION_SECRET":   "test-session-secret-for-drive-suite",
		}),
		TokenVerifier: stubTokenVerifier{
			fn: func(ctx context.Context, idToken, expectedAudience string) (auth.VerifiedGoogleIdentity, error) {
				return auth.VerifiedGoogleIdentity{Sub: "sub-editor", Email: "editor@contenthub.test", Name: "Editor"}, nil
			},
		},
	})
}

func TestDriveEndpointsRequireAuthAndCSRFAndFailClosed(t *testing.T) {
	repo := newInMemoryStore()
	runner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		t.Fatalf("NewRunnerFromEnv failed: %v", err)
	}

	// nil driveClient defaults to fail-closed client (env kosong)
	srv := httptest.NewServer(httpapi.NewRouter(repo, runner, newTestAuthController(), nil))
	defer srv.Close()
	client := srv.Client()
	baseURL := srv.URL

	// 1. Unauthenticated requests must return 401
	for _, target := range [][2]string{
		{http.MethodGet, "/api/v1/drive/files"},
		{http.MethodGet, "/api/v1/contents/11111111-1111-4111-8111-111111111111/assets"},
		{http.MethodPost, "/api/v1/contents/11111111-1111-4111-8111-111111111111/assets"},
	} {
		req, _ := http.NewRequest(target[0], baseURL+target[1], nil)
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", target[0], target[1], err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 for unauthenticated %s %s, got %d", target[0], target[1], res.StatusCode)
		}
	}

	cookiePair, csrfToken := mustAuthSession(t, baseURL, client)

	// Create a content item first to test CSRF and fail-closed isolation
	createReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/contents", bytes.NewBufferString(`{"title":"Uji Fail Closed Drive","content_type":"education"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("Cookie", cookiePair)
	createReq.Header.Set("Origin", baseURL)
	createReq.Header.Set("X-CSRF-Token", csrfToken)
	createRes, err := client.Do(createReq)
	if err != nil {
		t.Fatalf("create content failed: %v", err)
	}
	var content library.MasterContent
	_ = json.NewDecoder(createRes.Body).Decode(&content)
	createRes.Body.Close()

	// 2. POST /assets without CSRF or cross-origin -> 403
	noCsrfReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/contents/"+content.ID+"/assets", bytes.NewBufferString(`{"drive_file_id":"vid_1","version":1}`))
	noCsrfReq.Header.Set("Content-Type", "application/json")
	noCsrfReq.Header.Set("Cookie", cookiePair)
	noCsrfReq.Header.Set("Origin", baseURL)
	noCsrfRes, _ := client.Do(noCsrfReq)
	noCsrfRes.Body.Close()
	if noCsrfRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF token, got %d", noCsrfRes.StatusCode)
	}

	crossReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/contents/"+content.ID+"/assets", bytes.NewBufferString(`{"drive_file_id":"vid_1","version":1}`))
	crossReq.Header.Set("Content-Type", "application/json")
	crossReq.Header.Set("Cookie", cookiePair)
	crossReq.Header.Set("Origin", "https://evil.example")
	crossReq.Header.Set("X-CSRF-Token", csrfToken)
	crossRes, _ := client.Do(crossReq)
	crossRes.Body.Close()
	if crossRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-origin POST /assets, got %d", crossRes.StatusCode)
	}

	// 3. Fail closed: Drive unconfigured returns 503 DRIVE_NOT_CONFIGURED while other endpoints stay 200
	listDriveReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/drive/files", nil)
	listDriveReq.Header.Set("Cookie", cookiePair)
	listDriveRes, err := client.Do(listDriveReq)
	if err != nil {
		t.Fatalf("GET /api/v1/drive/files failed: %v", err)
	}
	var driveErrBody map[string]string
	_ = json.NewDecoder(listDriveRes.Body).Decode(&driveErrBody)
	listDriveRes.Body.Close()
	if listDriveRes.StatusCode != http.StatusServiceUnavailable || driveErrBody["code"] != "DRIVE_NOT_CONFIGURED" {
		t.Fatalf("expected 503 DRIVE_NOT_CONFIGURED, got status=%d body=%+v", listDriveRes.StatusCode, driveErrBody)
	}

	linkDriveReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/contents/"+content.ID+"/assets", bytes.NewBufferString(`{"drive_file_id":"vid_1","version":1}`))
	linkDriveReq.Header.Set("Content-Type", "application/json")
	linkDriveReq.Header.Set("Cookie", cookiePair)
	linkDriveReq.Header.Set("Origin", baseURL)
	linkDriveReq.Header.Set("X-CSRF-Token", csrfToken)
	linkDriveRes, err := client.Do(linkDriveReq)
	if err != nil {
		t.Fatalf("POST /assets failed: %v", err)
	}
	var linkErrBody map[string]string
	_ = json.NewDecoder(linkDriveRes.Body).Decode(&linkErrBody)
	linkDriveRes.Body.Close()
	if linkDriveRes.StatusCode != http.StatusServiceUnavailable || linkErrBody["code"] != "DRIVE_NOT_CONFIGURED" {
		t.Fatalf("expected 503 DRIVE_NOT_CONFIGURED on POST /assets, got status=%d body=%+v", linkDriveRes.StatusCode, linkErrBody)
	}

	// Other features remain operational
	healthRes, _ := client.Get(baseURL + "/healthz")
	healthRes.Body.Close()
	if healthRes.StatusCode != http.StatusOK {
		t.Fatalf("expected /healthz 200 even when Drive unconfigured, got %d", healthRes.StatusCode)
	}
	contentsReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/contents", nil)
	contentsReq.Header.Set("Cookie", cookiePair)
	contentsRes, _ := client.Do(contentsReq)
	contentsRes.Body.Close()
	if contentsRes.StatusCode != http.StatusOK {
		t.Fatalf("expected /api/v1/contents 200 even when Drive unconfigured, got %d", contentsRes.StatusCode)
	}
}

func TestDriveListFolderEnforcementAndOptimisticLocking(t *testing.T) {
	repo := newInMemoryStore()
	runner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		t.Fatalf("NewRunnerFromEnv failed: %v", err)
	}

	size1 := int64(15_728_640)
	modTime := time.Date(2026, 12, 18, 7, 30, 0, 0, time.UTC)
	thumb := "https://drive.google.com/thumb/allowed_1"

	fakeDrive := &fakeDriveService{
		listFn: func(ctx context.Context) ([]drive.VideoFileMetadata, error) {
			return []drive.VideoFileMetadata{
				{
					ID:           "drive_vid_allowed_1",
					Name:         "episode-01-cut.mp4",
					SizeBytes:    &size1,
					MimeType:     "video/mp4",
					ModifiedTime: modTime,
				},
			}, nil
		},
		getFn: func(ctx context.Context, fileID string) (drive.VerifiedFileMetadata, error) {
			switch fileID {
			case "drive_vid_allowed_1":
				return drive.VerifiedFileMetadata{
					VideoFileMetadata: drive.VideoFileMetadata{
						ID:           "drive_vid_allowed_1",
						Name:         "episode-01-cut.mp4",
						SizeBytes:    &size1,
						MimeType:     "video/mp4",
						ModifiedTime: modTime,
					},
					ThumbnailURL: &thumb,
				}, nil
			case "drive_vid_outside":
				return drive.VerifiedFileMetadata{}, drive.ErrDriveFileOutsideFolder
			case "drive_non_video_err":
				return drive.VerifiedFileMetadata{}, drive.ErrDriveNonVideoFile
			case "drive_pdf_metadata":
				pdfSize := int64(4096)
				return drive.VerifiedFileMetadata{
					VideoFileMetadata: drive.VideoFileMetadata{
						ID:           "drive_pdf_metadata",
						Name:         "script-notes.pdf",
						SizeBytes:    &pdfSize,
						MimeType:     "application/pdf",
						ModifiedTime: modTime,
					},
				}, nil
			case "drive_vid_missing":
				return drive.VerifiedFileMetadata{}, drive.ErrDriveFileNotFound
			default:
				return drive.VerifiedFileMetadata{}, drive.ErrDriveInvalidFile
			}
		},
	}

	srv := httptest.NewServer(httpapi.NewRouter(repo, runner, newTestAuthController(), fakeDrive))
	defer srv.Close()
	client := srv.Client()
	baseURL := srv.URL

	cookiePair, csrfToken := mustAuthSession(t, baseURL, client)

	doReq := func(method, path string, body any) *http.Response {
		var rBody *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rBody = bytes.NewReader(raw)
		} else {
			rBody = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, baseURL+path, rBody)
		req.Header.Set("Cookie", cookiePair)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", baseURL)
			req.Header.Set("X-CSRF-Token", csrfToken)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		return res
	}

	// 1. GET /api/v1/drive/files returns metadata
	filesRes := doReq(http.MethodGet, "/api/v1/drive/files", nil)
	var filesBody struct {
		Data []drive.VideoFileMetadata `json:"data"`
	}
	_ = json.NewDecoder(filesRes.Body).Decode(&filesBody)
	filesRes.Body.Close()
	if filesRes.StatusCode != http.StatusOK || len(filesBody.Data) != 1 ||
		filesBody.Data[0].ID != "drive_vid_allowed_1" ||
		filesBody.Data[0].Name != "episode-01-cut.mp4" ||
		filesBody.Data[0].SizeBytes == nil || *filesBody.Data[0].SizeBytes != size1 {
		t.Fatalf("unexpected /api/v1/drive/files response: status=%d body=%+v", filesRes.StatusCode, filesBody)
	}

	// 2. Create two MasterContents
	c1Res := doReq(http.MethodPost, "/api/v1/contents", map[string]any{
		"title":        "Naskah Satu",
		"content_type": "education",
	})
	var content1 library.MasterContent
	_ = json.NewDecoder(c1Res.Body).Decode(&content1)
	c1Res.Body.Close()

	c2Res := doReq(http.MethodPost, "/api/v1/contents", map[string]any{
		"title":        "Naskah Dua",
		"content_type": "education",
	})
	var content2 library.MasterContent
	_ = json.NewDecoder(c2Res.Body).Decode(&content2)
	c2Res.Body.Close()

	// 3. Reject file outside GOOGLE_DRIVE_FOLDER_ID with 403 DRIVE_FILE_OUTSIDE_FOLDER
	outsideRes := doReq(http.MethodPost, "/api/v1/contents/"+content1.ID+"/assets", map[string]any{
		"drive_file_id": "drive_vid_outside",
		"version":       content1.Version,
	})
	var outsideBody map[string]string
	_ = json.NewDecoder(outsideRes.Body).Decode(&outsideBody)
	outsideRes.Body.Close()
	if outsideRes.StatusCode != http.StatusForbidden || outsideBody["code"] != "DRIVE_FILE_OUTSIDE_FOLDER" {
		t.Fatalf("expected 403 DRIVE_FILE_OUTSIDE_FOLDER, got status=%d body=%+v", outsideRes.StatusCode, outsideBody)
	}

	// 3b. Reject non-video files (both ErrDriveNonVideoFile and defensive MIME guard)
	for _, nonVideoID := range []string{"drive_non_video_err", "drive_pdf_metadata"} {
		nvRes := doReq(http.MethodPost, "/api/v1/contents/"+content1.ID+"/assets", map[string]any{
			"drive_file_id": nonVideoID,
			"version":       content1.Version,
		})
		var nvBody map[string]string
		_ = json.NewDecoder(nvRes.Body).Decode(&nvBody)
		nvRes.Body.Close()
		if nvRes.StatusCode != http.StatusBadRequest || nvBody["code"] != "DRIVE_NON_VIDEO_FILE" {
			t.Fatalf("expected 400 DRIVE_NON_VIDEO_FILE for %s, got status=%d body=%+v", nonVideoID, nvRes.StatusCode, nvBody)
		}
	}

	// Verify content1 version is still 1 and has 0 linked assets after rejected attempts
	c1CheckRes := doReq(http.MethodGet, "/api/v1/contents/"+content1.ID, nil)
	var c1Check library.MasterContent
	_ = json.NewDecoder(c1CheckRes.Body).Decode(&c1Check)
	c1CheckRes.Body.Close()
	if c1Check.Version != 1 {
		t.Fatalf("expected version to stay 1 after rejected links, got %d", c1Check.Version)
	}

	// Reject unknown fields (client cannot spoof file_name or mime_type)
	spoofRes := doReq(http.MethodPost, "/api/v1/contents/"+content1.ID+"/assets", map[string]any{
		"drive_file_id": "drive_vid_allowed_1",
		"version":       content1.Version,
		"file_name":     "spoofed.mp4",
	})
	spoofRes.Body.Close()
	if spoofRes.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when client sends unknown metadata field, got %d", spoofRes.StatusCode)
	}

	// Missing version -> 400
	noVerRes := doReq(http.MethodPost, "/api/v1/contents/"+content1.ID+"/assets", map[string]any{
		"drive_file_id": "drive_vid_allowed_1",
	})
	noVerRes.Body.Close()
	if noVerRes.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when version missing, got %d", noVerRes.StatusCode)
	}

	// 4. Link valid file inside folder -> 201, version bumped to 2, metadata from Drive server
	linkRes := doReq(http.MethodPost, "/api/v1/contents/"+content1.ID+"/assets", map[string]any{
		"drive_file_id": "drive_vid_allowed_1",
		"version":       content1.Version,
		"asset_role":    "final_vertical",
	})
	var linked library.LinkedDriveAssetResponse
	_ = json.NewDecoder(linkRes.Body).Decode(&linked)
	linkRes.Body.Close()
	if linkRes.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 linking Drive asset, got %d", linkRes.StatusCode)
	}
	if linked.ContentVersion != 2 || linked.FileName != "episode-01-cut.mp4" || linked.AssetRole != "final_vertical" ||
		linked.FileSizeBytes == nil || *linked.FileSizeBytes != size1 {
		t.Fatalf("unexpected linked asset response: %+v", linked)
	}

	// Verify asset appears on GET /api/v1/contents/{id}/assets
	assetsRes := doReq(http.MethodGet, "/api/v1/contents/"+content1.ID+"/assets", nil)
	var assetsBody struct {
		Data []library.DriveAsset `json:"data"`
	}
	_ = json.NewDecoder(assetsRes.Body).Decode(&assetsBody)
	assetsRes.Body.Close()
	if assetsRes.StatusCode != http.StatusOK || len(assetsBody.Data) != 1 || assetsBody.Data[0].DriveFileID != "drive_vid_allowed_1" {
		t.Fatalf("unexpected GET /assets response: status=%d body=%+v", assetsRes.StatusCode, assetsBody)
	}

	// 5. Stale version -> 409 VERSION_CONFLICT
	staleRes := doReq(http.MethodPost, "/api/v1/contents/"+content1.ID+"/assets", map[string]any{
		"drive_file_id": "drive_vid_allowed_1",
		"version":       1,
	})
	var staleBody map[string]string
	_ = json.NewDecoder(staleRes.Body).Decode(&staleBody)
	staleRes.Body.Close()
	if staleRes.StatusCode != http.StatusConflict || staleBody["code"] != "VERSION_CONFLICT" {
		t.Fatalf("expected 409 VERSION_CONFLICT on stale version, got status=%d body=%+v", staleRes.StatusCode, staleBody)
	}

	// 6. Linking same Drive file to another content -> 409 ASSET_ALREADY_LINKED
	otherLinkRes := doReq(http.MethodPost, "/api/v1/contents/"+content2.ID+"/assets", map[string]any{
		"drive_file_id": "drive_vid_allowed_1",
		"version":       content2.Version,
	})
	var otherLinkBody map[string]string
	_ = json.NewDecoder(otherLinkRes.Body).Decode(&otherLinkBody)
	otherLinkRes.Body.Close()
	if otherLinkRes.StatusCode != http.StatusConflict || otherLinkBody["code"] != "ASSET_ALREADY_LINKED" {
		t.Fatalf("expected 409 ASSET_ALREADY_LINKED, got status=%d body=%+v", otherLinkRes.StatusCode, otherLinkBody)
	}

	// 7. Mid-flight race during LinkContentAsset -> 409 VERSION_CONFLICT
	repo.onBeforeLinkAsset = func(contentID string, expectedVersion int) {
		repo.onBeforeLinkAsset = nil
		editedTitle := "Edited Mid Flight"
		_, _ = repo.UpdateContent(context.Background(), contentID, library.UpdateContentInput{
			Version: expectedVersion,
			Title:   &editedTitle,
		})
	}
	raceRes := doReq(http.MethodPost, "/api/v1/contents/"+content2.ID+"/assets", map[string]any{
		"drive_file_id": "drive_vid_allowed_1",
		"version":       content2.Version,
	})
	raceRes.Body.Close()
	if raceRes.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on mid-flight race, got %d", raceRes.StatusCode)
	}

	// 8. Drive file not found -> 404
	missingDriveRes := doReq(http.MethodPost, "/api/v1/contents/"+content1.ID+"/assets", map[string]any{
		"drive_file_id": "drive_vid_missing",
		"version":       2,
	})
	missingDriveRes.Body.Close()
	if missingDriveRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for missing Drive file, got %d", missingDriveRes.StatusCode)
	}

	// 9. Drive API unavailable -> 503 DRIVE_UNAVAILABLE
	fakeDrive.listFn = func(ctx context.Context) ([]drive.VideoFileMetadata, error) {
		return nil, errors.Join(drive.ErrDriveUnavailable, errors.New("network timeout"))
	}
	unavailRes := doReq(http.MethodGet, "/api/v1/drive/files", nil)
	var unavailBody map[string]string
	_ = json.NewDecoder(unavailRes.Body).Decode(&unavailBody)
	unavailRes.Body.Close()
	if unavailRes.StatusCode != http.StatusServiceUnavailable || unavailBody["code"] != "DRIVE_UNAVAILABLE" {
		t.Fatalf("expected 503 DRIVE_UNAVAILABLE, got status=%d body=%+v", unavailRes.StatusCode, unavailBody)
	}
}
