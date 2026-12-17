// ============================================================
// File      : auth.go
// Proyek    : ContentHub (apps/api-go/internal/auth)
// Deskripsi : Autentikasi Google Identity Services (google.golang.org/api/idtoken),
//             email allowlist (ALLOWED_EMAILS), cookie sesi HMAC-SHA256
//             (HttpOnly, Secure, SameSite=None), proteksi CSRF, & fail-closed env check.
// ============================================================

package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	SessionCookieName = "contenthub_session"
	CSRFHeaderName    = "X-CSRF-Token"
	DefaultSessionTTL = 12 * time.Hour
)

var (
	ErrAuthConfiguration  = errors.New("Konfigurasi autentikasi server belum lengkap.")
	ErrInvalidGoogleToken = errors.New("Token Google tidak valid atau telah kedaluwarsa.")
	ErrEmailNotAllowed    = errors.New("Email ini belum terdaftar")
	ErrCSRFValidation     = errors.New("Permintaan ditolak karena validasi CSRF gagal.")
)

type contextKey struct{}

type AuthConfig struct {
	GoogleClientID string
	AllowedEmails  map[string]struct{}
	SessionSecret  string
}

type PublicConfig struct {
	Configured     bool    `json:"configured"`
	GoogleClientID *string `json:"google_client_id"`
}

type AuthUser struct {
	Email   string `json:"email"`
	Name    string `json:"name,omitempty"`
	Picture string `json:"picture,omitempty"`
}

type VerifiedGoogleIdentity struct {
	Sub     string
	Email   string
	Name    string
	Picture string
}

type GoogleTokenPayload struct {
	Issuer           string
	Subject          string
	Audience         string
	Audiences        []string
	IssuedAt         int64
	ExpiresAt        int64
	Email            string
	EmailVerified    bool
	EmailVerifiedSet bool
	Name             string
	Picture          string
}

type GoogleIDTokenVerifier interface {
	Verify(ctx context.Context, idToken, expectedAudience string) (VerifiedGoogleIdentity, error)
}

type SessionClaims struct {
	Sub     string `json:"sub"`
	Email   string `json:"email"`
	Name    string `json:"name,omitempty"`
	Picture string `json:"picture,omitempty"`
	CSRF    string `json:"csrf"`
	IAT     int64  `json:"iat"`
	EXP     int64  `json:"exp"`
}

type LoginResult struct {
	User            AuthUser
	CSRFToken       string
	SetCookieHeader string
}

type Options struct {
	Getenv        func(string) string
	TokenVerifier GoogleIDTokenVerifier
	SessionTTL    time.Duration
	Now           func() time.Time
}

type Controller struct {
	getenv        func(string) string
	tokenVerifier GoogleIDTokenVerifier
	sessionTTL    time.Duration
	now           func() time.Time
}

func NewController(opts Options) *Controller {
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	ttl := opts.SessionTTL
	if ttl <= 0 {
		ttl = DefaultSessionTTL
	}
	verifier := opts.TokenVerifier
	if verifier == nil {
		verifier = NewGoogleIDTokenVerifier(now)
	}
	return &Controller{
		getenv:        getenv,
		tokenVerifier: verifier,
		sessionTTL:    ttl,
		now:           now,
	}
}

func ParseAllowedEmails(raw string) map[string]struct{} {
	result := make(map[string]struct{})
	if strings.TrimSpace(raw) == "" {
		return result
	}
	for _, part := range strings.Split(raw, ",") {
		normalized := strings.ToLower(strings.TrimSpace(part))
		if normalized != "" && strings.Contains(normalized, "@") {
			result[normalized] = struct{}{}
		}
	}
	return result
}

func ResolveAuthConfig(getenv func(string) string) (AuthConfig, bool) {
	if getenv == nil {
		return AuthConfig{}, false
	}
	clientID := strings.TrimSpace(getenv("GOOGLE_CLIENT_ID"))
	secret := strings.TrimSpace(getenv("SESSION_SECRET"))
	allowed := ParseAllowedEmails(getenv("ALLOWED_EMAILS"))

	// Fail closed: semua env wajib terisi tanpa nilai default maupun bypass dev.
	if clientID == "" || secret == "" || len(allowed) == 0 {
		return AuthConfig{}, false
	}

	return AuthConfig{
		GoogleClientID: clientID,
		AllowedEmails:  allowed,
		SessionSecret:  secret,
	}, true
}

func ValidateGoogleTokenPayload(
	payload *GoogleTokenPayload,
	expectedAudience string,
	now time.Time,
) (VerifiedGoogleIdentity, error) {
	if payload == nil {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Payload token Google kosong.", ErrInvalidGoogleToken)
	}

	audMatches := payload.Audience == expectedAudience
	if !audMatches && len(payload.Audiences) > 0 {
		for _, aud := range payload.Audiences {
			if aud == expectedAudience {
				audMatches = true
				break
			}
		}
	}
	if !audMatches || expectedAudience == "" {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Audience (aud) token Google tidak cocok.", ErrInvalidGoogleToken)
	}

	if payload.Issuer != "accounts.google.com" && payload.Issuer != "https://accounts.google.com" {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Issuer (iss) token Google tidak valid.", ErrInvalidGoogleToken)
	}

	if payload.ExpiresAt <= 0 || !time.Unix(payload.ExpiresAt, 0).After(now) {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Token Google sudah kedaluwarsa.", ErrInvalidGoogleToken)
	}

	if !payload.EmailVerifiedSet || !payload.EmailVerified {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Email Google belum terverifikasi (email_verified bukan true).", ErrInvalidGoogleToken)
	}

	normalizedEmail := strings.ToLower(strings.TrimSpace(payload.Email))
	if normalizedEmail == "" || strings.TrimSpace(payload.Subject) == "" {
		return VerifiedGoogleIdentity{}, fmt.Errorf("%w: Token Google tidak memuat email atau identitas pengguna yang valid.", ErrInvalidGoogleToken)
	}

	identity := VerifiedGoogleIdentity{
		Sub:   payload.Subject,
		Email: normalizedEmail,
	}
	if name := strings.TrimSpace(payload.Name); name != "" {
		identity.Name = name
	}
	if strings.HasPrefix(payload.Picture, "https://") {
		identity.Picture = payload.Picture
	}
	return identity, nil
}

func signPayload(encodedPayload, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(encodedPayload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func timingSafeEqualStrings(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func CreateSignedSessionToken(
	identity VerifiedGoogleIdentity,
	secret string,
	ttl time.Duration,
	now time.Time,
) (string, SessionClaims, error) {
	if ttl <= 0 {
		ttl = DefaultSessionTTL
	}
	csrfBytes := make([]byte, 32)
	if _, err := rand.Read(csrfBytes); err != nil {
		return "", SessionClaims{}, fmt.Errorf("auth.CreateSignedSessionToken.rand: %w", err)
	}

	iat := now.Unix()
	exp := iat + int64(ttl.Seconds())
	claims := SessionClaims{
		Sub:     identity.Sub,
		Email:   strings.ToLower(strings.TrimSpace(identity.Email)),
		Name:    identity.Name,
		Picture: identity.Picture,
		CSRF:    base64.RawURLEncoding.EncodeToString(csrfBytes),
		IAT:     iat,
		EXP:     exp,
	}

	rawJSON, err := json.Marshal(claims)
	if err != nil {
		return "", SessionClaims{}, fmt.Errorf("auth.CreateSignedSessionToken.marshal: %w", err)
	}

	encodedPayload := base64.RawURLEncoding.EncodeToString(rawJSON)
	signature := signPayload(encodedPayload, secret)
	return encodedPayload + "." + signature, claims, nil
}

type rawSessionClaims struct {
	Sub     string `json:"sub"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
	CSRF    string `json:"csrf"`
	IAT     *int64 `json:"iat"`
	EXP     *int64 `json:"exp"`
}

func VerifySignedSessionToken(token, secret string, now time.Time) (*SessionClaims, bool) {
	dotIdx := strings.IndexByte(token, '.')
	if dotIdx <= 0 || dotIdx != strings.LastIndexByte(token, '.') {
		return nil, false
	}

	encodedPayload := token[:dotIdx]
	providedSignature := token[dotIdx+1:]
	if encodedPayload == "" || providedSignature == "" {
		return nil, false
	}

	expectedSignature := signPayload(encodedPayload, secret)
	if !timingSafeEqualStrings(providedSignature, expectedSignature) {
		return nil, false
	}

	raw, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return nil, false
	}

	var parsed rawSessionClaims
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, false
	}

	if parsed.Sub == "" ||
		parsed.Email == "" ||
		len(parsed.CSRF) < 16 ||
		parsed.IAT == nil ||
		parsed.EXP == nil {
		return nil, false
	}

	if *parsed.EXP <= now.Unix() {
		return nil, false
	}

	claims := &SessionClaims{
		Sub:   parsed.Sub,
		Email: strings.ToLower(strings.TrimSpace(parsed.Email)),
		Name:  parsed.Name,
		CSRF:  parsed.CSRF,
		IAT:   *parsed.IAT,
		EXP:   *parsed.EXP,
	}
	if strings.HasPrefix(parsed.Picture, "https://") {
		claims.Picture = parsed.Picture
	}
	return claims, true
}

func BuildSetSessionCookieHeader(token string, ttl time.Duration) string {
	if ttl <= 0 {
		ttl = DefaultSessionTTL
	}
	return fmt.Sprintf(
		"%s=%s; Path=/; Max-Age=%d; HttpOnly; Secure; SameSite=None",
		SessionCookieName,
		token,
		int64(ttl.Seconds()),
	)
}

func BuildClearSessionCookieHeader() string {
	return SessionCookieName + "=; Path=/; Max-Age=0; Expires=Thu, 01 Jan 1970 00:00:00 GMT; HttpOnly; Secure; SameSite=None"
}

func extractOrigin(rawURL string) (string, bool) {
	if strings.TrimSpace(rawURL) == "" {
		return "", false
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "http" && scheme != "https") || parsed.Host == "" {
		return "", false
	}
	return strings.ToLower(scheme + "://" + parsed.Host), true
}

func firstHeaderItem(raw string) string {
	if raw == "" {
		return ""
	}
	first, _, _ := strings.Cut(raw, ",")
	return strings.TrimSpace(first)
}

func getAllowedRequestOrigins(r *http.Request, getenv func(string) string) map[string]struct{} {
	allowed := make(map[string]struct{})
	if getenv != nil {
		if appOrigin, ok := extractOrigin(strings.TrimSpace(getenv("APP_URL"))); ok {
			allowed[appOrigin] = struct{}{}
		}
	}

	forwardedHost := firstHeaderItem(r.Header.Get("X-Forwarded-Host"))
	hostHeader := strings.TrimSpace(r.Host)

	forwardedProto := strings.ToLower(firstHeaderItem(r.Header.Get("X-Forwarded-Proto")))
	proto := "http"
	if forwardedProto == "https" || forwardedProto == "http" {
		proto = forwardedProto
	} else if r.TLS != nil {
		proto = "https"
	}

	for _, host := range []string{forwardedHost, hostHeader} {
		if host == "" {
			continue
		}
		if primary, ok := extractOrigin(proto + "://" + host); ok {
			allowed[primary] = struct{}{}
		}
		if httpsOrigin, ok := extractOrigin("https://" + host); ok {
			allowed[httpsOrigin] = struct{}{}
		}
	}

	return allowed
}

func VerifySameOriginRequest(r *http.Request, getenv func(string) string) bool {
	if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
		return false
	}

	allowedOrigins := getAllowedRequestOrigins(r, getenv)

	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		normalized, ok := extractOrigin(origin)
		if !ok {
			return false
		}
		_, found := allowedOrigins[normalized]
		return found
	}

	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		normalized, ok := extractOrigin(referer)
		if !ok {
			return false
		}
		_, found := allowedOrigins[normalized]
		return found
	}

	return true
}

func (c *Controller) ToAuthUser(claims *SessionClaims) AuthUser {
	return AuthUser{
		Email:   claims.Email,
		Name:    claims.Name,
		Picture: claims.Picture,
	}
}

func (c *Controller) GetPublicConfig() PublicConfig {
	cfg, ok := ResolveAuthConfig(c.getenv)
	if !ok {
		return PublicConfig{Configured: false, GoogleClientID: nil}
	}
	clientID := cfg.GoogleClientID
	return PublicConfig{
		Configured:     true,
		GoogleClientID: &clientID,
	}
}

func (c *Controller) GetActiveSession(r *http.Request) *SessionClaims {
	cfg, ok := ResolveAuthConfig(c.getenv)
	if !ok {
		return nil
	}

	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return nil
	}

	claims, valid := VerifySignedSessionToken(cookie.Value, cfg.SessionSecret, c.now())
	if !valid {
		return nil
	}

	if _, allowed := cfg.AllowedEmails[strings.ToLower(claims.Email)]; !allowed {
		return nil
	}

	return claims
}

func (c *Controller) AuthenticateGoogleCredential(
	ctx context.Context,
	r *http.Request,
	credential string,
) (LoginResult, error) {
	cfg, ok := ResolveAuthConfig(c.getenv)
	if !ok {
		return LoginResult{}, fmt.Errorf(
			"%w: Autentikasi belum siap: GOOGLE_CLIENT_ID, ALLOWED_EMAILS, dan SESSION_SECRET wajib diatur di server.",
			ErrAuthConfiguration,
		)
	}

	if !VerifySameOriginRequest(r, c.getenv) {
		return LoginResult{}, fmt.Errorf("%w: Origin permintaan login tidak diizinkan.", ErrCSRFValidation)
	}

	identity, err := c.tokenVerifier.Verify(ctx, credential, cfg.GoogleClientID)
	if err != nil {
		return LoginResult{}, err
	}

	if _, allowed := cfg.AllowedEmails[strings.ToLower(identity.Email)]; !allowed {
		return LoginResult{}, ErrEmailNotAllowed
	}

	token, claims, err := CreateSignedSessionToken(identity, cfg.SessionSecret, c.sessionTTL, c.now())
	if err != nil {
		return LoginResult{}, err
	}

	return LoginResult{
		User:            c.ToAuthUser(&claims),
		CSRFToken:       claims.CSRF,
		SetCookieHeader: BuildSetSessionCookieHeader(token, c.sessionTTL),
	}, nil
}

func (c *Controller) ValidateLogoutCSRF(r *http.Request) error {
	if !VerifySameOriginRequest(r, c.getenv) {
		return fmt.Errorf("%w: Origin permintaan logout tidak valid.", ErrCSRFValidation)
	}

	session := c.GetActiveSession(r)
	if session != nil {
		provided := strings.TrimSpace(r.Header.Get(CSRFHeaderName))
		if provided == "" || !timingSafeEqualStrings(provided, session.CSRF) {
			return fmt.Errorf("%w: Token CSRF tidak valid untuk logout.", ErrCSRFValidation)
		}
	}
	return nil
}

func SessionFromContext(ctx context.Context) (*SessionClaims, bool) {
	claims, ok := ctx.Value(contextKey{}).(*SessionClaims)
	return claims, ok && claims != nil
}

func isMutatingMethod(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func (c *Controller) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		session := c.GetActiveSession(r)
		if session == nil {
			writeAuthJSONError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Silakan login dengan akun Google terlebih dahulu.")
			return
		}
		ctx := context.WithValue(r.Context(), contextKey{}, session)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (c *Controller) RequireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isMutatingMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}

		if !VerifySameOriginRequest(r, c.getenv) {
			writeAuthJSONError(w, http.StatusForbidden, "CSRF_ERROR", "Permintaan ditolak karena Origin tidak cocok (proteksi CSRF).")
			return
		}

		session, ok := SessionFromContext(r.Context())
		if !ok {
			session = c.GetActiveSession(r)
		}
		provided := strings.TrimSpace(r.Header.Get(CSRFHeaderName))
		if session == nil || provided == "" || !timingSafeEqualStrings(provided, session.CSRF) {
			writeAuthJSONError(w, http.StatusForbidden, "CSRF_ERROR", "Token CSRF tidak valid atau tidak disertakan.")
			return
		}

		next.ServeHTTP(w, r)
	})
}

func writeAuthJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"code":  code,
		"error": message,
	})
}
