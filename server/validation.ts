/* ============================================================
 * File      : validation.ts
 * Proyek    : ContentHub (server)
 * Deskripsi : Validasi input murni & error domain sesuai kontrak OpenAPI v1.1.0
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import type { ContentStatus } from '../apps/web/src/lib/api/openapi.types.ts';

export const DEFAULT_WORKSPACE_ID = '00000000-0000-0000-0000-000000000001';

export type ContentType = 'education' | 'general' | 'viral';
export type SafeZonePlatform = 'tiktok' | 'youtube_shorts' | 'instagram_reels';

const UUID_PATTERN =
  /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;

const ALLOWED_CONTENT_TYPES = new Set<ContentType>(['education', 'general', 'viral']);
const ALLOWED_PLATFORMS = new Set<SafeZonePlatform>([
  'tiktok',
  'youtube_shorts',
  'instagram_reels',
]);
const ALLOWED_STATUSES = new Set<ContentStatus>([
  'idea',
  'drafting_dsl',
  'validation_passed',
  'production',
  'ui_check',
  'scheduled',
  'published',
  'analyzed',
  'failed',
]);

export class InvalidInputError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'InvalidInputError';
  }
}

export class NotFoundError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'NotFoundError';
  }
}

export class ConflictError extends Error {
  constructor(message = 'Naskah ini sudah diubah orang lain') {
    super(message);
    this.name = 'ConflictError';
  }
}

export class DatabaseUnavailableError extends Error {
  readonly details?: string;

  constructor(message: string, details?: string) {
    super(message);
    this.name = 'DatabaseUnavailableError';
    this.details = details;
  }
}

export interface CreateSeriesInput {
  workspace_id: string;
  name: string;
  description: string;
}

export interface CreateContentInput {
  workspace_id: string;
  series_id: string | null;
  parent_content_id: string | null;
  title: string;
  content_type: ContentType;
  hook_type: string | null;
  script_dsl: string;
}

export interface UpdateContentInput {
  version: number;
  has_series_id: boolean;
  series_id: string | null;
  title?: string;
  content_type?: ContentType;
  has_hook_type: boolean;
  hook_type: string | null;
  script_dsl?: string;
  status?: ContentStatus;
}

export interface ValidateContentInput {
  default_platform: SafeZonePlatform;
  version?: number;
}

export function isValidUuid(value: string): boolean {
  return UUID_PATTERN.test(value.trim());
}

export function resolveWorkspaceId(raw?: unknown): string {
  if (raw === undefined || raw === null || raw === '') {
    return DEFAULT_WORKSPACE_ID;
  }
  if (typeof raw !== 'string') {
    throw new InvalidInputError('workspace_id harus berformat UUID yang valid');
  }
  const trimmed = raw.trim();
  if (!trimmed) {
    return DEFAULT_WORKSPACE_ID;
  }
  if (!isValidUuid(trimmed)) {
    throw new InvalidInputError('workspace_id harus berformat UUID yang valid');
  }
  return trimmed;
}

export function validateContentType(raw?: unknown): ContentType {
  if (raw === undefined || raw === null || raw === '') {
    return 'education';
  }
  if (typeof raw !== 'string') {
    throw new InvalidInputError('content_type harus education, general, atau viral');
  }
  const normalized = raw.trim().toLowerCase() as ContentType;
  if (!ALLOWED_CONTENT_TYPES.has(normalized)) {
    throw new InvalidInputError('content_type harus education, general, atau viral');
  }
  return normalized;
}

export function validateStatus(raw: unknown): ContentStatus {
  if (typeof raw !== 'string') {
    throw new InvalidInputError('status konten tidak valid');
  }
  const normalized = raw.trim().toLowerCase() as ContentStatus;
  if (!ALLOWED_STATUSES.has(normalized)) {
    throw new InvalidInputError('status konten tidak valid');
  }
  return normalized;
}

export function validatePlatform(raw?: unknown): SafeZonePlatform {
  if (raw === undefined || raw === null || raw === '') {
    return 'tiktok';
  }
  if (typeof raw !== 'string') {
    throw new InvalidInputError(
      'default_platform harus tiktok, youtube_shorts, atau instagram_reels'
    );
  }
  const normalized = raw.trim().toLowerCase() as SafeZonePlatform;
  if (!ALLOWED_PLATFORMS.has(normalized)) {
    throw new InvalidInputError(
      'default_platform harus tiktok, youtube_shorts, atau instagram_reels'
    );
  }
  return normalized;
}

export function validateVersionNumber(raw: unknown): number {
  if (typeof raw !== 'number' || !Number.isInteger(raw) || raw < 1 || raw > 2_147_483_647) {
    throw new InvalidInputError('version wajib berupa bilangan bulat >= 1');
  }
  return raw;
}

export function parseValidateContentInput(body: unknown): ValidateContentInput {
  if (body === undefined || body === null) {
    return { default_platform: 'tiktok' };
  }
  const obj = asPlainObject(body);
  const allowedKeys = new Set(['default_platform', 'version']);
  for (const key of Object.keys(obj)) {
    if (!allowedKeys.has(key)) {
      throw new InvalidInputError(`Field tidak dikenal pada permintaan: ${key}`);
    }
  }
  const result: ValidateContentInput = {
    default_platform: validatePlatform(obj.default_platform),
  };
  if (obj.version !== undefined) {
    result.version = validateVersionNumber(obj.version);
  }
  return result;
}

function asPlainObject(body: unknown): Record<string, unknown> {
  if (!body || typeof body !== 'object' || Array.isArray(body)) {
    throw new InvalidInputError('Format JSON permintaan tidak valid');
  }
  return body as Record<string, unknown>;
}

function parseOptionalUuid(value: unknown, fieldName: string): string | null {
  if (value === undefined || value === null) {
    return null;
  }
  if (typeof value !== 'string') {
    throw new InvalidInputError(`${fieldName} tidak valid`);
  }
  const trimmed = value.trim();
  if (!trimmed) {
    return null;
  }
  if (!isValidUuid(trimmed)) {
    throw new InvalidInputError(`${fieldName} tidak valid`);
  }
  return trimmed;
}

export function parseCreateSeriesInput(body: unknown): CreateSeriesInput {
  const obj = asPlainObject(body);
  const allowedKeys = new Set(['workspace_id', 'name', 'description']);
  for (const key of Object.keys(obj)) {
    if (!allowedKeys.has(key)) {
      throw new InvalidInputError(`Field tidak dikenal pada permintaan: ${key}`);
    }
  }

  if (typeof obj.name !== 'string') {
    throw new InvalidInputError('nama seri harus 2–150 karakter');
  }
  const name = obj.name.trim();
  if (name.length < 2 || name.length > 150) {
    throw new InvalidInputError('nama seri harus 2–150 karakter');
  }

  let description = '';
  if (obj.description !== undefined && obj.description !== null) {
    if (typeof obj.description !== 'string') {
      throw new InvalidInputError('description harus berupa teks');
    }
    description = obj.description.trim();
  }

  return {
    workspace_id: resolveWorkspaceId(obj.workspace_id),
    name,
    description,
  };
}

export function parseCreateContentInput(body: unknown): CreateContentInput {
  const obj = asPlainObject(body);
  const allowedKeys = new Set([
    'workspace_id',
    'series_id',
    'parent_content_id',
    'title',
    'content_type',
    'hook_type',
    'script_dsl',
  ]);
  for (const key of Object.keys(obj)) {
    if (!allowedKeys.has(key)) {
      throw new InvalidInputError(`Field tidak dikenal pada permintaan: ${key}`);
    }
  }

  if (typeof obj.title !== 'string') {
    throw new InvalidInputError('judul konten harus 3–200 karakter');
  }
  const title = obj.title.trim();
  if (title.length < 3 || title.length > 200) {
    throw new InvalidInputError('judul konten harus 3–200 karakter');
  }

  let hookType: string | null = null;
  if (obj.hook_type !== undefined && obj.hook_type !== null) {
    if (typeof obj.hook_type !== 'string') {
      throw new InvalidInputError('hook_type harus berupa teks');
    }
    const trimmed = obj.hook_type.trim();
    hookType = trimmed ? trimmed : null;
  }

  let scriptDsl = '';
  if (obj.script_dsl !== undefined && obj.script_dsl !== null) {
    if (typeof obj.script_dsl !== 'string') {
      throw new InvalidInputError('script_dsl harus berupa teks');
    }
    scriptDsl = obj.script_dsl;
  }

  return {
    workspace_id: resolveWorkspaceId(obj.workspace_id),
    series_id: parseOptionalUuid(obj.series_id, 'series_id'),
    parent_content_id: parseOptionalUuid(obj.parent_content_id, 'parent_content_id'),
    title,
    content_type: validateContentType(obj.content_type),
    hook_type: hookType,
    script_dsl: scriptDsl,
  };
}

export function parseUpdateContentInput(body: unknown): UpdateContentInput {
  const obj = asPlainObject(body);
  const allowedKeys = new Set([
    'version',
    'series_id',
    'title',
    'content_type',
    'hook_type',
    'script_dsl',
    'status',
  ]);
  for (const key of Object.keys(obj)) {
    if (!allowedKeys.has(key)) {
      throw new InvalidInputError(`Field tidak dikenal pada permintaan: ${key}`);
    }
  }

  const version = validateVersionNumber(obj.version);

  const result: UpdateContentInput = {
    version,
    has_series_id: Object.prototype.hasOwnProperty.call(obj, 'series_id'),
    series_id: null,
    has_hook_type: Object.prototype.hasOwnProperty.call(obj, 'hook_type'),
    hook_type: null,
  };

  if (result.has_series_id) {
    result.series_id = parseOptionalUuid(obj.series_id, 'series_id');
  }

  if (obj.title !== undefined) {
    if (typeof obj.title !== 'string') {
      throw new InvalidInputError('judul konten harus 3–200 karakter');
    }
    const trimmed = obj.title.trim();
    if (trimmed.length < 3 || trimmed.length > 200) {
      throw new InvalidInputError('judul konten harus 3–200 karakter');
    }
    result.title = trimmed;
  }

  if (obj.content_type !== undefined) {
    result.content_type = validateContentType(obj.content_type);
  }

  if (result.has_hook_type) {
    if (obj.hook_type === null) {
      result.hook_type = null;
    } else if (typeof obj.hook_type === 'string') {
      const trimmed = obj.hook_type.trim();
      result.hook_type = trimmed ? trimmed : null;
    } else {
      throw new InvalidInputError('hook_type harus berupa teks');
    }
  }

  if (obj.script_dsl !== undefined) {
    if (typeof obj.script_dsl !== 'string') {
      throw new InvalidInputError('script_dsl harus berupa teks');
    }
    result.script_dsl = obj.script_dsl;
  }

  if (obj.status !== undefined) {
    result.status = validateStatus(obj.status);
  }

  return result;
}
