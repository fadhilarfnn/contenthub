// ============================================================
// File      : client_test.go
// Proyek    : ContentHub (apps/api-go/internal/instagram)
// Deskripsi : Unit test klien Instagram Reels Resumable Upload & ValidateAccount
//             (kredensial per panggilan) menggunakan httptest tanpa Graph API asli.
// ============================================================

package instagram_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/instagram"
)

func TestInstagramClientRejectsEmptyCredentials(t *testing.T) {
	client := instagram.NewClient(instagram.Options{})
	if _, err := client.ValidateAccount(context.Background(), instagram.Credentials{}); !errors.Is(err, instagram.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured from ValidateAccount, got %v", err)
	}
	_, err := client.PublishReel(context.Background(), instagram.Credentials{}, instagram.PublishReelInput{
		VideoStream: bytes.NewReader([]byte("video")),
		FileSize:    5,
		Caption:     "test",
	}, nil)
	if !errors.Is(err, instagram.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured from PublishReel, got %v", err)
	}
}

func TestInstagramClientValidateAccountHappyPathAndErrors(t *testing.T) {
	const accountID = "17841400001234567"
	const secretToken = "DUMMY_VALIDATE_TOKEN_SECRET_111"

	var limitFail atomic.Bool
	var usernameFail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("expected GET, got %s", r.Method)
		}
		if r.Header.Get("Authorization") != "Bearer "+secretToken {
			t.Fatalf("expected Bearer token header")
		}
		if r.URL.Query().Get("access_token") != "" {
			t.Fatalf("token must not be sent in query string")
		}
		w.Header().Set("Content-Type", "application/json")

		if strings.HasSuffix(r.URL.Path, "/content_publishing_limit") {
			if r.URL.Query().Get("fields") != "quota_usage,config" {
				t.Fatalf("expected fields=quota_usage,config, got %q", r.URL.Query().Get("fields"))
			}
			if limitFail.Load() {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": map[string]any{
						"message":        "Permission denied echoing " + secretToken + " " + strings.Repeat("a", 240),
						"error_user_msg": "User message echoing " + secretToken,
						"type":           "OAuthException",
						"code":           200,
						"error_subcode":  5258005,
						"fbtrace_id":     "TraceLimit200",
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{{"quota_usage": 1, "config": map[string]any{"quota_total": 50}}},
			})
			return
		}

		if r.URL.Query().Get("fields") != "username" {
			t.Fatalf("expected fields=username, got %q", r.URL.Query().Get("fields"))
		}
		if usernameFail.Load() {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{
					"message":        "Username blocked echoing " + secretToken,
					"error_user_msg": "Cannot read username " + secretToken,
					"type":           "OAuthException",
					"code":           200,
					"error_subcode":  5258005,
					"fbtrace_id":     "TraceUser5258005",
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":       accountID,
			"username": "contenthub_creator",
		})
	}))
	defer srv.Close()

	client := instagram.NewClient(instagram.Options{GraphBaseURL: srv.URL})
	creds := instagram.Credentials{AccountID: accountID, AccessToken: secretToken}

	// 1. Limit OK + username OK
	profile, err := client.ValidateAccount(context.Background(), creds)
	if err != nil {
		t.Fatalf("expected ValidateAccount success, got %v", err)
	}
	if !profile.UsernameFetched || profile.Username != "contenthub_creator" || profile.ExternalAccountID != accountID {
		t.Fatalf("unexpected profile: %+v", profile)
	}

	// 2. Limit OK + username gagal (code=200 subcode=5258005) -> tetap sukses, log detail tersensor
	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(origOut)

	usernameFail.Store(true)
	profileNoUser, err := client.ValidateAccount(context.Background(), creds)
	if err != nil {
		t.Fatalf("expected ValidateAccount to succeed when only username fails, got %v", err)
	}
	if profileNoUser.UsernameFetched || profileNoUser.Username != "" || profileNoUser.ExternalAccountID != accountID {
		t.Fatalf("unexpected fallback profile: %+v", profileNoUser)
	}
	loggedUserFail := logBuf.String()
	for _, must := range []string{
		"step=fetch_username",
		"code=200",
		"subcode=5258005",
		`fbtrace_id="TraceUser5258005"`,
		`error_message="Username blocked echoing [REDACTED]"`,
		`error_user_msg="Cannot read username [REDACTED]"`,
	} {
		if !strings.Contains(loggedUserFail, must) {
			t.Fatalf("expected log to contain %s, got:\n%s", must, loggedUserFail)
		}
	}
	if strings.Contains(loggedUserFail, secretToken) {
		t.Fatalf("token leaked in fetch_username log:\n%s", loggedUserFail)
	}

	// 3. Limit gagal -> ditolak dengan pesan netral menyebut langkah & tanpa token
	logBuf.Reset()
	limitFail.Store(true)
	_, err = client.ValidateAccount(context.Background(), creds)
	var pubErr *instagram.PublishError
	if !errors.As(err, &pubErr) || pubErr.Code != "IG_API_200_5258005" {
		t.Fatalf("expected IG_API_200_5258005, got %v", err)
	}
	expectedMsg := "Izin Instagram belum memadai untuk langkah validate_account. Cek izin token di Meta."
	if pubErr.Message != expectedMsg {
		t.Fatalf("expected neutral message %q, got %q", expectedMsg, pubErr.Message)
	}
	loggedLimitFail := logBuf.String()
	for _, must := range []string{
		"step=validate_account",
		`fbtrace_id="TraceLimit200"`,
		"error_message=",
		"error_user_msg=",
	} {
		if !strings.Contains(loggedLimitFail, must) {
			t.Fatalf("expected limit failure log to contain %s, got:\n%s", must, loggedLimitFail)
		}
	}
	if strings.Contains(loggedLimitFail, secretToken) || strings.Contains(pubErr.Message, secretToken) {
		t.Fatalf("token leaked in limit failure error or log")
	}
}

func TestInstagramClientPublishReelResumableHappyPath(t *testing.T) {
	const accountID = "17841400001234567"
	const secretToken = "DUMMY_TEST_SECRET_TOKEN_987654"
	const containerID = "17910503208554013"
	const mediaID = "18001234567890123"
	videoBytes := []byte("mock-mp4-reel-stream-data-1234567890")

	var pollCalls atomic.Int32
	var receivedUploadBytes []byte
	var receivedCaption string

	var ruploadSrv *httptest.Server
	ruploadSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("expected POST to rupload, got %s", r.Method)
		}
		if r.Header.Get("Authorization") != "OAuth "+secretToken {
			t.Fatalf("expected OAuth Authorization header on rupload")
		}
		if r.Header.Get("offset") != "0" {
			t.Fatalf("expected offset=0, got %q", r.Header.Get("offset"))
		}
		if r.Header.Get("file_size") != "36" {
			t.Fatalf("expected file_size=36, got %q", r.Header.Get("file_size"))
		}
		if r.URL.Query().Get("access_token") != "" {
			t.Fatalf("token must not be sent in query string")
		}
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read upload body: %v", err)
		}
		receivedUploadBytes = data
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
	}))
	defer ruploadSrv.Close()

	graphMux := http.NewServeMux()
	graphMux.HandleFunc("POST /v22.0/"+accountID+"/media", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secretToken {
			t.Fatalf("expected Bearer Authorization header on create container")
		}
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Form.Get("media_type") != "REELS" || r.Form.Get("upload_type") != "resumable" {
			t.Fatalf("unexpected create container form: %v", r.Form)
		}
		receivedCaption = r.Form.Get("caption")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":  containerID,
			"uri": ruploadSrv.URL + "/ig-api-upload/v22.0/" + containerID,
		})
	})

	graphMux.HandleFunc("GET /v22.0/"+containerID, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secretToken {
			t.Fatalf("expected Bearer Authorization header on poll")
		}
		if r.URL.Query().Get("fields") != "status_code,status" {
			t.Fatalf("unexpected poll fields: %q", r.URL.Query().Get("fields"))
		}
		callNum := pollCalls.Add(1)
		status := "IN_PROGRESS"
		if callNum >= 2 {
			status = "FINISHED"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":          containerID,
			"status_code": status,
		})
	})

	graphMux.HandleFunc("POST /v22.0/"+accountID+"/media_publish", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secretToken {
			t.Fatalf("expected Bearer Authorization header on publish")
		}
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Form.Get("creation_id") != containerID {
			t.Fatalf("expected creation_id=%s, got %q", containerID, r.Form.Get("creation_id"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": mediaID})
	})

	graphSrv := httptest.NewServer(graphMux)
	defer graphSrv.Close()

	client := instagram.NewClient(instagram.Options{
		GraphBaseURL:    graphSrv.URL,
		RuploadBaseURL:  ruploadSrv.URL,
		PollInterval:    5 * time.Millisecond,
		MaxPollAttempts: 5,
	})
	creds := instagram.Credentials{AccountID: accountID, AccessToken: secretToken}

	var callbackContainerID string
	res, err := client.PublishReel(context.Background(), creds, instagram.PublishReelInput{
		VideoStream: bytes.NewReader(videoBytes),
		FileSize:    int64(len(videoBytes)),
		Caption:     "Caption uji Reels",
	}, func(id string) {
		callbackContainerID = id
	})
	if err != nil {
		t.Fatalf("expected PublishReel success, got %v", err)
	}
	if callbackContainerID != containerID || res.ContainerID != containerID {
		t.Fatalf("expected containerID=%s, got callback=%q result=%q", containerID, callbackContainerID, res.ContainerID)
	}
	if res.MediaID != mediaID {
		t.Fatalf("expected mediaID=%s, got %q", mediaID, res.MediaID)
	}
	if !bytes.Equal(receivedUploadBytes, videoBytes) {
		t.Fatalf("uploaded bytes mismatch: got %q, want %q", receivedUploadBytes, videoBytes)
	}
	if receivedCaption != "Caption uji Reels" {
		t.Fatalf("unexpected caption: %q", receivedCaption)
	}
	if pollCalls.Load() != 2 {
		t.Fatalf("expected 2 poll calls (IN_PROGRESS -> FINISHED), got %d", pollCalls.Load())
	}
}

func TestInstagramClientHandlesMetaErrorsWithoutLeakingToken(t *testing.T) {
	const accountID = "17841400001234567"
	const secretToken = "DUMMY_SECRET_MUST_NOT_LEAK_12345"

	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(origOut)

	graphSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"message":       "Unsupported video format with echoed token " + secretToken,
				"type":          "OAuthException",
				"code":          9007,
				"error_subcode": 2207026,
			},
		})
	}))
	defer graphSrv.Close()

	client := instagram.NewClient(instagram.Options{
		GraphBaseURL:    graphSrv.URL,
		RuploadBaseURL:  graphSrv.URL,
		PollInterval:    5 * time.Millisecond,
		MaxPollAttempts: 3,
	})

	_, err := client.PublishReel(context.Background(), instagram.Credentials{
		AccountID:   accountID,
		AccessToken: secretToken,
	}, instagram.PublishReelInput{
		VideoStream: bytes.NewReader([]byte("video")),
		FileSize:    5,
	}, nil)
	if err == nil {
		t.Fatalf("expected PublishError, got nil")
	}
	var pubErr *instagram.PublishError
	if !errors.As(err, &pubErr) {
		t.Fatalf("expected *instagram.PublishError, got %T: %v", err, err)
	}
	if pubErr.Code != "IG_API_9007_2207026" {
		t.Fatalf("expected code IG_API_9007_2207026, got %q", pubErr.Code)
	}
	if strings.Contains(pubErr.Message, secretToken) || strings.Contains(logBuf.String(), secretToken) {
		t.Fatalf("token leaked in error or log: msg=%q log=%q", pubErr.Message, logBuf.String())
	}
}

func TestInstagramClientRejectsUntrustedUploadURIAndProcessingError(t *testing.T) {
	const accountID = "17841400001234567"
	const secretToken = "DUMMY_TEST_TOKEN_UNT"
	const containerID = "179999"

	var sendUntrustedURI atomic.Bool
	ruploadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer ruploadSrv.Close()

	graphSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/media") {
			uri := ruploadSrv.URL + "/ig-api-upload/v22.0/" + containerID
			if sendUntrustedURI.Load() {
				uri = "https://evil.example.com/steal"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": containerID, "uri": uri})
			return
		}
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status_code": "ERROR",
				"status":      "ProcessingFailedError token=" + secretToken,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer graphSrv.Close()

	client := instagram.NewClient(instagram.Options{
		GraphBaseURL:    graphSrv.URL,
		RuploadBaseURL:  ruploadSrv.URL,
		PollInterval:    5 * time.Millisecond,
		MaxPollAttempts: 3,
	})
	creds := instagram.Credentials{AccountID: accountID, AccessToken: secretToken}

	// 1. Untrusted upload URI blocked
	sendUntrustedURI.Store(true)
	_, err := client.PublishReel(context.Background(), creds, instagram.PublishReelInput{
		VideoStream: bytes.NewReader([]byte("video")),
		FileSize:    5,
	}, nil)
	var pubErr *instagram.PublishError
	if !errors.As(err, &pubErr) || pubErr.Code != "IG_UNTRUSTED_UPLOAD_URI" {
		t.Fatalf("expected IG_UNTRUSTED_UPLOAD_URI, got %v", err)
	}

	// 2. Processing ERROR reported without leaking token
	sendUntrustedURI.Store(false)
	_, err = client.PublishReel(context.Background(), creds, instagram.PublishReelInput{
		VideoStream: bytes.NewReader([]byte("video")),
		FileSize:    5,
	}, nil)
	if !errors.As(err, &pubErr) || pubErr.Code != "IG_PROCESSING_ERROR" {
		t.Fatalf("expected IG_PROCESSING_ERROR, got %v", err)
	}
	if strings.Contains(pubErr.Message, secretToken) {
		t.Fatalf("token leaked in processing error: %q", pubErr.Message)
	}
}

func TestInstagramClientHandlesRuploadDebugInfoAndNonJSONErrors(t *testing.T) {
	const accountID = "17841400001234567"
	const secretToken = "DUMMY_RUPLOAD_SECRET_TOKEN_XYZ"
	const containerID = "17910503208559999"

	var mode atomic.Int32
	var ruploadSrv *httptest.Server
	ruploadSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if mode.Load() == 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"debug_info": map[string]any{
					"type":      "ProcessingFailedError",
					"message":   "Invalid offset or file_size echoing " + secretToken,
					"retriable": false,
				},
				"fbtrace_id": "AbC123Trace",
			})
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("NON_JSON_ERROR token=" + secretToken + " " + strings.Repeat("x", 260)))
	}))
	defer ruploadSrv.Close()

	graphSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":  containerID,
			"uri": ruploadSrv.URL + "/ig-api-upload/v22.0/" + containerID,
		})
	}))
	defer graphSrv.Close()

	client := instagram.NewClient(instagram.Options{
		GraphBaseURL:    graphSrv.URL,
		RuploadBaseURL:  ruploadSrv.URL,
		PollInterval:    5 * time.Millisecond,
		MaxPollAttempts: 3,
	})
	creds := instagram.Credentials{AccountID: accountID, AccessToken: secretToken}

	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(origOut)

	// 1. JSON debug_info 400 response
	mode.Store(0)
	videoData := []byte("0123456789abcdef")
	_, err := client.PublishReel(context.Background(), creds, instagram.PublishReelInput{
		VideoStream: bytes.NewReader(videoData),
		FileSize:    int64(len(videoData)),
	}, nil)
	var pubErr *instagram.PublishError
	if !errors.As(err, &pubErr) {
		t.Fatalf("expected *instagram.PublishError, got %T: %v", err, err)
	}
	if pubErr.Step != "upload_video" {
		t.Fatalf("expected step=upload_video, got %q", pubErr.Step)
	}
	if !strings.Contains(pubErr.Message, "Invalid offset or file_size") {
		t.Fatalf("expected debug_info.message in PublishError.Message, got %q", pubErr.Message)
	}
	if strings.Contains(pubErr.Message, secretToken) {
		t.Fatalf("token leaked in PublishError.Message: %q", pubErr.Message)
	}
	if pubErr.Code != "IG_RUPLOAD_ProcessingFailedError" {
		t.Fatalf("expected code IG_RUPLOAD_ProcessingFailedError, got %q", pubErr.Code)
	}

	loggedJSON := logBuf.String()
	for _, mustContain := range []string{
		"http_status=400",
		`content_type="application/json"`,
		`debug_type="ProcessingFailedError"`,
		`debug_message="Invalid offset or file_size echoing [REDACTED]"`,
		"retriable=false",
		`fbtrace_id="AbC123Trace"`,
		"file_size=16",
		`header_offset="0"`,
		`header_file_size="16"`,
	} {
		if !strings.Contains(loggedJSON, mustContain) {
			t.Fatalf("expected log to contain %s, got:\n%s", mustContain, loggedJSON)
		}
	}
	if strings.Contains(loggedJSON, secretToken) {
		t.Fatalf("token leaked in JSON error log:\n%s", loggedJSON)
	}

	// 2. Non-JSON 400 response (>250 chars) truncated to 200 chars and redacted
	logBuf.Reset()
	mode.Store(1)
	_, err = client.PublishReel(context.Background(), creds, instagram.PublishReelInput{
		VideoStream: bytes.NewReader(videoData),
		FileSize:    int64(len(videoData)),
	}, nil)
	if !errors.As(err, &pubErr) || pubErr.Step != "upload_video" || pubErr.Code != "IG_HTTP_400" {
		t.Fatalf("expected upload_video IG_HTTP_400 for non-JSON error, got %v", err)
	}

	loggedRaw := logBuf.String()
	for _, mustContain := range []string{
		"http_status=400",
		`content_type="text/plain; charset=utf-8"`,
		`raw_body_snippet="NON_JSON_ERROR token=[REDACTED]`,
		"file_size=16",
	} {
		if !strings.Contains(loggedRaw, mustContain) {
			t.Fatalf("expected non-JSON log to contain %s, got:\n%s", mustContain, loggedRaw)
		}
	}
	if strings.Contains(loggedRaw, secretToken) {
		t.Fatalf("token leaked in non-JSON error log:\n%s", loggedRaw)
	}

	const snippetKey = `raw_body_snippet="`
	start := strings.Index(loggedRaw, snippetKey)
	if start == -1 {
		t.Fatalf("raw_body_snippet missing in log:\n%s", loggedRaw)
	}
	rest := loggedRaw[start+len(snippetKey):]
	end := strings.Index(rest, `"`)
	if end == -1 {
		t.Fatalf("raw_body_snippet closing quote missing in log:\n%s", loggedRaw)
	}
	snippet := rest[:end]
	if len([]rune(snippet)) != 200 {
		t.Fatalf("expected non-JSON snippet truncated to 200 chars, got %d chars: %q", len([]rune(snippet)), snippet)
	}
}
