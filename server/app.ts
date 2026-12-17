/* ============================================================
 * File      : app.ts
 * Proyek    : ContentHub (server)
 * Deskripsi : Express API router & handler sesuai kontrak contracts/openapi.yaml v1.1.0
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import express, { type NextFunction, type Request, type Response } from 'express';
import {
  AuthConfigurationError,
  CsrfValidationError,
  EmailNotAllowedError,
  InvalidGoogleTokenError,
  buildClearSessionCookieHeader,
  createAuthController,
  type AuthController,
} from './auth.ts';
import { isDatabaseConnectivityError, sanitizeDbErrorDetails } from './db.ts';
import type { ServerDslValidator } from './dslWasm.ts';
import type { LibraryRepository } from './repository.ts';
import {
  ConflictError,
  DatabaseUnavailableError,
  InvalidInputError,
  NotFoundError,
  parseCreateContentInput,
  parseCreateSeriesInput,
  parseUpdateContentInput,
  parseValidateContentInput,
  resolveWorkspaceId,
} from './validation.ts';

export interface ApiAppDependencies {
  repo: LibraryRepository;
  validator: ServerDslValidator;
  auth?: AuthController;
}

function handleRouteError(res: Response, err: unknown, fallbackMessage: string): void {
  if (err instanceof InvalidInputError) {
    res.status(400).json({ error: err.message });
    return;
  }
  if (err instanceof NotFoundError) {
    res.status(404).json({ error: err.message });
    return;
  }
  if (err instanceof ConflictError) {
    res.status(409).json({ code: 'VERSION_CONFLICT', error: err.message });
    return;
  }
  if (err instanceof DatabaseUnavailableError || isDatabaseConnectivityError(err)) {
    const message =
      err instanceof DatabaseUnavailableError
        ? err.message
        : 'Database PostgreSQL tidak dapat dijangkau melalui DATABASE_URL. Periksa status server PostgreSQL online dan kredensial koneksi.';
    res.status(503).json({
      code: 'DATABASE_UNAVAILABLE',
      error: message,
      details: sanitizeDbErrorDetails(err),
    });
    return;
  }

  console.error('[contenthub-api]', fallbackMessage, sanitizeDbErrorDetails(err));
  res.status(500).json({ error: fallbackMessage });
}

export function createApiApp(deps: ApiAppDependencies): express.Express {
  const app = express();
  const auth = deps.auth ?? createAuthController();

  app.set('trust proxy', 1);
  app.disable('x-powered-by');
  app.use(express.json({ limit: '1mb' }));

  // Tangani JSON malformed sebelum masuk ke handler
  app.use((err: unknown, _req: Request, res: Response, next: NextFunction) => {
    if (err instanceof SyntaxError && 'status' in err && (err as { status?: number }).status === 400) {
      res.status(400).json({ error: 'Format JSON permintaan tidak valid' });
      return;
    }
    if (err && typeof err === 'object' && 'type' in err && err.type === 'entity.too.large') {
      res.status(413).json({ error: 'Ukuran body permintaan melebihi batas 1 MB' });
      return;
    }
    next(err);
  });

  app.get('/healthz', async (_req: Request, res: Response) => {
    try {
      await deps.repo.ping();
      res.status(200).json({
        service: 'contenthub-api-express',
        version: '1.2.0',
        status: 'ok',
        database: 'ok',
        validator: 'rust-wasm',
      });
    } catch (err) {
      res.status(503).json({
        service: 'contenthub-api-express',
        version: '1.2.0',
        status: 'degraded',
        database: 'unreachable',
        validator: 'rust-wasm',
        code: 'DATABASE_UNAVAILABLE',
        error:
          err instanceof DatabaseUnavailableError
            ? err.message
            : 'Database PostgreSQL tidak dapat dijangkau melalui DATABASE_URL.',
        details: sanitizeDbErrorDetails(err),
      });
    }
  });

  // Endpoint autentikasi Google Identity Services (/api/auth/*)
  const authRouter = express.Router();

  authRouter.use((_req: Request, res: Response, next: NextFunction) => {
    res.setHeader('Cache-Control', 'no-store');
    next();
  });

  authRouter.get('/config', (_req: Request, res: Response) => {
    res.status(200).json(auth.getPublicConfig());
  });

  authRouter.get('/me', (req: Request, res: Response) => {
    const session = auth.getActiveSession(req);
    if (!session) {
      res.status(200).json({
        authenticated: false,
        user: null,
        csrf_token: null,
      });
      return;
    }
    res.status(200).json({
      authenticated: true,
      user: auth.toAuthUser(session),
      csrf_token: session.csrf,
    });
  });

  authRouter.post('/google', async (req: Request, res: Response) => {
    const body = req.body;
    if (!body || typeof body !== 'object' || Array.isArray(body)) {
      res.status(400).json({ code: 'INVALID_INPUT', error: 'Body permintaan login harus berupa JSON.' });
      return;
    }
    const keys = Object.keys(body as Record<string, unknown>);
    if (keys.some((k) => k !== 'credential')) {
      res.status(400).json({ code: 'INVALID_INPUT', error: 'Field permintaan login tidak dikenali.' });
      return;
    }
    const credential = (body as Record<string, unknown>).credential;
    if (typeof credential !== 'string' || credential.trim().length < 10) {
      res.status(400).json({ code: 'INVALID_INPUT', error: 'ID token Google (credential) wajib diisi.' });
      return;
    }

    try {
      const result = await auth.authenticateGoogleCredential(req, credential);
      res.setHeader('Set-Cookie', result.setCookieHeader);
      res.status(200).json({
        authenticated: true,
        user: result.user,
        csrf_token: result.csrfToken,
      });
    } catch (err) {
      if (err instanceof AuthConfigurationError) {
        res.status(503).json({ code: 'AUTH_NOT_CONFIGURED', error: err.message });
        return;
      }
      if (err instanceof EmailNotAllowedError) {
        res.status(403).json({ code: 'EMAIL_NOT_ALLOWED', error: 'Email ini belum terdaftar' });
        return;
      }
      if (err instanceof CsrfValidationError) {
        res.status(403).json({ code: 'CSRF_ERROR', error: err.message });
        return;
      }
      if (err instanceof InvalidGoogleTokenError) {
        res.status(401).json({ code: 'INVALID_GOOGLE_TOKEN', error: err.message });
        return;
      }
      res.status(500).json({ error: 'Gagal memproses autentikasi Google.' });
    }
  });

  authRouter.post('/logout', (req: Request, res: Response) => {
    try {
      auth.validateLogoutCsrf(req);
      res.setHeader('Set-Cookie', buildClearSessionCookieHeader());
      res.status(200).json({ ok: true });
    } catch (err) {
      if (err instanceof CsrfValidationError) {
        res.status(403).json({ code: 'CSRF_ERROR', error: err.message });
        return;
      }
      res.status(500).json({ error: 'Gagal memproses logout.' });
    }
  });

  app.use('/api/auth', authRouter);

  // Semua endpoint /api/v1/* wajib login (401) dan mutasi dilindungi CSRF (403)
  const apiV1 = express.Router();
  apiV1.use((req, res, next) => auth.requireSessionMiddleware(req, res, next));
  apiV1.use((req, res, next) => auth.requireCsrfMiddleware(req, res, next));

  apiV1.get('/series', async (req: Request, res: Response) => {
    try {
      const workspaceId = resolveWorkspaceId(req.query.workspace_id);
      const items = await deps.repo.listSeries(workspaceId);
      res.status(200).json({ data: items });
    } catch (err) {
      handleRouteError(res, err, 'Gagal mengambil daftar seri dari database');
    }
  });

  apiV1.post('/series', async (req: Request, res: Response) => {
    try {
      const input = parseCreateSeriesInput(req.body);
      const created = await deps.repo.createSeries(input);
      res.status(201).json(created);
    } catch (err) {
      handleRouteError(res, err, 'Gagal menyimpan seri ke database');
    }
  });

  apiV1.get('/contents', async (req: Request, res: Response) => {
    try {
      const workspaceId = resolveWorkspaceId(req.query.workspace_id);
      const seriesId =
        typeof req.query.series_id === 'string' ? req.query.series_id : undefined;
      const status = typeof req.query.status === 'string' ? req.query.status : undefined;
      const items = await deps.repo.listContents(workspaceId, seriesId, status);
      res.status(200).json({ data: items });
    } catch (err) {
      handleRouteError(res, err, 'Gagal mengambil daftar naskah konten dari database');
    }
  });

  apiV1.post('/contents', async (req: Request, res: Response) => {
    try {
      const input = parseCreateContentInput(req.body);
      const created = await deps.repo.createContent(input);
      res.status(201).json(created);
    } catch (err) {
      handleRouteError(res, err, 'Gagal menyimpan naskah konten ke database');
    }
  });

  apiV1.get('/contents/:id', async (req: Request, res: Response) => {
    try {
      const item = await deps.repo.getContent(String(req.params.id ?? ''));
      res.status(200).json(item);
    } catch (err) {
      handleRouteError(res, err, 'Gagal memuat detail naskah konten');
    }
  });

  apiV1.patch('/contents/:id', async (req: Request, res: Response) => {
    try {
      const input = parseUpdateContentInput(req.body);
      const updated = await deps.repo.updateContent(String(req.params.id ?? ''), input);
      res.status(200).json(updated);
    } catch (err) {
      handleRouteError(res, err, 'Gagal memperbarui naskah konten');
    }
  });

  apiV1.post('/contents/:id/validate', async (req: Request, res: Response) => {
    try {
      const validateInput = parseValidateContentInput(req.body);
      const content = await deps.repo.getContent(String(req.params.id ?? ''));
      if (validateInput.version !== undefined && content.version !== validateInput.version) {
        throw new ConflictError('Naskah ini sudah diubah orang lain');
      }

      const report = deps.validator.validateScript(
        content.script_dsl,
        content.content_type,
        validateInput.default_platform
      );
      const saved = await deps.repo.saveValidationRun(content.id, report, content.version);
      res.status(200).json(saved);
    } catch (err) {
      handleRouteError(res, err, 'Gagal memvalidasi naskah dengan WASM packages/dsl-rust');
    }
  });

  apiV1.get('/contents/:id/validations', async (req: Request, res: Response) => {
    try {
      const runs = await deps.repo.listValidationRuns(String(req.params.id ?? ''));
      res.status(200).json({ data: runs });
    } catch (err) {
      handleRouteError(res, err, 'Gagal mengambil riwayat validasi dari database');
    }
  });

  apiV1.use((_req: Request, res: Response) => {
    res.status(404).json({ error: 'Endpoint API tidak ditemukan' });
  });

  app.use('/api/v1', apiV1);

  // Pastikan path /api/* yang tidak dikenal selalu mengembalikan JSON 404, bukan HTML SPA
  app.use('/api', (_req: Request, res: Response) => {
    res.status(404).json({ error: 'Endpoint API tidak ditemukan' });
  });

  return app;
}
