// ============================================================
// File      : auth_http_test.go
// Proyek    : ContentHub (apps/api-go/internal/httpapi)
// Deskripsi : Integration test alur autentikasi HTTP lengkap (paritas server/auth.test.ts)
// ============================================================

package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/auth"
	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
	"github.com/contenthub/monorepo/apps/api-go/internal/httpapi"
)

const (
	testGoogleClientID = "1234567890-testclient.apps.googleusercontent.com"
	testSessionSecret  = "super-strong-test-session-secret-do-not-hardcode-in-prod"
)

func mapEnv(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestHTTPAuthFlow(t *testing.T) {
	currentNow := time.Unix(1_800_000_000, 0)
	envMap := map[string]string{
		"GOOGLE_CLIENT_ID": testGoogleClientID,
		"ALLOWED_EMAILS":   "  Alice@Example.com , Bob@Example.com ",
		"SESSION_SECRET":   testSessionSecret,
	}

	mockVerifier := stubTokenVerifier{
		fn: func(ctx context.Context, idToken, expectedAudience string) (auth.VerifiedGoogleIdentity, error) {
			if expectedAudience != testGoogleClientID {
				t.Fatalf("unexpected audience: %s", expectedAudience)
			}
			switch idToken {
			case "valid-token-alice":
				return auth.ValidateGoogleTokenPayload(&auth.GoogleTokenPayload{
					Issuer:           "https://accounts.google.com",
					Subject:          "sub-alice",
					Audience:         expectedAudience,
					IssuedAt:         currentNow.Unix() - 5,
					ExpiresAt:        currentNow.Unix() + 600,
					Email:            "ALICE@example.com",
					EmailVerified:    true,
					EmailVerifiedSet: true,
					Name:             "Alice",
				}, expectedAudience, currentNow)
			case "valid-token-unlisted":
				return auth.ValidateGoogleTokenPayload(&auth.GoogleTokenPayload{
					Issuer:           "https://accounts.google.com",
					Subject:          "sub-intruder",
					Audience:         expectedAudience,
					IssuedAt:         currentNow.Unix() - 5,
					ExpiresAt:        currentNow.Unix() + 600,
					Email:            "stranger@outside.org",
					EmailVerified:    true,
					EmailVerifiedSet: true,
				}, expectedAudience, currentNow)
			case "unverified-email-token":
				return auth.ValidateGoogleTokenPayload(&auth.GoogleTokenPayload{
					Issuer:           "https://accounts.google.com",
					Subject:          "sub-unverified",
					Audience:         expectedAudience,
					IssuedAt:         currentNow.Unix() - 5,
					ExpiresAt:        currentNow.Unix() + 600,
					Email:            "alice@example.com",
					EmailVerified:    false,
					EmailVerifiedSet: true,
				}, expectedAudience, currentNow)
			default:
				return auth.VerifiedGoogleIdentity{}, fmt.Errorf("%w: Signature invalid", auth.ErrInvalidGoogleToken)
			}
		},
	}

	authCtrl := auth.NewController(auth.Options{
		Getenv:        func(k string) string { return envMap[k] },
		TokenVerifier: mockVerifier,
		SessionTTL:    600 * time.Second,
		Now:           func() time.Time { return currentNow },
	})

	runner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		t.Fatalf("NewRunnerFromEnv failed: %v", err)
	}
	srv := httptest.NewServer(httpapi.NewRouter(newInMemoryStore(), runner, authCtrl, nil))
	defer srv.Close()
	client := srv.Client()
	baseURL := srv.URL

	// 1. Public config exposes only google_client_id (never secrets or allowlist)
	configRes, err := client.Get(baseURL + "/api/auth/config")
	if err != nil {
		t.Fatalf("GET /api/auth/config failed: %v", err)
	}
	configBytes, _ := io.ReadAll(configRes.Body)
	configRes.Body.Close()
	if configRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/auth/config, got %d", configRes.StatusCode)
	}
	configText := string(configBytes)
	if strings.Contains(configText, testSessionSecret) || strings.Contains(strings.ToLower(configText), "alice@example.com") {
		t.Fatalf("/api/auth/config leaked secret or allowlist: %s", configText)
	}
	var configBody struct {
		Configured     bool    `json:"configured"`
		GoogleClientID *string `json:"google_client_id"`
	}
	_ = json.Unmarshal(configBytes, &configBody)
	if !configBody.Configured || configBody.GoogleClientID == nil || *configBody.GoogleClientID != testGoogleClientID {
		t.Fatalf("unexpected /api/auth/config body: %s", configText)
	}

	// /api/auth/me before login
	meBeforeRes, _ := client.Get(baseURL + "/api/auth/me")
	var meBefore struct {
		Authenticated bool   `json:"authenticated"`
		User          any    `json:"user"`
		CSRFToken     string `json:"csrf_token"`
	}
	_ = json.NewDecoder(meBeforeRes.Body).Decode(&meBefore)
	meBeforeRes.Body.Close()
	if meBeforeRes.StatusCode != http.StatusOK || meBefore.Authenticated {
		t.Fatalf("expected unauthenticated /api/auth/me, got status=%d auth=%v", meBeforeRes.StatusCode, meBefore.Authenticated)
	}

	// 2. Unauthenticated requests to /api/v1/* MUST return 401
	unauthTargets := [][2]string{
		{http.MethodGet, "/api/v1/series"},
		{http.MethodPost, "/api/v1/series"},
		{http.MethodGet, "/api/v1/contents"},
		{http.MethodPost, "/api/v1/contents"},
		{http.MethodPatch, "/api/v1/contents/11111111-1111-4111-8111-111111111111"},
		{http.MethodPost, "/api/v1/contents/11111111-1111-4111-8111-111111111111/validate"},
		{http.MethodGet, "/api/v1/contents/11111111-1111-4111-8111-111111111111/validations"},
		{http.MethodGet, "/api/v1/unknown-endpoint"},
	}
	for _, target := range unauthTargets {
		req, _ := http.NewRequest(target[0], baseURL+target[1], nil)
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", target[0], target[1], err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s %s must return 401 when unauthenticated, got %d", target[0], target[1], res.StatusCode)
		}
	}

	// 3. Invalid token / unverified email -> 401, no cookie
	postGoogle := func(cred string) *http.Response {
		body, _ := json.Marshal(map[string]string{"credential": cred})
		req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/auth/google", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", baseURL)
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST /api/auth/google failed: %v", err)
		}
		return res
	}

	badSigRes := postGoogle("forged-token-value")
	badSigRes.Body.Close()
	if badSigRes.StatusCode != http.StatusUnauthorized || badSigRes.Header.Get("Set-Cookie") != "" {
		t.Fatalf("expected 401 and no cookie for forged token, got status=%d cookie=%q", badSigRes.StatusCode, badSigRes.Header.Get("Set-Cookie"))
	}

	unverifiedRes := postGoogle("unverified-email-token")
	unverifiedRes.Body.Close()
	if unverifiedRes.StatusCode != http.StatusUnauthorized || unverifiedRes.Header.Get("Set-Cookie") != "" {
		t.Fatalf("expected 401 and no cookie for unverified email, got status=%d", unverifiedRes.StatusCode)
	}

	// 4. Verified email NOT in ALLOWED_EMAILS -> 403 with exact message "Email ini belum terdaftar"
	forbiddenRes := postGoogle("valid-token-unlisted")
	var forbiddenBody map[string]string
	_ = json.NewDecoder(forbiddenRes.Body).Decode(&forbiddenBody)
	forbiddenRes.Body.Close()
	if forbiddenRes.StatusCode != http.StatusForbidden || forbiddenRes.Header.Get("Set-Cookie") != "" {
		t.Fatalf("expected 403 and no cookie for unlisted email, got %d", forbiddenRes.StatusCode)
	}
	if forbiddenBody["error"] != "Email ini belum terdaftar" {
		t.Fatalf("unexpected forbidden message: %+v", forbiddenBody)
	}

	// 5. Verified email IN ALLOWED_EMAILS (case-insensitive) -> 200 + HttpOnly Secure SameSite=None cookie
	loginRes := postGoogle("valid-token-alice")
	setCookie := loginRes.Header.Get("Set-Cookie")
	var loginBody struct {
		Authenticated bool `json:"authenticated"`
		User          struct {
			Email string `json:"email"`
		} `json:"user"`
		CSRFToken string `json:"csrf_token"`
	}
	_ = json.NewDecoder(loginRes.Body).Decode(&loginBody)
	loginRes.Body.Close()
	if loginRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on allowed login, got %d", loginRes.StatusCode)
	}
	if !strings.HasPrefix(setCookie, auth.SessionCookieName+"=") ||
		!regexp.MustCompile(`(?i)HttpOnly`).MatchString(setCookie) ||
		!regexp.MustCompile(`(?i)Secure`).MatchString(setCookie) ||
		!regexp.MustCompile(`(?i)Max-Age=600`).MatchString(setCookie) ||
		!regexp.MustCompile(`(?i)SameSite=None`).MatchString(setCookie) {
		t.Fatalf("invalid Set-Cookie attributes: %s", setCookie)
	}
	cookiePair := strings.Split(setCookie, ";")[0]
	if !loginBody.Authenticated || loginBody.User.Email != "alice@example.com" || len(loginBody.CSRFToken) < 16 {
		t.Fatalf("unexpected login response: %+v", loginBody)
	}

	// /api/auth/me with active cookie
	meAuthReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/auth/me", nil)
	meAuthReq.Header.Set("Cookie", cookiePair)
	meAuthRes, _ := client.Do(meAuthReq)
	var meAuth struct {
		Authenticated bool   `json:"authenticated"`
		CSRFToken     string `json:"csrf_token"`
	}
	_ = json.NewDecoder(meAuthRes.Body).Decode(&meAuth)
	meAuthRes.Body.Close()
	if !meAuth.Authenticated || meAuth.CSRFToken != loginBody.CSRFToken {
		t.Fatalf("expected authenticated /api/auth/me, got %+v", meAuth)
	}

	// 6. Authenticated GET /api/v1/series succeeds
	authedGetReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/series", nil)
	authedGetReq.Header.Set("Cookie", cookiePair)
	authedGetRes, _ := client.Do(authedGetReq)
	authedGetRes.Body.Close()
	if authedGetRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on authenticated GET /api/v1/series, got %d", authedGetRes.StatusCode)
	}

	// 7. CSRF protection on mutating /api/v1/* requests
	postSeries := func(origin, csrf string) int {
		req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/series", bytes.NewBufferString(`{"name":"Series CSRF Test"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookiePair)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST /api/v1/series failed: %v", err)
		}
		res.Body.Close()
		return res.StatusCode
	}

	if code := postSeries(baseURL, ""); code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF token, got %d", code)
	}
	if code := postSeries(baseURL, "wrong-token-1234567890"); code != http.StatusForbidden {
		t.Fatalf("expected 403 with wrong CSRF token, got %d", code)
	}
	if code := postSeries("https://evil-attacker.example", loginBody.CSRFToken); code != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-origin request, got %d", code)
	}
	if code := postSeries(baseURL, loginBody.CSRFToken); code != http.StatusCreated {
		t.Fatalf("expected 201 on valid authenticated mutation, got %d", code)
	}

	// 8. Logout requires CSRF when authenticated and clears cookie
	logoutNoCsrfReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/auth/logout", nil)
	logoutNoCsrfReq.Header.Set("Cookie", cookiePair)
	logoutNoCsrfReq.Header.Set("Origin", baseURL)
	logoutNoCsrfRes, _ := client.Do(logoutNoCsrfReq)
	logoutNoCsrfRes.Body.Close()
	if logoutNoCsrfRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on logout without CSRF, got %d", logoutNoCsrfRes.StatusCode)
	}

	logoutOkReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/auth/logout", nil)
	logoutOkReq.Header.Set("Cookie", cookiePair)
	logoutOkReq.Header.Set("Origin", baseURL)
	logoutOkReq.Header.Set("X-CSRF-Token", loginBody.CSRFToken)
	logoutOkRes, _ := client.Do(logoutOkReq)
	clearCookie := logoutOkRes.Header.Get("Set-Cookie")
	logoutOkRes.Body.Close()
	if logoutOkRes.StatusCode != http.StatusOK || !regexp.MustCompile(`(?i)Max-Age=0`).MatchString(clearCookie) {
		t.Fatalf("expected 200 and Max-Age=0 cookie on logout, got status=%d cookie=%q", logoutOkRes.StatusCode, clearCookie)
	}

	// 9. Session expiry invalidates existing cookie (401)
	currentNow = currentNow.Add(601 * time.Second)
	expiredReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/series", nil)
	expiredReq.Header.Set("Cookie", cookiePair)
	expiredRes, _ := client.Do(expiredReq)
	expiredRes.Body.Close()
	if expiredRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for expired session cookie, got %d", expiredRes.StatusCode)
	}

	// Reset clock & verify allowlist removal revokes existing cookie immediately
	currentNow = currentNow.Add(-601 * time.Second)
	envMap["ALLOWED_EMAILS"] = "bob@example.com"
	revokedReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/series", nil)
	revokedReq.Header.Set("Cookie", cookiePair)
	revokedRes, _ := client.Do(revokedReq)
	revokedRes.Body.Close()
	if revokedRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 when email removed from ALLOWED_EMAILS, got %d", revokedRes.StatusCode)
	}

	// 10. Fail closed when SESSION_SECRET is empty
	envMap = map[string]string{
		"GOOGLE_CLIENT_ID": testGoogleClientID,
		"ALLOWED_EMAILS":   "alice@example.com",
		"SESSION_SECRET":   "",
	}
	failConfigRes, _ := client.Get(baseURL + "/api/auth/config")
	var failConfig struct {
		Configured     bool    `json:"configured"`
		GoogleClientID *string `json:"google_client_id"`
	}
	_ = json.NewDecoder(failConfigRes.Body).Decode(&failConfig)
	failConfigRes.Body.Close()
	if failConfigRes.StatusCode != http.StatusOK || failConfig.Configured || failConfig.GoogleClientID != nil {
		t.Fatalf("expected fail-closed config response, got %+v", failConfig)
	}

	failLoginRes := postGoogle("valid-token-alice")
	failLoginRes.Body.Close()
	if failLoginRes.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on login when auth env incomplete, got %d", failLoginRes.StatusCode)
	}

	failApiReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/series", nil)
	failApiReq.Header.Set("Cookie", cookiePair)
	failApiRes, _ := client.Do(failApiReq)
	failApiRes.Body.Close()
	if failApiRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /api/v1 when auth env incomplete, got %d", failApiRes.StatusCode)
	}
}
