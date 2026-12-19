import test from 'node:test';
import assert from 'node:assert/strict';
import {
  LibraryApiError,
  classifyHttpFailure,
  classifyInvalidJsonResponse,
  classifyNetworkException,
  formatDriveAssetError,
  formatFileSizeBytes,
  formatPublicationError,
  formatSocialAccountError,
  isBackendOutageError,
} from './backendStatus';

test('classifies proxy 503 API_UNREACHABLE clearly', () => {
  const info = classifyHttpFailure(
    503,
    {
      code: 'API_UNREACHABLE',
      error: 'Server backend Express tidak merespons.',
      details: 'connect ECONNREFUSED 127.0.0.1:3000',
    },
    '{"code":"API_UNREACHABLE"}'
  );
  assert.equal(info.code, 'API_UNREACHABLE');
  assert.equal(info.status, 503);
  assert.match(info.title, /API Express/i);
  assert.equal(isBackendOutageError(new LibraryApiError(info)), true);
});

test('classifies 503 DATABASE_UNAVAILABLE distinctly from API outage', () => {
  const info = classifyHttpFailure(
    503,
    {
      code: 'DATABASE_UNAVAILABLE',
      error: 'Database PostgreSQL tidak dapat dijangkau. Pastikan layanan PostgreSQL aktif.',
    },
    '{"code":"DATABASE_UNAVAILABLE"}'
  );
  assert.equal(info.code, 'DATABASE_UNAVAILABLE');
  assert.match(info.title, /PostgreSQL/i);
  assert.equal(isBackendOutageError(new LibraryApiError(info)), true);
});

test('treats empty HTTP 500 proxy response as API_UNREACHABLE', () => {
  const info = classifyHttpFailure(500, null, '');
  assert.equal(info.code, 'API_UNREACHABLE');
  assert.equal(isBackendOutageError(new LibraryApiError(info)), true);
});

test('classifies HTML fallback on /api/v1 as API_UNREACHABLE instead of crashing', () => {
  const info = classifyInvalidJsonResponse(200, '<!doctype html><html><body>SPA</body></html>');
  assert.equal(info.code, 'API_UNREACHABLE');
  assert.match(info.message, /HTML/);
});

test('classifies AbortError as TIMEOUT outage', () => {
  const abortErr = new Error('The operation was aborted');
  abortErr.name = 'AbortError';
  const info = classifyNetworkException(abortErr);
  assert.equal(info.code, 'TIMEOUT');
  assert.equal(isBackendOutageError(new LibraryApiError(info)), true);
});

test('does not classify HTTP 400 validation error as backend outage', () => {
  const info = classifyHttpFailure(400, { error: 'Judul minimal 3 karakter' }, '{}');
  assert.equal(info.code, 'HTTP_ERROR');
  assert.equal(isBackendOutageError(new LibraryApiError(info)), false);
});

test('classifies HTTP 409 conflict clearly without treating it as backend outage', () => {
  const info = classifyHttpFailure(
    409,
    { code: 'VERSION_CONFLICT', error: 'Naskah ini sudah diubah orang lain' },
    '{"code":"VERSION_CONFLICT"}'
  );
  assert.equal(info.status, 409);
  assert.equal(info.code, 'HTTP_ERROR');
  assert.equal(info.message, 'Naskah ini sudah diubah orang lain');
  assert.equal(isBackendOutageError(new LibraryApiError(info)), false);
});

test('classifies 503 DRIVE_NOT_CONFIGURED distinctly from API outage with clear Indonesian message', () => {
  const info = classifyHttpFailure(
    503,
    { code: 'DRIVE_NOT_CONFIGURED', error: 'Drive env missing' },
    '{"code":"DRIVE_NOT_CONFIGURED"}'
  );
  const err = new LibraryApiError(info);
  assert.equal(info.code, 'HTTP_ERROR');
  assert.equal(info.serverCode, 'DRIVE_NOT_CONFIGURED');
  assert.equal(isBackendOutageError(err), false);
  assert.match(formatDriveAssetError(err, 'fallback'), /belum dikonfigurasi/i);
});

test('formats Google Drive asset errors clearly in Indonesian', () => {
  const outsideErr = new LibraryApiError(
    classifyHttpFailure(403, { code: 'DRIVE_FILE_OUTSIDE_FOLDER', error: 'outside' }, '{}')
  );
  assert.match(formatDriveAssetError(outsideErr, 'fallback'), /di luar folder/i);

  const versionErr = new LibraryApiError(
    classifyHttpFailure(409, { code: 'VERSION_CONFLICT', error: 'conflict' }, '{}')
  );
  assert.match(formatDriveAssetError(versionErr, 'fallback'), /sudah diubah orang lain/i);

  const linkedErr = new LibraryApiError(
    classifyHttpFailure(409, { code: 'ASSET_ALREADY_LINKED', error: 'linked' }, '{}')
  );
  assert.match(formatDriveAssetError(linkedErr, 'fallback'), /tertaut ke naskah lain/i);

  const nonVideoErr = new LibraryApiError(
    classifyHttpFailure(400, { code: 'DRIVE_NON_VIDEO_FILE', error: 'non-video' }, '{}')
  );
  assert.match(formatDriveAssetError(nonVideoErr, 'fallback'), /video\/\*/i);
});

test('formatFileSizeBytes formats null, bytes, KB, MB, and GB cleanly', () => {
  assert.equal(formatFileSizeBytes(null), '—');
  assert.equal(formatFileSizeBytes(512), '512 B');
  assert.equal(formatFileSizeBytes(2048), '2.0 KB');
  assert.equal(formatFileSizeBytes(5 * 1024 * 1024), '5.0 MB');
  assert.equal(formatFileSizeBytes(2 * 1024 * 1024 * 1024), '2.00 GB');
});

test('classifies Instagram publication errors distinctly from global backend outage', () => {
  const notCfgInfo = classifyHttpFailure(
    503,
    { code: 'INSTAGRAM_NOT_CONFIGURED', error: 'missing env' },
    '{"code":"INSTAGRAM_NOT_CONFIGURED"}'
  );
  const notCfgErr = new LibraryApiError(notCfgInfo);
  assert.equal(notCfgInfo.code, 'HTTP_ERROR');
  assert.equal(notCfgInfo.serverCode, 'INSTAGRAM_NOT_CONFIGURED');
  assert.equal(isBackendOutageError(notCfgErr), false);
  assert.match(formatPublicationError(notCfgErr, 'fallback'), /belum dikonfigurasi/i);

  const notReadyErr = new LibraryApiError(
    classifyHttpFailure(
      409,
      { code: 'CONTENT_NOT_READY_TO_PUBLISH', error: 'not ready' },
      '{}'
    )
  );
  assert.equal(isBackendOutageError(notReadyErr), false);
  assert.match(formatPublicationError(notReadyErr, 'fallback'), /siap_unggah/i);

  const activeErr = new LibraryApiError(
    classifyHttpFailure(
      409,
      { code: 'PUBLICATION_ALREADY_ACTIVE', error: 'already active' },
      '{}'
    )
  );
  assert.equal(isBackendOutageError(activeErr), false);
  assert.match(formatPublicationError(activeErr, 'fallback'), /masih sedang diproses/i);
});

test('classifies social account errors distinctly from global backend outage', () => {
  const notCfgInfo = classifyHttpFailure(
    503,
    { code: 'SOCIAL_ACCOUNTS_NOT_CONFIGURED', error: 'missing key' },
    '{"code":"SOCIAL_ACCOUNTS_NOT_CONFIGURED"}'
  );
  const notCfgErr = new LibraryApiError(notCfgInfo);
  assert.equal(notCfgInfo.code, 'HTTP_ERROR');
  assert.equal(notCfgInfo.serverCode, 'SOCIAL_ACCOUNTS_NOT_CONFIGURED');
  assert.equal(isBackendOutageError(notCfgErr), false);
  assert.match(formatSocialAccountError(notCfgErr, 'fallback'), /TOKEN_ENCRYPTION_KEY/i);

  const disabledErr = new LibraryApiError(
    classifyHttpFailure(409, { code: 'SOCIAL_ACCOUNT_DISABLED', error: 'disabled' }, '{}')
  );
  assert.equal(isBackendOutageError(disabledErr), false);
  assert.match(formatSocialAccountError(disabledErr, 'fallback'), /dinonaktifkan/i);
  assert.match(formatPublicationError(disabledErr, 'fallback'), /dinonaktifkan/i);

  const dupErr = new LibraryApiError(
    classifyHttpFailure(409, { code: 'SOCIAL_ACCOUNT_ALREADY_EXISTS', error: 'dup' }, '{}')
  );
  assert.equal(isBackendOutageError(dupErr), false);
  assert.match(formatSocialAccountError(dupErr, 'fallback'), /sudah terdaftar/i);
});
