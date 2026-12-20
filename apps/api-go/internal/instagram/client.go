// ============================================================
// File      : client.go
// Proyek    : ContentHub (apps/api-go/internal/instagram)
// Deskripsi : Adapter unggah Instagram Reels via Resumable Upload
//             (Instagram API with Facebook Login / System User token)
//             berbasis streaming io.Reader tanpa menyimpan video ke disk.
//             Lihat docs/instagram-publishing.md untuk spesifikasi lengkap.
// ============================================================

package instagram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultGraphBaseURL   = "https://graph.facebook.com"
	DefaultRuploadBaseURL = "https://rupload.facebook.com"
	DefaultAPIVersion     = "v22.0"
	DefaultPollInterval   = 5 * time.Second
	DefaultMaxPollAttempt = 60

	maxAPIResponseSize = 1 << 20  // 1 MiB
	maxErrorBodySize   = 64 << 10 // 64 KiB
	maxSanitizedMsgLen = 300
)

var (
	ErrNotConfigured = errors.New("Kredensial akun Instagram tidak lengkap.")
)

type Credentials struct {
	AccountID   string
	AccessToken string
}

type AccountProfile struct {
	ExternalAccountID string
	Username          string
	UsernameFetched   bool
}

type PublishReelInput struct {
	VideoStream io.Reader
	FileSize    int64
	Caption     string
}

type PublishReelResult struct {
	ContainerID string
	MediaID     string
}

type PublishError struct {
	Step        string
	Code        string
	Message     string
	ContainerID string
}

func (e *PublishError) Error() string {
	if e == nil {
		return ""
	}
	if e.Code != "" {
		return fmt.Sprintf("%s (%s)", e.Message, e.Code)
	}
	return e.Message
}

type Publisher interface {
	ValidateAccount(ctx context.Context, creds Credentials) (AccountProfile, error)
	PublishReel(ctx context.Context, creds Credentials, input PublishReelInput, onContainerCreated func(containerID string)) (PublishReelResult, error)
}

type Options struct {
	Getenv          func(string) string
	GraphBaseURL    string
	RuploadBaseURL  string
	APIVersion      string
	HTTPClient      *http.Client
	PollInterval    time.Duration
	MaxPollAttempts int
}

type Client struct {
	getenv          func(string) string
	graphBaseURL    string
	ruploadBaseURL  string
	apiVersion      string
	httpClient      *http.Client
	pollInterval    time.Duration
	maxPollAttempts int
}

func NewClient(opts Options) *Client {
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	graphBase := strings.TrimRight(strings.TrimSpace(opts.GraphBaseURL), "/")
	if graphBase == "" {
		graphBase = DefaultGraphBaseURL
	}
	ruploadBase := strings.TrimRight(strings.TrimSpace(opts.RuploadBaseURL), "/")
	if ruploadBase == "" {
		ruploadBase = DefaultRuploadBaseURL
	}
	apiVersion := strings.Trim(strings.TrimSpace(opts.APIVersion), "/")
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	pollInterval := opts.PollInterval
	if pollInterval <= 0 {
		pollInterval = DefaultPollInterval
	}
	maxPoll := opts.MaxPollAttempts
	if maxPoll <= 0 {
		maxPoll = DefaultMaxPollAttempt
	}

	return &Client{
		getenv:          getenv,
		graphBaseURL:    graphBase,
		ruploadBaseURL:  ruploadBase,
		apiVersion:      apiVersion,
		httpClient:      httpClient,
		pollInterval:    pollInterval,
		maxPollAttempts: maxPoll,
	}
}

func (c *Client) resolveVersion() string {
	version := c.apiVersion
	if version == "" {
		version = strings.Trim(strings.TrimSpace(c.getenv("INSTAGRAM_GRAPH_API_VERSION")), "/")
	}
	if version == "" {
		version = DefaultAPIVersion
	}
	return version
}

func (c *Client) ValidateAccount(ctx context.Context, creds Credentials) (AccountProfile, error) {
	accountID := strings.TrimSpace(creds.AccountID)
	token := strings.TrimSpace(creds.AccessToken)
	if accountID == "" || token == "" {
		return AccountProfile{}, ErrNotConfigured
	}
	version := c.resolveVersion()

	// 1. Validasi utama: content_publishing_limit (menguji izin unggah dan kepemilikan akun).
	limitParams := url.Values{}
	limitParams.Set("fields", "quota_usage,config")
	limitEndpoint := fmt.Sprintf("%s/%s/%s/content_publishing_limit?%s", c.graphBaseURL, version, url.PathEscape(accountID), limitParams.Encode())

	limitReq, err := http.NewRequestWithContext(ctx, http.MethodGet, limitEndpoint, nil)
	if err != nil {
		return AccountProfile{}, &PublishError{
			Step:    "validate_account",
			Code:    "IG_REQUEST_BUILD_FAILED",
			Message: "Gagal menyiapkan permintaan validasi akun Instagram.",
		}
	}
	limitReq.Header.Set("Authorization", "Bearer "+token)
	limitReq.Header.Set("Accept", "application/json")

	limitResp, err := c.httpClient.Do(limitReq)
	if err != nil {
		logTransportFailure("validate_account", err)
		return AccountProfile{}, &PublishError{
			Step:    "validate_account",
			Code:    "IG_TRANSPORT_ERROR",
			Message: "Gagal menghubungi Instagram Graph API saat memvalidasi akun.",
		}
	}
	defer limitResp.Body.Close()

	if limitResp.StatusCode < 200 || limitResp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(limitResp.Body, maxErrorBodySize))
		return AccountProfile{}, handleMetaHTTPError("validate_account", limitResp.StatusCode, errBody, token)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(limitResp.Body, maxAPIResponseSize))

	// 2. Usaha terbaik: ambil username dari profil IG (jika gagal, akun tetap dianggap valid).
	profile := AccountProfile{
		ExternalAccountID: accountID,
		UsernameFetched:   false,
	}

	userParams := url.Values{}
	userParams.Set("fields", "username")
	userEndpoint := fmt.Sprintf("%s/%s/%s?%s", c.graphBaseURL, version, url.PathEscape(accountID), userParams.Encode())

	userReq, err := http.NewRequestWithContext(ctx, http.MethodGet, userEndpoint, nil)
	if err != nil {
		return profile, nil
	}
	userReq.Header.Set("Authorization", "Bearer "+token)
	userReq.Header.Set("Accept", "application/json")

	userResp, err := c.httpClient.Do(userReq)
	if err != nil {
		logTransportFailure("fetch_username", err)
		return profile, nil
	}
	defer userResp.Body.Close()

	if userResp.StatusCode < 200 || userResp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(userResp.Body, maxErrorBodySize))
		_ = handleMetaHTTPError("fetch_username", userResp.StatusCode, errBody, token)
		return profile, nil
	}

	userBody, err := io.ReadAll(io.LimitReader(userResp.Body, maxAPIResponseSize))
	if err != nil {
		return profile, nil
	}

	var payload struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	}
	if err := json.Unmarshal(userBody, &payload); err != nil {
		return profile, nil
	}
	if resolvedID := strings.TrimSpace(payload.ID); resolvedID != "" {
		profile.ExternalAccountID = resolvedID
	}
	if username := strings.TrimSpace(payload.Username); username != "" {
		profile.Username = username
		profile.UsernameFetched = true
	}
	return profile, nil
}

func (c *Client) PublishReel(
	ctx context.Context,
	creds Credentials,
	input PublishReelInput,
	onContainerCreated func(containerID string),
) (PublishReelResult, error) {
	accountID := strings.TrimSpace(creds.AccountID)
	token := strings.TrimSpace(creds.AccessToken)
	if accountID == "" || token == "" {
		return PublishReelResult{}, ErrNotConfigured
	}
	version := c.resolveVersion()
	if input.VideoStream == nil || input.FileSize <= 0 {
		return PublishReelResult{}, &PublishError{
			Step:    "upload_video",
			Code:    "INVALID_VIDEO_STREAM",
			Message: "Stream atau ukuran file video tidak valid untuk diunggah ke Instagram.",
		}
	}

	// Langkah 1: Buat container Reels (upload_type=resumable)
	containerID, uploadURI, pubErr := c.createContainer(ctx, accountID, token, version, input.Caption)
	if pubErr != nil {
		return PublishReelResult{}, pubErr
	}
	if onContainerCreated != nil {
		onContainerCreated(containerID)
	}

	// Langkah 2: Streaming binary video ke rupload.facebook.com tanpa menulis ke disk
	if pubErr = c.uploadVideoStream(ctx, uploadURI, containerID, token, version, input.VideoStream, input.FileSize); pubErr != nil {
		pubErr.ContainerID = containerID
		return PublishReelResult{ContainerID: containerID}, pubErr
	}

	// Langkah 3: Polling status_code sampai FINISHED
	if pubErr = c.pollContainerStatus(ctx, containerID, token, version); pubErr != nil {
		pubErr.ContainerID = containerID
		return PublishReelResult{ContainerID: containerID}, pubErr
	}

	// Langkah 4: Publikasikan container
	mediaID, pubErr := c.publishContainer(ctx, accountID, containerID, token, version)
	if pubErr != nil {
		pubErr.ContainerID = containerID
		return PublishReelResult{ContainerID: containerID}, pubErr
	}

	return PublishReelResult{
		ContainerID: containerID,
		MediaID:     mediaID,
	}, nil
}

func (c *Client) createContainer(
	ctx context.Context,
	accountID string,
	token string,
	version string,
	caption string,
) (string, string, *PublishError) {
	endpoint := fmt.Sprintf("%s/%s/%s/media", c.graphBaseURL, version, url.PathEscape(accountID))
	form := url.Values{}
	form.Set("media_type", "REELS")
	form.Set("upload_type", "resumable")
	if trimmed := strings.TrimSpace(caption); trimmed != "" {
		form.Set("caption", trimmed)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", &PublishError{
			Step:    "create_container",
			Code:    "IG_REQUEST_BUILD_FAILED",
			Message: "Gagal menyiapkan permintaan pembuatan container Instagram.",
		}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		logTransportFailure("create_container", err)
		return "", "", &PublishError{
			Step:    "create_container",
			Code:    "IG_TRANSPORT_ERROR",
			Message: "Gagal menghubungi Instagram Graph API saat membuat container.",
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodySize))
		return "", "", handleMetaHTTPError("create_container", resp.StatusCode, errBody, token)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseSize))
	if err != nil {
		return "", "", &PublishError{
			Step:    "create_container",
			Code:    "IG_READ_ERROR",
			Message: "Gagal membaca respons pembuatan container Instagram.",
		}
	}

	var payload struct {
		ID  string `json:"id"`
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || strings.TrimSpace(payload.ID) == "" {
		return "", "", &PublishError{
			Step:    "create_container",
			Code:    "IG_INVALID_RESPONSE",
			Message: "Respons pembuatan container Instagram tidak valid.",
		}
	}
	return strings.TrimSpace(payload.ID), strings.TrimSpace(payload.URI), nil
}

func (c *Client) uploadVideoStream(
	ctx context.Context,
	uploadURI string,
	containerID string,
	token string,
	version string,
	videoStream io.Reader,
	fileSize int64,
) *PublishError {
	targetURL := fmt.Sprintf("%s/ig-api-upload/%s/%s", c.ruploadBaseURL, version, url.PathEscape(containerID))
	if uploadURI != "" {
		parsedURI, parseErr := url.Parse(uploadURI)
		parsedAllowed, allowedErr := url.Parse(c.ruploadBaseURL)
		if parseErr != nil || allowedErr != nil ||
			!strings.EqualFold(parsedURI.Scheme, parsedAllowed.Scheme) ||
			!strings.EqualFold(parsedURI.Host, parsedAllowed.Host) {
			return &PublishError{
				Step:    "upload_video",
				Code:    "IG_UNTRUSTED_UPLOAD_URI",
				Message: "Host upload Instagram yang dikembalikan API tidak sesuai dengan host resmi.",
			}
		}
		targetURL = uploadURI
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, videoStream)
	if err != nil {
		return &PublishError{
			Step:    "upload_video",
			Code:    "IG_REQUEST_BUILD_FAILED",
			Message: "Gagal menyiapkan permintaan unggah video ke Instagram.",
		}
	}
	offsetVal := "0"
	fileSizeVal := strconv.FormatInt(fileSize, 10)

	req.ContentLength = fileSize
	req.Header.Set("Authorization", "OAuth "+token)
	req.Header.Set("offset", offsetVal)
	req.Header.Set("file_size", fileSizeVal)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Accept", "application/json")

	log.Printf(
		"[contenthub-instagram] uploading video stream: file_size=%d header_offset=%q header_file_size=%q content_length=%d",
		fileSize,
		offsetVal,
		fileSizeVal,
		req.ContentLength,
	)

	// Hilangkan timeout tetap 30s saat streaming biner; batas waktu dikontrol oleh ctx.
	streamClient := *c.httpClient
	streamClient.Timeout = 0

	resp, err := streamClient.Do(req)
	if err != nil {
		logTransportFailure("upload_video", err)
		return &PublishError{
			Step:    "upload_video",
			Code:    "IG_TRANSPORT_ERROR",
			Message: "Gagal mengirim stream video ke server unggah Instagram.",
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodySize))
		return handleRuploadHTTPError(
			resp.StatusCode,
			resp.Header.Get("Content-Type"),
			errBody,
			token,
			fileSize,
			offsetVal,
			fileSizeVal,
		)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxAPIResponseSize))
	return nil
}

func (c *Client) pollContainerStatus(
	ctx context.Context,
	containerID string,
	token string,
	version string,
) *PublishError {
	params := url.Values{}
	params.Set("fields", "status_code,status")
	endpoint := fmt.Sprintf("%s/%s/%s?%s", c.graphBaseURL, version, url.PathEscape(containerID), params.Encode())

	for attempt := 0; attempt < c.maxPollAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return &PublishError{
				Step:    "poll_status",
				Code:    "IG_POLL_CANCELED",
				Message: "Proses menunggu pemrosesan video Instagram dibatalkan atau habis waktu.",
			}
		}

		statusCode, statusDetail, pubErr := c.fetchContainerStatus(ctx, endpoint, token)
		if pubErr != nil {
			return pubErr
		}

		switch strings.ToUpper(strings.TrimSpace(statusCode)) {
		case "FINISHED":
			return nil
		case "ERROR":
			msg := "Instagram gagal memproses video Reels."
			if cleaned := sanitizeErrorMessage(statusDetail, token); cleaned != "" {
				msg = "Instagram gagal memproses video Reels: " + cleaned
			}
			return &PublishError{
				Step:    "poll_status",
				Code:    "IG_PROCESSING_ERROR",
				Message: msg,
			}
		case "EXPIRED":
			return &PublishError{
				Step:    "poll_status",
				Code:    "IG_CONTAINER_EXPIRED",
				Message: "Container unggahan Instagram kedaluwarsa sebelum dipublikasikan.",
			}
		case "PUBLISHED":
			return &PublishError{
				Step:    "poll_status",
				Code:    "IG_ALREADY_PUBLISHED",
				Message: "Container unggahan Instagram sudah pernah dipublikasikan.",
			}
		default:
			// IN_PROGRESS atau status awal kosong — tunggu lalu coba lagi
			if attempt == c.maxPollAttempts-1 {
				break
			}
			timer := time.NewTimer(c.pollInterval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return &PublishError{
					Step:    "poll_status",
					Code:    "IG_POLL_CANCELED",
					Message: "Proses menunggu pemrosesan video Instagram dibatalkan atau habis waktu.",
				}
			case <-timer.C:
			}
		}
	}

	return &PublishError{
		Step:    "poll_status",
		Code:    "IG_POLL_TIMEOUT",
		Message: "Pemrosesan video di Instagram melebihi batas percobaan polling.",
	}
}

func (c *Client) fetchContainerStatus(
	ctx context.Context,
	endpoint string,
	token string,
) (string, string, *PublishError) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", &PublishError{
			Step:    "poll_status",
			Code:    "IG_REQUEST_BUILD_FAILED",
			Message: "Gagal menyiapkan permintaan status container Instagram.",
		}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		logTransportFailure("poll_status", err)
		return "", "", &PublishError{
			Step:    "poll_status",
			Code:    "IG_TRANSPORT_ERROR",
			Message: "Gagal memeriksa status pemrosesan video di Instagram.",
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodySize))
		return "", "", handleMetaHTTPError("poll_status", resp.StatusCode, errBody, token)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseSize))
	if err != nil {
		return "", "", &PublishError{
			Step:    "poll_status",
			Code:    "IG_READ_ERROR",
			Message: "Gagal membaca respons status container Instagram.",
		}
	}

	var payload struct {
		StatusCode string `json:"status_code"`
		Status     string `json:"status"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", "", &PublishError{
			Step:    "poll_status",
			Code:    "IG_INVALID_RESPONSE",
			Message: "Respons status container Instagram tidak valid.",
		}
	}
	return payload.StatusCode, payload.Status, nil
}

func (c *Client) publishContainer(
	ctx context.Context,
	accountID string,
	containerID string,
	token string,
	version string,
) (string, *PublishError) {
	endpoint := fmt.Sprintf("%s/%s/%s/media_publish", c.graphBaseURL, version, url.PathEscape(accountID))
	form := url.Values{}
	form.Set("creation_id", containerID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", &PublishError{
			Step:    "media_publish",
			Code:    "IG_REQUEST_BUILD_FAILED",
			Message: "Gagal menyiapkan permintaan publikasi Instagram Reels.",
		}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		logTransportFailure("media_publish", err)
		return "", &PublishError{
			Step:    "media_publish",
			Code:    "IG_TRANSPORT_ERROR",
			Message: "Gagal menghubungi Instagram Graph API saat mempublikasikan Reels.",
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodySize))
		return "", handleMetaHTTPError("media_publish", resp.StatusCode, errBody, token)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseSize))
	if err != nil {
		return "", &PublishError{
			Step:    "media_publish",
			Code:    "IG_READ_ERROR",
			Message: "Gagal membaca respons publikasi Instagram Reels.",
		}
	}

	var payload struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || strings.TrimSpace(payload.ID) == "" {
		return "", &PublishError{
			Step:    "media_publish",
			Code:    "IG_INVALID_RESPONSE",
			Message: "Respons publikasi Instagram Reels tidak menyertakan media ID.",
		}
	}
	return strings.TrimSpace(payload.ID), nil
}

type metaErrorPayload struct {
	FBTraceID string `json:"fbtrace_id"`
	Error     struct {
		Message      string `json:"message"`
		ErrorUserMsg string `json:"error_user_msg"`
		Type         string `json:"type"`
		Code         int    `json:"code"`
		ErrorSubcode int    `json:"error_subcode"`
		FBTraceID    string `json:"fbtrace_id"`
	} `json:"error"`
}

type ruploadErrorPayload struct {
	DebugInfo *struct {
		Type      string `json:"type"`
		Message   string `json:"message"`
		Retriable *bool  `json:"retriable"`
	} `json:"debug_info"`
	FBTraceID string `json:"fbtrace_id"`
	Error     *struct {
		Message      string `json:"message"`
		Type         string `json:"type"`
		Code         int    `json:"code"`
		ErrorSubcode int    `json:"error_subcode"`
		FBTraceID    string `json:"fbtrace_id"`
	} `json:"error"`
}

func handleRuploadHTTPError(
	statusCode int,
	contentType string,
	body []byte,
	token string,
	fileSize int64,
	headerOffset string,
	headerFileSize string,
) *PublishError {
	respCT := strings.TrimSpace(contentType)

	var ruploadErr ruploadErrorPayload
	jsonErr := json.Unmarshal(body, &ruploadErr)

	if jsonErr == nil && ruploadErr.DebugInfo != nil {
		debugType := strings.TrimSpace(ruploadErr.DebugInfo.Type)
		debugMsg := sanitizeErrorMessage(ruploadErr.DebugInfo.Message, token)
		retriableStr := "unknown"
		if ruploadErr.DebugInfo.Retriable != nil {
			retriableStr = strconv.FormatBool(*ruploadErr.DebugInfo.Retriable)
		}
		fbTraceID := strings.TrimSpace(ruploadErr.FBTraceID)

		log.Printf(
			"[contenthub-instagram] request failed: step=upload_video http_status=%d content_type=%q debug_type=%q debug_message=%q retriable=%s fbtrace_id=%q file_size=%d header_offset=%q header_file_size=%q",
			statusCode,
			respCT,
			debugType,
			debugMsg,
			retriableStr,
			fbTraceID,
			fileSize,
			headerOffset,
			headerFileSize,
		)

		code := fmt.Sprintf("IG_HTTP_%d", statusCode)
		if debugType != "" {
			code = "IG_RUPLOAD_" + debugType
		}
		msg := debugMsg
		if msg == "" {
			msg = "Gagal mengunggah biner video ke server unggah Instagram."
		}
		return &PublishError{
			Step:    "upload_video",
			Code:    code,
			Message: msg,
		}
	}

	if jsonErr == nil && ruploadErr.Error != nil && (ruploadErr.Error.Code != 0 || strings.TrimSpace(ruploadErr.Error.Message) != "") {
		fbTraceID := strings.TrimSpace(ruploadErr.FBTraceID)
		if fbTraceID == "" {
			fbTraceID = strings.TrimSpace(ruploadErr.Error.FBTraceID)
		}
		log.Printf(
			"[contenthub-instagram] request failed: step=upload_video http_status=%d content_type=%q fbtrace_id=%q file_size=%d header_offset=%q header_file_size=%q",
			statusCode,
			respCT,
			fbTraceID,
			fileSize,
			headerOffset,
			headerFileSize,
		)
		return handleMetaHTTPError("upload_video", statusCode, body, token)
	}

	rawSnippet := sanitizeBodySnippet(string(body), token, 200)
	fbTraceID := ""
	if jsonErr == nil {
		fbTraceID = strings.TrimSpace(ruploadErr.FBTraceID)
	}
	log.Printf(
		"[contenthub-instagram] request failed: step=upload_video http_status=%d content_type=%q raw_body_snippet=%q fbtrace_id=%q file_size=%d header_offset=%q header_file_size=%q",
		statusCode,
		respCT,
		rawSnippet,
		fbTraceID,
		fileSize,
		headerOffset,
		headerFileSize,
	)

	return &PublishError{
		Step:    "upload_video",
		Code:    fmt.Sprintf("IG_HTTP_%d", statusCode),
		Message: "Gagal mengunggah biner video ke server unggah Instagram.",
	}
}

func sanitizeBodySnippet(raw string, token string, maxChars int) string {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return ""
	}
	if token != "" {
		cleaned = strings.ReplaceAll(cleaned, token, "[REDACTED]")
	}
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	runes := []rune(cleaned)
	if maxChars > 0 && len(runes) > maxChars {
		return string(runes[:maxChars])
	}
	return cleaned
}

func handleMetaHTTPError(step string, statusCode int, body []byte, token string) *PublishError {
	var metaErr metaErrorPayload
	_ = json.Unmarshal(body, &metaErr)

	code := fmt.Sprintf("IG_HTTP_%d", statusCode)
	if metaErr.Error.Code != 0 {
		if metaErr.Error.ErrorSubcode != 0 {
			code = fmt.Sprintf("IG_API_%d_%d", metaErr.Error.Code, metaErr.Error.ErrorSubcode)
		} else {
			code = fmt.Sprintf("IG_API_%d", metaErr.Error.Code)
		}
	}

	fbTraceID := strings.TrimSpace(metaErr.Error.FBTraceID)
	if fbTraceID == "" {
		fbTraceID = strings.TrimSpace(metaErr.FBTraceID)
	}
	logMetaMsg := sanitizeBodySnippet(metaErr.Error.Message, token, 200)
	logUserMsg := sanitizeBodySnippet(metaErr.Error.ErrorUserMsg, token, 200)

	// Log terstruktur tanpa token, header Authorization, maupun isi video.
	log.Printf(
		"[contenthub-instagram] request failed: step=%s http_status=%d type=%q code=%d subcode=%d fbtrace_id=%q error_message=%q error_user_msg=%q",
		step,
		statusCode,
		strings.TrimSpace(metaErr.Error.Type),
		metaErr.Error.Code,
		metaErr.Error.ErrorSubcode,
		fbTraceID,
		logMetaMsg,
		logUserMsg,
	)

	msg := "Permintaan ke Instagram API gagal."
	switch {
	case metaErr.Error.Code == 190:
		msg = "Token akses Instagram tidak valid atau sudah kedaluwarsa."
	case metaErr.Error.Code == 10 || metaErr.Error.Code == 200:
		msg = fmt.Sprintf("Izin Instagram belum memadai untuk langkah %s. Cek izin token di Meta.", step)
	case metaErr.Error.Code == 9007 && metaErr.Error.ErrorSubcode == 2207026:
		msg = "Format video tidak didukung oleh Instagram Reels (pastikan MP4 H.264/AAC dengan moov atom di depan)."
	case metaErr.Error.Code == 4 || metaErr.Error.Code == 17 || metaErr.Error.Code == 32 || metaErr.Error.Code == 613:
		msg = "Batas permintaan (rate limit) Instagram API sedang terlampaui."
	default:
		if sanitized := sanitizeErrorMessage(metaErr.Error.Message, token); sanitized != "" {
			msg = sanitized
		}
	}

	return &PublishError{
		Step:    step,
		Code:    code,
		Message: msg,
	}
}

func sanitizeErrorMessage(raw string, token string) string {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return ""
	}
	if token != "" {
		cleaned = strings.ReplaceAll(cleaned, token, "[REDACTED]")
	}
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	if len(cleaned) > maxSanitizedMsgLen {
		cleaned = cleaned[:maxSanitizedMsgLen] + "..."
	}
	return cleaned
}

func logTransportFailure(step string, err error) {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		log.Printf("[contenthub-instagram] request failed: step=%s transport_error=%v", step, urlErr.Err)
		return
	}
	log.Printf("[contenthub-instagram] request failed: step=%s transport_error=%v", step, err)
}
