// ============================================================
// File      : client_test.go
// Proyek    : ContentHub (apps/api-go/internal/instagram)
// Deskripsi : Unit test klien Instagram Reels Resumable Upload menggunakan
//             httptest tanpa menyentuh Graph API / rupload asli.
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

func TestInstagramClientFailClosedWhenEnvMissing(t *testing.T) {
	client := instagram.NewClient(instagram.Options{
		Getenv: func(string) string { return "" },
	})
	if err := client.EnsureConfigured(); !errors.Is(err, instagram.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
	_, err := client.PublishReel(context.Background(), instagram.PublishReelInput{
		VideoStream: bytes.NewReader([]byte("video")),
		FileSize:    5,
		Caption:     "test",
	}, nil)
	if !errors.Is(err, instagram.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured from PublishReel, got %v", err)
	}
}

func TestInstagramClientPublishReelResumableHappyPath(t *testing.T) {
	const accountID = "17841400001234567"
	const secretToken = "EAA_TEST_SECRET_TOKEN_987654"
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
		Getenv: func(k string) string {
			switch k {
			case "INSTAGRAM_TEST_ACCOUNT_ID":
				return accountID
			case "INSTAGRAM_TEST_ACCESS_TOKEN":
				return secretToken
			default:
				return ""
			}
		},
	})

	var callbackContainerID string
	res, err := client.PublishReel(context.Background(), instagram.PublishReelInput{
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
	const secretToken = "EAA_SECRET_MUST_NOT_LEAK_12345"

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
		Getenv: func(k string) string {
			switch k {
			case "INSTAGRAM_TEST_ACCOUNT_ID":
				return accountID
			case "INSTAGRAM_TEST_ACCESS_TOKEN":
				return secretToken
			default:
				return ""
			}
		},
	})

	_, err := client.PublishReel(context.Background(), instagram.PublishReelInput{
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
	const secretToken = "EAA_TEST_TOKEN_UNT"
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
		Getenv: func(k string) string {
			if k == "INSTAGRAM_TEST_ACCOUNT_ID" {
				return accountID
			}
			if k == "INSTAGRAM_TEST_ACCESS_TOKEN" {
				return secretToken
			}
			return ""
		},
	})

	// 1. Untrusted upload URI blocked
	sendUntrustedURI.Store(true)
	_, err := client.PublishReel(context.Background(), instagram.PublishReelInput{
		VideoStream: bytes.NewReader([]byte("video")),
		FileSize:    5,
	}, nil)
	var pubErr *instagram.PublishError
	if !errors.As(err, &pubErr) || pubErr.Code != "IG_UNTRUSTED_UPLOAD_URI" {
		t.Fatalf("expected IG_UNTRUSTED_UPLOAD_URI, got %v", err)
	}

	// 2. Processing ERROR reported without leaking token
	sendUntrustedURI.Store(false)
	_, err = client.PublishReel(context.Background(), instagram.PublishReelInput{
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
