/* ============================================================
 * File      : app.test.ts
 * Proyek    : ContentHub (server)
 * Deskripsi : Unit test deterministik untuk server WASM DSL, koneksi DB, & seluruh endpoint OpenAPI Express
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import type { AddressInfo } from 'node:net';
import test from 'node:test';
import type {
  ContentSeries,
  MasterContent,
  ValidationRunResult,
} from '../apps/web/src/lib/api/openapi.types.ts';
import { createApiApp } from './app.ts';
import { createAuthController } from './auth.ts';
import { buildPoolConfig, sanitizeDbErrorDetails, type DatabaseManager } from './db.ts';
import { createWasmDslValidator, type ServerValidationReport } from './dslWasm.ts';
import { PostgresLibraryRepository, type LibraryRepository } from './repository.ts';
import {
  ConflictError,
  DatabaseUnavailableError,
  InvalidInputError,
  NotFoundError,
  isValidUuid,
  type CreateContentInput,
  type CreateSeriesInput,
  type UpdateContentInput,
} from './validation.ts';

const COMPLIANT_EDUCATION_SCRIPT = `[HOOK 0.0-3.0s]
visual: Close-up diagram antrean paket data memerah
verbal: Kenapa server API tiba-tiba lambat saat trafik naik?
context: Rahasianya ada di ukuran connection pool database.

[KONSEP_INTI 3.0-12.0s]
Connection pool membatasi jumlah koneksi aktif ke PostgreSQL agar CPU database tidak habis oleh context switching.

[ANALOGI 12.0-22.0s]
Bayangkan kasir minimarket: membuka 200 meja kasir di toko sempit justru membuat antrean macet dibanding 8 kasir cepat yang teratur.

[NARASI 22.0-35.0s]
Gunakan rumus jumlah core CPU dikali dua ditambah satu spindle efektif untuk menentukan batas koneksi optimal pada pool aplikasi Anda.

[VISUAL_TEXT 22.0-35.0s]
Rumus Pool: (2 x Core CPU) + 1

[VISUAL_CUE 22.0-35.0s]
Tampilkan highlight hijau dan panah fokus pada grafik throughput di titik 17 koneksi.

[RECAP/CTA 35.0-42.0s]
Simpan rumus pool ini dan tulis ukuran pool produksi Anda di kolom komentar.`;

const NON_COMPLIANT_EDUCATION_SCRIPT = `[HOOK 0.0-3.0s]
Sebelum kita mulai jangan lupa tekan tombol ikuti dulu ya teman-teman!

[KONSEP_INTI 3.0-12.0s]
Indeks B-Tree mempercepat pencarian baris pada tabel besar dalam kompleksitas logaritmik.

[NARASI 12.0-24.0s]
Indeks B-Tree menjaga kunci tetap terurut pada struktur pohon berimbang sehingga mesin database tidak perlu memindai seluruh halaman tabel satu per satu.

[VISUAL_TEXT 12.0-24.0s]
Indeks B-Tree menjaga kunci tetap terurut pada struktur pohon berimbang sehingga mesin database tidak perlu memindai seluruh halaman tabel satu per satu.

[VISUAL_CUE 30.0-36.0s]
Tampilkan cuplikan layar terminal berjalan biasa.`;

class InMemoryLibraryRepository implements LibraryRepository {
  private readonly series = new Map<string, ContentSeries>();
  private readonly contents = new Map<string, MasterContent>();
  private readonly validations = new Map<string, ValidationRunResult[]>();
  failWithDbUnavailable = false;

  private ensureAvailable(): void {
    if (this.failWithDbUnavailable) {
      throw new DatabaseUnavailableError(
        'Variabel lingkungan DATABASE_URL belum diatur.',
        'DATABASE_URL missing'
      );
    }
  }

  async ping(): Promise<void> {
    this.ensureAvailable();
  }

  async listSeries(workspaceId: string): Promise<ContentSeries[]> {
    this.ensureAvailable();
    return [...this.series.values()].filter((s) => s.workspace_id === workspaceId);
  }

  async createSeries(input: CreateSeriesInput): Promise<ContentSeries> {
    this.ensureAvailable();
    const item: ContentSeries = {
      id: crypto.randomUUID(),
      workspace_id: input.workspace_id,
      name: input.name,
      ...(input.description ? { description: input.description } : {}),
      created_at: new Date().toISOString(),
    };
    this.series.set(item.id, item);
    return item;
  }

  async listContents(
    workspaceId: string,
    seriesId?: string,
    status?: string
  ): Promise<MasterContent[]> {
    this.ensureAvailable();
    return [...this.contents.values()].filter((item) => {
      if (item.workspace_id !== workspaceId) return false;
      if (seriesId && item.series_id !== seriesId) return false;
      if (status && item.status !== status) return false;
      return true;
    });
  }

  async getContent(id: string): Promise<MasterContent> {
    this.ensureAvailable();
    if (!isValidUuid(id)) {
      throw new InvalidInputError('id konten tidak valid');
    }
    const found = this.contents.get(id);
    if (!found) {
      throw new NotFoundError('Naskah konten tidak ditemukan');
    }
    return found;
  }

  async createContent(input: CreateContentInput): Promise<MasterContent> {
    this.ensureAvailable();
    const now = new Date().toISOString();
    const seriesName = input.series_id ? this.series.get(input.series_id)?.name ?? null : null;
    const item: MasterContent = {
      id: crypto.randomUUID(),
      workspace_id: input.workspace_id,
      series_id: input.series_id,
      ...(seriesName ? { series_name: seriesName } : {}),
      parent_content_id: input.parent_content_id,
      title: input.title,
      content_type: input.content_type,
      hook_type: input.hook_type,
      script_dsl: input.script_dsl,
      status: input.script_dsl.trim() ? 'drafting_dsl' : 'idea',
      version: 1,
      drive_folder_id: null,
      created_at: now,
      updated_at: now,
    };
    this.contents.set(item.id, item);
    return item;
  }

  async updateContent(id: string, input: UpdateContentInput): Promise<MasterContent> {
    this.ensureAvailable();
    const current = await this.getContent(id);
    if (current.version !== input.version) {
      throw new ConflictError('Naskah ini sudah diubah orang lain');
    }
    const nextSeriesId = input.has_series_id ? input.series_id : current.series_id;
    const seriesName = nextSeriesId ? this.series.get(nextSeriesId)?.name ?? null : null;
    const nextContentType = input.content_type ?? current.content_type;
    const nextScriptDsl = input.script_dsl ?? current.script_dsl;
    const validationInputsChanged =
      nextScriptDsl !== current.script_dsl || nextContentType !== current.content_type;
    const next: MasterContent = {
      ...current,
      series_id: nextSeriesId,
      series_name: seriesName,
      title: input.title ?? current.title,
      content_type: nextContentType,
      hook_type: input.has_hook_type ? input.hook_type : current.hook_type,
      script_dsl: nextScriptDsl,
      status:
        input.status ??
        (validationInputsChanged && current.status === 'validation_passed'
          ? 'drafting_dsl'
          : current.status),
      version: current.version + 1,
      latest_validation_score: validationInputsChanged
        ? null
        : (current.latest_validation_score ?? null),
      latest_validation_passed: validationInputsChanged
        ? null
        : (current.latest_validation_passed ?? null),
      updated_at: new Date().toISOString(),
    };
    this.contents.set(id, next);
    return next;
  }

  async saveValidationRun(
    contentId: string,
    report: ServerValidationReport,
    expectedVersion: number
  ): Promise<ValidationRunResult> {
    this.ensureAvailable();
    const current = await this.getContent(contentId);
    if (current.version !== expectedVersion) {
      throw new ConflictError('Naskah ini sudah diubah orang lain');
    }
    const run: ValidationRunResult = {
      id: crypto.randomUUID(),
      master_content_id: contentId,
      validator_type: 'dsl',
      ruleset_version: report.ruleset_version,
      score: report.score,
      passed: report.passed,
      hard_failure_count: report.hard_failure_count,
      guideline_count: report.guideline_count,
      evaluated_rule_count: report.evaluated_rule_count,
      parse_diagnostics: report.parse_diagnostics,
      issues: report.issues,
      created_at: new Date().toISOString(),
    };
    const list = this.validations.get(contentId) ?? [];
    list.unshift(run);
    this.validations.set(contentId, list);
    this.contents.set(contentId, {
      ...current,
      status: report.passed ? 'validation_passed' : 'drafting_dsl',
      latest_validation_score: report.score,
      latest_validation_passed: report.passed,
      updated_at: new Date().toISOString(),
    });
    return run;
  }

  async listValidationRuns(contentId: string): Promise<ValidationRunResult[]> {
    this.ensureAvailable();
    if (!isValidUuid(contentId)) {
      throw new InvalidInputError('id konten tidak valid');
    }
    return this.validations.get(contentId) ?? [];
  }
}

test('server WASM validator evaluates rules from contracts/dsl-rules accurately', () => {
  const validator = createWasmDslValidator();

  const passReport = validator.validateScript(COMPLIANT_EDUCATION_SCRIPT, 'education', 'tiktok');
  assert.equal(passReport.passed, true);
  assert.equal(passReport.score, 100);
  assert.equal(passReport.issues.length, 0);

  const failReport = validator.validateScript(
    NON_COMPLIANT_EDUCATION_SCRIPT,
    'education',
    'tiktok'
  );
  assert.equal(failReport.passed, false);
  assert.ok(failReport.hard_failure_count >= 1);
  assert.ok(failReport.issues.some((i) => i.rule_id === 'RULE-EDU-001'));
  assert.ok(failReport.issues.every((i) => i.citation.length > 0 && i.reference_path.length > 0));
});

test('buildPoolConfig enables SSL for online hosts and redacts credentials in error details', () => {
  const remote = buildPoolConfig('postgresql://user:supersecret@db.neon.tech:5432/contenthub');
  assert.ok(remote.ssl && typeof remote.ssl === 'object');

  const disabled = buildPoolConfig(
    'postgresql://user:supersecret@localhost:5432/contenthub?sslmode=disable'
  );
  assert.equal(disabled.ssl, false);

  assert.throws(() => buildPoolConfig('not-a-valid-url'), DatabaseUnavailableError);

  const sanitized = sanitizeDbErrorDetails(
    new Error('connect failed for postgresql://admin:secret123@db.example.com:5432/prod')
  );
  assert.doesNotMatch(sanitized, /secret123/);
  assert.match(sanitized, /\[REDACTED\]/);
});

test('Express OpenAPI routes handle Series, MasterContent, WASM validation, and DB outage', async () => {
  const repo = new InMemoryLibraryRepository();
  const validator = createWasmDslValidator();
  const auth = createAuthController({
    getEnv: () => ({
      GOOGLE_CLIENT_ID: 'test-client.apps.googleusercontent.com',
      ALLOWED_EMAILS: 'editor@contenthub.test',
      SESSION_SECRET: 'test-session-secret-for-openapi-suite',
    }),
    tokenVerifier: {
      async verify(idToken: string) {
        assert.equal(idToken, 'test-google-id-token');
        return { sub: 'sub-editor', email: 'editor@contenthub.test', name: 'Editor' };
      },
    },
  });
  const app = createApiApp({ repo, validator, auth });

  const server = await new Promise<ReturnType<typeof app.listen>>((resolve) => {
    const s = app.listen(0, '127.0.0.1', () => resolve(s));
  });

  try {
    const { port } = server.address() as AddressInfo;
    const baseUrl = `http://127.0.0.1:${port}`;

    // 1. Healthz OK
    const healthRes = await fetch(`${baseUrl}/healthz`);
    assert.equal(healthRes.status, 200);
    const healthBody = (await healthRes.json()) as { validator: string; status: string };
    assert.equal(healthBody.status, 'ok');
    assert.equal(healthBody.validator, 'rust-wasm');

    // Authenticate session cookie + CSRF token
    const loginRes = await fetch(`${baseUrl}/api/auth/google`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: baseUrl },
      body: JSON.stringify({ credential: 'test-google-id-token' }),
    });
    assert.equal(loginRes.status, 200);
    const setCookieHeader = loginRes.headers.get('set-cookie');
    assert.ok(setCookieHeader);
    const sessionCookie = setCookieHeader.split(';')[0];
    const loginBody = (await loginRes.json()) as { csrf_token: string };
    const authReadHeaders = { Cookie: sessionCookie };
    const authWriteHeaders = {
      'Content-Type': 'application/json',
      Cookie: sessionCookie,
      Origin: baseUrl,
      'X-CSRF-Token': loginBody.csrf_token,
    };

    // 2. Create & list Series
    const createSeriesRes = await fetch(`${baseUrl}/api/v1/series`, {
      method: 'POST',
      headers: authWriteHeaders,
      body: JSON.stringify({ name: 'Bedah Backend', description: 'Seri arsitektur server' }),
    });
    assert.equal(createSeriesRes.status, 201);
    const createdSeries = (await createSeriesRes.json()) as ContentSeries;
    assert.equal(createdSeries.name, 'Bedah Backend');

    const listSeriesRes = await fetch(`${baseUrl}/api/v1/series`, { headers: authReadHeaders });
    assert.equal(listSeriesRes.status, 200);
    const listSeriesBody = (await listSeriesRes.json()) as { data: ContentSeries[] };
    assert.equal(listSeriesBody.data.length, 1);

    // 3. Create MasterContent, validate via Rust WASM, inspect validations
    const createContentRes = await fetch(`${baseUrl}/api/v1/contents`, {
      method: 'POST',
      headers: authWriteHeaders,
      body: JSON.stringify({
        series_id: createdSeries.id,
        title: 'Connection Pool PostgreSQL',
        content_type: 'education',
        script_dsl: COMPLIANT_EDUCATION_SCRIPT,
      }),
    });
    assert.equal(createContentRes.status, 201);
    const createdContent = (await createContentRes.json()) as MasterContent;
    assert.equal(createdContent.series_name, 'Bedah Backend');
    assert.equal(createdContent.version, 1);

    const validateRes = await fetch(`${baseUrl}/api/v1/contents/${createdContent.id}/validate`, {
      method: 'POST',
      headers: authWriteHeaders,
      body: JSON.stringify({ default_platform: 'tiktok', version: createdContent.version }),
    });
    assert.equal(validateRes.status, 200);
    const run = (await validateRes.json()) as ValidationRunResult;
    assert.equal(run.passed, true);
    assert.equal(run.score, 100);

    const historyRes = await fetch(`${baseUrl}/api/v1/contents/${createdContent.id}/validations`, {
      headers: authReadHeaders,
    });
    assert.equal(historyRes.status, 200);
    const historyBody = (await historyRes.json()) as { data: ValidationRunResult[] };
    assert.equal(historyBody.data.length, 1);
    assert.equal(historyBody.data[0].id, run.id);

    // 4a. PATCH without version -> 400
    const missingVersionRes = await fetch(`${baseUrl}/api/v1/contents/${createdContent.id}`, {
      method: 'PATCH',
      headers: authWriteHeaders,
      body: JSON.stringify({ title: 'Tanpa Version' }),
    });
    assert.equal(missingVersionRes.status, 400);

    // 4b. PATCH with unchanged script_dsl & content_type (e.g. title only or identical draft) preserves score & status, bumps version
    const noopPatchRes = await fetch(`${baseUrl}/api/v1/contents/${createdContent.id}`, {
      method: 'PATCH',
      headers: authWriteHeaders,
      body: JSON.stringify({
        version: createdContent.version,
        title: 'Connection Pool PostgreSQL (Revisi Judul)',
        content_type: 'education',
        script_dsl: COMPLIANT_EDUCATION_SCRIPT,
      }),
    });
    assert.equal(noopPatchRes.status, 200);
    const unchangedPatched = (await noopPatchRes.json()) as MasterContent;
    assert.equal(unchangedPatched.version, 2);
    assert.equal(unchangedPatched.status, 'validation_passed');
    assert.equal(unchangedPatched.latest_validation_score, 100);
    assert.equal(unchangedPatched.latest_validation_passed, true);

    // 4c. Two-user lost-update check: stale version=1 from User B gets 409 and does NOT overwrite User A
    const stalePatchRes = await fetch(`${baseUrl}/api/v1/contents/${createdContent.id}`, {
      method: 'PATCH',
      headers: authWriteHeaders,
      body: JSON.stringify({
        version: 1,
        title: 'Timpaan User B (Harus Ditolak)',
        script_dsl: 'Naskah lama dari user B',
      }),
    });
    assert.equal(stalePatchRes.status, 409);
    const stalePatchBody = (await stalePatchRes.json()) as { code: string; error: string };
    assert.equal(stalePatchBody.code, 'VERSION_CONFLICT');
    assert.equal(stalePatchBody.error, 'Naskah ini sudah diubah orang lain');

    const afterConflictGet = await fetch(`${baseUrl}/api/v1/contents/${createdContent.id}`, {
      headers: authReadHeaders,
    });
    assert.equal(afterConflictGet.status, 200);
    const afterConflictContent = (await afterConflictGet.json()) as MasterContent;
    assert.equal(afterConflictContent.version, 2);
    assert.equal(afterConflictContent.title, 'Connection Pool PostgreSQL (Revisi Judul)');
    assert.equal(afterConflictContent.script_dsl, COMPLIANT_EDUCATION_SCRIPT);

    // 4d. PATCH with changed script_dsl clears latest_validation_score/passed and resets validation_passed -> drafting_dsl
    const patchRes = await fetch(`${baseUrl}/api/v1/contents/${createdContent.id}`, {
      method: 'PATCH',
      headers: authWriteHeaders,
      body: JSON.stringify({
        version: unchangedPatched.version,
        script_dsl: NON_COMPLIANT_EDUCATION_SCRIPT,
      }),
    });
    assert.equal(patchRes.status, 200);
    const patched = (await patchRes.json()) as MasterContent;
    assert.equal(patched.version, 3);
    assert.equal(patched.status, 'drafting_dsl');
    assert.equal(patched.latest_validation_score, null);
    assert.equal(patched.latest_validation_passed, null);

    // Reloading list confirms stale score is not returned
    const listAfterEditRes = await fetch(`${baseUrl}/api/v1/contents`, { headers: authReadHeaders });
    assert.equal(listAfterEditRes.status, 200);
    const listAfterEdit = (await listAfterEditRes.json()) as { data: MasterContent[] };
    assert.equal(listAfterEdit.data[0].latest_validation_score, null);
    assert.equal(listAfterEdit.data[0].latest_validation_passed, null);

    // 4e. Validate with stale version=2 -> 409 and does NOT save a validation run
    const staleValidateRes = await fetch(`${baseUrl}/api/v1/contents/${createdContent.id}/validate`, {
      method: 'POST',
      headers: authWriteHeaders,
      body: JSON.stringify({ default_platform: 'tiktok', version: 2 }),
    });
    assert.equal(staleValidateRes.status, 409);
    const historyAfterStaleValidate = (await (
      await fetch(`${baseUrl}/api/v1/contents/${createdContent.id}/validations`, {
        headers: authReadHeaders,
      })
    ).json()) as { data: ValidationRunResult[] };
    assert.equal(historyAfterStaleValidate.data.length, 1);

    // 4f. Re-validate with current version=3, then change only content_type -> score is also cleared until re-validated
    const revalidateRes = await fetch(`${baseUrl}/api/v1/contents/${createdContent.id}/validate`, {
      method: 'POST',
      headers: authWriteHeaders,
      body: JSON.stringify({ default_platform: 'tiktok', version: patched.version }),
    });
    assert.equal(revalidateRes.status, 200);
    const secondRun = (await revalidateRes.json()) as ValidationRunResult;
    assert.equal(secondRun.passed, false);

    const schemaChangeRes = await fetch(`${baseUrl}/api/v1/contents/${createdContent.id}`, {
      method: 'PATCH',
      headers: authWriteHeaders,
      body: JSON.stringify({ version: patched.version, content_type: 'viral' }),
    });
    assert.equal(schemaChangeRes.status, 200);
    const schemaChanged = (await schemaChangeRes.json()) as MasterContent;
    assert.equal(schemaChanged.version, 4);
    assert.equal(schemaChanged.latest_validation_score, null);
    assert.equal(schemaChanged.latest_validation_passed, null);

    // 5. Input validation & 404 checks
    const badFieldRes = await fetch(`${baseUrl}/api/v1/series`, {
      method: 'POST',
      headers: authWriteHeaders,
      body: JSON.stringify({ name: 'Valid Name', unexpected: true }),
    });
    assert.equal(badFieldRes.status, 400);

    const notFoundRes = await fetch(`${baseUrl}/api/v1/contents/${crypto.randomUUID()}`, {
      headers: authReadHeaders,
    });
    assert.equal(notFoundRes.status, 404);

    const unknownApiRes = await fetch(`${baseUrl}/api/v1/does-not-exist`, {
      headers: authReadHeaders,
    });
    assert.equal(unknownApiRes.status, 404);

    // 6. Database unavailable returns 503 DATABASE_UNAVAILABLE cleanly
    repo.failWithDbUnavailable = true;
    const outageRes = await fetch(`${baseUrl}/api/v1/series`, { headers: authReadHeaders });
    assert.equal(outageRes.status, 503);
    const outageBody = (await outageRes.json()) as { code: string; error: string };
    assert.equal(outageBody.code, 'DATABASE_UNAVAILABLE');
  } finally {
    await new Promise<void>((resolve) => server.close(() => resolve()));
  }
});

test('PostgresLibraryRepository enforces atomic optimistic locking on updateContent and saveValidationRun', async () => {
  const contentId = crypto.randomUUID();
  const workspaceId = crypto.randomUUID();
  const runId = crypto.randomUUID();
  const now = new Date().toISOString();

  const stored = {
    id: contentId,
    workspace_id: workspaceId,
    series_id: null as string | null,
    series_name: null as string | null,
    parent_content_id: null as string | null,
    title: 'Judul Awal',
    content_type: 'education' as 'education' | 'general' | 'viral',
    hook_type: null as string | null,
    script_dsl: COMPLIANT_EDUCATION_SCRIPT,
    status: 'validation_passed',
    version: 1,
    drive_folder_id: null as string | null,
    current_validation_run_id: runId as string | null,
    created_at: now,
    updated_at: now,
  };

  const runs = new Map<string, { score: number; passed: boolean }>([
    [runId, { score: 100, passed: true }],
  ]);

  const recordedUpdates: Array<{ sql: string; params: unknown[] }> = [];
  const txEvents: string[] = [];

  const fakePool = {
    async query(sql: string, params: unknown[] = []) {
      if (sql.includes('FROM master_contents mc') && sql.includes('WHERE mc.id = $1::uuid')) {
        assert.match(sql, /LEFT JOIN validation_runs vr ON vr\.id = mc\.current_validation_run_id/);
        assert.match(sql, /mc\.version/);
        const currentRun = stored.current_validation_run_id
          ? runs.get(stored.current_validation_run_id) ?? null
          : null;
        return {
          rows: [
            {
              ...stored,
              latest_validation_score: currentRun ? currentRun.score : null,
              latest_validation_passed: currentRun ? currentRun.passed : null,
            },
          ],
        };
      }
      if (sql.includes('UPDATE master_contents')) {
        assert.match(sql, /version\s*=\s*version\s*\+\s*1/);
        assert.match(sql, /WHERE id = \$1::uuid\s+AND version = \$9::integer/);
        recordedUpdates.push({ sql, params });
        const expectedVersion = Number(params[8]);
        if (stored.version !== expectedVersion) {
          return { rows: [] };
        }
        stored.series_id = params[1] as string | null;
        stored.title = params[2] as string;
        stored.content_type = params[3] as 'education' | 'general' | 'viral';
        stored.hook_type = params[4] as string | null;
        stored.script_dsl = params[5] as string;
        stored.status = params[6] as string;
        if (params[7] === true) {
          stored.current_validation_run_id = null;
        }
        stored.version += 1;
        return { rows: [{ id: stored.id }] };
      }
      throw new Error(`Unexpected query: ${sql}`);
    },
    async connect() {
      const nextRunId = crypto.randomUUID();
      let pendingRun: { id: string; score: number; passed: boolean } | null = null;
      return {
        async query(sql: string, params: unknown[] = []) {
          if (sql === 'BEGIN') {
            txEvents.push('BEGIN');
            pendingRun = null;
            return { rows: [] };
          }
          if (sql === 'COMMIT') {
            txEvents.push('COMMIT');
            if (pendingRun) {
              runs.set(pendingRun.id, { score: pendingRun.score, passed: pendingRun.passed });
            }
            return { rows: [] };
          }
          if (sql === 'ROLLBACK') {
            txEvents.push('ROLLBACK');
            pendingRun = null;
            return { rows: [] };
          }
          if (sql.includes('INSERT INTO validation_runs')) {
            pendingRun = { id: nextRunId, score: Number(params[2]), passed: Boolean(params[3]) };
            return { rows: [{ id: nextRunId, created_at: now }] };
          }
          if (sql.includes('INSERT INTO validation_issues')) {
            return { rows: [] };
          }
          if (sql.includes('UPDATE master_contents')) {
            assert.match(sql, /WHERE id = \$1::uuid\s+AND version = \$4::integer/);
            const expectedVersion = Number(params[3]);
            if (stored.version !== expectedVersion) {
              return { rows: [] };
            }
            stored.status = params[1] as string;
            stored.current_validation_run_id = params[2] as string;
            return { rows: [{ id: stored.id }] };
          }
          throw new Error(`Unexpected client query: ${sql}`);
        },
        release() {},
      };
    },
  };

  const fakeDb = {
    async getReadyPool() {
      return fakePool;
    },
    async ping() {},
  } as unknown as DatabaseManager;

  const repo = new PostgresLibraryRepository(fakeDb);

  // 1. Save with matching version=1 and identical script_dsl/content_type -> bumps to version=2, keeps score
  const unchanged = await repo.updateContent(contentId, {
    version: 1,
    title: 'Judul Revisi',
    content_type: 'education',
    script_dsl: COMPLIANT_EDUCATION_SCRIPT,
    has_series_id: false,
    series_id: null,
    has_hook_type: false,
    hook_type: null,
  });
  assert.equal(recordedUpdates[0].params[7], false);
  assert.equal(recordedUpdates[0].params[8], 1);
  assert.equal(unchanged.version, 2);
  assert.equal(unchanged.status, 'validation_passed');
  assert.equal(unchanged.latest_validation_score, 100);
  assert.equal(unchanged.latest_validation_passed, true);

  // 2. Stale save with version=1 (now DB is version=2) -> throws ConflictError and changes nothing
  await assert.rejects(
    () =>
      repo.updateContent(contentId, {
        version: 1,
        title: 'Timpaan Stale',
        script_dsl: 'Berubah diam-diam',
        has_series_id: false,
        series_id: null,
        has_hook_type: false,
        hook_type: null,
      }),
    ConflictError
  );
  assert.equal(stored.version, 2);
  assert.equal(stored.title, 'Judul Revisi');
  assert.equal(stored.script_dsl, COMPLIANT_EDUCATION_SCRIPT);

  // 3. Save with matching version=2 & modified script_dsl -> bumps to version=3, clears current_validation_run_id
  const scriptEdited = await repo.updateContent(contentId, {
    version: 2,
    script_dsl: `${COMPLIANT_EDUCATION_SCRIPT}\n# tambahan`,
    has_series_id: false,
    series_id: null,
    has_hook_type: false,
    hook_type: null,
  });
  assert.equal(recordedUpdates[2].params[7], true);
  assert.equal(scriptEdited.version, 3);
  assert.equal(scriptEdited.status, 'drafting_dsl');
  assert.equal(scriptEdited.latest_validation_score, null);
  assert.equal(scriptEdited.latest_validation_passed, null);

  // 4. Stale saveValidationRun (expectedVersion=2 when DB is already version=3) -> ROLLBACK + ConflictError, zero runs persisted
  const validator = createWasmDslValidator();
  const report = validator.validateScript(stored.script_dsl, stored.content_type, 'tiktok');
  const runsBeforeConflict = runs.size;
  txEvents.length = 0;
  await assert.rejects(() => repo.saveValidationRun(contentId, report, 2), ConflictError);
  assert.deepEqual(txEvents, ['BEGIN', 'ROLLBACK']);
  assert.equal(runs.size, runsBeforeConflict);
  assert.equal(stored.current_validation_run_id, null);

  // 5. Matching saveValidationRun (expectedVersion=3) -> COMMIT succeeds
  txEvents.length = 0;
  const savedRun = await repo.saveValidationRun(contentId, report, 3);
  assert.deepEqual(txEvents, ['BEGIN', 'COMMIT']);
  const afterRevalidate = await repo.getContent(contentId);
  assert.equal(afterRevalidate.latest_validation_score, savedRun.score);
  assert.equal(afterRevalidate.latest_validation_passed, savedRun.passed);

  // 6. Save with matching version=3 & modified content_type -> bumps to version=4, clears current_validation_run_id
  const schemaEdited = await repo.updateContent(contentId, {
    version: 3,
    content_type: 'viral',
    has_series_id: false,
    series_id: null,
    has_hook_type: false,
    hook_type: null,
  });
  assert.equal(schemaEdited.version, 4);
  assert.equal(schemaEdited.latest_validation_score, null);
  assert.equal(schemaEdited.latest_validation_passed, null);
});

test('POST /api/v1/contents/:id/validate returns 409 and saves nothing when content changes mid-validation', async () => {
  const repo = new InMemoryLibraryRepository();
  const validator = createWasmDslValidator();
  const auth = createAuthController({
    getEnv: () => ({
      GOOGLE_CLIENT_ID: 'test-client.apps.googleusercontent.com',
      ALLOWED_EMAILS: 'editor@contenthub.test',
      SESSION_SECRET: 'test-session-secret-mid-validation-race',
    }),
    tokenVerifier: {
      async verify() {
        return { sub: 'sub-editor', email: 'editor@contenthub.test', name: 'Editor' };
      },
    },
  });

  // Simulasikan race: user lain mengubah naskah tepat setelah getContent dibaca dan sebelum saveValidationRun menyimpan
  let simulateConcurrentEditOnNextValidate = false;
  const racingRepo: LibraryRepository = {
    ping: () => repo.ping(),
    listSeries: (w) => repo.listSeries(w),
    createSeries: (i) => repo.createSeries(i),
    listContents: (w, s, st) => repo.listContents(w, s, st),
    getContent: (id) => repo.getContent(id),
    createContent: (i) => repo.createContent(i),
    updateContent: (id, i) => repo.updateContent(id, i),
    listValidationRuns: (id) => repo.listValidationRuns(id),
    async saveValidationRun(contentId, report, expectedVersion) {
      if (simulateConcurrentEditOnNextValidate) {
        simulateConcurrentEditOnNextValidate = false;
        await repo.updateContent(contentId, {
          version: expectedVersion,
          script_dsl: NON_COMPLIANT_EDUCATION_SCRIPT,
          has_series_id: false,
          series_id: null,
          has_hook_type: false,
          hook_type: null,
        });
      }
      return repo.saveValidationRun(contentId, report, expectedVersion);
    },
  };

  const app = createApiApp({ repo: racingRepo, validator, auth });
  const server = await new Promise<ReturnType<typeof app.listen>>((resolve) => {
    const s = app.listen(0, '127.0.0.1', () => resolve(s));
  });

  try {
    const { port } = server.address() as AddressInfo;
    const baseUrl = `http://127.0.0.1:${port}`;

    const loginRes = await fetch(`${baseUrl}/api/auth/google`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: baseUrl },
      body: JSON.stringify({ credential: 'test-google-id-token' }),
    });
    const sessionCookie = loginRes.headers.get('set-cookie')!.split(';')[0];
    const { csrf_token } = (await loginRes.json()) as { csrf_token: string };
    const headers = {
      'Content-Type': 'application/json',
      Cookie: sessionCookie,
      Origin: baseUrl,
      'X-CSRF-Token': csrf_token,
    };

    const created = (await (
      await fetch(`${baseUrl}/api/v1/contents`, {
        method: 'POST',
        headers,
        body: JSON.stringify({
          title: 'Uji Race Validasi',
          content_type: 'education',
          script_dsl: COMPLIANT_EDUCATION_SCRIPT,
        }),
      })
    ).json()) as MasterContent;
    assert.equal(created.version, 1);

    // Trigger concurrent edit right between read and saveValidationRun
    simulateConcurrentEditOnNextValidate = true;
    const raceRes = await fetch(`${baseUrl}/api/v1/contents/${created.id}/validate`, {
      method: 'POST',
      headers,
      body: JSON.stringify({ default_platform: 'tiktok' }),
    });
    assert.equal(raceRes.status, 409);
    const raceBody = (await raceRes.json()) as { error: string };
    assert.equal(raceBody.error, 'Naskah ini sudah diubah orang lain');

    // Pastikan hasil validasi lama tidak tersimpan dan perubahan user lain tetap utuh
    const runsAfter = (await (
      await fetch(`${baseUrl}/api/v1/contents/${created.id}/validations`, {
        headers: { Cookie: sessionCookie },
      })
    ).json()) as { data: ValidationRunResult[] };
    assert.equal(runsAfter.data.length, 0);

    const latestContent = (await (
      await fetch(`${baseUrl}/api/v1/contents/${created.id}`, {
        headers: { Cookie: sessionCookie },
      })
    ).json()) as MasterContent;
    assert.equal(latestContent.version, 2);
    assert.equal(latestContent.script_dsl, NON_COMPLIANT_EDUCATION_SCRIPT);
    assert.equal(latestContent.latest_validation_score, null);
  } finally {
    await new Promise<void>((resolve) => server.close(() => resolve()));
  }
});
