/* ============================================================
 * File      : server.ts
 * Proyek    : ContentHub
 * Deskripsi : Entry point tunggal Express (TypeScript) + Vite middleware di port 3000
 *             dengan validasi server WASM (packages/dsl-rust) & PostgreSQL via DATABASE_URL
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import 'dotenv/config';
import express, { type Request, type Response } from 'express';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createApiApp } from './server/app.ts';
import { DatabaseManager } from './server/db.ts';
import { createWasmDslValidator } from './server/dslWasm.ts';
import { PostgresLibraryRepository } from './server/repository.ts';

const ROOT_DIR = path.dirname(fileURLToPath(import.meta.url));
const DIST_DIR = path.resolve(ROOT_DIR, 'dist');

function parseCliOption(flag: string): string | undefined {
  const args = process.argv.slice(2);
  for (let i = 0; i < args.length; i += 1) {
    const current = args[i];
    if (current === flag && i + 1 < args.length) {
      return args[i + 1];
    }
    if (current.startsWith(`${flag}=`)) {
      return current.slice(flag.length + 1);
    }
  }
  return undefined;
}

async function startServer(): Promise<void> {
  const cliPort = parseCliOption('--port');
  const cliHost = parseCliOption('--host');
  const rawPort = cliPort || process.env.PORT || '3000';
  const port = Number.parseInt(rawPort, 10);
  const resolvedPort = Number.isFinite(port) && port > 0 ? port : 3000;
  const host = cliHost || process.env.HOST || '0.0.0.0';

  const db = new DatabaseManager();
  const repo = new PostgresLibraryRepository(db);
  const validator = createWasmDslValidator();

  const app = createApiApp({ repo, validator });

  const isProduction = process.env.NODE_ENV === 'production';

  if (!isProduction) {
    const { createServer: createViteServer } = await import('vite');
    const vite = await createViteServer({
      root: ROOT_DIR,
      server: {
        middlewareMode: true,
        hmr: process.env.DISABLE_HMR === 'true' ? false : undefined,
      },
      appType: 'spa',
    });
    app.use(vite.middlewares);
  } else {
    app.use(express.static(DIST_DIR));
    app.get('*', (_req: Request, res: Response) => {
      const indexPath = path.join(DIST_DIR, 'index.html');
      if (fs.existsSync(indexPath)) {
        res.sendFile(indexPath);
        return;
      }
      res.status(503).send('Build frontend dist/index.html belum tersedia. Jalankan npm run build.');
    });
  }

  const server = app.listen(resolvedPort, host, () => {
    console.log(
      `[contenthub] Express + ${isProduction ? 'static dist' : 'Vite'} aktif di http://${host}:${resolvedPort}`
    );
  });

  // Jalankan koneksi + migrasi PostgreSQL secara non-blocking agar web tetap terbuka
  // walaupun DATABASE_URL belum diatur atau database sedang tidak dapat dijangkau.
  void db.warmUp();

  const shutdown = (): void => {
    server.close(() => {
      void db.close().finally(() => {
        process.exit(0);
      });
    });
  };

  process.once('SIGTERM', shutdown);
  process.once('SIGINT', shutdown);
}

startServer().catch((err) => {
  console.error('[contenthub] Gagal menyalakan server:', err);
  process.exit(1);
});
