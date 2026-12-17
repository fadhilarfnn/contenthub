/* ============================================================
 * File      : dev-go.mjs
 * Proyek    : ContentHub
 * Deskripsi : Menjalankan frontend Vite (port 3000) dengan proxy /api -> Go API (port 8080)
 *             serta memastikan binary packages/dsl-rust tersedia.
 * ============================================================ */

import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const API_GO_DIR = path.join(ROOT_DIR, 'apps', 'api-go');
const IS_WINDOWS = process.platform === 'win32';

function resolveGoBinary() {
  const probe = spawnSync('go', ['version'], { stdio: 'ignore', shell: false });
  if (probe.status === 0) {
    return 'go';
  }
  if (IS_WINDOWS) {
    const candidates = [
      'C:\\Program Files\\Go\\bin\\go.exe',
      path.join(process.env.LOCALAPPDATA || '', 'Programs', 'Go', 'bin', 'go.exe'),
    ];
    for (const candidate of candidates) {
      if (candidate && fs.existsSync(candidate)) {
        return candidate;
      }
    }
  }
  console.error('[contenthub] Go CLI tidak ditemukan di PATH. Pastikan Go sudah terpasang.');
  process.exit(1);
}

function ensureRustDslBinary() {
  const binName = IS_WINDOWS ? 'contenthub-dsl-cli.exe' : 'contenthub-dsl-cli';
  const releaseBin = path.join(ROOT_DIR, 'packages', 'dsl-rust', 'target', 'release', binName);
  if (fs.existsSync(releaseBin)) {
    return releaseBin;
  }

  console.log('[contenthub] Membangun binary packages/dsl-rust (release)...');
  const cargoBuild = spawnSync(
    'cargo',
    ['build', '--release', '--manifest-path', path.join(ROOT_DIR, 'packages', 'dsl-rust', 'Cargo.toml')],
    { cwd: ROOT_DIR, stdio: 'inherit', shell: false }
  );
  if (cargoBuild.status !== 0) {
    console.error('[contenthub] Gagal membangun binary packages/dsl-rust.');
    process.exit(cargoBuild.status ?? 1);
  }
  return releaseBin;
}

const goBin = resolveGoBinary();
const dslCliBin = ensureRustDslBinary();

const apiPort = process.env.API_PORT?.trim() || '8080';
const webPort = process.env.PORT?.trim() || '3000';
const webHost = process.env.HOST?.trim() || '0.0.0.0';
const proxyTarget = `http://127.0.0.1:${apiPort}`;

const goEnv = {
  ...process.env,
  API_PORT: apiPort,
  API_HOST: process.env.API_HOST?.trim() || '127.0.0.1',
  DSL_CLI_BIN: process.env.DSL_CLI_BIN?.trim() || dslCliBin,
  DSL_RULES_DIR: process.env.DSL_RULES_DIR?.trim() || path.join(ROOT_DIR, 'contracts', 'dsl-rules'),
};

const viteEnv = {
  ...process.env,
  VITE_API_PROXY_TARGET: proxyTarget,
};

console.log(`[contenthub] Menyalakan Go API (${proxyTarget}) & Vite (http://${webHost}:${webPort})...`);

const goProc = spawn(goBin, ['run', './cmd/api'], {
  cwd: API_GO_DIR,
  env: goEnv,
  stdio: 'inherit',
  shell: false,
});

const viteBin = path.join(ROOT_DIR, 'node_modules', 'vite', 'bin', 'vite.js');
const viteProc = spawn(process.execPath, [viteBin, '--port', webPort, '--host', webHost], {
  cwd: ROOT_DIR,
  env: viteEnv,
  stdio: 'inherit',
  shell: false,
});

let shuttingDown = false;
function shutdown(exitCode = 0) {
  if (shuttingDown) {
    return;
  }
  shuttingDown = true;
  if (!goProc.killed) {
    goProc.kill('SIGTERM');
  }
  if (!viteProc.killed) {
    viteProc.kill('SIGTERM');
  }
  setTimeout(() => process.exit(exitCode), 150);
}

process.once('SIGINT', () => shutdown(0));
process.once('SIGTERM', () => shutdown(0));

goProc.on('exit', (code) => {
  if (!shuttingDown) {
    console.error(`[contenthub] Proses Go API berhenti (exit=${code ?? 'signal'}).`);
    shutdown(code ?? 1);
  }
});

viteProc.on('exit', (code) => {
  if (!shuttingDown) {
    console.error(`[contenthub] Proses Vite berhenti (exit=${code ?? 'signal'}).`);
    shutdown(code ?? 1);
  }
});
