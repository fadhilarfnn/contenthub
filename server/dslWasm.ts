/* ============================================================
 * File      : dslWasm.ts
 * Proyek    : ContentHub (server)
 * Deskripsi : Validator DSL sisi server berbasis WebAssembly packages/dsl-rust
 *             (apps/web/src/lib/wasm/contenthub_dsl_bg.wasm) + kontrak contracts/dsl-rules/*.json
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  initSync,
  validate_dsl_bundle_wasm,
} from '../apps/web/src/lib/wasm/contenthub_dsl.js';
import type {
  ParseDiagnostic,
  ValidationIssue,
} from '../apps/web/src/lib/api/openapi.types.ts';
import {
  validateContentType,
  validatePlatform,
  type ContentType,
  type SafeZonePlatform,
} from './validation.ts';

const SERVER_DIR = path.dirname(fileURLToPath(import.meta.url));
const ROOT_DIR = path.resolve(SERVER_DIR, '..');
const DEFAULT_WASM_PATH = path.resolve(
  ROOT_DIR,
  'apps/web/src/lib/wasm/contenthub_dsl_bg.wasm'
);
const DEFAULT_RULES_DIR = path.resolve(ROOT_DIR, 'contracts/dsl-rules');

export interface ServerValidationReport {
  ruleset_id: string;
  ruleset_version: string;
  score: number;
  passed: boolean;
  hard_failure_count: number;
  guideline_count: number;
  evaluated_rule_count: number;
  parse_diagnostics: ParseDiagnostic[];
  issues: ValidationIssue[];
}

export interface ServerDslValidator {
  validateScript(
    scriptDsl: string,
    contentType: ContentType,
    defaultPlatform: SafeZonePlatform
  ): ServerValidationReport;
}

interface RawWasmBundleReport {
  ruleset_id?: string;
  ruleset_version?: string;
  score: number;
  passed: boolean;
  hard_failure_count: number;
  guideline_count: number;
  evaluated_rule_count: number;
  parse_diagnostics?: ParseDiagnostic[];
  issues?: ValidationIssue[];
}

interface LoadedRuleContracts {
  hookRulesJson: string;
  educationRulesJson: string;
  safeZoneRulesJson: string;
  hookVersion: string;
  educationVersion: string;
}

let wasmInitialized = false;

function resolveRulesDir(): string {
  const configured = process.env.DSL_RULES_DIR?.trim();
  if (configured) {
    const resolved = path.resolve(configured);
    if (fs.existsSync(resolved)) {
      return resolved;
    }
  }
  return DEFAULT_RULES_DIR;
}

function readContractFile(rulesDir: string, filename: string): { raw: string; version: string } {
  const baseWithSep = rulesDir.endsWith(path.sep) ? rulesDir : `${rulesDir}${path.sep}`;
  const fullPath = path.resolve(rulesDir, filename);
  if (!fullPath.startsWith(baseWithSep)) {
    throw new Error(`Path aturan di luar direktori kontrak: ${filename}`);
  }
  const raw = fs.readFileSync(fullPath, 'utf8');
  const parsed = JSON.parse(raw) as { version?: string; ruleset_version?: string };
  const version = parsed.ruleset_version || parsed.version || '1.0.0';
  return { raw, version };
}

function loadRuleContracts(rulesDir: string): LoadedRuleContracts {
  const hook = readContractFile(rulesDir, 'hook-stack.rules.json');
  const edu = readContractFile(rulesDir, 'education.rules.json');
  const safeZone = readContractFile(rulesDir, 'safe-zone.rules.json');

  return {
    hookRulesJson: hook.raw,
    educationRulesJson: edu.raw,
    safeZoneRulesJson: safeZone.raw,
    hookVersion: hook.version,
    educationVersion: edu.version,
  };
}

function ensureWasmInitialized(wasmPath: string): void {
  if (wasmInitialized) {
    return;
  }
  const wasmBytes = fs.readFileSync(wasmPath);
  initSync({ module: wasmBytes });
  wasmInitialized = true;
}

export function createWasmDslValidator(options?: {
  wasmPath?: string;
  rulesDir?: string;
}): ServerDslValidator {
  const wasmPath = options?.wasmPath ? path.resolve(options.wasmPath) : DEFAULT_WASM_PATH;
  const rulesDir = options?.rulesDir ? path.resolve(options.rulesDir) : resolveRulesDir();

  ensureWasmInitialized(wasmPath);
  const contracts = loadRuleContracts(rulesDir);

  return {
    validateScript(
      scriptDsl: string,
      contentType: ContentType,
      defaultPlatform: SafeZonePlatform
    ): ServerValidationReport {
      const validType = validateContentType(contentType);
      const validPlatform = validatePlatform(defaultPlatform);

      const rawJson = validate_dsl_bundle_wasm(
        scriptDsl,
        validType,
        contracts.hookRulesJson,
        contracts.educationRulesJson,
        contracts.safeZoneRulesJson,
        validPlatform
      );

      const parsed = JSON.parse(rawJson) as RawWasmBundleReport;
      const fallbackVersion =
        validType === 'education' ? contracts.educationVersion : contracts.hookVersion;

      return {
        ruleset_id: parsed.ruleset_id || (validType === 'education' ? 'BUNDLE_EDU_HOOK' : 'HOOK_STACK'),
        ruleset_version: parsed.ruleset_version || fallbackVersion,
        score: parsed.score,
        passed: parsed.passed,
        hard_failure_count: parsed.hard_failure_count ?? 0,
        guideline_count: parsed.guideline_count ?? 0,
        evaluated_rule_count: parsed.evaluated_rule_count ?? 0,
        parse_diagnostics: Array.isArray(parsed.parse_diagnostics) ? parsed.parse_diagnostics : [],
        issues: Array.isArray(parsed.issues) ? parsed.issues : [],
      };
    },
  };
}
