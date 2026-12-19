/* ============================================================
 * File      : libraryClient.ts
 * Proyek    : ContentHub
 * Deskripsi : REST Client bertipe OpenAPI v1.1.0 untuk Series, MasterContent, & Validasi Rust DSL
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import type {
  ContentSeries,
  CreatePublicationRequest,
  CreateSocialAccountRequest,
  DashboardSummaryResponse,
  DriveAsset,
  DriveAssetRole,
  DriveFileMetadata,
  LinkedDriveAssetResponse,
  ManagedSocialAccount,
  MasterContent,
  PublicationRecord,
  ValidationRunResult,
} from '../../../apps/web/src/lib/api/openapi.types';
import {
  LibraryApiError,
  classifyHttpFailure,
  classifyInvalidJsonResponse,
  classifyNetworkException,
} from './backendStatus';
import { getCsrfToken, notifyUnauthorizedSession } from './authClient';

export {
  LibraryApiError,
  formatDriveAssetError,
  formatFileSizeBytes,
  formatPublicationError,
  formatSocialAccountError,
  isBackendOutageError,
} from './backendStatus';
export type { BackendErrorCode, BackendFailureInfo } from './backendStatus';

const API_BASE =
  (import.meta.env.VITE_API_BASE_URL as string | undefined)?.replace(/\/+$/, '') || '/api/v1';
const REQUEST_TIMEOUT_MS = 8000;
const MUTATING_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

async function requestJson<T>(path: string, init?: RequestInit): Promise<T> {
  const controller = new AbortController();
  const timeoutId = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);

  const method = (init?.method ?? 'GET').toUpperCase();
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...((init?.headers as Record<string, string> | undefined) ?? {}),
  };

  if (MUTATING_METHODS.has(method)) {
    const csrfToken = getCsrfToken();
    if (csrfToken) {
      headers['X-CSRF-Token'] = csrfToken;
    }
  }

  let response: Response;
  try {
    response = await fetch(`${API_BASE}${path}`, {
      ...init,
      credentials: 'include',
      signal: controller.signal,
      headers,
    });
  } catch (err) {
    throw new LibraryApiError(classifyNetworkException(err));
  } finally {
    clearTimeout(timeoutId);
  }

  const text = await response.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = null;
    }
  }

  if (!response.ok) {
    if (response.status === 401) {
      notifyUnauthorizedSession();
    }
    throw new LibraryApiError(classifyHttpFailure(response.status, parsed, text));
  }

  if (parsed === null || typeof parsed !== 'object') {
    throw new LibraryApiError(classifyInvalidJsonResponse(response.status, text));
  }

  return parsed as T;
}

export async function listSeries(): Promise<ContentSeries[]> {
  const payload = await requestJson<{ data?: ContentSeries[] }>('/series');
  if (!Array.isArray(payload.data)) {
    throw new LibraryApiError(classifyInvalidJsonResponse(200, JSON.stringify(payload)));
  }
  return payload.data;
}

export async function createSeries(input: {
  name: string;
  description?: string;
}): Promise<ContentSeries> {
  return requestJson<ContentSeries>('/series', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function listContents(filters?: {
  seriesId?: string;
  status?: string;
}): Promise<MasterContent[]> {
  const params = new URLSearchParams();
  if (filters?.seriesId) {
    params.set('series_id', filters.seriesId);
  }
  if (filters?.status) {
    params.set('status', filters.status);
  }
  const qs = params.toString();
  const payload = await requestJson<{ data?: MasterContent[] }>(
    qs ? `/contents?${qs}` : '/contents'
  );
  if (!Array.isArray(payload.data)) {
    throw new LibraryApiError(classifyInvalidJsonResponse(200, JSON.stringify(payload)));
  }
  return payload.data;
}

export async function createContent(input: {
  series_id?: string | null;
  title: string;
  content_type: 'education' | 'general' | 'viral';
  hook_type?: string;
  script_dsl: string;
}): Promise<MasterContent> {
  return requestJson<MasterContent>('/contents', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function updateContent(
  id: string,
  input: {
    version: number;
    series_id?: string | null;
    title?: string;
    content_type?: 'education' | 'general' | 'viral';
    hook_type?: string;
    script_dsl?: string;
  }
): Promise<MasterContent> {
  return requestJson<MasterContent>(`/contents/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: JSON.stringify(input),
  });
}

export async function validateContentDsl(
  id: string,
  defaultPlatform: 'tiktok' | 'youtube_shorts' | 'instagram_reels' = 'tiktok',
  version?: number
): Promise<ValidationRunResult> {
  return requestJson<ValidationRunResult>(`/contents/${encodeURIComponent(id)}/validate`, {
    method: 'POST',
    body: JSON.stringify({
      default_platform: defaultPlatform,
      ...(version !== undefined ? { version } : {}),
    }),
  });
}

export async function listContentValidations(id: string): Promise<ValidationRunResult[]> {
  const payload = await requestJson<{ data?: ValidationRunResult[] }>(
    `/contents/${encodeURIComponent(id)}/validations`
  );
  if (!Array.isArray(payload.data)) {
    throw new LibraryApiError(classifyInvalidJsonResponse(200, JSON.stringify(payload)));
  }
  return payload.data;
}

export async function listContentAssets(id: string): Promise<DriveAsset[]> {
  const payload = await requestJson<{ data?: DriveAsset[] }>(
    `/contents/${encodeURIComponent(id)}/assets`
  );
  if (!Array.isArray(payload.data)) {
    throw new LibraryApiError(classifyInvalidJsonResponse(200, JSON.stringify(payload)));
  }
  return payload.data;
}

export async function listDriveVideoFiles(): Promise<DriveFileMetadata[]> {
  const payload = await requestJson<{ data?: DriveFileMetadata[] }>('/drive/files');
  if (!Array.isArray(payload.data)) {
    throw new LibraryApiError(classifyInvalidJsonResponse(200, JSON.stringify(payload)));
  }
  return payload.data;
}

export async function getDashboardSummary(
  workspaceId?: string
): Promise<DashboardSummaryResponse> {
  const qs = workspaceId ? `?workspace_id=${encodeURIComponent(workspaceId)}` : '';
  return requestJson<DashboardSummaryResponse>(`/dashboard/summary${qs}`);
}

export async function linkContentDriveAsset(
  id: string,
  input: {
    drive_file_id: string;
    version: number;
    asset_role?: DriveAssetRole;
  }
): Promise<LinkedDriveAssetResponse> {
  return requestJson<LinkedDriveAssetResponse>(`/contents/${encodeURIComponent(id)}/assets`, {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function createContentPublication(
  contentId: string,
  input: CreatePublicationRequest
): Promise<PublicationRecord> {
  return requestJson<PublicationRecord>(
    `/contents/${encodeURIComponent(contentId)}/publications`,
    {
      method: 'POST',
      body: JSON.stringify(input),
    }
  );
}

export async function getPublicationStatus(publicationId: string): Promise<PublicationRecord> {
  return requestJson<PublicationRecord>(`/publications/${encodeURIComponent(publicationId)}`);
}

export async function listSocialAccounts(): Promise<ManagedSocialAccount[]> {
  const payload = await requestJson<{ data?: ManagedSocialAccount[] }>('/social-accounts');
  if (!Array.isArray(payload.data)) {
    throw new LibraryApiError(classifyInvalidJsonResponse(200, JSON.stringify(payload)));
  }
  return payload.data;
}

export async function createSocialAccount(
  input: CreateSocialAccountRequest
): Promise<ManagedSocialAccount> {
  return requestJson<ManagedSocialAccount>('/social-accounts', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function disableSocialAccount(id: string): Promise<ManagedSocialAccount> {
  return requestJson<ManagedSocialAccount>(`/social-accounts/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}
