/* ============================================================
 * File      : auth.ts
 * Proyek    : ContentHub (server)
 * Deskripsi : Autentikasi Google Identity Services (google-auth-library),
 *             email allowlist (ALLOWED_EMAILS), cookie sesi HMAC-SHA256
 *             (HttpOnly, Secure, SameSite=None), proteksi CSRF, & fail-closed env check.
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import crypto from 'node:crypto';
import type { NextFunction, Request, Response } from 'express';
import { OAuth2Client, type TokenPayload } from 'google-auth-library';
import type { AuthUser } from '../apps/web/src/lib/api/openapi.types.ts';

export const SESSION_COOKIE_NAME = 'contenthub_session';
export const CSRF_HEADER_NAME = 'x-csrf-token';
export const DEFAULT_SESSION_TTL_SECONDS = 12 * 60 * 60; // 12 jam

const VALID_GOOGLE_ISSUERS = new Set(['accounts.google.com', 'https://accounts.google.com']);
const MUTATING_HTTP_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

export interface AuthConfig {
  googleClientId: string;
  allowedEmails: Set<string>;
  sessionSecret: string;
}

export type AuthConfigResolution =
  | { configured: true; config: AuthConfig }
  | { configured: false };

export interface VerifiedGoogleIdentity {
  sub: string;
  email: string;
  name?: string;
  picture?: string;
}

export interface GoogleIdTokenVerifier {
  verify(idToken: string, expectedAudience: string): Promise<VerifiedGoogleIdentity>;
}

export interface SessionClaims {
  sub: string;
  email: string;
  name?: string;
  picture?: string;
  csrf: string;
  iat: number;
  exp: number;
}

export interface AuthServiceOptions {
  getEnv?: () => NodeJS.ProcessEnv;
  tokenVerifier?: GoogleIdTokenVerifier;
  sessionTtlSeconds?: number;
  now?: () => number;
}

export class AuthConfigurationError extends Error {
  constructor(message = 'Konfigurasi autentikasi server belum lengkap.') {
    super(message);
    this.name = 'AuthConfigurationError';
  }
}

export class InvalidGoogleTokenError extends Error {
  constructor(message = 'Token Google tidak valid atau telah kedaluwarsa.') {
    super(message);
    this.name = 'InvalidGoogleTokenError';
  }
}

export class EmailNotAllowedError extends Error {
  constructor(message = 'Email ini belum terdaftar') {
    super(message);
    this.name = 'EmailNotAllowedError';
  }
}

export class CsrfValidationError extends Error {
  constructor(message = 'Permintaan ditolak karena validasi CSRF gagal.') {
    super(message);
    this.name = 'CsrfValidationError';
  }
}

export function parseAllowedEmails(raw: string | undefined): Set<string> {
  if (!raw) {
    return new Set();
  }
  const normalized = raw
    .split(',')
    .map((item) => item.trim().toLowerCase())
    .filter((item) => item.length > 0 && item.includes('@'));
  return new Set(normalized);
}

export function resolveAuthConfig(env: NodeJS.ProcessEnv): AuthConfigResolution {
  const googleClientId = (env.GOOGLE_CLIENT_ID ?? '').trim();
  const sessionSecret = (env.SESSION_SECRET ?? '').trim();
  const allowedEmails = parseAllowedEmails(env.ALLOWED_EMAILS);

  // Fail closed: semua env wajib terisi tanpa nilai default maupun bypass dev.
  if (!googleClientId || !sessionSecret || allowedEmails.size === 0) {
    return { configured: false };
  }

  return {
    configured: true,
    config: {
      googleClientId,
      allowedEmails,
      sessionSecret,
    },
  };
}

export function validateGoogleTokenPayload(
  payload: TokenPayload | undefined,
  expectedAudience: string,
  nowMs: number = Date.now()
): VerifiedGoogleIdentity {
  if (!payload) {
    throw new InvalidGoogleTokenError('Payload token Google kosong.');
  }

  const audMatches = Array.isArray(payload.aud)
    ? payload.aud.includes(expectedAudience)
    : payload.aud === expectedAudience;
  if (!audMatches) {
    throw new InvalidGoogleTokenError('Audience (aud) token Google tidak cocok.');
  }

  if (!payload.iss || !VALID_GOOGLE_ISSUERS.has(payload.iss)) {
    throw new InvalidGoogleTokenError('Issuer (iss) token Google tidak valid.');
  }

  if (typeof payload.exp !== 'number' || payload.exp * 1000 <= nowMs) {
    throw new InvalidGoogleTokenError('Token Google sudah kedaluwarsa.');
  }

  if (payload.email_verified !== true) {
    throw new InvalidGoogleTokenError('Email Google belum terverifikasi (email_verified bukan true).');
  }

  const normalizedEmail = typeof payload.email === 'string' ? payload.email.trim().toLowerCase() : '';
  if (!normalizedEmail || !payload.sub) {
    throw new InvalidGoogleTokenError('Token Google tidak memuat email atau identitas pengguna yang valid.');
  }

  const identity: VerifiedGoogleIdentity = {
    sub: payload.sub,
    email: normalizedEmail,
  };
  if (typeof payload.name === 'string' && payload.name.trim()) {
    identity.name = payload.name.trim();
  }
  if (typeof payload.picture === 'string' && payload.picture.startsWith('https://')) {
    identity.picture = payload.picture;
  }
  return identity;
}

export function createGoogleIdTokenVerifier(now: () => number = () => Date.now()): GoogleIdTokenVerifier {
  const client = new OAuth2Client();

  return {
    async verify(idToken: string, expectedAudience: string): Promise<VerifiedGoogleIdentity> {
      const trimmed = idToken.trim();
      if (!trimmed) {
        throw new InvalidGoogleTokenError('ID token Google kosong.');
      }
      let payload: TokenPayload | undefined;
      try {
        const ticket = await client.verifyIdToken({
          idToken: trimmed,
          audience: expectedAudience,
        });
        payload = ticket.getPayload();
      } catch {
        throw new InvalidGoogleTokenError('Verifikasi tanda tangan atau klaim ID token Google gagal.');
      }
      return validateGoogleTokenPayload(payload, expectedAudience, now());
    },
  };
}

function signPayload(encodedPayload: string, secret: string): string {
  return crypto.createHmac('sha256', secret).update(encodedPayload).digest('base64url');
}

function timingSafeEqualStrings(a: string, b: string): boolean {
  const bufA = Buffer.from(a, 'utf8');
  const bufB = Buffer.from(b, 'utf8');
  if (bufA.length !== bufB.length) {
    return false;
  }
  return crypto.timingSafeEqual(bufA, bufB);
}

export function createSignedSessionToken(
  identity: VerifiedGoogleIdentity,
  secret: string,
  ttlSeconds: number = DEFAULT_SESSION_TTL_SECONDS,
  nowMs: number = Date.now()
): { token: string; claims: SessionClaims } {
  const iat = Math.floor(nowMs / 1000);
  const exp = iat + ttlSeconds;
  const claims: SessionClaims = {
    sub: identity.sub,
    email: identity.email.trim().toLowerCase(),
    ...(identity.name ? { name: identity.name } : {}),
    ...(identity.picture ? { picture: identity.picture } : {}),
    csrf: crypto.randomBytes(32).toString('base64url'),
    iat,
    exp,
  };
  const encodedPayload = Buffer.from(JSON.stringify(claims), 'utf8').toString('base64url');
  const signature = signPayload(encodedPayload, secret);
  return {
    token: `${encodedPayload}.${signature}`,
    claims,
  };
}

export function verifySignedSessionToken(
  token: string,
  secret: string,
  nowMs: number = Date.now()
): SessionClaims | null {
  const dotIdx = token.indexOf('.');
  if (dotIdx <= 0 || dotIdx !== token.lastIndexOf('.')) {
    return null;
  }

  const encodedPayload = token.slice(0, dotIdx);
  const providedSignature = token.slice(dotIdx + 1);
  if (!encodedPayload || !providedSignature) {
    return null;
  }

  const expectedSignature = signPayload(encodedPayload, secret);
  if (!timingSafeEqualStrings(providedSignature, expectedSignature)) {
    return null;
  }

  try {
    const raw = Buffer.from(encodedPayload, 'base64url').toString('utf8');
    const parsed = JSON.parse(raw) as Partial<SessionClaims>;
    if (
      typeof parsed.sub !== 'string' ||
      !parsed.sub ||
      typeof parsed.email !== 'string' ||
      !parsed.email ||
      typeof parsed.csrf !== 'string' ||
      parsed.csrf.length < 16 ||
      typeof parsed.iat !== 'number' ||
      typeof parsed.exp !== 'number'
    ) {
      return null;
    }

    const nowSeconds = Math.floor(nowMs / 1000);
    if (parsed.exp <= nowSeconds) {
      return null;
    }

    return {
      sub: parsed.sub,
      email: parsed.email.trim().toLowerCase(),
      ...(typeof parsed.name === 'string' && parsed.name ? { name: parsed.name } : {}),
      ...(typeof parsed.picture === 'string' && parsed.picture.startsWith('https://')
        ? { picture: parsed.picture }
        : {}),
      csrf: parsed.csrf,
      iat: parsed.iat,
      exp: parsed.exp,
    };
  } catch {
    return null;
  }
}

export function parseCookies(cookieHeader: string | undefined): Record<string, string> {
  const result: Record<string, string> = {};
  if (!cookieHeader) {
    return result;
  }
  const pairs = cookieHeader.split(';');
  for (const pair of pairs) {
    const eqIdx = pair.indexOf('=');
    if (eqIdx <= 0) {
      continue;
    }
    const name = pair.slice(0, eqIdx).trim();
    const value = pair.slice(eqIdx + 1).trim();
    if (name) {
      result[name] = value;
    }
  }
  return result;
}

export function buildSetSessionCookieHeader(
  token: string,
  ttlSeconds: number = DEFAULT_SESSION_TTL_SECONDS
): string {
  return `${SESSION_COOKIE_NAME}=${token}; Path=/; Max-Age=${ttlSeconds}; HttpOnly; Secure; SameSite=None`;
}

export function buildClearSessionCookieHeader(): string {
  return `${SESSION_COOKIE_NAME}=; Path=/; Max-Age=0; Expires=Thu, 01 Jan 1970 00:00:00 GMT; HttpOnly; Secure; SameSite=None`;
}

function extractOrigin(rawUrl: string | undefined): string | null {
  if (!rawUrl) {
    return null;
  }
  try {
    const parsed = new URL(rawUrl);
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
      return null;
    }
    return parsed.origin.toLowerCase();
  } catch {
    return null;
  }
}

function getAllowedRequestOrigins(req: Request, env: NodeJS.ProcessEnv): Set<string> {
  const allowed = new Set<string>();

  const appOrigin = extractOrigin(env.APP_URL);
  if (appOrigin) {
    allowed.add(appOrigin);
  }

  const forwardedHostRaw = req.headers['x-forwarded-host'];
  const forwardedHost = Array.isArray(forwardedHostRaw)
    ? forwardedHostRaw[0]
    : forwardedHostRaw?.split(',')[0]?.trim();
  const hostHeader = req.headers.host?.trim();

  const forwardedProtoRaw = req.headers['x-forwarded-proto'];
  const forwardedProto = Array.isArray(forwardedProtoRaw)
    ? forwardedProtoRaw[0]
    : forwardedProtoRaw?.split(',')[0]?.trim();
  const proto = forwardedProto === 'https' || forwardedProto === 'http' ? forwardedProto : req.protocol;

  for (const host of [forwardedHost, hostHeader]) {
    if (!host) continue;
    const primaryOrigin = extractOrigin(`${proto}://${host}`);
    if (primaryOrigin) {
      allowed.add(primaryOrigin);
    }
    const httpsOrigin = extractOrigin(`https://${host}`);
    if (httpsOrigin) {
      allowed.add(httpsOrigin);
    }
  }

  return allowed;
}

export function verifySameOriginRequest(req: Request, env: NodeJS.ProcessEnv): boolean {
  const secFetchSite = req.headers['sec-fetch-site'];
  if (typeof secFetchSite === 'string' && secFetchSite.toLowerCase() === 'cross-site') {
    return false;
  }

  const allowedOrigins = getAllowedRequestOrigins(req, env);

  const originHeader = req.headers.origin;
  if (typeof originHeader === 'string' && originHeader.trim()) {
    const normalized = extractOrigin(originHeader.trim());
    return normalized !== null && allowedOrigins.has(normalized);
  }

  const refererHeader = req.headers.referer;
  if (typeof refererHeader === 'string' && refererHeader.trim()) {
    const normalized = extractOrigin(refererHeader.trim());
    return normalized !== null && allowedOrigins.has(normalized);
  }

  return true;
}

export interface RequestWithAuth extends Request {
  authSession?: SessionClaims;
}

export interface AuthController {
  getPublicConfig(): { configured: boolean; google_client_id: string | null };
  authenticateGoogleCredential(
    req: Request,
    credential: string
  ): Promise<{ user: AuthUser; csrfToken: string; setCookieHeader: string }>;
  getActiveSession(req: Request): SessionClaims | null;
  requireSessionMiddleware(req: Request, res: Response, next: NextFunction): void;
  requireCsrfMiddleware(req: Request, res: Response, next: NextFunction): void;
  validateLogoutCsrf(req: Request): void;
  toAuthUser(claims: SessionClaims): AuthUser;
}

export function createAuthController(options: AuthServiceOptions = {}): AuthController {
  const getEnv = options.getEnv ?? (() => process.env);
  const now = options.now ?? (() => Date.now());
  const sessionTtlSeconds = options.sessionTtlSeconds ?? DEFAULT_SESSION_TTL_SECONDS;
  const tokenVerifier = options.tokenVerifier ?? createGoogleIdTokenVerifier(now);

  function toAuthUser(claims: SessionClaims): AuthUser {
    return {
      email: claims.email,
      ...(claims.name ? { name: claims.name } : {}),
      ...(claims.picture ? { picture: claims.picture } : {}),
    };
  }

  function getActiveSession(req: Request): SessionClaims | null {
    const resolution = resolveAuthConfig(getEnv());
    if (!resolution.configured) {
      return null;
    }
    const cookies = parseCookies(req.headers.cookie);
    const rawToken = cookies[SESSION_COOKIE_NAME];
    if (!rawToken) {
      return null;
    }
    const claims = verifySignedSessionToken(rawToken, resolution.config.sessionSecret, now());
    if (!claims) {
      return null;
    }
    // Pastikan email masih terdaftar di ALLOWED_EMAILS
    if (!resolution.config.allowedEmails.has(claims.email.toLowerCase())) {
      return null;
    }
    return claims;
  }

  return {
    getPublicConfig() {
      const resolution = resolveAuthConfig(getEnv());
      if (!resolution.configured) {
        return { configured: false, google_client_id: null };
      }
      return {
        configured: true,
        google_client_id: resolution.config.googleClientId,
      };
    },

    async authenticateGoogleCredential(req: Request, credential: string) {
      const env = getEnv();
      const resolution = resolveAuthConfig(env);
      if (!resolution.configured) {
        throw new AuthConfigurationError(
          'Autentikasi belum siap: GOOGLE_CLIENT_ID, ALLOWED_EMAILS, dan SESSION_SECRET wajib diatur di server.'
        );
      }

      if (!verifySameOriginRequest(req, env)) {
        throw new CsrfValidationError('Origin permintaan login tidak diizinkan.');
      }

      const identity = await tokenVerifier.verify(credential, resolution.config.googleClientId);
      if (!resolution.config.allowedEmails.has(identity.email.toLowerCase())) {
        throw new EmailNotAllowedError('Email ini belum terdaftar');
      }

      const { token, claims } = createSignedSessionToken(
        identity,
        resolution.config.sessionSecret,
        sessionTtlSeconds,
        now()
      );

      return {
        user: toAuthUser(claims),
        csrfToken: claims.csrf,
        setCookieHeader: buildSetSessionCookieHeader(token, sessionTtlSeconds),
      };
    },

    getActiveSession,

    requireSessionMiddleware(req: Request, res: Response, next: NextFunction): void {
      res.setHeader('Cache-Control', 'no-store');
      const session = getActiveSession(req);
      if (!session) {
        res.status(401).json({
          code: 'UNAUTHORIZED',
          error: 'Silakan login dengan akun Google terlebih dahulu.',
        });
        return;
      }
      (req as RequestWithAuth).authSession = session;
      next();
    },

    requireCsrfMiddleware(req: Request, res: Response, next: NextFunction): void {
      if (!MUTATING_HTTP_METHODS.has(req.method.toUpperCase())) {
        next();
        return;
      }

      const env = getEnv();
      if (!verifySameOriginRequest(req, env)) {
        res.status(403).json({
          code: 'CSRF_ERROR',
          error: 'Permintaan ditolak karena Origin tidak cocok (proteksi CSRF).',
        });
        return;
      }

      const session = (req as RequestWithAuth).authSession ?? getActiveSession(req);
      const headerValue = req.headers[CSRF_HEADER_NAME];
      const providedToken = Array.isArray(headerValue) ? headerValue[0] : headerValue;

      if (
        !session ||
        typeof providedToken !== 'string' ||
        !providedToken.trim() ||
        !timingSafeEqualStrings(providedToken.trim(), session.csrf)
      ) {
        res.status(403).json({
          code: 'CSRF_ERROR',
          error: 'Token CSRF tidak valid atau tidak disertakan.',
        });
        return;
      }

      next();
    },

    validateLogoutCsrf(req: Request): void {
      const env = getEnv();
      if (!verifySameOriginRequest(req, env)) {
        throw new CsrfValidationError('Origin permintaan logout tidak valid.');
      }

      const session = getActiveSession(req);
      if (session) {
        const headerValue = req.headers[CSRF_HEADER_NAME];
        const providedToken = Array.isArray(headerValue) ? headerValue[0] : headerValue;
        if (
          typeof providedToken !== 'string' ||
          !providedToken.trim() ||
          !timingSafeEqualStrings(providedToken.trim(), session.csrf)
        ) {
          throw new CsrfValidationError('Token CSRF tidak valid untuk logout.');
        }
      }
    },

    toAuthUser,
  };
}
