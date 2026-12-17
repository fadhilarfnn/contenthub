/* ============================================================
 * File      : authClient.ts
 * Proyek    : ContentHub
 * Deskripsi : Klien autentikasi Google Identity Services & manajemen token CSRF in-memory
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import type {
  AuthConfigResponse,
  AuthSessionResponse,
} from '../../../apps/web/src/lib/api/openapi.types';

let inMemoryCsrfToken: string | null = null;
const unauthorizedListeners = new Set<() => void>();

export function getCsrfToken(): string | null {
  return inMemoryCsrfToken;
}

export function setCsrfToken(token: string | null): void {
  inMemoryCsrfToken = token && token.trim() ? token.trim() : null;
}

export function onUnauthorizedSession(listener: () => void): () => void {
  unauthorizedListeners.add(listener);
  return () => {
    unauthorizedListeners.delete(listener);
  };
}

export function notifyUnauthorizedSession(): void {
  setCsrfToken(null);
  for (const listener of unauthorizedListeners) {
    listener();
  }
}

export class AuthRequestError extends Error {
  readonly status: number;
  readonly code?: string;

  constructor(status: number, message: string, code?: string) {
    super(message);
    this.name = 'AuthRequestError';
    this.status = status;
    this.code = code;
  }
}

async function parseJsonSafe(response: Response): Promise<Record<string, unknown> | null> {
  const text = await response.text();
  if (!text) {
    return null;
  }
  try {
    const parsed = JSON.parse(text);
    return parsed && typeof parsed === 'object' ? (parsed as Record<string, unknown>) : null;
  } catch {
    return null;
  }
}

export async function fetchAuthConfig(): Promise<AuthConfigResponse> {
  const response = await fetch('/api/auth/config', {
    method: 'GET',
    credentials: 'include',
    headers: { Accept: 'application/json' },
  });
  const body = await parseJsonSafe(response);
  if (!response.ok || !body) {
    throw new AuthRequestError(
      response.status,
      typeof body?.error === 'string'
        ? body.error
        : 'Gagal memuat konfigurasi autentikasi dari server.',
      typeof body?.code === 'string' ? body.code : undefined
    );
  }
  return {
    configured: Boolean(body.configured),
    google_client_id:
      typeof body.google_client_id === 'string' && body.google_client_id.trim()
        ? body.google_client_id.trim()
        : null,
  };
}

export async function fetchAuthSession(): Promise<AuthSessionResponse> {
  const response = await fetch('/api/auth/me', {
    method: 'GET',
    credentials: 'include',
    headers: { Accept: 'application/json' },
  });
  const body = await parseJsonSafe(response);
  if (!response.ok || !body) {
    setCsrfToken(null);
    return { authenticated: false, user: null, csrf_token: null };
  }
  const authenticated = Boolean(body.authenticated);
  const csrfToken = typeof body.csrf_token === 'string' ? body.csrf_token : null;
  setCsrfToken(authenticated ? csrfToken : null);
  return {
    authenticated,
    user:
      authenticated && body.user && typeof body.user === 'object'
        ? (body.user as AuthSessionResponse['user'])
        : null,
    csrf_token: authenticated ? csrfToken : null,
  };
}

export async function signInWithGoogleCredential(credential: string): Promise<AuthSessionResponse> {
  const response = await fetch('/api/auth/google', {
    method: 'POST',
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
    },
    body: JSON.stringify({ credential }),
  });
  const body = await parseJsonSafe(response);
  if (!response.ok || !body) {
    setCsrfToken(null);
    throw new AuthRequestError(
      response.status,
      typeof body?.error === 'string'
        ? body.error
        : `Login Google gagal (HTTP ${response.status}).`,
      typeof body?.code === 'string' ? body.code : undefined
    );
  }

  const csrfToken = typeof body.csrf_token === 'string' ? body.csrf_token : null;
  setCsrfToken(csrfToken);
  return {
    authenticated: Boolean(body.authenticated),
    user: (body.user as AuthSessionResponse['user']) ?? null,
    csrf_token: csrfToken,
  };
}

export async function logoutSession(): Promise<void> {
  const csrfToken = getCsrfToken();
  const headers: Record<string, string> = {
    Accept: 'application/json',
  };
  if (csrfToken) {
    headers['X-CSRF-Token'] = csrfToken;
  }

  const response = await fetch('/api/auth/logout', {
    method: 'POST',
    credentials: 'include',
    headers,
  });

  if (!response.ok) {
    const body = await parseJsonSafe(response);
    throw new AuthRequestError(
      response.status,
      typeof body?.error === 'string' ? body.error : 'Gagal keluar dari sesi.',
      typeof body?.code === 'string' ? body.code : undefined
    );
  }

  setCsrfToken(null);
}
