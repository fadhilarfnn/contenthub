/* ============================================================
 * File      : db.ts
 * Proyek    : ContentHub (server)
 * Deskripsi : Koneksi PostgreSQL online lewat DATABASE_URL + runner migrasi SQL idempoten
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { Pool, type PoolConfig } from 'pg';
import { DEFAULT_WORKSPACE_ID, DatabaseUnavailableError } from './validation.ts';

const SERVER_DIR = path.dirname(fileURLToPath(import.meta.url));
const ROOT_DIR = path.resolve(SERVER_DIR, '..');
const DEFAULT_MIGRATIONS_DIR = path.resolve(ROOT_DIR, 'apps/api-go/internal/db/migrations');
const MIGRATION_ADVISORY_LOCK_ID = 84729103;

const LOCAL_HOSTNAMES = new Set(['localhost', '127.0.0.1', '::1', 'postgres']);

export function buildPoolConfig(databaseUrl: string): PoolConfig {
  const trimmed = databaseUrl.trim();
  let parsedUrl: URL;
  try {
    parsedUrl = new URL(trimmed);
  } catch {
    throw new DatabaseUnavailableError(
      'Format variabel lingkungan DATABASE_URL tidak valid. Pastikan menggunakan URL PostgreSQL yang benar.'
    );
  }

  if (parsedUrl.protocol !== 'postgres:' && parsedUrl.protocol !== 'postgresql:') {
    throw new DatabaseUnavailableError(
      'DATABASE_URL harus menggunakan skema postgres:// atau postgresql://.'
    );
  }

  const sslMode = (parsedUrl.searchParams.get('sslmode') || '').toLowerCase();
  const isLocalHost = LOCAL_HOSTNAMES.has(parsedUrl.hostname.toLowerCase());

  let ssl: PoolConfig['ssl'] = undefined;
  if (sslMode === 'disable') {
    ssl = false;
  } else if (
    sslMode === 'require' ||
    sslMode === 'prefer' ||
    sslMode === 'verify-ca' ||
    sslMode === 'verify-full' ||
    !isLocalHost
  ) {
    ssl = {
      rejectUnauthorized: process.env.PGSSLREJECTUNAUTHORIZED === 'true',
    };
  }

  return {
    connectionString: trimmed,
    ssl,
    max: 10,
    idleTimeoutMillis: 30_000,
    connectionTimeoutMillis: 5_000,
  };
}

export function isDatabaseConnectivityError(err: unknown): boolean {
  if (err instanceof DatabaseUnavailableError) {
    return true;
  }
  if (!err || typeof err !== 'object') {
    return false;
  }
  const pgCode = 'code' in err && typeof err.code === 'string' ? err.code : '';
  if (
    pgCode === 'ECONNREFUSED' ||
    pgCode === 'ENOTFOUND' ||
    pgCode === 'ETIMEDOUT' ||
    pgCode === 'EAI_AGAIN' ||
    pgCode === 'ECONNRESET' ||
    pgCode === '57P01' ||
    pgCode === '57P03' ||
    pgCode === '08001' ||
    pgCode === '08006' ||
    pgCode === '28P01' ||
    pgCode === '3D000'
  ) {
    return true;
  }
  const msg =
    err instanceof Error ? err.message.toLowerCase() : String(err).toLowerCase();
  return (
    msg.includes('connection refused') ||
    msg.includes('failed to connect') ||
    msg.includes('timeout expired') ||
    msg.includes('connection terminated') ||
    msg.includes('getaddrinfo') ||
    msg.includes('no pg_hba.conf entry') ||
    msg.includes('ssl')
  );
}

export function sanitizeDbErrorDetails(err: unknown): string {
  if (err instanceof DatabaseUnavailableError && err.details) {
    return err.details;
  }
  const raw = err instanceof Error ? err.message : String(err);
  return raw.replace(/postgres(?:ql)?:\/\/[^\s]+/gi, 'postgresql://[REDACTED]');
}

export class DatabaseManager {
  private readonly migrationsDir: string;
  private readonly getDatabaseUrl: () => string | undefined;
  private pool: Pool | null = null;
  private activeConnectionString: string | null = null;
  private migrationReady = false;
  private migrationInFlight: Promise<void> | null = null;

  constructor(options?: {
    migrationsDir?: string;
    getDatabaseUrl?: () => string | undefined;
  }) {
    this.migrationsDir = options?.migrationsDir
      ? path.resolve(options.migrationsDir)
      : DEFAULT_MIGRATIONS_DIR;
    this.getDatabaseUrl = options?.getDatabaseUrl ?? (() => process.env.DATABASE_URL);
  }

  private resolvePool(): Pool {
    const rawUrl = this.getDatabaseUrl()?.trim();
    if (!rawUrl) {
      throw new DatabaseUnavailableError(
        'Variabel lingkungan DATABASE_URL belum diatur. Atur DATABASE_URL ke PostgreSQL online Anda untuk menyimpan dan memuat data Pustaka Konten.'
      );
    }

    if (this.pool && this.activeConnectionString === rawUrl) {
      return this.pool;
    }

    if (this.pool) {
      void this.pool.end().catch(() => {});
      this.pool = null;
      this.migrationReady = false;
      this.migrationInFlight = null;
    }

    const config = buildPoolConfig(rawUrl);
    const nextPool = new Pool(config);
    nextPool.on('error', (poolErr) => {
      console.error('PostgreSQL pool background error:', sanitizeDbErrorDetails(poolErr));
    });

    this.pool = nextPool;
    this.activeConnectionString = rawUrl;
    return nextPool;
  }

  async getReadyPool(): Promise<Pool> {
    const pool = this.resolvePool();
    if (this.migrationReady) {
      return pool;
    }
    if (!this.migrationInFlight) {
      this.migrationInFlight = this.runMigrations(pool)
        .then(() => {
          this.migrationReady = true;
        })
        .catch((err) => {
          this.migrationReady = false;
          throw err;
        })
        .finally(() => {
          this.migrationInFlight = null;
        });
    }
    await this.migrationInFlight;
    return pool;
  }

  async ping(): Promise<void> {
    const pool = await this.getReadyPool();
    try {
      await pool.query('SELECT 1');
    } catch (err) {
      if (isDatabaseConnectivityError(err)) {
        throw new DatabaseUnavailableError(
          'Database PostgreSQL tidak dapat dijangkau melalui DATABASE_URL. Periksa status server PostgreSQL online dan kredensial koneksi.',
          sanitizeDbErrorDetails(err)
        );
      }
      throw err;
    }
  }

  async warmUp(): Promise<void> {
    const rawUrl = this.getDatabaseUrl()?.trim();
    if (!rawUrl) {
      console.warn(
        '[contenthub-db] DATABASE_URL belum diatur — server tetap berjalan dalam mode tanpa database sampai DATABASE_URL tersedia.'
      );
      return;
    }
    try {
      await this.getReadyPool();
      console.log('[contenthub-db] PostgreSQL terhubung dan migrasi skema siap.');
    } catch (err) {
      console.warn(
        '[contenthub-db] Gagal terhubung/migrasi PostgreSQL saat startup (server tetap menyala):',
        sanitizeDbErrorDetails(err)
      );
    }
  }

  async close(): Promise<void> {
    if (this.pool) {
      const current = this.pool;
      this.pool = null;
      this.activeConnectionString = null;
      this.migrationReady = false;
      this.migrationInFlight = null;
      await current.end();
    }
  }

  private async runMigrations(pool: Pool): Promise<void> {
    let client;
    try {
      client = await pool.connect();
    } catch (err) {
      throw new DatabaseUnavailableError(
        'Database PostgreSQL tidak dapat dijangkau melalui DATABASE_URL. Periksa apakah PostgreSQL online aktif dan kredensial benar.',
        sanitizeDbErrorDetails(err)
      );
    }

    try {
      await client.query('SELECT pg_advisory_lock($1)', [MIGRATION_ADVISORY_LOCK_ID]);

      await client.query(`
        CREATE TABLE IF NOT EXISTS schema_migrations (
          filename TEXT PRIMARY KEY,
          applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )
      `);

      const existing = await client.query<{ filename: string }>(
        'SELECT filename FROM schema_migrations'
      );
      const applied = new Set(existing.rows.map((row) => row.filename));

      const sqlFiles = fs
        .readdirSync(this.migrationsDir)
        .filter((file) => file.endsWith('.sql'))
        .sort();

      // Jika skema awal 000001_init.sql sudah terpasang sebelum tabel schema_migrations ada,
      // tandai sudah terpasang agar tidak gagal pada CREATE TYPE / CREATE TABLE non-IF-NOT-EXISTS.
      if (!applied.has('000001_init.sql')) {
        const tableCheck = await client.query<{ exists: boolean }>(
          "SELECT to_regclass('public.master_contents') IS NOT NULL AS exists"
        );
        if (tableCheck.rows[0]?.exists) {
          await client.query(
            'INSERT INTO schema_migrations (filename) VALUES ($1) ON CONFLICT (filename) DO NOTHING',
            ['000001_init.sql']
          );
          applied.add('000001_init.sql');
        }
      }

      const baseWithSep = this.migrationsDir.endsWith(path.sep)
        ? this.migrationsDir
        : `${this.migrationsDir}${path.sep}`;

      for (const file of sqlFiles) {
        if (applied.has(file)) {
          continue;
        }
        const fullPath = path.resolve(this.migrationsDir, file);
        if (!fullPath.startsWith(baseWithSep)) {
          throw new Error(`Path migrasi tidak valid: ${file}`);
        }
        const sql = fs.readFileSync(fullPath, 'utf8');
        await client.query('BEGIN');
        try {
          await client.query(sql);
          await client.query(
            'INSERT INTO schema_migrations (filename) VALUES ($1) ON CONFLICT (filename) DO NOTHING',
            [file]
          );
          await client.query('COMMIT');
        } catch (migrationErr) {
          await client.query('ROLLBACK');
          throw migrationErr;
        }
      }

      await client.query(
        `
          INSERT INTO workspaces (id, name)
          VALUES ($1::uuid, $2)
          ON CONFLICT (id) DO NOTHING
        `,
        [DEFAULT_WORKSPACE_ID, 'ContentHub Default Workspace']
      );
    } finally {
      try {
        await client.query('SELECT pg_advisory_unlock($1)', [MIGRATION_ADVISORY_LOCK_ID]);
      } catch {
        // abaikan error unlock saat koneksi terputus
      }
      client.release();
    }
  }
}
