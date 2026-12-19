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
  serverCode?: string;
}

export class LibraryApiError extends Error {
  readonly status: number;
  readonly code: BackendErrorCode;
  readonly title: string;
  readonly details?: string;
  readonly serverCode?: string;

  constructor(info: BackendFailureInfo) {
    super(info.message);
    this.name = 'LibraryApiError';
    this.status = info.status;
    this.code = info.code;
    this.title = info.title;
    this.details = info.details;
    this.serverCode = info.serverCode;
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
      serverCode,
    };
  }

  if (serverCode === 'DRIVE_NOT_CONFIGURED' || serverCode === 'DRIVE_UNAVAILABLE') {
    return {
      code: 'HTTP_ERROR',
      status,
      title:
        serverCode === 'DRIVE_NOT_CONFIGURED'
          ? 'Integrasi Google Drive belum dikonfigurasi'
          : 'Layanan Google Drive sementara tidak dapat dijangkau',
      message:
        serverCode === 'DRIVE_NOT_CONFIGURED'
          ? 'Integrasi Google Drive belum dikonfigurasi atau file kunci belum dapat dibaca di server.'
          : 'Layanan Google Drive API tidak dapat dijangkau saat ini.',
      serverCode,
    };
  }

  if (serverCode === 'SOCIAL_ACCOUNTS_NOT_CONFIGURED') {
    return {
      code: 'HTTP_ERROR',
      status,
      title: 'Fitur akun sosial media belum dikonfigurasi',
      message:
        'Kunci enkripsi TOKEN_ENCRYPTION_KEY belum diatur atau tidak valid (wajib base64 tepat 32 byte).',
      serverCode,
    };
  }

  if (serverCode === 'INSTAGRAM_NOT_CONFIGURED' || serverCode === 'INSTAGRAM_UNAVAILABLE') {
    return {
      code: 'HTTP_ERROR',
      status,
      title:
        serverCode === 'INSTAGRAM_NOT_CONFIGURED'
          ? 'Integrasi Instagram uji belum dikonfigurasi'
          : 'Layanan Instagram sementara tidak dapat dijangkau',
      message:
        serverCode === 'INSTAGRAM_NOT_CONFIGURED'
          ? 'Integrasi Instagram uji belum dikonfigurasi di server (INSTAGRAM_TEST_ACCOUNT_ID / INSTAGRAM_TEST_ACCESS_TOKEN).'
          : 'Layanan Instagram API tidak dapat dijangkau saat ini.',
      serverCode,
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
      serverCode: serverCode || undefined,
    };
  }

  if (status === 409) {
    let title = 'Konflik versi naskah';
    if (serverCode === 'ASSET_ALREADY_LINKED') {
      title = 'File Drive sudah tertaut ke naskah lain';
    } else if (serverCode === 'PUBLICATION_ALREADY_ACTIVE') {
      title = 'Publikasi sedang diproses';
    } else if (serverCode === 'CONTENT_NOT_READY_TO_PUBLISH') {
      title = 'Naskah belum siap diunggah';
    } else if (serverCode === 'SOCIAL_ACCOUNT_ALREADY_EXISTS') {
      title = 'Akun sosial media sudah terdaftar';
    } else if (serverCode === 'SOCIAL_ACCOUNT_DISABLED') {
      title = 'Akun sosial media nonaktif';
    }
    return {
      code: 'HTTP_ERROR',
      status: 409,
      title,
      message: serverError || 'Naskah ini sudah diubah orang lain',
      details: serverDetails,
      serverCode: serverCode || undefined,
    };
  }

  return {
    code: 'HTTP_ERROR',
    status,
    title: `Permintaan ke server gagal (HTTP ${status})`,
    message: serverError || `Server mengembalikan status HTTP ${status}.`,
    details: serverDetails,
    serverCode: serverCode || undefined,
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

export function formatDriveAssetError(err: unknown, fallbackMessage: string): string {
  if (err instanceof LibraryApiError) {
    if (err.serverCode === 'DRIVE_NOT_CONFIGURED') {
      return 'Integrasi Google Drive belum dikonfigurasi atau file kunci belum dapat dibaca di server. Fitur Pustaka Konten lain tetap dapat digunakan.';
    }
    if (err.serverCode === 'DRIVE_UNAVAILABLE') {
      return 'Layanan Google Drive sementara tidak dapat dijangkau. Coba lagi beberapa saat lagi.';
    }
    if (err.serverCode === 'DRIVE_FILE_OUTSIDE_FOLDER' || err.status === 403) {
      return 'File ini berada di luar folder Google Drive yang diizinkan dan tidak dapat ditautkan.';
    }
    if (err.serverCode === 'ASSET_ALREADY_LINKED') {
      return 'File video ini sudah tertaut ke naskah lain.';
    }
    if (err.serverCode === 'VERSION_CONFLICT' || err.status === 409) {
      return 'Naskah ini sudah diubah orang lain. Muat ulang naskah sebelum menautkan video.';
    }
    if (err.serverCode === 'DRIVE_NON_VIDEO_FILE') {
      return 'Hanya file bertipe video (video/*) yang dapat ditautkan.';
    }
    if (err.serverCode === 'DRIVE_FILE_NOT_FOUND' || err.status === 404) {
      return 'File video Google Drive tidak ditemukan atau sudah dihapus.';
    }
    if (err.message) {
      return err.message;
    }
  }
  return err instanceof Error && err.message ? err.message : fallbackMessage;
}

export function formatSocialAccountError(err: unknown, fallbackMessage: string): string {
  if (err instanceof LibraryApiError) {
    if (err.serverCode === 'SOCIAL_ACCOUNTS_NOT_CONFIGURED') {
      return 'Kunci enkripsi TOKEN_ENCRYPTION_KEY belum dikonfigurasi atau tidak valid (wajib base64 tepat 32 byte).';
    }
    if (err.serverCode === 'INSTAGRAM_ACCOUNT_VALIDATION_FAILED') {
      return err.message || 'Validasi akun Instagram gagal. Periksa ID akun dan token akses.';
    }
    if (err.serverCode === 'SOCIAL_ACCOUNT_ALREADY_EXISTS') {
      return 'Akun Instagram dengan ID tersebut sudah terdaftar.';
    }
    if (err.serverCode === 'SOCIAL_ACCOUNT_DISABLED') {
      return 'Akun sosial media ini sedang dinonaktifkan atau tokennya sudah dihapus.';
    }
    if (err.serverCode === 'SOCIAL_ACCOUNT_NOT_FOUND' || err.status === 404) {
      return 'Akun sosial media tidak ditemukan.';
    }
    if (err.message) {
      return err.message;
    }
  }
  return err instanceof Error && err.message ? err.message : fallbackMessage;
}

export function formatPublicationError(err: unknown, fallbackMessage: string): string {
  if (err instanceof LibraryApiError) {
    if (err.serverCode === 'SOCIAL_ACCOUNTS_NOT_CONFIGURED') {
      return 'Kunci enkripsi TOKEN_ENCRYPTION_KEY belum dikonfigurasi atau tidak valid di server.';
    }
    if (err.serverCode === 'SOCIAL_ACCOUNT_DISABLED') {
      return 'Akun Instagram tujuan sedang dinonaktifkan atau tokennya sudah dihapus.';
    }
    if (err.serverCode === 'SOCIAL_ACCOUNT_NOT_FOUND') {
      return 'Akun Instagram tujuan tidak ditemukan.';
    }
    if (err.serverCode === 'INSTAGRAM_NOT_CONFIGURED') {
      return 'Integrasi Instagram uji belum dikonfigurasi di server. Atur akun dan token uji terlebih dahulu.';
    }
    if (err.serverCode === 'CONTENT_NOT_READY_TO_PUBLISH') {
      return 'Naskah belum berstatus siap_unggah. Pastikan validasi terakhir lolos dan minimal 1 video Drive sudah tertaut.';
    }
    if (err.serverCode === 'PUBLICATION_ALREADY_ACTIVE') {
      return 'Publikasi untuk video ini ke Instagram masih sedang diproses. Tunggu hingga selesai sebelum mengunggah ulang.';
    }
    if (err.serverCode === 'INVALID_ASSET_TYPE') {
      return 'Hanya aset bertipe video (video/*) yang dapat diunggah ke Instagram Reels.';
    }
    if (err.serverCode === 'ASSET_NOT_FOUND' || err.status === 404) {
      return 'Aset video tidak ditemukan pada naskah ini.';
    }
    if (err.message) {
      return err.message;
    }
  }
  return err instanceof Error && err.message ? err.message : fallbackMessage;
}

export function formatFileSizeBytes(bytes: number | null | undefined): string {
  if (bytes === null || bytes === undefined || !Number.isFinite(bytes) || bytes < 0) {
    return '—';
  }
  if (bytes < 1024) {
    return `${bytes} B`;
  }
  const kb = bytes / 1024;
  if (kb < 1024) {
    return `${kb.toFixed(1)} KB`;
  }
  const mb = kb / 1024;
  if (mb < 1024) {
    return `${mb.toFixed(1)} MB`;
  }
  const gb = mb / 1024;
  return `${gb.toFixed(2)} GB`;
}
