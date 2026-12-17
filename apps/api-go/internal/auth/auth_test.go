// ============================================================
// File      : auth_test.go
// Proyek    : ContentHub (apps/api-go/internal/auth)
// Deskripsi : Unit test autentikasi Google Identity Services,
//             allowlist email, cookie sesi HMAC-SHA256, CSRF, & fail-closed env check.
// ============================================================

package auth_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/auth"
)

const (
	testClientID      = "1234567890-testclient.apps.googleusercontent.com"
	testSessionSecret = "super-strong-test-session-secret-do-not-hardcode-in-prod"
)

func mapEnv(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestParseAllowedEmails(t *testing.T) {
	allowed := auth.ParseAllowedEmails("  Alice@Example.COM , bob@company.id,  , CAROL@Test.org  ")
	if len(allowed) != 3 {
		t.Fatalf("expected 3 allowed emails, got %d", len(allowed))
	}
	for _, expected := range []string{"alice@example.com", "bob@company.id", "carol@test.org"} {
		if _, ok := allowed[expected]; !ok {
			t.Fatalf("expected %q to be in allowed emails", expected)
		}
	}
	if len(auth.ParseAllowedEmails("   , , ")) != 0 {
		t.Fatalf("expected empty set for blank comma list")
	}
	if len(auth.ParseAllowedEmails("")) != 0 {
		t.Fatalf("expected empty set for empty string")
	}
}

func TestResolveAuthConfigFailClosed(t *testing.T) {
	if _, ok := auth.ResolveAuthConfig(mapEnv(map[string]string{})); ok {
		t.Fatalf("expected fail closed on empty env")
	}
	if _, ok := auth.ResolveAuthConfig(mapEnv(map[string]string{
		"GOOGLE_CLIENT_ID": testClientID,
		"ALLOWED_EMAILS":   "alice@example.com",
		"SESSION_SECRET":   "   ",
	})); ok {
		t.Fatalf("expected fail closed when SESSION_SECRET is whitespace")
	}
	if _, ok := auth.ResolveAuthConfig(mapEnv(map[string]string{
		"GOOGLE_CLIENT_ID": "",
		"ALLOWED_EMAILS":   "alice@example.com",
		"SESSION_SECRET":   testSessionSecret,
	})); ok {
		t.Fatalf("expected fail closed when GOOGLE_CLIENT_ID is empty")
	}
	if _, ok := auth.ResolveAuthConfig(mapEnv(map[string]string{
		"GOOGLE_CLIENT_ID": testClientID,
		"ALLOWED_EMAILS":   " , ",
		"SESSION_SECRET":   testSessionSecret,
	})); ok {
		t.Fatalf("expected fail closed when ALLOWED_EMAILS has no valid email")
	}

	cfg, ok := auth.ResolveAuthConfig(mapEnv(map[string]string{
		"GOOGLE_CLIENT_ID": testClientID,
		"ALLOWED_EMAILS":   "Alice@Example.com, bob@example.com",
		"SESSION_SECRET":   testSessionSecret,
	}))
	if !ok {
		t.Fatalf("expected valid auth config to resolve")
	}
	if cfg.GoogleClientID != testClientID {
		t.Fatalf("unexpected client id: %s", cfg.GoogleClientID)
	}
	if _, exists := cfg.AllowedEmails["alice@example.com"]; !exists {
		t.Fatalf("expected alice@example.com normalized in allowlist")
	}
	if _, exists := cfg.AllowedEmails["bob@example.com"]; !exists {
		t.Fatalf("expected bob@example.com in allowlist")
	}
}

func TestValidateGoogleTokenPayload(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	base := auth.GoogleTokenPayload{
		Issuer:           "https://accounts.google.com",
		Subject:          "google-sub-1",
		Audience:         testClientID,
		IssuedAt:         now.Unix() - 60,
		ExpiresAt:        now.Unix() + 3600,
		Email:            "  Alice@Example.COM ",
		EmailVerified:    true,
		EmailVerifiedSet: true,
		Name:             "Alice",
	}

	identity, err := auth.ValidateGoogleTokenPayload(&base, testClientID, now)
	if err != nil {
		t.Fatalf("expected valid payload, got error: %v", err)
	}
	if identity.Email != "alice@example.com" || identity.Sub != "google-sub-1" {
		t.Fatalf("unexpected identity: %+v", identity)
	}

	// Also accepts accounts.google.com issuer
	altIss := base
	altIss.Issuer = "accounts.google.com"
	altIdentity, err := auth.ValidateGoogleTokenPayload(&altIss, testClientID, now)
	if err != nil || altIdentity.Email != "alice@example.com" {
		t.Fatalf("expected accounts.google.com issuer to succeed, err=%v", err)
	}

	// Wrong aud
	wrongAud := base
	wrongAud.Audience = "other-client"
	if _, err := auth.ValidateGoogleTokenPayload(&wrongAud, testClientID, now); !errors.Is(err, auth.ErrInvalidGoogleToken) {
		t.Fatalf("expected ErrInvalidGoogleToken for wrong aud, got %v", err)
	}

	// Wrong iss
	wrongIss := base
	wrongIss.Issuer = "https://evil.example"
	if _, err := auth.ValidateGoogleTokenPayload(&wrongIss, testClientID, now); !errors.Is(err, auth.ErrInvalidGoogleToken) {
		t.Fatalf("expected ErrInvalidGoogleToken for wrong iss, got %v", err)
	}

	// Expired exp
	expired := base
	expired.ExpiresAt = now.Unix() - 1
	if _, err := auth.ValidateGoogleTokenPayload(&expired, testClientID, now); !errors.Is(err, auth.ErrInvalidGoogleToken) {
		t.Fatalf("expected ErrInvalidGoogleToken for expired token, got %v", err)
	}

	// email_verified must be strictly true
	unverified := base
	unverified.EmailVerified = false
	if _, err := auth.ValidateGoogleTokenPayload(&unverified, testClientID, now); !errors.Is(err, auth.ErrInvalidGoogleToken) {
		t.Fatalf("expected ErrInvalidGoogleToken for email_verified=false, got %v", err)
	}

	missingVerified := base
	missingVerified.EmailVerifiedSet = false
	if _, err := auth.ValidateGoogleTokenPayload(&missingVerified, testClientID, now); !errors.Is(err, auth.ErrInvalidGoogleToken) {
		t.Fatalf("expected ErrInvalidGoogleToken for missing email_verified, got %v", err)
	}
}

func TestRealGoogleVerifierRejectsMalformedToken(t *testing.T) {
	verifier := auth.NewGoogleIDTokenVerifier(time.Now)
	_, err := verifier.Verify(context.Background(), "not.a.valid.google.jwt.token", testClientID)
	if !errors.Is(err, auth.ErrInvalidGoogleToken) {
		t.Fatalf("expected ErrInvalidGoogleToken for malformed token, got %v", err)
	}
}

func TestSignedSessionToken(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	token, claims, err := auth.CreateSignedSessionToken(
		auth.VerifiedGoogleIdentity{Sub: "sub-1", Email: "alice@example.com", Name: "Alice"},
		testSessionSecret,
		300*time.Second,
		now,
	)
	if err != nil {
		t.Fatalf("CreateSignedSessionToken failed: %v", err)
	}

	verified, ok := auth.VerifySignedSessionToken(token, testSessionSecret, now.Add(60*time.Second))
	if !ok || verified == nil {
		t.Fatalf("expected valid session token to verify")
	}
	if verified.Email != "alice@example.com" || verified.CSRF != claims.CSRF {
		t.Fatalf("unexpected verified claims: %+v", verified)
	}

	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		t.Fatalf("expected 2 token parts, got %d", len(parts))
	}

	// Tampered payload
	tamperedClaims := claims
	tamperedClaims.Email = "attacker@evil.com"
	tamperedJSON, _ := json.Marshal(tamperedClaims)
	tamperedPayload := base64.RawURLEncoding.EncodeToString(tamperedJSON)
	if _, ok := auth.VerifySignedSessionToken(tamperedPayload+"."+parts[1], testSessionSecret, now); ok {
		t.Fatalf("expected tampered payload to be rejected")
	}

	// Wrong secret
	if _, ok := auth.VerifySignedSessionToken(token, "wrong-secret", now); ok {
		t.Fatalf("expected wrong secret to be rejected")
	}

	// Expired
	if _, ok := auth.VerifySignedSessionToken(token, testSessionSecret, now.Add(301*time.Second)); ok {
		t.Fatalf("expected expired token to be rejected")
	}
}

func TestVerifySameOriginRequest(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://localhost:3000/api/v1/series", nil)
	req.Host = "localhost:3000"
	req.Header.Set("Origin", "http://localhost:3000")
	if !auth.VerifySameOriginRequest(req, nil) {
		t.Fatalf("expected same-origin localhost request to pass")
	}

	crossOriginReq := httptest.NewRequest(http.MethodPost, "http://localhost:3000/api/v1/series", nil)
	crossOriginReq.Host = "localhost:3000"
	crossOriginReq.Header.Set("Origin", "https://evil-attacker.example")
	if auth.VerifySameOriginRequest(crossOriginReq, nil) {
		t.Fatalf("expected cross-origin request to fail")
	}

	secFetchCross := httptest.NewRequest(http.MethodPost, "http://localhost:3000/api/v1/series", nil)
	secFetchCross.Host = "localhost:3000"
	secFetchCross.Header.Set("Sec-Fetch-Site", "cross-site")
	if auth.VerifySameOriginRequest(secFetchCross, nil) {
		t.Fatalf("expected Sec-Fetch-Site: cross-site to fail")
	}

	forwardedReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/v1/series", nil)
	forwardedReq.Host = "127.0.0.1:8080"
	forwardedReq.Header.Set("X-Forwarded-Host", "localhost:3000")
	forwardedReq.Header.Set("X-Forwarded-Proto", "http")
	forwardedReq.Header.Set("Origin", "http://localhost:3000")
	if !auth.VerifySameOriginRequest(forwardedReq, nil) {
		t.Fatalf("expected proxied request with X-Forwarded-Host to match Origin")
	}
}

func signTestRS256JWT(t *testing.T, key *rsa.PrivateKey, header map[string]any, claims map[string]any) string {
	t.Helper()
	hdrJSON, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	signingInput := base64.RawURLEncoding.EncodeToString(hdrJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestGoogleJWKSVerifierRealRS256Signature(t *testing.T) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	const testKid = "test-google-kid-1"
	nB64 := base64.RawURLEncoding.EncodeToString(privKey.PublicKey.N.Bytes())
	eB64 := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(privKey.PublicKey.E)).Bytes())

	jwksServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{
				{
					"kty": "RSA",
					"alg": "RS256",
					"use": "sig",
					"kid": testKid,
					"n":   nB64,
					"e":   eB64,
				},
			},
		})
	}))
	defer jwksServer.Close()

	now := time.Unix(1_800_000_000, 0)
	verifier := auth.NewGoogleIDTokenVerifierWithOptions(auth.GoogleJWKSOptions{
		CertsURL:   jwksServer.URL,
		HTTPClient: jwksServer.Client(),
		Now:        func() time.Time { return now },
	})

	validJWT := signTestRS256JWT(
		t,
		privKey,
		map[string]any{"alg": "RS256", "kid": testKid, "typ": "JWT"},
		map[string]any{
			"iss":            "https://accounts.google.com",
			"sub":            "sub-real-rsa",
			"aud":            testClientID,
			"iat":            now.Unix() - 10,
			"exp":            now.Unix() + 600,
			"email":          "Editor@ContentHub.test",
			"email_verified": true,
			"name":           "Editor RSA",
			"picture":        "https://lh3.googleusercontent.com/avatar.png",
		},
	)

	identity, err := verifier.Verify(context.Background(), validJWT, testClientID)
	if err != nil {
		t.Fatalf("expected valid RS256 JWT to verify, got %v", err)
	}
	if identity.Email != "editor@contenthub.test" || identity.Sub != "sub-real-rsa" {
		t.Fatalf("unexpected verified identity: %+v", identity)
	}

	// Tampered payload must fail signature check
	parts := strings.Split(validJWT, ".")
	tamperedClaims, _ := json.Marshal(map[string]any{
		"iss":            "https://accounts.google.com",
		"sub":            "sub-real-rsa",
		"aud":            testClientID,
		"iat":            now.Unix() - 10,
		"exp":            now.Unix() + 600,
		"email":          "evil@attacker.test",
		"email_verified": true,
	})
	tamperedJWT := parts[0] + "." + base64.RawURLEncoding.EncodeToString(tamperedClaims) + "." + parts[2]
	if _, err := verifier.Verify(context.Background(), tamperedJWT, testClientID); !errors.Is(err, auth.ErrInvalidGoogleToken) {
		t.Fatalf("expected tampered RS256 JWT to fail with ErrInvalidGoogleToken, got %v", err)
	}

	// alg: none must be rejected
	noneHdr, _ := json.Marshal(map[string]any{"alg": "none", "kid": testKid})
	noneJWT := base64.RawURLEncoding.EncodeToString(noneHdr) + "." + parts[1] + "." + parts[2]
	if _, err := verifier.Verify(context.Background(), noneJWT, testClientID); !errors.Is(err, auth.ErrInvalidGoogleToken) {
		t.Fatalf("expected alg:none JWT to fail with ErrInvalidGoogleToken, got %v", err)
	}

	// email_verified: false (or string "true") must be rejected
	unverifiedJWT := signTestRS256JWT(
		t,
		privKey,
		map[string]any{"alg": "RS256", "kid": testKid},
		map[string]any{
			"iss":            "https://accounts.google.com",
			"sub":            "sub-unverified",
			"aud":            testClientID,
			"iat":            now.Unix() - 10,
			"exp":            now.Unix() + 600,
			"email":          "editor@contenthub.test",
			"email_verified": "true",
		},
	)
	if _, err := verifier.Verify(context.Background(), unverifiedJWT, testClientID); !errors.Is(err, auth.ErrInvalidGoogleToken) {
		t.Fatalf("expected non-boolean email_verified to fail with ErrInvalidGoogleToken, got %v", err)
	}
}
