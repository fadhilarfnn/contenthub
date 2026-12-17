/* ============================================================
 * File      : wasmBridge.ts
 * Proyek    : ContentHub
 * Deskripsi : Jembatan eksekusi browser langsung ke artefak WebAssembly packages/dsl-rust
 *             (apps/web/src/lib/wasm/contenthub_dsl_bg.wasm) dengan fallback deterministik 1:1
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import initWasm, {
  validate_dsl_bundle_wasm,
  validate_safe_zone_wasm,
} from '../../../apps/web/src/lib/wasm/contenthub_dsl.js';
import wasmUrl from '../../../apps/web/src/lib/wasm/contenthub_dsl_bg.wasm?url';
import type { ValidationIssue } from '../../../apps/web/src/lib/api/openapi.types';
import {
  EDUCATION_RULESET,
  HOOK_STACK_RULESET,
  SAFE_ZONE_RULESET,
  evaluateDslScript,
  evaluatePlatformSafeZone,
  type DslBlock,
  type OverlayBoundingBox,
  type ParseDiagnostic,
  type SafeZoneEvaluationSummary,
  type SafeZonePlatformKey,
  type ScriptEvaluationSummary,
} from './validator';

const HOOK_RULESET_JSON = JSON.stringify(HOOK_STACK_RULESET);
const EDUCATION_RULESET_JSON = JSON.stringify(EDUCATION_RULESET);
const SAFE_ZONE_RULESET_JSON = JSON.stringify(SAFE_ZONE_RULESET);

interface RustDslBlockWire {
  tag: string;
  time_range: { start_sec: number; end_sec: number } | null;
  line_start: number;
  line_end: number;
  content: string;
  word_count: number;
}

interface RustValidationReportWire {
  score: number;
  passed: boolean;
  hard_failure_count: number;
  guideline_count: number;
  unverified_triggered_count: number;
  evaluated_rule_count: number;
  blocks: RustDslBlockWire[];
  parse_diagnostics: ParseDiagnostic[];
  issues: ValidationIssue[];
}

interface RustSafeZoneReportWire {
  score: number;
  passed: boolean;
  normalized_box: OverlayBoundingBox;
  issues: ValidationIssue[];
}

let wasmReady = false;
let wasmInitPromise: Promise<boolean> | null = null;

/**
 * Menginisialisasi biner WebAssembly packages/dsl-rust satu kali per sesi browser.
 */
export function initDslWasm(): Promise<boolean> {
  if (wasmReady) {
    return Promise.resolve(true);
  }
  if (wasmInitPromise) {
    return wasmInitPromise;
  }

  wasmInitPromise = initWasm({ module_or_path: wasmUrl })
    .then(() => {
      wasmReady = true;
      return true;
    })
    .catch(() => {
      wasmReady = false;
      return false;
    });

  return wasmInitPromise;
}

export function isDslWasmReady(): boolean {
  return wasmReady;
}

/**
 * Mengevaluasi naskah DSL melalui Rust WASM (bila siap) atau fallback TS 1:1.
 */
export function evaluateDslWithWasm(
  scriptDsl: string,
  contentType: 'education' | 'general' | 'viral',
  defaultPlatform: SafeZonePlatformKey = 'tiktok'
): ScriptEvaluationSummary & { engine: 'rust-wasm' | 'ts-fallback' } {
  if (!wasmReady) {
    return {
      ...evaluateDslScript(scriptDsl, contentType, defaultPlatform),
      engine: 'ts-fallback',
    };
  }

  const rawJson = validate_dsl_bundle_wasm(
    scriptDsl,
    contentType,
    HOOK_RULESET_JSON,
    EDUCATION_RULESET_JSON,
    SAFE_ZONE_RULESET_JSON,
    defaultPlatform
  );
  const parsed = JSON.parse(rawJson) as RustValidationReportWire;

  const blocks: DslBlock[] = parsed.blocks.map((block) => ({
    tag: block.tag,
    timeRange: block.time_range
      ? { startSec: block.time_range.start_sec, endSec: block.time_range.end_sec }
      : null,
    lineStart: block.line_start,
    lineEnd: block.line_end,
    content: block.content,
    wordCount: block.word_count,
  }));

  return {
    score: parsed.score,
    passed: parsed.passed,
    hardFailureCount: parsed.hard_failure_count,
    guidelineCount: parsed.guideline_count,
    unverifiedTriggeredCount: parsed.unverified_triggered_count,
    evaluatedRuleCount: parsed.evaluated_rule_count,
    blocks,
    parseDiagnostics: parsed.parse_diagnostics ?? [],
    issues: parsed.issues,
    engine: 'rust-wasm',
  };
}

/**
 * Mengevaluasi kotak UI Safe Zone melalui Rust WASM (bila siap) atau fallback TS 1:1.
 */
export function evaluateSafeZoneWithWasm(
  platform: SafeZonePlatformKey,
  box: OverlayBoundingBox,
  options: { hasDisclaimer?: boolean; frameWidth?: number; frameHeight?: number } = {}
): SafeZoneEvaluationSummary & { engine: 'rust-wasm' | 'ts-fallback' } {
  const frameWidth = options.frameWidth ?? 1080;
  const frameHeight = options.frameHeight ?? 1920;
  const hasDisclaimer = Boolean(options.hasDisclaimer);

  if (!wasmReady) {
    return {
      ...evaluatePlatformSafeZone(platform, box, options),
      engine: 'ts-fallback',
    };
  }

  const rawJson = validate_safe_zone_wasm(
    platform,
    box.x,
    box.y,
    box.width,
    box.height,
    frameWidth,
    frameHeight,
    hasDisclaimer,
    SAFE_ZONE_RULESET_JSON
  );
  const parsed = JSON.parse(rawJson) as RustSafeZoneReportWire;

  return {
    passed: parsed.passed,
    score: parsed.score,
    normalizedBox: parsed.normalized_box,
    issues: parsed.issues,
    engine: 'rust-wasm',
  };
}
