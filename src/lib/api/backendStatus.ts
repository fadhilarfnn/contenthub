/* ============================================================
 * File      : backendStatus.ts
 * Proyek    : ContentHub
 * Deskripsi : Klasifikasi error koneksi API Go & PostgreSQL (pure logic untuk UI & unit test)
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

export type BackendErrorCode =
  | 'API_UNREACHABLE'
  | 'DATABASE_UNAVAILABLE'
  | 'TIMEOUT'
  | 'NETWORK_ERROR'
  | 'INVALID_RESPONSE'
  | 'HTTP_ERROR';

export interface BackendFailureInfo {
  code: BackendErrorCode;
  status: number;
  title: string;
  message: string;
  details?: string;
}

export class LibraryApiError extends Error {
  readonly status: number;
  readonly code: BackendErrorCode;
  readonly title: string;
  readonly details?: string;

  constructor(info: BackendFailureInfo) {
    super(info.message);
    this.name = 'LibraryApiError';
    this.status = info.status;
    this.code = info.code;
    this.title = info.title;
    this.details = info.details;
  }
}

export function classifyHttpFailure(
  status: number,
  parsedBody: unknown,
  rawText: string
): BackendFailureInfo {
  const bodyObj =
    parsedBody && typeof parsedBody === 'object'
      ? (parsedBody as Record<string, unknown>)
      : null;
  const serverCode = typeof bodyObj?.code === 'string' ? bodyObj.code : '';
  const serverError = typeof bodyObj?.error === 'string' ? bodyObj.error : '';
  const serverDetails = typeof bodyObj?.details === 'string' ? bodyObj.details : undefined;

  if (serverCode === 'DATABASE_UNAVAILABLE') {
    return {
      code: 'DATABASE_UNAVAILABLE',
      status,
      title: 'Database PostgreSQL (DATABASE_URL) tidak dapat dijangkau',
      message:
        serverError ||
        'Server Express aktif, tetapi koneksi ke PostgreSQL online gagal. Pastikan variabel lingkungan DATABASE_URL sudah diatur dan server PostgreSQL dapat diakses.',
      details: serverDetails,
    };
  }

  if (
    serverCode === 'API_UNREACHABLE' ||
    status === 502 ||
    status === 503 ||
    status === 504 ||
    (status === 500 && rawText.trim() === '')
  ) {
    return {
      code: 'API_UNREACHABLE',
      status,
      title: 'Server API Express (/api/v1) tidak aktif atau tidak dapat dijangkau',
      message:
        serverError ||
        'Server backend Express tidak merespons. Halaman web tetap dapat dibuka, tetapi data Pustaka Konten (Series & Naskah di PostgreSQL) sementara tidak tersedia.',
      details: serverDetails,
    };
  }

  if (status === 409) {
    return {
      code: 'HTTP_ERROR',
      status: 409,
      title: 'Konflik versi naskah',
      message: serverError || 'Naskah ini sudah diubah orang lain',
      details: serverDetails,
    };
  }

  return {
    code: 'HTTP_ERROR',
    status,
    title: `Permintaan ke server gagal (HTTP ${status})`,
    message: serverError || `Server mengembalikan status HTTP ${status}.`,
    details: serverDetails,
  };
}

export function classifyInvalidJsonResponse(status: number, rawText: string): BackendFailureInfo {
  const looksLikeHtml = /^\s*</.test(rawText);
  return {
    code: looksLikeHtml ? 'API_UNREACHABLE' : 'INVALID_RESPONSE',
    status,
    title: looksLikeHtml
      ? 'Endpoint API Express (/api/v1) tidak terhubung'
      : 'Respons server bukan JSON yang valid',
    message: looksLikeHtml
      ? 'Permintaan ke /api/v1 mengembalikan halaman HTML, bukan respons JSON dari server Express. Pastikan aplikasi dijalankan lewat npm run dev (server.ts).'
      : 'Respons dari server backend tidak sesuai format kontrak OpenAPI JSON.',
  };
}

export function classifyNetworkException(err: unknown): BackendFailureInfo {
  if (err instanceof LibraryApiError) {
    return {
      code: err.code,
      status: err.status,
      title: err.title,
      message: err.message,
      details: err.details,
    };
  }

  if (err instanceof Error && err.name === 'AbortError') {
    return {
      code: 'TIMEOUT',
      status: 0,
      title: 'Koneksi ke server API atau PostgreSQL habis waktu (timeout)',
      message:
        'Server Express atau PostgreSQL online (DATABASE_URL) tidak merespons dalam batas waktu. Periksa koneksi database Anda.',
    };
  }

  const rawMsg = err instanceof Error ? err.message : String(err);
  return {
    code: 'NETWORK_ERROR',
    status: 0,
    title: 'Gagal terhubung ke server backend',
    message:
      'Browser tidak dapat menghubungi endpoint /api/v1 pada port 3000. Pastikan server Express sedang berjalan.',
    details: rawMsg,
  };
}

export function isBackendOutageError(err: unknown): boolean {
  if (!(err instanceof LibraryApiError)) {
    return false;
  }
  return (
    err.code === 'API_UNREACHABLE' ||
    err.code === 'DATABASE_UNAVAILABLE' ||
    err.code === 'TIMEOUT' ||
    err.code === 'NETWORK_ERROR'
  );
}
