import test from 'node:test';
import assert from 'node:assert/strict';
import {
  LibraryApiError,
  classifyHttpFailure,
  classifyInvalidJsonResponse,
  classifyNetworkException,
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
