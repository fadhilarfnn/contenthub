// ============================================================
// File      : google_verifier.go
// Proyek    : ContentHub (apps/api-go/internal/auth)
// Deskripsi : Verifier ID token Google berbasis RS256 + Google JWKS (stdlib crypto/rsa)
//             dengan caching Cache-Control dan validasi klaim ketat.
// ============================================================

package auth

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultGoogleCertsURL = "https://www.googleapis.com/oauth2/v3/certs"
	defaultJWKSCacheTTL   = 5 * time.Minute
	jwksRefreshCooldown   = 30 * time.Second
	maxJWKSResponseBytes  = 1 << 20 // 1 MiB
	minRSAModulusBits     = 2048
)

type GoogleJWKSOptions struct {
	CertsURL   string
	HTTPClient *http.Client
	Now        func() time.Time
}

type jwksDocument struct {
	Keys []jwkEntry `json:"keys"`
}

type jwkEntry struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	Typ string `json:"typ"`
}

type rawGoogleClaims struct {
	Iss           string          `json:"iss"`
	Sub           string          `json:"sub"`
	Aud           json.RawMessage `json:"aud"`
	Iat           int64           `json:"iat"`
	Exp           int64           `json:"exp"`
	Email         string          `json:"email"`
	EmailVerified json.RawMessage `json:"email_verified"`
	Name          string          `json:"name"`
	Picture       string          `json:"picture"`
}

type googleJWKSVerifier struct {
	certsURL   string
	httpClient *http.Client
	now        func() time.Time

	mu          sync.RWMutex
	keys        map[string]*rsa.PublicKey
	expiresAt   time.Time
	lastRefresh time.Time
}

func NewGoogleIDTokenVerifier(now func() time.Time) GoogleIDTokenVerifier {
	return NewGoogleIDTokenVerifierWithOptions(GoogleJWKSOptions{Now: now})
}

func NewGoogleIDTokenVerifierWithOptions(opts GoogleJWKSOptions) GoogleIDTokenVerifier {
	certsURL := strings.TrimSpace(opts.CertsURL)
	if certsURL == "" {
		certsURL = DefaultGoogleCertsURL
	}
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &googleJWKSVerifier{
		certsURL:   certsURL,
		httpClient: httpClient,
		now:        now,
		keys:       make(map[string]*rsa.PublicKey),
	}
}

func (v *googleJWKSVerifier) Verify(
	ctx context.Context,
	idToken string,
	expectedAudience string,
) (VerifiedGoogleIdentity, error) {
	trimmed := strings.TrimSpace(idToken)
	if trimmed == "" {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: ID token Google kosong.", ErrInvalidGoogleToken)
	}

	parts := strings.Split(trimmed, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Format JWT ID token Google tidak valid.", ErrInvalidGoogleToken)
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Header JWT tidak valid.", ErrInvalidGoogleToken)
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Header JSON JWT tidak valid.", ErrInvalidGoogleToken)
	}
	if hdr.Alg != "RS256" || strings.TrimSpace(hdr.Kid) == "" {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Algoritma atau kid JWT tidak didukung.", ErrInvalidGoogleToken)
	}

	pubKey, err := v.getPublicKey(ctx, hdr.Kid)
	if err != nil {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Kunci publik Google untuk verifikasi tidak tersedia.", ErrInvalidGoogleToken)
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Tanda tangan JWT tidak valid.", ErrInvalidGoogleToken)
	}
	signingInput := parts[0] + "." + parts[1]
	digest := sha256.Sum256([]byte(signingInput))
	if err := rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, digest[:], sigBytes); err != nil {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Verifikasi tanda tangan ID token Google gagal.", ErrInvalidGoogleToken)
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Payload JWT tidak valid.", ErrInvalidGoogleToken)
	}
	var rawClaims rawGoogleClaims
	if err := json.Unmarshal(payloadBytes, &rawClaims); err != nil {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Payload JSON JWT tidak valid.", ErrInvalidGoogleToken)
	}

	mapped := &GoogleTokenPayload{
		Issuer:    rawClaims.Iss,
		Subject:   rawClaims.Sub,
		IssuedAt:  rawClaims.Iat,
		ExpiresAt: rawClaims.Exp,
		Email:     rawClaims.Email,
		Name:      rawClaims.Name,
		Picture:   rawClaims.Picture,
	}

	if len(rawClaims.Aud) > 0 {
		var singleAud string
		if err := json.Unmarshal(rawClaims.Aud, &singleAud); err == nil {
			mapped.Audience = singleAud
		} else {
			var multiAud []string
			if err := json.Unmarshal(rawClaims.Aud, &multiAud); err == nil {
				mapped.Audiences = multiAud
			}
		}
	}

	if len(rawClaims.EmailVerified) > 0 {
		var verified bool
		if err := json.Unmarshal(rawClaims.EmailVerified, &verified); err == nil {
			mapped.EmailVerified = verified
			mapped.EmailVerifiedSet = true
		}
	}

	return ValidateGoogleTokenPayload(mapped, expectedAudience, v.now())
}

func (v *googleJWKSVerifier) getPublicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	now := v.now()

	v.mu.RLock()
	key, found := v.keys[kid]
	fresh := now.Before(v.expiresAt)
	canRefreshMissing := !found && now.Sub(v.lastRefresh) >= jwksRefreshCooldown
	v.mu.RUnlock()

	if found && fresh {
		return key, nil
	}
	if !fresh || canRefreshMissing {
		if err := v.refreshKeys(ctx); err == nil {
			v.mu.RLock()
			refreshedKey, refreshedFound := v.keys[kid]
			v.mu.RUnlock()
			if refreshedFound {
				return refreshedKey, nil
			}
		} else if found {
			// Gunakan kunci yang masih ada di cache jika refresh jaringan gagal sementara
			return key, nil
		} else {
			return nil, err
		}
	}
	if found {
		return key, nil
	}
	return nil, errors.New("kid not found in Google JWKS")
}

func (v *googleJWKSVerifier) refreshKeys(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.certsURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := v.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected JWKS HTTP status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxJWKSResponseBytes))
	if err != nil {
		return err
	}

	var doc jwksDocument
	if err := json.Unmarshal(body, &doc); err != nil {
		return err
	}

	parsed := make(map[string]*rsa.PublicKey, len(doc.Keys))
	for _, entry := range doc.Keys {
		if entry.Kty != "RSA" || strings.TrimSpace(entry.Kid) == "" {
			continue
		}
		if entry.Alg != "" && entry.Alg != "RS256" {
			continue
		}
		if entry.Use != "" && entry.Use != "sig" {
			continue
		}
		pubKey, err := parseRSAPublicKeyFromJWK(entry.N, entry.E)
		if err != nil {
			continue
		}
		parsed[entry.Kid] = pubKey
	}
	if len(parsed) == 0 {
		return errors.New("no valid RSA keys in Google JWKS")
	}

	ttl := parseCacheControlMaxAge(resp.Header.Get("Cache-Control"))
	now := v.now()

	v.mu.Lock()
	v.keys = parsed
	v.expiresAt = now.Add(ttl)
	v.lastRefresh = now
	v.mu.Unlock()
	return nil
}

func parseRSAPublicKeyFromJWK(nB64, eB64 string) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(nB64)
	if err != nil || len(nBytes) == 0 {
		return nil, errors.New("invalid JWK modulus")
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(eB64)
	if err != nil || len(eBytes) == 0 {
		return nil, errors.New("invalid JWK exponent")
	}

	n := new(big.Int).SetBytes(nBytes)
	if n.BitLen() < minRSAModulusBits {
		return nil, errors.New("RSA modulus too small")
	}

	e := new(big.Int).SetBytes(eBytes)
	if !e.IsInt64() || e.Int64() < 3 {
		return nil, errors.New("invalid RSA public exponent")
	}

	return &rsa.PublicKey{
		N: n,
		E: int(e.Int64()),
	}, nil
}

func parseCacheControlMaxAge(header string) time.Duration {
	if header == "" {
		return defaultJWKSCacheTTL
	}
	for _, directive := range strings.Split(header, ",") {
		part := strings.ToLower(strings.TrimSpace(directive))
		if strings.HasPrefix(part, "max-age=") {
			rawVal := strings.TrimPrefix(part, "max-age=")
			if seconds, err := strconv.Atoi(rawVal); err == nil && seconds > 0 {
				return time.Duration(seconds) * time.Second
			}
		}
	}
	return defaultJWKSCacheTTL
}
