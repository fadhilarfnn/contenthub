// ============================================================
// File      : publication_http_test.go
// Proyek    : ContentHub (apps/api-go/internal/httpapi)
// Deskripsi : Integration test endpoint publikasi Instagram Reels
//             (POST /api/v1/contents/{id}/publications & GET /api/v1/publications/{id})
//             dengan fake Drive & httptest Instagram tanpa menyentuh layanan nyata.
// ============================================================

package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/drive"
	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
	"github.com/contenthub/monorepo/apps/api-go/internal/httpapi"
	"github.com/contenthub/monorepo/apps/api-go/internal/instagram"
	"github.com/contenthub/monorepo/apps/api-go/internal/library"
)

func seedReadyContentWithVideo(
	t *testing.T,
	repo *inMemoryLibraryStore,
	mimeType string,
	sizeBytes int64,
	passed bool,
) (library.MasterContent, library.DriveAsset) {
	t.Helper()
	ctx := context.Background()
	content, err := repo.CreateContent(ctx, library.CreateContentInput{
		WorkspaceID: library.DefaultWorkspaceID,
		Title:       "Uji Reels Siap Unggah",
		ContentType: "education",
		ScriptDSL:   testCompliantScript,
	})
	if err != nil {
		t.Fatalf("seed CreateContent: %v", err)
	}
	if _, err := repo.SaveValidationRun(ctx, content.ID, library.SaveValidationInput{
		RulesetVersion: "test-1",
		Score:          95,
		Passed:         passed,
	}, content.Version); err != nil {
		t.Fatalf("seed SaveValidationRun: %v", err)
	}
	content, err = repo.GetContent(ctx, content.ID)
	if err != nil {
		t.Fatalf("seed GetContent: %v", err)
	}
	sizeCopy := sizeBytes
	linked, err := repo.LinkContentAsset(ctx, content.ID, library.LinkDriveAssetInput{
		DriveFileID:   "drive_vid_reels_" + content.ID,
		FileName:      "reels-final.mp4",
		AssetRole:     "final_vertical",
		MimeType:      mimeType,
		FileSizeBytes: &sizeCopy,
	}, content.Version)
	if err != nil {
		t.Fatalf("seed LinkContentAsset: %v", err)
	}
	content, _ = repo.GetContent(ctx, content.ID)
	return content, linked.DriveAsset
}

func pollUntilTerminal(
	t *testing.T,
	client *http.Client,
	baseURL string,
	cookiePair string,
	pubID string,
) library.Publication {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/publications/"+pubID, nil)
		req.Header.Set("Cookie", cookiePair)
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET publication status failed: %v", err)
		}
		var pub library.Publication
		_ = json.NewDecoder(res.Body).Decode(&pub)
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 on GET publication, got %d", res.StatusCode)
		}
		if pub.Status == library.PublicationStatusPublished || pub.Status == library.PublicationStatusFailed {
			return pub
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("publication %s did not reach terminal status in time", pubID)
	return library.Publication{}
}

func TestPublicationHappyPathAndDoubleUploadConflict(t *testing.T) {
	const accountID = "17841400001234567"
	const secretToken = "EAA_HTTP_TEST_SECRET_TOKEN"
	const containerID = "17910503208554999"
	const mediaID = "18001234567899999"
	videoPayload := []byte("streamed-drive-video-bytes-for-reels-test")

	repo := newInMemoryStore()
	content, asset := seedReadyContentWithVideo(t, repo, "video/mp4", int64(len(videoPayload)), true)

	runner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		t.Fatalf("NewRunnerFromEnv failed: %v", err)
	}

	var uploadedMu sync.Mutex
	var uploadedBytes []byte
	holdUpload := make(chan struct{})
	uploadStarted := make(chan struct{}, 1)
	var pollCount atomic.Int32

	ruploadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case uploadStarted <- struct{}{}:
		default:
		}
		<-holdUpload
		data, _ := io.ReadAll(r.Body)
		uploadedMu.Lock()
		uploadedBytes = data
		uploadedMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
	}))
	defer ruploadSrv.Close()

	graphMux := http.NewServeMux()
	graphMux.HandleFunc("POST /v22.0/"+accountID+"/media", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":  containerID,
			"uri": ruploadSrv.URL + "/ig-api-upload/v22.0/" + containerID,
		})
	})
	graphMux.HandleFunc("GET /v22.0/"+containerID, func(w http.ResponseWriter, r *http.Request) {
		status := "IN_PROGRESS"
		if pollCount.Add(1) >= 2 {
			status = "FINISHED"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status_code": status})
	})
	graphMux.HandleFunc("POST /v22.0/"+accountID+"/media_publish", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": mediaID})
	})
	graphSrv := httptest.NewServer(graphMux)
	defer graphSrv.Close()

	fakeDrive := &fakeDriveService{
		listFn: func(ctx context.Context) ([]drive.VideoFileMetadata, error) { return nil, nil },
		getFn:  func(ctx context.Context, fileID string) (drive.VerifiedFileMetadata, error) { return drive.VerifiedFileMetadata{}, nil },
		openFn: func(ctx context.Context, fileID string) (io.ReadCloser, int64, error) {
			if fileID != asset.DriveFileID {
				return nil, 0, drive.ErrDriveFileNotFound
			}
			return io.NopCloser(bytes.NewReader(videoPayload)), int64(len(videoPayload)), nil
		},
	}

	igClient := instagram.NewClient(instagram.Options{
		GraphBaseURL:    graphSrv.URL,
		RuploadBaseURL:  ruploadSrv.URL,
		PollInterval:    5 * time.Millisecond,
		MaxPollAttempts: 10,
		Getenv: mapEnv(map[string]string{
			"INSTAGRAM_TEST_ACCOUNT_ID":   accountID,
			"INSTAGRAM_TEST_ACCESS_TOKEN": secretToken,
		}),
	})

	srv := httptest.NewServer(httpapi.NewRouterWithInstagram(repo, runner, newTestAuthController(), fakeDrive, igClient))
	defer srv.Close()
	client := srv.Client()
	baseURL := srv.URL

	cookiePair, csrfToken := mustAuthSession(t, baseURL, client)

	postPub := func(cID string, body map[string]any, withCsrf bool) *http.Response {
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/contents/"+cID+"/publications", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookiePair)
		req.Header.Set("Origin", baseURL)
		if withCsrf {
			req.Header.Set("X-CSRF-Token", csrfToken)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST publication failed: %v", err)
		}
		return res
	}

	// 1. Accepted 202
	res := postPub(content.ID, map[string]any{
		"platform": "instagram",
		"asset_id": asset.ID,
		"caption":  "Halo Instagram Reels!",
	}, true)
	var queued library.Publication
	_ = json.NewDecoder(res.Body).Decode(&queued)
	res.Body.Close()
	if res.StatusCode != http.StatusAccepted || queued.Status != library.PublicationStatusQueued {
		t.Fatalf("expected 202 queued, got status=%d body=%+v", res.StatusCode, queued)
	}

	// Tunggu hingga goroutine aktif mengunggah agar pasti berstatus processing
	select {
	case <-uploadStarted:
	case <-time.After(2 * time.Second):
		t.Fatalf("background upload did not start")
	}

	// 2. Double upload conflict while first publication is active
	dupRes := postPub(content.ID, map[string]any{
		"platform": "instagram",
		"asset_id": asset.ID,
		"caption":  "Dobel!",
	}, true)
	var dupBody map[string]string
	_ = json.NewDecoder(dupRes.Body).Decode(&dupBody)
	dupRes.Body.Close()
	if dupRes.StatusCode != http.StatusConflict || dupBody["code"] != "PUBLICATION_ALREADY_ACTIVE" {
		t.Fatalf("expected 409 PUBLICATION_ALREADY_ACTIVE, got status=%d body=%+v", dupRes.StatusCode, dupBody)
	}

	// Lepas blokir unggahan dan tunggu hingga published
	close(holdUpload)
	finalPub := pollUntilTerminal(t, client, baseURL, cookiePair, queued.ID)
	if finalPub.Status != library.PublicationStatusPublished {
		t.Fatalf("expected published, got %+v", finalPub)
	}
	if finalPub.ContainerID == nil || *finalPub.ContainerID != containerID {
		t.Fatalf("expected container_id=%s, got %+v", containerID, finalPub.ContainerID)
	}
	if finalPub.MediaID == nil || *finalPub.MediaID != mediaID {
		t.Fatalf("expected media_id=%s, got %+v", mediaID, finalPub.MediaID)
	}

	uploadedMu.Lock()
	defer uploadedMu.Unlock()
	if !bytes.Equal(uploadedBytes, videoPayload) {
		t.Fatalf("streamed bytes mismatch: got %q, want %q", uploadedBytes, videoPayload)
	}
}

func TestPublicationErrorFromInstagramAndSanitization(t *testing.T) {
	const accountID = "17841400001234567"
	const secretToken = "EAA_DO_NOT_LEAK_IN_DB_OR_RESPONSE"

	repo := newInMemoryStore()
	content, asset := seedReadyContentWithVideo(t, repo, "video/mp4", 12, true)
	runner, _ := dsl.NewRunnerFromEnv()

	graphSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"message":       "Format error echoing " + secretToken,
				"type":          "OAuthException",
				"code":          9007,
				"error_subcode": 2207026,
			},
		})
	}))
	defer graphSrv.Close()

	fakeDrive := &fakeDriveService{
		listFn: func(ctx context.Context) ([]drive.VideoFileMetadata, error) { return nil, nil },
		getFn:  func(ctx context.Context, fileID string) (drive.VerifiedFileMetadata, error) { return drive.VerifiedFileMetadata{}, nil },
		openFn: func(ctx context.Context, fileID string) (io.ReadCloser, int64, error) {
			return io.NopCloser(bytes.NewReader([]byte("twelve-bytes"))), 12, nil
		},
	}

	igClient := instagram.NewClient(instagram.Options{
		GraphBaseURL:    graphSrv.URL,
		RuploadBaseURL:  graphSrv.URL,
		PollInterval:    5 * time.Millisecond,
		MaxPollAttempts: 3,
		Getenv: mapEnv(map[string]string{
			"INSTAGRAM_TEST_ACCOUNT_ID":   accountID,
			"INSTAGRAM_TEST_ACCESS_TOKEN": secretToken,
		}),
	})

	srv := httptest.NewServer(httpapi.NewRouterWithInstagram(repo, runner, newTestAuthController(), fakeDrive, igClient))
	defer srv.Close()
	client := srv.Client()
	baseURL := srv.URL

	cookiePair, csrfToken := mustAuthSession(t, baseURL, client)

	raw, _ := json.Marshal(map[string]any{
		"platform": "instagram",
		"asset_id": asset.ID,
	})
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/contents/"+content.ID+"/publications", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", cookiePair)
	req.Header.Set("Origin", baseURL)
	req.Header.Set("X-CSRF-Token", csrfToken)
	res, _ := client.Do(req)
	var queued library.Publication
	_ = json.NewDecoder(res.Body).Decode(&queued)
	res.Body.Close()
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", res.StatusCode)
	}

	finalPub := pollUntilTerminal(t, client, baseURL, cookiePair, queued.ID)
	if finalPub.Status != library.PublicationStatusFailed {
		t.Fatalf("expected failed status, got %+v", finalPub)
	}
	if finalPub.ErrorCode == nil || *finalPub.ErrorCode != "IG_API_9007_2207026" {
		t.Fatalf("expected error_code IG_API_9007_2207026, got %+v", finalPub.ErrorCode)
	}
	if finalPub.ErrorMessage == nil || strings.Contains(*finalPub.ErrorMessage, secretToken) {
		t.Fatalf("error_message missing or leaked token: %+v", finalPub.ErrorMessage)
	}
}

func TestPublicationGuardrailsAuthCSRFFailClosedAndNotReady(t *testing.T) {
	repo := newInMemoryStore()
	runner, _ := dsl.NewRunnerFromEnv()

	// 1. Fail closed when IG env is empty (nil igClient)
	srvUnconfigured := httptest.NewServer(httpapi.NewRouterWithInstagram(repo, runner, newTestAuthController(), nil, nil))
	defer srvUnconfigured.Close()
	client := srvUnconfigured.Client()

	// 1a. Unauthenticated -> 401
	unauthReq, _ := http.NewRequest(http.MethodPost, srvUnconfigured.URL+"/api/v1/contents/11111111-1111-4111-8111-111111111111/publications", bytes.NewBufferString(`{}`))
	unauthRes, _ := client.Do(unauthReq)
	unauthRes.Body.Close()
	if unauthRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated POST publication, got %d", unauthRes.StatusCode)
	}

	unauthGet, _ := client.Get(srvUnconfigured.URL + "/api/v1/publications/11111111-1111-4111-8111-111111111111")
	unauthGet.Body.Close()
	if unauthGet.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated GET publication, got %d", unauthGet.StatusCode)
	}

	cookiePair, csrfToken := mustAuthSession(t, srvUnconfigured.URL, client)
	readyContent, readyAsset := seedReadyContentWithVideo(t, repo, "video/mp4", 100, true)

	// 1b. Missing CSRF -> 403
	raw, _ := json.Marshal(map[string]any{"platform": "instagram", "asset_id": readyAsset.ID})
	noCsrfReq, _ := http.NewRequest(http.MethodPost, srvUnconfigured.URL+"/api/v1/contents/"+readyContent.ID+"/publications", bytes.NewReader(raw))
	noCsrfReq.Header.Set("Content-Type", "application/json")
	noCsrfReq.Header.Set("Cookie", cookiePair)
	noCsrfReq.Header.Set("Origin", srvUnconfigured.URL)
	noCsrfRes, _ := client.Do(noCsrfReq)
	noCsrfRes.Body.Close()
	if noCsrfRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF, got %d", noCsrfRes.StatusCode)
	}

	// 1c. Empty Instagram token -> 503 INSTAGRAM_NOT_CONFIGURED
	failClosedReq, _ := http.NewRequest(http.MethodPost, srvUnconfigured.URL+"/api/v1/contents/"+readyContent.ID+"/publications", bytes.NewReader(raw))
	failClosedReq.Header.Set("Content-Type", "application/json")
	failClosedReq.Header.Set("Cookie", cookiePair)
	failClosedReq.Header.Set("Origin", srvUnconfigured.URL)
	failClosedReq.Header.Set("X-CSRF-Token", csrfToken)
	failClosedRes, _ := client.Do(failClosedReq)
	var fcBody map[string]string
	_ = json.NewDecoder(failClosedRes.Body).Decode(&fcBody)
	failClosedRes.Body.Close()
	if failClosedRes.StatusCode != http.StatusServiceUnavailable || fcBody["code"] != "INSTAGRAM_NOT_CONFIGURED" {
		t.Fatalf("expected 503 INSTAGRAM_NOT_CONFIGURED, got status=%d body=%+v", failClosedRes.StatusCode, fcBody)
	}

	// 2. Configured Instagram client, test non-ready / wrong asset / non-video guardrails
	igClient := instagram.NewClient(instagram.Options{
		Getenv: mapEnv(map[string]string{
			"INSTAGRAM_TEST_ACCOUNT_ID":   "123",
			"INSTAGRAM_TEST_ACCESS_TOKEN": "tok",
		}),
	})
	srvReady := httptest.NewServer(httpapi.NewRouterWithInstagram(repo, runner, newTestAuthController(), nil, igClient))
	defer srvReady.Close()
	cookie2, csrf2 := mustAuthSession(t, srvReady.URL, srvReady.Client())

	doPost := func(contentID string, assetID string) (int, map[string]string) {
		b, _ := json.Marshal(map[string]any{"platform": "instagram", "asset_id": assetID})
		req, _ := http.NewRequest(http.MethodPost, srvReady.URL+"/api/v1/contents/"+contentID+"/publications", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookie2)
		req.Header.Set("Origin", srvReady.URL)
		req.Header.Set("X-CSRF-Token", csrf2)
		res, err := srvReady.Client().Do(req)
		if err != nil {
			t.Fatalf("POST failed: %v", err)
		}
		defer res.Body.Close()
		var out map[string]string
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}

	// 2a. Content belum lolos validasi (perlu_perbaikan) -> 409 CONTENT_NOT_READY_TO_PUBLISH
	failedContent, failedAsset := seedReadyContentWithVideo(t, repo, "video/mp4", 100, false)
	if st, body := doPost(failedContent.ID, failedAsset.ID); st != http.StatusConflict || body["code"] != "CONTENT_NOT_READY_TO_PUBLISH" {
		t.Fatalf("expected 409 CONTENT_NOT_READY_TO_PUBLISH, got status=%d body=%+v", st, body)
	}

	// 2b. Asset milik naskah lain -> 404 ASSET_NOT_FOUND
	if st, body := doPost(readyContent.ID, failedAsset.ID); st != http.StatusNotFound || body["code"] != "ASSET_NOT_FOUND" {
		t.Fatalf("expected 404 ASSET_NOT_FOUND, got status=%d body=%+v", st, body)
	}

	// 2c. Asset bertipe non-video (mis. image/png) -> 400 INVALID_ASSET_TYPE
	size := int64(50)
	nonVideoLinked, _ := repo.LinkContentAsset(context.Background(), readyContent.ID, library.LinkDriveAssetInput{
		DriveFileID:   "drive_thumb_png",
		FileName:      "thumb.png",
		AssetRole:     "thumbnail",
		MimeType:      "image/png",
		FileSizeBytes: &size,
	}, readyContent.Version)
	if st, body := doPost(readyContent.ID, nonVideoLinked.ID); st != http.StatusBadRequest || body["code"] != "INVALID_ASSET_TYPE" {
		t.Fatalf("expected 400 INVALID_ASSET_TYPE, got status=%d body=%+v", st, body)
	}
}
