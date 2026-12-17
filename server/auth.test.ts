/* ============================================================
 * File      : auth.test.ts
 * Proyek    : ContentHub (server)
 * Deskripsi : Unit & integration test autentikasi Google Identity Services,
 *             email allowlist, signed HttpOnly Secure cookie, CSRF, & fail-closed behavior
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import type { AddressInfo } from 'node:net';
import test from 'node:test';
import type { TokenPayload } from 'google-auth-library';
import { createApiApp } from './app.ts';
import {
  InvalidGoogleTokenError,
  SESSION_COOKIE_NAME,
  createAuthController,
  createGoogleIdTokenVerifier,
  createSignedSessionToken,
  parseAllowedEmails,
  resolveAuthConfig,
  validateGoogleTokenPayload,
  verifySignedSessionToken,
  type GoogleIdTokenVerifier,
} from './auth.ts';
import { createWasmDslValidator } from './dslWasm.ts';
import type { LibraryRepository } from './repository.ts';

const TEST_CLIENT_ID = '1234567890-testclient.apps.googleusercontent.com';
const TEST_SESSION_SECRET = 'super-strong-test-session-secret-do-not-hardcode-in-prod';

function createStubRepo(): LibraryRepository {
  return {
    async ping() {},
    async listSeries() {
      return [];
    },
    async createSeries(input) {
      return {
        id: crypto.randomUUID(),
        workspace_id: input.workspace_id,
        name: input.name,
        created_at: new Date().toISOString(),
      };
    },
    async listContents() {
      return [];
    },
    async getContent() {
      throw new Error('not implemented');
    },
    async createContent() {
      throw new Error('not implemented');
    },
    async updateContent() {
      throw new Error('not implemented');
    },
    async saveValidationRun() {
      throw new Error('not implemented');
    },
    async listValidationRuns() {
      return [];
    },
  };
}

function extractCookiePair(setCookieHeader: string | null): string {
  assert.ok(setCookieHeader, 'Set-Cookie header harus ada');
  return setCookieHeader.split(';')[0];
}

test('parseAllowedEmails normalizes whitespace and casing cleanly', () => {
  const allowed = parseAllowedEmails('  Alice@Example.COM , bob@company.id,  , CAROL@Test.org  ');
  assert.equal(allowed.size, 3);
  assert.equal(allowed.has('alice@example.com'), true);
  assert.equal(allowed.has('bob@company.id'), true);
  assert.equal(allowed.has('carol@test.org'), true);
  assert.equal(parseAllowedEmails('   , , ').size, 0);
  assert.equal(parseAllowedEmails(undefined).size, 0);
});

test('resolveAuthConfig fails closed whenever any required env is missing or empty', () => {
  assert.equal(resolveAuthConfig({}).configured, false);
  assert.equal(
    resolveAuthConfig({
      GOOGLE_CLIENT_ID: TEST_CLIENT_ID,
      ALLOWED_EMAILS: 'alice@example.com',
      SESSION_SECRET: '   ',
    }).configured,
    false
  );
  assert.equal(
    resolveAuthConfig({
      GOOGLE_CLIENT_ID: '',
      ALLOWED_EMAILS: 'alice@example.com',
      SESSION_SECRET: TEST_SESSION_SECRET,
    }).configured,
    false
  );
  assert.equal(
    resolveAuthConfig({
      GOOGLE_CLIENT_ID: TEST_CLIENT_ID,
      ALLOWED_EMAILS: ' , ',
      SESSION_SECRET: TEST_SESSION_SECRET,
    }).configured,
    false
  );

  const ok = resolveAuthConfig({
    GOOGLE_CLIENT_ID: TEST_CLIENT_ID,
    ALLOWED_EMAILS: 'Alice@Example.com, bob@example.com',
    SESSION_SECRET: TEST_SESSION_SECRET,
  });
  assert.equal(ok.configured, true);
  if (ok.configured) {
    assert.equal(ok.config.googleClientId, TEST_CLIENT_ID);
    assert.equal(ok.config.allowedEmails.has('alice@example.com'), true);
    assert.equal(ok.config.allowedEmails.has('bob@example.com'), true);
  }
});

test('validateGoogleTokenPayload enforces aud, iss, exp, and email_verified === true', () => {
  const nowMs = 1_800_000_000_000;
  const validPayload: TokenPayload = {
    iss: 'https://accounts.google.com',
    sub: 'google-sub-1',
    aud: TEST_CLIENT_ID,
    iat: Math.floor(nowMs / 1000) - 60,
    exp: Math.floor(nowMs / 1000) + 3600,
    email: '  Alice@Example.COM ',
    email_verified: true,
    name: 'Alice',
  };

  const identity = validateGoogleTokenPayload(validPayload, TEST_CLIENT_ID, nowMs);
  assert.equal(identity.email, 'alice@example.com');
  assert.equal(identity.sub, 'google-sub-1');

  // Also accepts accounts.google.com issuer
  const altIss = validateGoogleTokenPayload(
    { ...validPayload, iss: 'accounts.google.com' },
    TEST_CLIENT_ID,
    nowMs
  );
  assert.equal(altIss.email, 'alice@example.com');

  // Wrong aud
  assert.throws(
    () => validateGoogleTokenPayload({ ...validPayload, aud: 'other-client' }, TEST_CLIENT_ID, nowMs),
    InvalidGoogleTokenError
  );

  // Wrong iss
  assert.throws(
    () => validateGoogleTokenPayload({ ...validPayload, iss: 'https://evil.example' }, TEST_CLIENT_ID, nowMs),
    InvalidGoogleTokenError
  );

  // Expired exp
  assert.throws(
    () =>
      validateGoogleTokenPayload(
        { ...validPayload, exp: Math.floor(nowMs / 1000) - 1 },
        TEST_CLIENT_ID,
        nowMs
      ),
    InvalidGoogleTokenError
  );

  // email_verified must be strictly true
  assert.throws(
    () => validateGoogleTokenPayload({ ...validPayload, email_verified: false }, TEST_CLIENT_ID, nowMs),
    InvalidGoogleTokenError
  );
  assert.throws(
    () =>
      validateGoogleTokenPayload(
        { ...validPayload, email_verified: undefined },
        TEST_CLIENT_ID,
        nowMs
      ),
    InvalidGoogleTokenError
  );
});

test('real google-auth-library verifier rejects malformed/forged ID tokens', async () => {
  const verifier = createGoogleIdTokenVerifier();
  await assert.rejects(
    () => verifier.verify('not.a.valid.google.jwt.token', TEST_CLIENT_ID),
    InvalidGoogleTokenError
  );
});

test('signed session token rejects tampering, wrong secret, and expiration', () => {
  const nowMs = 1_800_000_000_000;
  const { token, claims } = createSignedSessionToken(
    { sub: 'sub-1', email: 'alice@example.com', name: 'Alice' },
    TEST_SESSION_SECRET,
    300,
    nowMs
  );

  const verified = verifySignedSessionToken(token, TEST_SESSION_SECRET, nowMs + 60_000);
  assert.ok(verified);
  assert.equal(verified.email, 'alice@example.com');
  assert.equal(verified.csrf, claims.csrf);

  // Tampered payload
  const [payloadPart, sigPart] = token.split('.');
  const tamperedPayload = Buffer.from(
    JSON.stringify({ ...claims, email: 'attacker@evil.com' }),
    'utf8'
  ).toString('base64url');
  assert.equal(verifySignedSessionToken(`${tamperedPayload}.${sigPart}`, TEST_SESSION_SECRET, nowMs), null);

  // Wrong secret
  assert.equal(verifySignedSessionToken(`${payloadPart}.${sigPart}`, 'wrong-secret', nowMs), null);

  // Expired
  assert.equal(verifySignedSessionToken(token, TEST_SESSION_SECRET, nowMs + 301_000), null);
});

test('HTTP auth flow: fail closed, Google verification, allowlist 403, signed cookie, CSRF, /api/v1 401, and logout', async () => {
  let currentNowMs = 1_800_000_000_000;
  let env: NodeJS.ProcessEnv = {
    GOOGLE_CLIENT_ID: TEST_CLIENT_ID,
    ALLOWED_EMAILS: '  Alice@Example.com , Bob@Example.com ',
    SESSION_SECRET: TEST_SESSION_SECRET,
  };

  const mockVerifier: GoogleIdTokenVerifier = {
    async verify(idToken: string, expectedAudience: string) {
      assert.equal(expectedAudience, TEST_CLIENT_ID);
      if (idToken === 'valid-token-alice') {
        return validateGoogleTokenPayload(
          {
            iss: 'https://accounts.google.com',
            sub: 'sub-alice',
            aud: expectedAudience,
            iat: Math.floor(currentNowMs / 1000) - 5,
            exp: Math.floor(currentNowMs / 1000) + 600,
            email: 'ALICE@example.com',
            email_verified: true,
            name: 'Alice',
          },
          expectedAudience,
          currentNowMs
        );
      }
      if (idToken === 'valid-token-unlisted') {
        return validateGoogleTokenPayload(
          {
            iss: 'https://accounts.google.com',
            sub: 'sub-intruder',
            aud: expectedAudience,
            iat: Math.floor(currentNowMs / 1000) - 5,
            exp: Math.floor(currentNowMs / 1000) + 600,
            email: 'stranger@outside.org',
            email_verified: true,
          },
          expectedAudience,
          currentNowMs
        );
      }
      if (idToken === 'unverified-email-token') {
        return validateGoogleTokenPayload(
          {
            iss: 'https://accounts.google.com',
            sub: 'sub-unverified',
            aud: expectedAudience,
            iat: Math.floor(currentNowMs / 1000) - 5,
            exp: Math.floor(currentNowMs / 1000) + 600,
            email: 'alice@example.com',
            email_verified: false,
          },
          expectedAudience,
          currentNowMs
        );
      }
      throw new InvalidGoogleTokenError('Signature invalid');
    },
  };

  const auth = createAuthController({
    getEnv: () => env,
    tokenVerifier: mockVerifier,
    sessionTtlSeconds: 600,
    now: () => currentNowMs,
  });

  const app = createApiApp({
    repo: createStubRepo(),
    validator: createWasmDslValidator(),
    auth,
  });

  const server = await new Promise<ReturnType<typeof app.listen>>((resolve) => {
    const s = app.listen(0, '127.0.0.1', () => resolve(s));
  });

  try {
    const { port } = server.address() as AddressInfo;
    const baseUrl = `http://127.0.0.1:${port}`;

    // 1. Public config exposes only google_client_id (never secrets or allowlist)
    const configRes = await fetch(`${baseUrl}/api/auth/config`);
    assert.equal(configRes.status, 200);
    const configText = await configRes.text();
    assert.doesNotMatch(configText, new RegExp(TEST_SESSION_SECRET));
    assert.doesNotMatch(configText, /alice@example\.com/i);
    const configBody = JSON.parse(configText) as { configured: boolean; google_client_id: string | null };
    assert.equal(configBody.configured, true);
    assert.equal(configBody.google_client_id, TEST_CLIENT_ID);

    // 2. Unauthenticated requests to /api/v1/* MUST return 401
    for (const [method, path] of [
      ['GET', '/api/v1/series'],
      ['POST', '/api/v1/series'],
      ['GET', '/api/v1/contents'],
      ['POST', '/api/v1/contents'],
      ['PATCH', `/api/v1/contents/${crypto.randomUUID()}`],
      ['POST', `/api/v1/contents/${crypto.randomUUID()}/validate`],
      ['GET', `/api/v1/contents/${crypto.randomUUID()}/validations`],
      ['GET', '/api/v1/unknown-endpoint'],
    ] as const) {
      const res = await fetch(`${baseUrl}${path}`, { method });
      assert.equal(res.status, 401, `${method} ${path} harus mengembalikan 401 saat belum login`);
    }

    // 3. Invalid token / unverified email -> 401, no cookie
    const badSigRes = await fetch(`${baseUrl}/api/auth/google`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: baseUrl },
      body: JSON.stringify({ credential: 'forged-token-value' }),
    });
    assert.equal(badSigRes.status, 401);
    assert.equal(badSigRes.headers.get('set-cookie'), null);

    const unverifiedRes = await fetch(`${baseUrl}/api/auth/google`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: baseUrl },
      body: JSON.stringify({ credential: 'unverified-email-token' }),
    });
    assert.equal(unverifiedRes.status, 401);
    assert.equal(unverifiedRes.headers.get('set-cookie'), null);

    // 4. Verified email NOT in ALLOWED_EMAILS -> 403 with exact message "Email ini belum terdaftar"
    const forbiddenRes = await fetch(`${baseUrl}/api/auth/google`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: baseUrl },
      body: JSON.stringify({ credential: 'valid-token-unlisted' }),
    });
    assert.equal(forbiddenRes.status, 403);
    assert.equal(forbiddenRes.headers.get('set-cookie'), null);
    const forbiddenBody = (await forbiddenRes.json()) as { error: string };
    assert.equal(forbiddenBody.error, 'Email ini belum terdaftar');

    // 5. Verified email IN ALLOWED_EMAILS (case-insensitive) -> 200 + HttpOnly Secure SameSite=None cookie
    const loginRes = await fetch(`${baseUrl}/api/auth/google`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: baseUrl },
      body: JSON.stringify({ credential: 'valid-token-alice' }),
    });
    assert.equal(loginRes.status, 200);
    const setCookie = loginRes.headers.get('set-cookie');
    assert.ok(setCookie, 'Cookie sesi harus disetel');
    assert.match(setCookie, new RegExp(`^${SESSION_COOKIE_NAME}=`));
    assert.match(setCookie, /HttpOnly/i);
    assert.match(setCookie, /Secure/i);
    assert.match(setCookie, /Max-Age=600/i);
    assert.match(setCookie, /SameSite=None/i);

    const cookiePair = extractCookiePair(setCookie);
    const loginBody = (await loginRes.json()) as {
      authenticated: boolean;
      user: { email: string };
      csrf_token: string;
    };
    assert.equal(loginBody.authenticated, true);
    assert.equal(loginBody.user.email, 'alice@example.com');
    assert.ok(loginBody.csrf_token.length >= 16);

    // 6. Authenticated GET /api/v1/series succeeds
    const authedGetRes = await fetch(`${baseUrl}/api/v1/series`, {
      headers: { Cookie: cookiePair },
    });
    assert.equal(authedGetRes.status, 200);

    // 7. CSRF protection on mutating /api/v1/* requests
    const missingCsrfRes = await fetch(`${baseUrl}/api/v1/series`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Cookie: cookiePair,
        Origin: baseUrl,
      },
      body: JSON.stringify({ name: 'Blocked Without CSRF' }),
    });
    assert.equal(missingCsrfRes.status, 403);

    const wrongCsrfRes = await fetch(`${baseUrl}/api/v1/series`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Cookie: cookiePair,
        Origin: baseUrl,
        'X-CSRF-Token': 'wrong-token-1234567890',
      },
      body: JSON.stringify({ name: 'Blocked Wrong CSRF' }),
    });
    assert.equal(wrongCsrfRes.status, 403);

    const crossOriginRes = await fetch(`${baseUrl}/api/v1/series`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Cookie: cookiePair,
        Origin: 'https://evil-attacker.example',
        'X-CSRF-Token': loginBody.csrf_token,
      },
      body: JSON.stringify({ name: 'Blocked Cross Origin' }),
    });
    assert.equal(crossOriginRes.status, 403);

    const validMutationRes = await fetch(`${baseUrl}/api/v1/series`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Cookie: cookiePair,
        Origin: baseUrl,
        'X-CSRF-Token': loginBody.csrf_token,
      },
      body: JSON.stringify({ name: 'Valid Authenticated Series' }),
    });
    assert.equal(validMutationRes.status, 201);

    // 8. Logout requires CSRF when authenticated and clears cookie
    const logoutNoCsrfRes = await fetch(`${baseUrl}/api/auth/logout`, {
      method: 'POST',
      headers: { Cookie: cookiePair, Origin: baseUrl },
    });
    assert.equal(logoutNoCsrfRes.status, 403);

    const logoutOkRes = await fetch(`${baseUrl}/api/auth/logout`, {
      method: 'POST',
      headers: {
        Cookie: cookiePair,
        Origin: baseUrl,
        'X-CSRF-Token': loginBody.csrf_token,
      },
    });
    assert.equal(logoutOkRes.status, 200);
    const clearCookie = logoutOkRes.headers.get('set-cookie');
    assert.ok(clearCookie && /Max-Age=0/i.test(clearCookie));

    // 9. Session expiry invalidates existing cookie (401)
    currentNowMs += 601_000;
    const expiredRes = await fetch(`${baseUrl}/api/v1/series`, {
      headers: { Cookie: cookiePair },
    });
    assert.equal(expiredRes.status, 401);

    // Reset clock & verify allowlist removal revokes existing cookie immediately
    currentNowMs -= 601_000;
    env = { ...env, ALLOWED_EMAILS: 'bob@example.com' };
    const revokedEmailRes = await fetch(`${baseUrl}/api/v1/series`, {
      headers: { Cookie: cookiePair },
    });
    assert.equal(revokedEmailRes.status, 401);

    // 10. Fail closed when SESSION_SECRET is empty
    env = {
      GOOGLE_CLIENT_ID: TEST_CLIENT_ID,
      ALLOWED_EMAILS: 'alice@example.com',
      SESSION_SECRET: '',
    };
    const failClosedConfigRes = await fetch(`${baseUrl}/api/auth/config`);
    assert.equal(failClosedConfigRes.status, 200);
    const failClosedConfig = (await failClosedConfigRes.json()) as {
      configured: boolean;
      google_client_id: string | null;
    };
    assert.equal(failClosedConfig.configured, false);
    assert.equal(failClosedConfig.google_client_id, null);

    const failClosedLoginRes = await fetch(`${baseUrl}/api/auth/google`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: baseUrl },
      body: JSON.stringify({ credential: 'valid-token-alice' }),
    });
    assert.equal(failClosedLoginRes.status, 503);

    const failClosedApiRes = await fetch(`${baseUrl}/api/v1/series`, {
      headers: { Cookie: cookiePair },
    });
    assert.equal(failClosedApiRes.status, 401);
  } finally {
    await new Promise<void>((resolve) => server.close(() => resolve()));
  }
});
