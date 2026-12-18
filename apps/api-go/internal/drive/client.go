// ============================================================
// File      : client.go
// Proyek    : ContentHub (apps/api-go/internal/drive)
// Deskripsi : Klien Google Drive API v3 baca saja (scope drive.readonly) berbasis
//             service account (GOOGLE_APPLICATION_CREDENTIALS) & folder (GOOGLE_DRIVE_FOLDER_ID)
//             dengan verifikasi parent folder di server serta perilaku fail-closed.
// ============================================================

package drive

import (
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
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ScopeDriveReadOnly = "https://www.googleapis.com/auth/drive.readonly"
	DefaultAPIBaseURL  = "https://www.googleapis.com"
	DefaultTokenURI    = "https://oauth2.googleapis.com/token"
	jwtGrantType       = "urn:ietf:params:oauth:grant-type:jwt-bearer"
	googleFolderMime   = "application/vnd.google-apps.folder"
	maxAPIResponseSize = 2 << 20 // 2 MiB
	maxKeyFileSize     = 1 << 20 // 1 MiB
)

var (
	ErrDriveNotConfigured     = errors.New("Integrasi Google Drive belum siap: pastikan GOOGLE_APPLICATION_CREDENTIALS dan GOOGLE_DRIVE_FOLDER_ID sudah diatur dengan file kunci yang valid.")
	ErrDriveFileOutsideFolder = errors.New("File Google Drive tidak berada di folder yang diizinkan.")
	ErrDriveFileNotFound      = errors.New("File Google Drive tidak ditemukan.")
	ErrDriveInvalidFile       = errors.New("ID atau tipe file Google Drive tidak valid.")
	ErrDriveNonVideoFile      = errors.New("Hanya file bertipe video (video/*) yang dapat ditautkan.")
	ErrDriveUnavailable       = errors.New("Layanan Google Drive API tidak dapat dijangkau saat ini.")

	validDriveIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
)

type VideoFileMetadata struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	SizeBytes    *int64    `json:"size_bytes"`
	MimeType     string    `json:"mime_type"`
	ModifiedTime time.Time `json:"modified_time"`
}

type VerifiedFileMetadata struct {
	VideoFileMetadata
	ThumbnailURL *string
	ChecksumMD5  *string
}

type Service interface {
	ListVideoFiles(ctx context.Context) ([]VideoFileMetadata, error)
	GetFileInFolder(ctx context.Context, fileID string) (VerifiedFileMetadata, error)
}

type Options struct {
	Getenv     func(string) string
	HTTPClient *http.Client
	APIBaseURL string
	Now        func() time.Time
}

type serviceAccountKeyFile struct {
	Type         string `json:"type"`
	ClientEmail  string `json:"client_email"`
	PrivateKey   string `json:"private_key"`
	PrivateKeyID string `json:"private_key_id"`
	TokenURI     string `json:"token_uri"`
}

type loadedCredentials struct {
	keyPath      string
	modTime      time.Time
	size         int64
	clientEmail  string
	privateKeyID string
	privateKey   *rsa.PrivateKey
	tokenURI     string
}

type cachedAccessToken struct {
	token     string
	expiresAt time.Time
	keyPath   string
	modTime   time.Time
}

type Client struct {
	getenv     func(string) string
	httpClient *http.Client
	apiBaseURL string
	now        func() time.Time

	mu    sync.Mutex
	creds *loadedCredentials
	token *cachedAccessToken
}

func NewClient(opts Options) *Client {
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	apiBaseURL := strings.TrimRight(strings.TrimSpace(opts.APIBaseURL), "/")
	if apiBaseURL == "" {
		apiBaseURL = DefaultAPIBaseURL
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Client{
		getenv:     getenv,
		httpClient: httpClient,
		apiBaseURL: apiBaseURL,
		now:        now,
	}
}

func (c *Client) ListVideoFiles(ctx context.Context) ([]VideoFileMetadata, error) {
	creds, folderID, err := c.resolveConfigured(ctx)
	if err != nil {
		return nil, err
	}

	accessToken, err := c.getAccessToken(ctx, creds)
	if err != nil {
		return nil, err
	}

	escapedFolder := escapeDriveQueryLiteral(folderID)
	queryStr := fmt.Sprintf("'%s' in parents and mimeType contains 'video/' and trashed = false", escapedFolder)

	params := url.Values{}
	params.Set("q", queryStr)
	params.Set("fields", "files(id,name,size,mimeType,modifiedTime)")
	params.Set("orderBy", "modifiedTime desc")
	params.Set("pageSize", "100")
	params.Set("supportsAllDrives", "true")
	params.Set("includeItemsFromAllDrives", "true")

	endpoint := c.apiBaseURL + "/drive/v3/files?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, ErrDriveUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, ErrDriveUnavailable
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, ErrDriveUnavailable
	}
	if resp.StatusCode != http.StatusOK {
		return nil, ErrDriveUnavailable
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseSize))
	if err != nil {
		return nil, ErrDriveUnavailable
	}

	var payload struct {
		Files []driveAPIFile `json:"files"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, ErrDriveUnavailable
	}

	items := make([]VideoFileMetadata, 0, len(payload.Files))
	for _, f := range payload.Files {
		if f.ID == "" || f.Trashed {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(f.MimeType)), "video/") {
			continue
		}
		meta, mapErr := mapDriveAPIFile(f)
		if mapErr != nil {
			continue
		}
		items = append(items, meta.VideoFileMetadata)
	}
	return items, nil
}

func (c *Client) GetFileInFolder(ctx context.Context, fileID string) (VerifiedFileMetadata, error) {
	trimmedID := strings.TrimSpace(fileID)
	if !validDriveIDPattern.MatchString(trimmedID) {
		return VerifiedFileMetadata{}, ErrDriveInvalidFile
	}

	creds, folderID, err := c.resolveConfigured(ctx)
	if err != nil {
		return VerifiedFileMetadata{}, err
	}

	accessToken, err := c.getAccessToken(ctx, creds)
	if err != nil {
		return VerifiedFileMetadata{}, err
	}

	params := url.Values{}
	params.Set("fields", "id,name,size,mimeType,modifiedTime,parents,trashed,thumbnailLink,md5Checksum")
	params.Set("supportsAllDrives", "true")

	endpoint := c.apiBaseURL + "/drive/v3/files/" + url.PathEscape(trimmedID) + "?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return VerifiedFileMetadata{}, ErrDriveUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return VerifiedFileMetadata{}, ErrDriveUnavailable
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return VerifiedFileMetadata{}, ErrDriveFileNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return VerifiedFileMetadata{}, ErrDriveUnavailable
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseSize))
	if err != nil {
		return VerifiedFileMetadata{}, ErrDriveUnavailable
	}

	var fileResp driveAPIFile
	if err := json.Unmarshal(body, &fileResp); err != nil {
		return VerifiedFileMetadata{}, ErrDriveUnavailable
	}

	if fileResp.ID == "" || fileResp.Trashed {
		return VerifiedFileMetadata{}, ErrDriveFileNotFound
	}

	inAllowedFolder := false
	for _, parent := range fileResp.Parents {
		if parent == folderID {
			inAllowedFolder = true
			break
		}
	}
	if !inAllowedFolder {
		return VerifiedFileMetadata{}, ErrDriveFileOutsideFolder
	}

	normalizedMime := strings.ToLower(strings.TrimSpace(fileResp.MimeType))
	if strings.EqualFold(normalizedMime, googleFolderMime) || !strings.HasPrefix(normalizedMime, "video/") {
		return VerifiedFileMetadata{}, ErrDriveNonVideoFile
	}

	return mapDriveAPIFile(fileResp)
}

func (c *Client) resolveConfigured(_ context.Context) (*loadedCredentials, string, error) {
	keyPath := strings.TrimSpace(c.getenv("GOOGLE_APPLICATION_CREDENTIALS"))
	folderID := strings.TrimSpace(c.getenv("GOOGLE_DRIVE_FOLDER_ID"))
	if keyPath == "" || folderID == "" {
		return nil, "", ErrDriveNotConfigured
	}

	info, err := os.Stat(keyPath)
	if err != nil || info.IsDir() || info.Size() <= 0 || info.Size() > maxKeyFileSize {
		return nil, "", ErrDriveNotConfigured
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.creds != nil &&
		c.creds.keyPath == keyPath &&
		c.creds.modTime.Equal(info.ModTime()) &&
		c.creds.size == info.Size() {
		return c.creds, folderID, nil
	}

	rawBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, "", ErrDriveNotConfigured
	}

	var keyDoc serviceAccountKeyFile
	if err := json.Unmarshal(rawBytes, &keyDoc); err != nil {
		return nil, "", ErrDriveNotConfigured
	}

	if strings.TrimSpace(keyDoc.Type) != "service_account" ||
		strings.TrimSpace(keyDoc.ClientEmail) == "" ||
		strings.TrimSpace(keyDoc.PrivateKey) == "" {
		return nil, "", ErrDriveNotConfigured
	}

	rsaKey, err := parseRSAPrivateKeyPEM(keyDoc.PrivateKey)
	if err != nil {
		return nil, "", ErrDriveNotConfigured
	}

	tokenURI := strings.TrimSpace(keyDoc.TokenURI)
	if tokenURI == "" {
		tokenURI = DefaultTokenURI
	}

	loaded := &loadedCredentials{
		keyPath:      keyPath,
		modTime:      info.ModTime(),
		size:         info.Size(),
		clientEmail:  strings.TrimSpace(keyDoc.ClientEmail),
		privateKeyID: strings.TrimSpace(keyDoc.PrivateKeyID),
		privateKey:   rsaKey,
		tokenURI:     tokenURI,
	}
	c.creds = loaded
	c.token = nil
	return loaded, folderID, nil
}

func (c *Client) getAccessToken(ctx context.Context, creds *loadedCredentials) (string, error) {
	now := c.now()

	c.mu.Lock()
	if c.token != nil &&
		c.token.keyPath == creds.keyPath &&
		c.token.modTime.Equal(creds.modTime) &&
		now.Before(c.token.expiresAt.Add(-60*time.Second)) {
		tok := c.token.token
		c.mu.Unlock()
		return tok, nil
	}
	c.mu.Unlock()

	assertion, err := buildServiceAccountJWT(creds, now)
	if err != nil {
		return "", ErrDriveNotConfigured
	}

	form := url.Values{}
	form.Set("grant_type", jwtGrantType)
	form.Set("assertion", assertion)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, creds.tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", ErrDriveUnavailable
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", ErrDriveUnavailable
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", ErrDriveUnavailable
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseSize))
	if err != nil {
		return "", ErrDriveUnavailable
	}

	var tokResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokResp); err != nil || strings.TrimSpace(tokResp.AccessToken) == "" {
		return "", ErrDriveUnavailable
	}

	expiresIn := tokResp.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	expiresAt := now.Add(time.Duration(expiresIn) * time.Second)

	c.mu.Lock()
	c.token = &cachedAccessToken{
		token:     tokResp.AccessToken,
		expiresAt: expiresAt,
		keyPath:   creds.keyPath,
		modTime:   creds.modTime,
	}
	c.mu.Unlock()

	return tokResp.AccessToken, nil
}

func buildServiceAccountJWT(creds *loadedCredentials, now time.Time) (string, error) {
	headerMap := map[string]string{
		"alg": "RS256",
		"typ": "JWT",
	}
	if creds.privateKeyID != "" {
		headerMap["kid"] = creds.privateKeyID
	}
	hdrBytes, err := json.Marshal(headerMap)
	if err != nil {
		return "", err
	}

	iat := now.Unix()
	claimsBytes, err := json.Marshal(map[string]any{
		"iss":   creds.clientEmail,
		"scope": ScopeDriveReadOnly,
		"aud":   creds.tokenURI,
		"iat":   iat,
		"exp":   iat + 3600,
	})
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(hdrBytes) + "." +
		base64.RawURLEncoding.EncodeToString(claimsBytes)

	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, creds.privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func parseRSAPrivateKeyPEM(pemStr string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, errors.New("invalid PEM block")
	}
	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("non-RSA PKCS8 key")
		}
		return rsaKey, nil
	}
	if rsaKey, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return rsaKey, nil
	}
	return nil, errors.New("unsupported RSA private key format")
}

type driveAPIFile struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Size          string   `json:"size"`
	MimeType      string   `json:"mimeType"`
	ModifiedTime  string   `json:"modifiedTime"`
	Parents       []string `json:"parents"`
	Trashed       bool     `json:"trashed"`
	ThumbnailLink string   `json:"thumbnailLink"`
	MD5Checksum   string   `json:"md5Checksum"`
}

func mapDriveAPIFile(f driveAPIFile) (VerifiedFileMetadata, error) {
	var sizePtr *int64
	if strings.TrimSpace(f.Size) != "" {
		parsedSize, err := strconv.ParseInt(strings.TrimSpace(f.Size), 10, 64)
		if err == nil {
			sizePtr = &parsedSize
		}
	}

	modTime := time.Time{}
	if strings.TrimSpace(f.ModifiedTime) != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, f.ModifiedTime); err == nil {
			modTime = parsed.UTC()
		} else if parsed, err := time.Parse(time.RFC3339, f.ModifiedTime); err == nil {
			modTime = parsed.UTC()
		}
	}

	var thumbPtr *string
	if strings.TrimSpace(f.ThumbnailLink) != "" {
		t := strings.TrimSpace(f.ThumbnailLink)
		thumbPtr = &t
	}
	var md5Ptr *string
	if strings.TrimSpace(f.MD5Checksum) != "" {
		m := strings.TrimSpace(f.MD5Checksum)
		md5Ptr = &m
	}

	return VerifiedFileMetadata{
		VideoFileMetadata: VideoFileMetadata{
			ID:           f.ID,
			Name:         f.Name,
			SizeBytes:    sizePtr,
			MimeType:     f.MimeType,
			ModifiedTime: modTime,
		},
		ThumbnailURL: thumbPtr,
		ChecksumMD5:  md5Ptr,
	}, nil
}

func escapeDriveQueryLiteral(raw string) string {
	s := strings.ReplaceAll(raw, `\`, `\\`)
	return strings.ReplaceAll(s, `'`, `\'`)
}
