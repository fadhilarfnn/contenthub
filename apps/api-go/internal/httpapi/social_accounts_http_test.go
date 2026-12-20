// ============================================================
// File      : social_accounts_http_test.go
// Proyek    : ContentHub (apps/api-go/internal/httpapi)
// Deskripsi : Integration test endpoint multi-akun sosial media
//             (GET/POST/DELETE /api/v1/social-accounts), fail-closed enkripsi,
//             anti-bocor token, dan unggah paralel 1 video ke 2 akun berbeda.
// ============================================================

package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/drive"
	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
	"github.com/contenthub/monorepo/apps/api-go/internal/httpapi"
	"github.com/contenthub/monorepo/apps/api-go/internal/instagram"
	"github.com/contenthub/monorepo/apps/api-go/internal/library"
)

func TestSocialAccountsAuthCSRFFailClosedAndCRUD(t *testing.T) {
	const tokenAlpha = "DUMMY_ACCOUNT_TOKEN_ALPHA_777"
	const tokenNoUser = "DUMMY_ACCOUNT_TOKEN_NOUSER_555"
	const tokenBad = "DUMMY_ACCOUNT_TOKEN_BAD_888"

	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(origOut)

	repo := newInMemoryStore()
	runner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		t.Fatalf("NewRunnerFromEnv: %v", err)
	}

	// 1. Fail closed when TOKEN_ENCRYPTION_KEY empty
	srvFailClosed := httptest.NewServer(httpapi.NewRouterWithServices(repo, runner, newTestAuthController(), nil, nil, nil))
	defer srvFailClosed.Close()
	c1 := srvFailClosed.Client()

	// 1a. Unauthenticated -> 401
	for _, target := range [][2]string{
		{http.MethodGet, "/api/v1/social-accounts"},
		{http.MethodPost, "/api/v1/social-accounts"},
		{http.MethodDelete, "/api/v1/social-accounts/11111111-1111-4111-8111-111111111111"},
	} {
		req, _ := http.NewRequest(target[0], srvFailClosed.URL+target[1], nil)
		res, err := c1.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", target[0], target[1], err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 for unauth %s %s, got %d", target[0], target[1], res.StatusCode)
		}
	}

	cookie1, csrf1 := mustAuthSession(t, srvFailClosed.URL, c1)

	// 1b. Missing CSRF -> 403
	noCsrfPost, _ := http.NewRequest(http.MethodPost, srvFailClosed.URL+"/api/v1/social-accounts", bytes.NewBufferString(`{}`))
	noCsrfPost.Header.Set("Content-Type", "application/json")
	noCsrfPost.Header.Set("Cookie", cookie1)
	noCsrfPost.Header.Set("Origin", srvFailClosed.URL)
	noCsrfRes, _ := c1.Do(noCsrfPost)
	noCsrfRes.Body.Close()
	if noCsrfRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 missing CSRF on POST, got %d", noCsrfRes.StatusCode)
	}

	noCsrfDel, _ := http.NewRequest(http.MethodDelete, srvFailClosed.URL+"/api/v1/social-accounts/11111111-1111-4111-8111-111111111111", nil)
	noCsrfDel.Header.Set("Cookie", cookie1)
	noCsrfDel.Header.Set("Origin", srvFailClosed.URL)
	noCsrfDelRes, _ := c1.Do(noCsrfDel)
	noCsrfDelRes.Body.Close()
	if noCsrfDelRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 missing CSRF on DELETE, got %d", noCsrfDelRes.StatusCode)
	}

	// 1c. Authenticated with empty key -> 503 SOCIAL_ACCOUNTS_NOT_CONFIGURED
	fcGet, _ := http.NewRequest(http.MethodGet, srvFailClosed.URL+"/api/v1/social-accounts", nil)
	fcGet.Header.Set("Cookie", cookie1)
	fcGetRes, _ := c1.Do(fcGet)
	var fcBody map[string]string
	_ = json.NewDecoder(fcGetRes.Body).Decode(&fcBody)
	fcGetRes.Body.Close()
	if fcGetRes.StatusCode != http.StatusServiceUnavailable || fcBody["code"] != "SOCIAL_ACCOUNTS_NOT_CONFIGURED" {
		t.Fatalf("expected 503 SOCIAL_ACCOUNTS_NOT_CONFIGURED, got status=%d body=%+v", fcGetRes.StatusCode, fcBody)
	}
	_ = csrf1

	// 2. Full CRUD with fake Instagram Graph API and valid 32-byte cipher
	igSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		authHdr := r.Header.Get("Authorization")
		isLimit := strings.HasSuffix(r.URL.Path, "/content_publishing_limit")

		if authHdr == "Bearer "+tokenAlpha {
			if isLimit {
				_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"quota_usage": 0}}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":       "17841400001111111",
				"username": "kreator_alpha",
			})
			return
		}
		if authHdr == "Bearer "+tokenNoUser {
			if isLimit {
				_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"quota_usage": 2}}})
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{
					"message":        "Cannot read username echoing " + tokenNoUser,
					"error_user_msg": "Permission issue",
					"type":           "OAuthException",
					"code":           200,
					"error_subcode":  5258005,
					"fbtrace_id":     "TraceNoUser1",
				},
			})
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"message":        "Invalid token echoing " + tokenBad,
				"error_user_msg": "Check token",
				"type":           "OAuthException",
				"code":           200,
				"error_subcode":  5258005,
				"fbtrace_id":     "TraceBad1",
			},
		})
	}))
	defer igSrv.Close()

	cipher := newTestCipher(t)
	igClient := instagram.NewClient(instagram.Options{GraphBaseURL: igSrv.URL})
	srv := httptest.NewServer(httpapi.NewRouterWithServices(repo, runner, newTestAuthController(), nil, igClient, cipher))
	defer srv.Close()
	client := srv.Client()
	cookie, csrf := mustAuthSession(t, srv.URL, client)

	doJSON := func(method, path string, body any) (int, []byte) {
		var rBody io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rBody = bytes.NewReader(raw)
		}
		req, _ := http.NewRequest(method, srv.URL+path, rBody)
		req.Header.Set("Cookie", cookie)
		if method != http.MethodGet {
			req.Header.Set("Origin", srv.URL)
			req.Header.Set("X-CSRF-Token", csrf)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(res.Body)
		return res.StatusCode, out
	}

	// 2a. Validation failure must NOT save and must NOT leak token
	st, body := doJSON(http.MethodPost, "/api/v1/social-accounts", map[string]any{
		"platform":            "instagram",
		"external_account_id": "17841400009999999",
		"access_token":        tokenBad,
	})
	if st != http.StatusBadRequest ||
		!strings.Contains(string(body), "INSTAGRAM_ACCOUNT_VALIDATION_FAILED") ||
		!strings.Contains(string(body), "validate_account") {
		t.Fatalf("expected 400 INSTAGRAM_ACCOUNT_VALIDATION_FAILED mentioning validate_account, got %d %s", st, string(body))
	}
	if strings.Contains(string(body), tokenBad) || strings.Contains(logBuf.String(), tokenBad) {
		t.Fatalf("bad token leaked in response or log")
	}
	_, listBody := doJSON(http.MethodGet, "/api/v1/social-accounts", nil)
	if !strings.Contains(string(listBody), `"data":[]`) {
		t.Fatalf("failed validation must not save account, got %s", string(listBody))
	}

	// 2b. Successful save derives display_name from Instagram username and omits token
	st, createBody := doJSON(http.MethodPost, "/api/v1/social-accounts", map[string]any{
		"platform":            "instagram",
		"external_account_id": "17841400001111111",
		"access_token":        tokenAlpha,
	})
	if st != http.StatusCreated {
		t.Fatalf("expected 201, got %d %s", st, string(createBody))
	}
	if strings.Contains(string(createBody), tokenAlpha) || strings.Contains(string(createBody), "token") {
		t.Fatalf("create response leaked token field/value: %s", string(createBody))
	}
	var created library.SocialAccount
	_ = json.Unmarshal(createBody, &created)
	if created.DisplayName != "kreator_alpha" || created.Status != library.SocialAccountStatusActive {
		t.Fatalf("unexpected created account: %+v", created)
	}

	// 2c. Duplicate account rejected with 409
	st, dupBody := doJSON(http.MethodPost, "/api/v1/social-accounts", map[string]any{
		"platform":            "instagram",
		"external_account_id": "17841400001111111",
		"access_token":        tokenAlpha,
	})
	if st != http.StatusConflict || !strings.Contains(string(dupBody), "SOCIAL_ACCOUNT_ALREADY_EXISTS") {
		t.Fatalf("expected 409 SOCIAL_ACCOUNT_ALREADY_EXISTS, got %d %s", st, string(dupBody))
	}

	// 2d. GET list omits tokens
	st, listBody = doJSON(http.MethodGet, "/api/v1/social-accounts", nil)
	if st != http.StatusOK || strings.Contains(string(listBody), tokenAlpha) || strings.Contains(string(listBody), "token") {
		t.Fatalf("GET list failed or leaked token: %d %s", st, string(listBody))
	}

	// 2e. DELETE disables account and blocks new publications while keeping old ones
	content, asset := seedReadyContentWithVideo(t, repo, "video/mp4", 10, true)
	oldPub, err := repo.CreatePublication(context.Background(), content.ID, library.CreatePublicationInput{
		Platform:  "instagram",
		AssetID:   asset.ID,
		AccountID: created.ID,
	})
	if err != nil {
		t.Fatalf("seed publication failed: %v", err)
	}

	st, delBody := doJSON(http.MethodDelete, "/api/v1/social-accounts/"+created.ID, nil)
	if st != http.StatusOK || !strings.Contains(string(delBody), `"status":"disabled"`) {
		t.Fatalf("expected 200 disabled account, got %d %s", st, string(delBody))
	}
	if _, err := repo.GetPublication(context.Background(), oldPub.Publication.ID); err != nil {
		t.Fatalf("expected old publication to remain readable after account disable, got %v", err)
	}
	st, pubErrBody := doJSON(http.MethodPost, "/api/v1/contents/"+content.ID+"/publications", map[string]any{
		"platform":   "instagram",
		"asset_id":   asset.ID,
		"account_id": created.ID,
	})
	if st != http.StatusConflict || !strings.Contains(string(pubErrBody), "SOCIAL_ACCOUNT_DISABLED") {
		t.Fatalf("expected 409 SOCIAL_ACCOUNT_DISABLED, got %d %s", st, string(pubErrBody))
	}

	if strings.Contains(logBuf.String(), tokenAlpha) {
		t.Fatalf("token alpha leaked into server log")
	}

	// 2f. Limit OK + username gagal + label diisi -> tersimpan dengan label dan warning
	st, labelBody := doJSON(http.MethodPost, "/api/v1/social-accounts", map[string]any{
		"platform":            "instagram",
		"external_account_id": "17841400002224567",
		"access_token":        tokenNoUser,
		"label":               "Akun Utama Brand",
	})
	if st != http.StatusCreated {
		t.Fatalf("expected 201 for limit OK + username fail with label, got %d %s", st, string(labelBody))
	}
	var savedWithLabel library.SocialAccount
	_ = json.Unmarshal(labelBody, &savedWithLabel)
	if savedWithLabel.DisplayName != "Akun Utama Brand" || savedWithLabel.Warning == nil || *savedWithLabel.Warning == "" {
		t.Fatalf("expected display_name=label and warning, got %+v", savedWithLabel)
	}
	if strings.Contains(string(labelBody), tokenNoUser) || strings.Contains(logBuf.String(), tokenNoUser) {
		t.Fatalf("tokenNoUser leaked in response or log")
	}

	// 2g. Limit OK + username gagal + tanpa label -> tersimpan dengan "Instagram <4 digit terakhir>"
	st, fallbackBody := doJSON(http.MethodPost, "/api/v1/social-accounts", map[string]any{
		"platform":            "instagram",
		"external_account_id": "17841400003339876",
		"access_token":        tokenNoUser,
	})
	if st != http.StatusCreated {
		t.Fatalf("expected 201 for limit OK + username fail without label, got %d %s", st, string(fallbackBody))
	}
	var savedFallback library.SocialAccount
	_ = json.Unmarshal(fallbackBody, &savedFallback)
	if savedFallback.DisplayName != "Instagram 9876" || savedFallback.Warning == nil || *savedFallback.Warning == "" {
		t.Fatalf("expected display_name='Instagram 9876' and warning, got %+v", savedFallback)
	}
}

func TestSingleVideoCanPublishConcurrentlyToTwoDifferentAccounts(t *testing.T) {
	repo := newInMemoryStore()
	cipher := newTestCipher(t)
	runner, _ := dsl.NewRunnerFromEnv()

	acc1 := seedSocialAccount(t, repo, cipher, "17841001", "akun_satu", "DUMMY_TOK_1")
	acc2 := seedSocialAccount(t, repo, cipher, "17841002", "akun_dua", "DUMMY_TOK_2")
	content, asset := seedReadyContentWithVideo(t, repo, "video/mp4", 11, true)

	hold := make(chan struct{})
	var mu sync.Mutex
	seenTokens := make(map[string]bool)

	ruploadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenTokens[r.Header.Get("Authorization")] = true
		mu.Unlock()
		<-hold
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
	}))
	defer ruploadSrv.Close()

	graphMux := http.NewServeMux()
	for _, id := range []string{"17841001", "17841002"} {
		extID := id
		cID := "container_" + extID
		graphMux.HandleFunc("POST /v22.0/"+extID+"/media", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":  cID,
				"uri": ruploadSrv.URL + "/ig-api-upload/v22.0/" + cID,
			})
		})
		graphMux.HandleFunc("GET /v22.0/"+cID, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"status_code": "FINISHED"})
		})
		graphMux.HandleFunc("POST /v22.0/"+extID+"/media_publish", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "media_" + extID})
		})
	}
	graphSrv := httptest.NewServer(graphMux)
	defer graphSrv.Close()

	fakeDrive := &fakeDriveService{
		listFn: func(ctx context.Context) ([]drive.VideoFileMetadata, error) { return nil, nil },
		getFn:  func(ctx context.Context, fileID string) (drive.VerifiedFileMetadata, error) { return drive.VerifiedFileMetadata{}, nil },
		openFn: func(ctx context.Context, fileID string) (io.ReadCloser, int64, error) {
			return io.NopCloser(bytes.NewReader([]byte("elevenbytes"))), 11, nil
		},
	}

	igClient := instagram.NewClient(instagram.Options{
		GraphBaseURL:    graphSrv.URL,
		RuploadBaseURL:  ruploadSrv.URL,
		PollInterval:    5 * time.Millisecond,
		MaxPollAttempts: 5,
	})

	srv := httptest.NewServer(httpapi.NewRouterWithServices(repo, runner, newTestAuthController(), fakeDrive, igClient, cipher))
	defer srv.Close()
	client := srv.Client()
	cookie, csrf := mustAuthSession(t, srv.URL, client)

	postPub := func(accountID string) (int, library.Publication) {
		raw, _ := json.Marshal(map[string]any{
			"platform":   "instagram",
			"asset_id":   asset.ID,
			"account_id": accountID,
		})
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/contents/"+content.ID+"/publications", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Origin", srv.URL)
		req.Header.Set("X-CSRF-Token", csrf)
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST publication: %v", err)
		}
		defer res.Body.Close()
		var pub library.Publication
		_ = json.NewDecoder(res.Body).Decode(&pub)
		return res.StatusCode, pub
	}

	st1, pub1 := postPub(acc1.ID)
	st2, pub2 := postPub(acc2.ID)
	if st1 != http.StatusAccepted || st2 != http.StatusAccepted {
		t.Fatalf("expected both accounts accepted (202), got st1=%d st2=%d", st1, st2)
	}

	close(hold)
	final1 := pollUntilTerminal(t, client, srv.URL, cookie, pub1.ID)
	final2 := pollUntilTerminal(t, client, srv.URL, cookie, pub2.ID)
	if final1.Status != library.PublicationStatusPublished || final2.Status != library.PublicationStatusPublished {
		t.Fatalf("expected both published, got %+v and %+v", final1, final2)
	}

	mu.Lock()
	defer mu.Unlock()
	if !seenTokens["OAuth DUMMY_TOK_1"] || !seenTokens["OAuth DUMMY_TOK_2"] {
		t.Fatalf("expected both decrypted tokens used per account, got keys=%v", seenTokens)
	}
}
