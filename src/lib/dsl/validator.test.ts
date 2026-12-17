/* ============================================================
 * File      : validator.test.ts
 * Proyek    : ContentHub
 * Deskripsi : Unit test deterministik (node:test) & uji paritas 1:1 Rust CLI vs TS evaluator
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  computeDeterministicStaggeredSchedule,
  evaluateDslScript,
  evaluatePlatformSafeZone,
  parseDslBlocks,
  parseDslDocument,
} from './validator';

const COMPLIANT_EDUCATION_SCRIPT = `[HOOK 0.0-3.0s]
visual: Close-up diagram antrean paket data memerah
verbal: Kenapa server API tiba-tiba lambat saat trafik naik?
context: Rahasianya ada di ukuran connection pool database.

[KONSEP_INTI 3.0-12.0s]
Connection pool membatasi jumlah koneksi aktif ke PostgreSQL agar CPU database tidak habis oleh context switching.

[ANALOGI 12.0-22.0s]
Bayangkan kasir minimarket: membuka 200 meja kasir di toko sempit justru membuat antrean macet dibanding 8 kasir cepat yang teratur.

[NARASI 22.0-35.0s]
Gunakan rumus jumlah core CPU dikali dua ditambah satu spindle efektif untuk menentukan batas koneksi optimal pada pool aplikasi Go Anda.

[VISUAL_TEXT 22.0-35.0s]
Rumus Pool: (2 x Core CPU) + 1

[VISUAL_CUE 22.0-35.0s]
Tampilkan highlight hijau dan panah fokus pada grafik throughput di titik 17 koneksi.

[RECAP/CTA 35.0-42.0s]
Simpan rumus pool ini dan tulis ukuran pool produksi Anda di kolom komentar.`;

test('parseDslBlocks parses tags, timestamps (seconds and MM:SS), and line spans accurately', () => {
  const blocks = parseDslBlocks(COMPLIANT_EDUCATION_SCRIPT);
  assert.equal(blocks.length, 7);
  assert.equal(blocks[0].tag, 'HOOK');
  assert.deepEqual(blocks[0].timeRange, { startSec: 0, endSec: 3 });
  assert.equal(blocks[6].tag, 'RECAP/CTA');

  const mmssDoc = parseDslDocument(
    'Teks yatim sebelum blok\n[HOOK 00:00-00:03]\nvisual: X\nverbal: Y\n[KONSEP_INTI 00:10-00:05]\nTerbalik'
  );
  assert.equal(mmssDoc.blocks[0].timeRange?.endSec, 3);
  assert.ok(mmssDoc.diagnostics.some((d) => d.code === 'PARSE_ORPHAN_CONTENT'));
  assert.ok(mmssDoc.diagnostics.some((d) => d.code === 'PARSE_INVALID_TIMESTAMP'));
});

test('compliant education script passes Mayer CTML and Hook Stack rules with 100 score', () => {
  const summary = evaluateDslScript(COMPLIANT_EDUCATION_SCRIPT, 'education');
  assert.equal(summary.passed, true);
  assert.equal(summary.score, 100);
  assert.equal(summary.issues.length, 0);
});

test('missing ANALOGI and verbatim VISUAL_TEXT trigger Mayer RULE-EDU-001 and RULE-EDU-004', () => {
  const flawedScript = `[HOOK 0.0-3.0s]
visual: Grafik laten naik
verbal: Ini penyebab query lambat!
context: Mari kita bedah indeks B-Tree.

[KONSEP_INTI 3.0-12.0s]
Indeks B-Tree mempercepat pencarian baris pada tabel besar dalam kompleksitas logaritmik.

[NARASI 12.0-24.0s]
Indeks B-Tree menjaga kunci tetap terurut pada struktur pohon berimbang sehingga mesin database tidak perlu memindai seluruh halaman tabel.

[VISUAL_TEXT 12.0-24.0s]
Indeks B-Tree menjaga kunci tetap terurut pada struktur pohon berimbang sehingga mesin database tidak perlu memindai seluruh halaman tabel.

[VISUAL_CUE 12.0-24.0s]
Tampilkan highlight pada simpul akar diagram B-Tree.

[CTA 24.0-28.0s]
Ikuti seri optimasi database berikutnya.`;

  const summary = evaluateDslScript(flawedScript, 'education');
  const ruleIds = summary.issues.map((issue) => issue.rule_id);
  assert.ok(ruleIds.includes('RULE-EDU-001'), 'Expected RULE-EDU-001 missing analogy');
  assert.ok(ruleIds.includes('RULE-EDU-004'), 'Expected RULE-EDU-004 redundancy violation');
  assert.ok(ruleIds.includes('RULE-HOOK-005'), 'Expected RULE-HOOK-005 >12 words visual text');
});

test('temporal contiguity gap > 1.0s triggers HARD_RULE RULE-EDU-005 and fails validation', () => {
  const desyncedScript = `[HOOK 0.0-3.0s]
visual: Diagram memori
verbal: Mengenal Garbage Collector
context: Perbedaan Go dan Rust.

[KONSEP_INTI 3.0-10.0s]
Ownership di Rust membebaskan memori saat variabel keluar dari scope kompilasi.

[ANALOGI 10.0-18.0s]
Seperti buku perpustakaan yang otomatis kembali ke rak begitu peminjam keluar ruangan.

[NARASI 18.0-25.0s]
Compiler memeriksa masa hidup referensi tanpa jeda runtime garbage collector.

[VISUAL_CUE 32.0-38.0s]
Tampilkan panah highlight pada kurva latensi p99.

[CTA 38.0-42.0s]
Bagikan ke rekan tim backend Anda.`;

  const summary = evaluateDslScript(desyncedScript, 'education');
  assert.equal(summary.passed, false);
  assert.ok(summary.issues.some((i) => i.rule_id === 'RULE-EDU-005' && i.severity === 'HARD_RULE'));
});

test('UI Safe Zone evaluator enforces verified TikTok, YouTube Shorts, Instagram Reels, and 4K scaling', () => {
  const safeCenter = evaluatePlatformSafeZone('tiktok', {
    x: 160,
    y: 320,
    width: 560,
    height: 360,
  });
  assert.equal(safeCenter.passed, true);
  assert.equal(safeCenter.issues.length, 0);

  const safe4k = evaluatePlatformSafeZone(
    'tiktok',
    { x: 320, y: 640, width: 1120, height: 640 },
    { frameWidth: 2160, frameHeight: 3840 }
  );
  assert.equal(safe4k.passed, true);
  assert.deepEqual(safe4k.normalizedBox, { x: 160, y: 320, width: 560, height: 320 });

  const tiktokRightAndBottomCollision = evaluatePlatformSafeZone('tiktok', {
    x: 520,
    y: 1120,
    width: 380,
    height: 260,
  });
  assert.equal(tiktokRightAndBottomCollision.passed, false);
  assert.deepEqual(
    tiktokRightAndBottomCollision.issues.map((i) => i.rule_id).sort(),
    ['RULE-SAFE-TT-001', 'RULE-SAFE-TT-002']
  );

  const reelsWithDisclaimer = evaluatePlatformSafeZone(
    'instagram_reels',
    { x: 100, y: 980, width: 700, height: 220 },
    { hasDisclaimer: true }
  );
  assert.equal(reelsWithDisclaimer.passed, false);
  assert.ok(reelsWithDisclaimer.issues.some((i) => i.rule_id === 'RULE-SAFE-IG-001'));

  const reelsUnverifiedMarginWarning = evaluatePlatformSafeZone(
    'instagram_reels',
    { x: 30, y: 320, width: 700, height: 220 },
    { hasDisclaimer: false }
  );
  assert.equal(reelsUnverifiedMarginWarning.passed, true);
  assert.equal(reelsUnverifiedMarginWarning.issues[0]?.verification_status, '[UNVERIFIED]');
});

test('1:1 parity between compiled packages/dsl-rust CLI binary and TypeScript fallback', () => {
  const cliPath = path.resolve(
    process.cwd(),
    'packages/dsl-rust/target/release/contenthub-dsl-cli'
  );
  if (!fs.existsSync(cliPath)) {
    return;
  }

  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'contenthub-parity-'));
  const scriptWithOverlay = `${COMPLIANT_EDUCATION_SCRIPT}\n\n[OVERLAY platform=tiktok x=520 y=1180 w=380 h=240]\nHeadline Tabrakan\n`;
  const scriptFile = path.join(tmpDir, 'script.md');
  fs.writeFileSync(scriptFile, scriptWithOverlay, 'utf8');

  let stdout = '';
  try {
    stdout = execFileSync(
      cliPath,
      [
        'validate',
        scriptFile,
        'contracts/dsl-rules/hook-stack.rules.json',
        'contracts/dsl-rules/education.rules.json',
        '--safe-zone',
        'contracts/dsl-rules/safe-zone.rules.json',
      ],
      { encoding: 'utf8' }
    );
  } catch (err) {
    const execErr = err as { status?: number; stdout?: string };
    assert.equal(execErr.status, 3, 'Expected exit code 3 on HARD_RULE overlay collision');
    stdout = execErr.stdout ?? '';
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }

  const rustReport = JSON.parse(stdout) as {
    score: number;
    passed: boolean;
    hard_failure_count: number;
    issues: Array<{ rule_id: string }>;
  };
  const tsReport = evaluateDslScript(scriptWithOverlay, 'education', 'tiktok');

  assert.equal(rustReport.score, tsReport.score);
  assert.equal(rustReport.passed, tsReport.passed);
  assert.equal(rustReport.hard_failure_count, tsReport.hardFailureCount);
  assert.deepEqual(
    rustReport.issues.map((i) => i.rule_id).sort(),
    tsReport.issues.map((i) => i.rule_id).sort()
  );
});

test('staggered batch scheduler enforces anti-spam delay bounds between accounts', () => {
  const slots = computeDeterministicStaggeredSchedule(
    '2026-12-17T01:00:00.000Z',
    [
      { variantId: 'v-1', handle: '@contenthub.edukasi', platform: 'tiktok' },
      { variantId: 'v-2', handle: '@contenthub.reels', platform: 'instagram' },
      { variantId: 'v-3', handle: '@ContentHubShorts', platform: 'youtube' },
    ],
    15,
    45
  );

  assert.equal(slots.length, 3);
  assert.equal(slots[0].applied_delay_minutes, 0);
  for (let i = 1; i < slots.length; i += 1) {
    assert.ok(
      slots[i].applied_delay_minutes >= 15 && slots[i].applied_delay_minutes <= 45,
      `Delay ${slots[i].applied_delay_minutes}m must stay within [15, 45]`
    );
  }
});
