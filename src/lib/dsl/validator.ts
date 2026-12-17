/* ============================================================
 * File      : validator.ts
 * Proyek    : ContentHub
 * Deskripsi : Pure-function AST parser & evaluator berbasis kontrak contracts/dsl-rules/*.json
 *             (Paritas 1:1 dengan packages/dsl-rust sebagai fallback & uji Node)
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import educationRulesetRaw from '../../../contracts/dsl-rules/education.rules.json';
import hookStackRulesetRaw from '../../../contracts/dsl-rules/hook-stack.rules.json';
import safeZoneRulesetRaw from '../../../contracts/dsl-rules/safe-zone.rules.json';
import type {
  ScheduledSlot,
  ValidationIssue,
  ValidationSeverity,
  VerificationStatus,
} from '../../../apps/web/src/lib/api/openapi.types';

export interface TimeRange {
  startSec: number;
  endSec: number;
}

export interface DslBlock {
  tag: string;
  timeRange: TimeRange | null;
  lineStart: number;
  lineEnd: number;
  content: string;
  wordCount?: number;
}

export interface ParseDiagnostic {
  code: string;
  line_number: number;
  message: string;
}

export interface ScriptOverlaySpec {
  platform: SafeZonePlatformKey | null;
  boundingBox: OverlayBoundingBox;
  frameWidth: number;
  frameHeight: number;
  hasDisclaimer: boolean;
  lineStart: number;
  lineEnd: number;
}

export interface ParsedScriptDocument {
  blocks: DslBlock[];
  overlays: ScriptOverlaySpec[];
  diagnostics: ParseDiagnostic[];
  totalLines: number;
}

export interface RuleCheckSpec {
  type: string;
  anchor_block?: string;
  required_after?: string;
  target_blocks?: string[];
  forbidden_patterns?: string[];
  source_block?: string;
  required_markers?: string[];
  source_a?: string;
  source_b?: string;
  max_ratio?: number;
  primary_block?: string;
  companion_block?: string;
  max_gap_seconds?: number;
  target_block?: string;
  max_words?: number;
  max_start_sec?: number;
  max_end_sec?: number;
  accepted_blocks?: string[];
  required_submarkers?: string[];
  x_min_px?: number;
  x_max_px?: number;
  y_min_px?: number;
  y_max_px?: number;
  y_max_when_disclaimer_px?: number;
}

export interface RuleDefinition {
  id: string;
  ref_id: string;
  platform?: SafeZonePlatformKey;
  verification_status: VerificationStatus;
  name: string;
  severity: ValidationSeverity;
  weight: number;
  check: RuleCheckSpec;
  message: string;
  citation: string;
  reference_path: string;
}

export interface DslRulesetContract {
  schema_version: string;
  ruleset_id: string;
  content_type: string;
  index_reference: string;
  rules: RuleDefinition[];
}

export type SafeZonePlatformKey = 'tiktok' | 'youtube_shorts' | 'instagram_reels';

export interface PlatformSafeZoneSpec {
  ref_id: string;
  verification_status: VerificationStatus;
  disclaimer_bottom_margin_px_verified?: number;
  disclaimer_bottom_margin_pct_verified?: number;
  margins_px: {
    top: number;
    bottom: number;
    left: number;
    right: number;
  };
  margins_pct: {
    top: number;
    bottom: number;
    left: number;
    right: number;
  };
  safe_box_px: {
    x_min: number;
    x_max: number;
    y_min: number;
    y_max: number;
    width: number;
    height: number;
  };
}

export interface SafeZoneRulesetContract {
  schema_version: string;
  ruleset_id: string;
  reference_canvas: {
    width_px: number;
    height_px: number;
    aspect_ratio: string;
  };
  index_reference: string;
  platforms: Record<SafeZonePlatformKey, PlatformSafeZoneSpec>;
  rules: RuleDefinition[];
}

export interface OverlayBoundingBox {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface ScriptEvaluationSummary {
  score: number;
  passed: boolean;
  hardFailureCount: number;
  guidelineCount: number;
  unverifiedTriggeredCount: number;
  evaluatedRuleCount: number;
  blocks: DslBlock[];
  parseDiagnostics: ParseDiagnostic[];
  issues: ValidationIssue[];
}

export interface SafeZoneEvaluationSummary {
  passed: boolean;
  score: number;
  normalizedBox: OverlayBoundingBox;
  issues: ValidationIssue[];
}

export const EDUCATION_RULESET = educationRulesetRaw as unknown as DslRulesetContract;
export const HOOK_STACK_RULESET = hookStackRulesetRaw as unknown as DslRulesetContract;
export const SAFE_ZONE_RULESET = safeZoneRulesetRaw as unknown as SafeZoneRulesetContract;

const DEFAULT_CANVAS_W = SAFE_ZONE_RULESET.reference_canvas.width_px;
const DEFAULT_CANVAS_H = SAFE_ZONE_RULESET.reference_canvas.height_px;

/**
 * Mengurai naskah Markdown-DSL menjadi dokumen AST deterministik termasuk overlay inline & diagnostik.
 */
export function parseDslDocument(scriptDsl: string): ParsedScriptDocument {
  const lines = scriptDsl.split(/\r?\n/);
  const blocks: DslBlock[] = [];
  const overlays: ScriptOverlaySpec[] = [];
  const diagnostics: ParseDiagnostic[] = [];
  let activeBlock: DslBlock | null = null;

  for (let index = 0; index < lines.length; index += 1) {
    const lineNumber = index + 1;
    const trimmed = lines[index].trim();

    if (trimmed.length === 0 || trimmed.startsWith('//') || trimmed.startsWith('<!--')) {
      continue;
    }

    if (trimmed.startsWith('[')) {
      const closingBracketIndex = trimmed.indexOf(']');
      if (closingBracketIndex === -1) {
        diagnostics.push({
          code: 'PARSE_UNCLOSED_HEADER',
          line_number: lineNumber,
          message: 'Header blok dimulai dengan `[` tetapi tidak ditutup dengan `]`.',
        });
        continue;
      }

      const rawInside = trimmed.slice(1, closingBracketIndex).trim();
      if (!rawInside) {
        diagnostics.push({
          code: 'PARSE_EMPTY_TAG',
          line_number: lineNumber,
          message: 'Tag blok di dalam `[]` tidak boleh kosong.',
        });
        continue;
      }

      const tokens = rawInside.split(/\s+/);
      const tag = tokens[0].toUpperCase();
      if (!/^[A-Z0-9_/-]+$/.test(tag)) {
        diagnostics.push({
          code: 'PARSE_INVALID_TAG',
          line_number: lineNumber,
          message: `Tag blok \`${tag}\` mengandung karakter tidak valid.`,
        });
        continue;
      }

      let timeRange: TimeRange | null = null;
      const attrs: Record<string, string> = {};

      for (const token of tokens.slice(1)) {
        const eqIdx = token.indexOf('=');
        if (eqIdx > 0) {
          const key = token.slice(0, eqIdx).trim().toLowerCase();
          const val = token.slice(eqIdx + 1).trim().replace(/^["']|["']$/g, '');
          if (key) {
            attrs[key] = val;
          }
        } else if (timeRange === null && token.includes('-')) {
          const parsedRange = parseTimeRange(token);
          if (parsedRange) {
            timeRange = parsedRange;
          } else {
            diagnostics.push({
              code: 'PARSE_INVALID_TIMESTAMP',
              line_number: lineNumber,
              message: `Format timestamp \`${token}\` tidak valid atau end < start.`,
            });
          }
        }
      }

      if (activeBlock !== null) {
        activeBlock.wordCount = tokenizeWords(activeBlock.content).length;
        blocks.push(activeBlock);
      }

      const inlineRest = trimmed.slice(closingBracketIndex + 1).trim();
      activeBlock = {
        tag,
        timeRange,
        lineStart: lineNumber,
        lineEnd: lineNumber,
        content: inlineRest,
      };

      if (tag === 'OVERLAY') {
        const parsedOverlay = buildOverlaySpec(attrs, lineNumber, lineNumber, diagnostics);
        if (parsedOverlay) {
          overlays.push(parsedOverlay);
        }
      }
      continue;
    }

    if (activeBlock === null) {
      diagnostics.push({
        code: 'PARSE_ORPHAN_CONTENT',
        line_number: lineNumber,
        message: 'Teks ditemukan di luar blok DSL sebelum tag header `[TAG]` pertama.',
      });
      continue;
    }

    activeBlock.lineEnd = lineNumber;
    activeBlock.content = activeBlock.content ? `${activeBlock.content}\n${trimmed}` : trimmed;

    if (trimmed.toLowerCase().startsWith('overlay:')) {
      const rest = trimmed.slice('overlay:'.length).trim();
      const attrs: Record<string, string> = {};
      for (const token of rest.split(/\s+/)) {
        const eqIdx = token.indexOf('=');
        if (eqIdx > 0) {
          attrs[token.slice(0, eqIdx).toLowerCase()] = token
            .slice(eqIdx + 1)
            .replace(/^["']|["']$/g, '');
        }
      }
      const parsedOverlay = buildOverlaySpec(attrs, lineNumber, lineNumber, diagnostics);
      if (parsedOverlay) {
        overlays.push(parsedOverlay);
      }
    }
  }

  if (activeBlock !== null) {
    activeBlock.wordCount = tokenizeWords(activeBlock.content).length;
    blocks.push(activeBlock);
  }

  return {
    blocks,
    overlays,
    diagnostics,
    totalLines: lines.length,
  };
}

/**
 * Mengurai naskah Markdown-DSL menjadi daftar blok AST deterministik.
 */
export function parseDslBlocks(scriptDsl: string): DslBlock[] {
  return parseDslDocument(scriptDsl).blocks;
}

function buildOverlaySpec(
  attrs: Record<string, string>,
  lineStart: number,
  lineEnd: number,
  diagnostics: ParseDiagnostic[]
): ScriptOverlaySpec | null {
  const x = parseIntegerAttr(attrs.x);
  const y = parseIntegerAttr(attrs.y);
  const width = parseIntegerAttr(attrs.w ?? attrs.width);
  const height = parseIntegerAttr(attrs.h ?? attrs.height);

  if (x === null || y === null || width === null || height === null) {
    diagnostics.push({
      code: 'PARSE_INCOMPLETE_OVERLAY',
      line_number: lineStart,
      message: 'Deklarasi overlay memerlukan atribut numerik x, y, w/width, dan h/height.',
    });
    return null;
  }

  if (width <= 0 || height <= 0) {
    diagnostics.push({
      code: 'PARSE_INVALID_OVERLAY_BOUNDS',
      line_number: lineStart,
      message: 'Lebar dan tinggi kotak overlay harus bernilai positif (> 0).',
    });
    return null;
  }

  const rawPlatform = attrs.platform?.toLowerCase();
  const platform: SafeZonePlatformKey | null =
    rawPlatform === 'tiktok' ||
    rawPlatform === 'youtube_shorts' ||
    rawPlatform === 'instagram_reels'
      ? rawPlatform
      : null;

  const frameWidth = parseIntegerAttr(attrs.frame_w ?? attrs.frame_width) ?? DEFAULT_CANVAS_W;
  const frameHeight = parseIntegerAttr(attrs.frame_h ?? attrs.frame_height) ?? DEFAULT_CANVAS_H;
  const hasDisclaimer = attrs.disclaimer === 'true' || attrs.disclaimer === '1';

  return {
    platform,
    boundingBox: { x, y, width, height },
    frameWidth,
    frameHeight,
    hasDisclaimer,
    lineStart,
    lineEnd,
  };
}

function parseIntegerAttr(raw?: string): number | null {
  if (!raw) {
    return null;
  }
  const cleaned = raw.replace(/px$/i, '').trim();
  if (!/^-?\d+$/.test(cleaned)) {
    return null;
  }
  const parsed = Number.parseInt(cleaned, 10);
  return Number.isNaN(parsed) ? null : parsed;
}

function parseTimeRange(rawRange: string): TimeRange | null {
  const cleaned = rawRange.replace(/[()]/g, '').trim();
  const parts = cleaned.split('-');
  if (parts.length !== 2) {
    return null;
  }
  const startSec = parseTimestampSeconds(parts[0]);
  const endSec = parseTimestampSeconds(parts[1]);
  if (startSec === null || endSec === null || endSec < startSec) {
    return null;
  }
  return { startSec, endSec };
}

function parseTimestampSeconds(raw: string): number | null {
  const trimmed = raw.trim().replace(/s$/i, '');
  if (!trimmed) {
    return null;
  }
  if (trimmed.includes(':')) {
    const segments = trimmed.split(':');
    if (segments.length !== 2) {
      return null;
    }
    const mins = Number.parseFloat(segments[0]);
    const secs = Number.parseFloat(segments[1]);
    if (Number.isNaN(mins) || Number.isNaN(secs) || mins < 0 || secs < 0) {
      return null;
    }
    return mins * 60 + secs;
  }
  const value = Number.parseFloat(trimmed);
  if (Number.isNaN(value) || value < 0) {
    return null;
  }
  return value;
}

/**
 * Mengevaluasi naskah terhadap kontrak ruleset aktif (Hook Stack + Education bila tipe konten education)
 * serta blok `[OVERLAY ...]` inline bila ditemukan.
 */
export function evaluateDslScript(
  scriptDsl: string,
  contentType: 'education' | 'general' | 'viral',
  defaultPlatform?: SafeZonePlatformKey
): ScriptEvaluationSummary {
  const doc = parseDslDocument(scriptDsl);
  const activeRules: RuleDefinition[] = [
    ...HOOK_STACK_RULESET.rules,
    ...(contentType === 'education' ? EDUCATION_RULESET.rules : []),
  ];

  const issues: ValidationIssue[] = [];
  let penalty = 0;
  let evaluatedRuleCount = activeRules.length;

  for (const rule of activeRules) {
    const hit = evaluateSingleScriptRule(doc.blocks, rule.check);
    if (hit !== null) {
      penalty += rule.weight;
      issues.push({
        rule_id: rule.id,
        rule_name: rule.name,
        severity: rule.severity,
        verification_status: rule.verification_status,
        line_start: hit.lineStart,
        line_end: hit.lineEnd,
        message: rule.message,
        measured_detail: hit.measuredDetail,
        citation: rule.citation,
        reference_path: rule.reference_path,
      });
    }
  }

  for (const overlay of doc.overlays) {
    const targetPlatform = overlay.platform ?? defaultPlatform;
    if (!targetPlatform) {
      continue;
    }
    const platformRuleCount = SAFE_ZONE_RULESET.rules.filter(
      (r) => r.platform === targetPlatform
    ).length;
    evaluatedRuleCount += platformRuleCount;

    const sz = evaluatePlatformSafeZone(targetPlatform, overlay.boundingBox, {
      hasDisclaimer: overlay.hasDisclaimer,
      frameWidth: overlay.frameWidth,
      frameHeight: overlay.frameHeight,
    });
    for (const issue of sz.issues) {
      const ruleWeight =
        SAFE_ZONE_RULESET.rules.find((r) => r.id === issue.rule_id)?.weight ?? 0;
      penalty += ruleWeight;
      issues.push({
        ...issue,
        line_start: overlay.lineStart,
        line_end: overlay.lineEnd,
      });
    }
  }

  const score = Math.max(0, 100 - Math.min(100, penalty));
  const hardFailureCount = issues.filter((item) => item.severity === 'HARD_RULE').length;
  const guidelineCount = issues.filter((item) => item.severity === 'GUIDELINE').length;
  const unverifiedTriggeredCount = issues.filter(
    (item) => item.verification_status === '[UNVERIFIED]'
  ).length;

  return {
    score,
    passed: hardFailureCount === 0 && score >= 70,
    hardFailureCount,
    guidelineCount,
    unverifiedTriggeredCount,
    evaluatedRuleCount,
    blocks: doc.blocks,
    parseDiagnostics: doc.diagnostics,
    issues,
  };
}

interface RuleHit {
  lineStart: number | null;
  lineEnd: number | null;
  measuredDetail?: string;
}

function evaluateSingleScriptRule(blocks: DslBlock[], check: RuleCheckSpec): RuleHit | null {
  switch (check.type) {
    case 'require_opening_block':
      return checkOpeningBlock(blocks, check);
    case 'require_any_block':
      return checkRequireAnyBlock(blocks, check);
    case 'require_hook_modality_cues':
      return checkHookModalityCues(blocks, check);
    case 'require_block_order':
      return checkBlockOrder(blocks, check);
    case 'forbid_filler_phrases':
      return checkForbiddenPhrases(blocks, check);
    case 'require_signaling_cue':
      return checkSignalingCue(blocks, check);
    case 'max_text_overlap_ratio':
      return checkMaxTextOverlap(blocks, check);
    case 'require_timestamp_overlap':
      return checkTimestampOverlap(blocks, check);
    case 'max_words_per_block':
      return checkMaxWordsPerBlock(blocks, check);
    default:
      return null;
  }
}

function checkOpeningBlock(blocks: DslBlock[], check: RuleCheckSpec): RuleHit | null {
  const first = blocks[0];
  if (!first) {
    return {
      lineStart: 1,
      lineEnd: 1,
      measuredDetail: `Dokumen kosong; blok pembuka [${check.target_block ?? 'HOOK'}] tidak ditemukan.`,
    };
  }
  if (first.tag !== check.target_block) {
    return {
      lineStart: first.lineStart,
      lineEnd: first.lineEnd,
      measuredDetail: `Blok pembuka adalah [${first.tag}], seharusnya [${check.target_block}].`,
    };
  }
  if (first.timeRange) {
    if (typeof check.max_start_sec === 'number' && first.timeRange.startSec > check.max_start_sec) {
      return {
        lineStart: first.lineStart,
        lineEnd: first.lineEnd,
        measuredDetail: `Blok [${first.tag}] dimulai pada ${first.timeRange.startSec.toFixed(1)}s (maks ${check.max_start_sec.toFixed(1)}s).`,
      };
    }
    if (typeof check.max_end_sec === 'number' && first.timeRange.endSec > check.max_end_sec) {
      return {
        lineStart: first.lineStart,
        lineEnd: first.lineEnd,
        measuredDetail: `Durasi [${first.tag}] berakhir di ${first.timeRange.endSec.toFixed(1)}s (maks ${check.max_end_sec.toFixed(1)}s).`,
      };
    }
  }
  return null;
}

function checkRequireAnyBlock(blocks: DslBlock[], check: RuleCheckSpec): RuleHit | null {
  const accepted = check.accepted_blocks ?? [];
  const found = blocks.some((block) => accepted.includes(block.tag));
  if (found) {
    return null;
  }
  const lastBlock = blocks[blocks.length - 1];
  return {
    lineStart: lastBlock ? lastBlock.lineEnd : 1,
    lineEnd: lastBlock ? lastBlock.lineEnd : 1,
    measuredDetail: `Tidak ditemukan salah satu blok wajib: ${accepted.join(', ')}.`,
  };
}

function checkHookModalityCues(blocks: DslBlock[], check: RuleCheckSpec): RuleHit | null {
  const target = blocks.find((block) => block.tag === check.target_block);
  if (!target) {
    return null;
  }
  const lowered = target.content.toLowerCase();
  const required = check.required_submarkers ?? [];
  const missing = required.filter((marker) => !lowered.includes(marker.toLowerCase()));
  if (missing.length === 0) {
    return null;
  }
  return {
    lineStart: target.lineStart,
    lineEnd: target.lineEnd,
    measuredDetail: `Sub-penanda [${target.tag}] belum lengkap: ${missing.join(', ')}.`,
  };
}

function checkBlockOrder(blocks: DslBlock[], check: RuleCheckSpec): RuleHit | null {
  const anchorIndex = blocks.findIndex((block) => block.tag === check.anchor_block);
  if (anchorIndex === -1) {
    return {
      lineStart: 1,
      lineEnd: 1,
      measuredDetail: `Blok jangkar [${check.anchor_block}] tidak ditemukan.`,
    };
  }
  const afterIndex = blocks.findIndex(
    (block, idx) => idx > anchorIndex && block.tag === check.required_after
  );
  if (afterIndex !== -1) {
    return null;
  }
  const anchor = blocks[anchorIndex];
  return {
    lineStart: anchor.lineStart,
    lineEnd: anchor.lineEnd,
    measuredDetail: `Tidak ditemukan blok [${check.required_after}] setelah [${check.anchor_block}].`,
  };
}

function checkForbiddenPhrases(blocks: DslBlock[], check: RuleCheckSpec): RuleHit | null {
  const targetTags = new Set(check.target_blocks ?? []);
  const patterns = (check.forbidden_patterns ?? []).map((item) => item.toLowerCase());

  for (const block of blocks) {
    if (!targetTags.has(block.tag)) {
      continue;
    }
    const lowered = block.content.toLowerCase();
    const found = patterns.find((phrase) => lowered.includes(phrase));
    if (found) {
      return {
        lineStart: block.lineStart,
        lineEnd: block.lineEnd,
        measuredDetail: `Frasa pengisi terdeteksi: "${found}".`,
      };
    }
  }
  return null;
}

function checkSignalingCue(blocks: DslBlock[], check: RuleCheckSpec): RuleHit | null {
  const cueBlocks = blocks.filter((block) => block.tag === check.source_block);
  if (cueBlocks.length === 0) {
    const firstBlock = blocks[0];
    return {
      lineStart: firstBlock ? firstBlock.lineStart : 1,
      lineEnd: firstBlock ? firstBlock.lineEnd : 1,
      measuredDetail: `Blok [${check.source_block}] tidak ditemukan dalam naskah.`,
    };
  }

  const markers = (check.required_markers ?? []).map((marker) => marker.toLowerCase());
  for (const cueBlock of cueBlocks) {
    const lowered = cueBlock.content.toLowerCase();
    if (!markers.some((marker) => lowered.includes(marker))) {
      return {
        lineStart: cueBlock.lineStart,
        lineEnd: cueBlock.lineEnd,
        measuredDetail: `Blok [${check.source_block}] tidak mengandung isyarat penanda visual.`,
      };
    }
  }
  return null;
}

function checkMaxTextOverlap(blocks: DslBlock[], check: RuleCheckSpec): RuleHit | null {
  const sourceAText = blocks
    .filter((block) => block.tag === check.source_a)
    .map((block) => block.content)
    .join(' ');

  if (!sourceAText) {
    return null;
  }

  const maxRatio = check.max_ratio ?? 0.6;
  const sourceBBlocks = blocks.filter((block) => block.tag === check.source_b);
  for (const candidate of sourceBBlocks) {
    const overlap = computeWordOverlapRatio(sourceAText, candidate.content);
    if (overlap > maxRatio) {
      return {
        lineStart: candidate.lineStart,
        lineEnd: candidate.lineEnd,
        measuredDetail: `Rasio kemiripan kata ${Math.round(overlap * 100)}% melampaui ambang batas ${Math.round(maxRatio * 100)}%.`,
      };
    }
  }
  return null;
}

function checkTimestampOverlap(blocks: DslBlock[], check: RuleCheckSpec): RuleHit | null {
  const primaryBlocks = blocks.filter((block) => block.tag === check.primary_block);
  const companionBlocks = blocks.filter((block) => block.tag === check.companion_block);
  if (primaryBlocks.length === 0) {
    return null;
  }
  if (companionBlocks.length === 0) {
    return {
      lineStart: primaryBlocks[0].lineStart,
      lineEnd: primaryBlocks[0].lineEnd,
      measuredDetail: `Blok pendamping [${check.companion_block}] tidak ditemukan untuk [${check.primary_block}].`,
    };
  }

  const maxGap = check.max_gap_seconds ?? 1.0;
  for (const companion of companionBlocks) {
    if (!companion.timeRange) {
      continue;
    }
    const timedPrimaries = primaryBlocks.filter((item) => item.timeRange !== null);
    if (timedPrimaries.length === 0) {
      continue;
    }
    let minGap = Number.POSITIVE_INFINITY;
    for (const primary of timedPrimaries) {
      if (!primary.timeRange) {
        continue;
      }
      const gap = Math.max(
        0,
        companion.timeRange.startSec - primary.timeRange.endSec,
        primary.timeRange.startSec - companion.timeRange.endSec
      );
      minGap = Math.min(minGap, gap);
    }
    if (minGap > maxGap) {
      return {
        lineStart: companion.lineStart,
        lineEnd: companion.lineEnd,
        measuredDetail: `Selisih timestamp ${minGap.toFixed(1)}s melebihi batas kontiguitas ${maxGap.toFixed(1)}s.`,
      };
    }
  }
  return null;
}

function checkMaxWordsPerBlock(blocks: DslBlock[], check: RuleCheckSpec): RuleHit | null {
  const maxWords = check.max_words ?? 65;
  const matching = blocks.filter((block) => block.tag === check.target_block);
  for (const block of matching) {
    const wordCount = tokenizeWords(block.content).length;
    if (wordCount > maxWords) {
      return {
        lineStart: block.lineStart,
        lineEnd: block.lineEnd,
        measuredDetail: `Blok [${block.tag}] berisi ${wordCount} kata (batas maksimal ${maxWords} kata).`,
      };
    }
  }
  return null;
}

export function computeWordOverlapRatio(sourceText: string, candidateText: string): number {
  const sourceTokens = new Set(tokenizeWords(sourceText));
  const candidateTokens = new Set(tokenizeWords(candidateText));
  if (sourceTokens.size === 0 || candidateTokens.size === 0) {
    return 0;
  }
  let matched = 0;
  for (const token of candidateTokens) {
    if (sourceTokens.has(token)) {
      matched += 1;
    }
  }
  return matched / sourceTokens.size;
}

export function tokenizeWords(text: string): string[] {
  return text
    .toLowerCase()
    .split(/[^a-z0-9]+/i)
    .filter((word) => word.length >= 2);
}

/**
 * Menormalkan kotak overlay dari resolusi sumber (mis. 720x1280 atau 2160x3840) ke kanvas 1080x1920.
 */
export function normalizeBoxToCanvas(
  box: OverlayBoundingBox,
  frameWidth = DEFAULT_CANVAS_W,
  frameHeight = DEFAULT_CANVAS_H
): OverlayBoundingBox {
  const safeW = frameWidth > 0 ? frameWidth : DEFAULT_CANVAS_W;
  const safeH = frameHeight > 0 ? frameHeight : DEFAULT_CANVAS_H;
  if (safeW === DEFAULT_CANVAS_W && safeH === DEFAULT_CANVAS_H) {
    return { ...box };
  }
  const scaleX = DEFAULT_CANVAS_W / safeW;
  const scaleY = DEFAULT_CANVAS_H / safeH;
  return {
    x: Math.round(box.x * scaleX),
    y: Math.round(box.y * scaleY),
    width: Math.round(box.width * scaleX),
    height: Math.round(box.height * scaleY),
  };
}

/**
 * Mengevaluasi kotak overlay pada kanvas 1080x1920 terhadap contracts/dsl-rules/safe-zone.rules.json.
 */
export function evaluatePlatformSafeZone(
  platform: SafeZonePlatformKey,
  box: OverlayBoundingBox,
  options: { hasDisclaimer?: boolean; frameWidth?: number; frameHeight?: number } = {}
): SafeZoneEvaluationSummary {
  const hasDisclaimer = Boolean(options.hasDisclaimer);
  const normalizedBox = normalizeBoxToCanvas(box, options.frameWidth, options.frameHeight);
  const platformRules = SAFE_ZONE_RULESET.rules.filter((rule) => rule.platform === platform);
  const issues: ValidationIssue[] = [];
  let penalty = 0;

  const xEnd = normalizedBox.x + normalizedBox.width;
  const yEnd = normalizedBox.y + normalizedBox.height;

  for (const rule of platformRules) {
    const check = rule.check;
    let measuredDetail: string | undefined;

    if (check.type === 'bounding_box_vertical') {
      const yMin = check.y_min_px ?? 0;
      const yMax = check.y_max_px ?? DEFAULT_CANVAS_H;
      if (normalizedBox.y < yMin || yEnd > yMax) {
        measuredDetail = `Rentang vertikal Y=${normalizedBox.y}..${yEnd}px keluar dari batas aman ${yMin}..${yMax}px.`;
      }
    } else if (check.type === 'bounding_box_horizontal') {
      const xMin = check.x_min_px ?? 0;
      const xMax = check.x_max_px ?? DEFAULT_CANVAS_W;
      if (normalizedBox.x < xMin || xEnd > xMax) {
        measuredDetail = `Rentang horizontal X=${normalizedBox.x}..${xEnd}px keluar dari batas aman ${xMin}..${xMax}px.`;
      }
    } else if (check.type === 'disclaimer_bottom_clearance') {
      const yMax = check.y_max_when_disclaimer_px ?? DEFAULT_CANVAS_H;
      if (hasDisclaimer && yEnd > yMax) {
        measuredDetail = `Batas bawah Y=${yEnd}px melampaui batas disclaimer ${yMax}px (40% area bawah).`;
      }
    } else if (check.type === 'bounding_box_envelope') {
      const xMin = check.x_min_px ?? 0;
      const xMax = check.x_max_px ?? DEFAULT_CANVAS_W;
      const yMin = check.y_min_px ?? 0;
      const yMax = check.y_max_px ?? DEFAULT_CANVAS_H;
      if (normalizedBox.x < xMin || xEnd > xMax || normalizedBox.y < yMin || yEnd > yMax) {
        measuredDetail = `Kotak (${normalizedBox.x}..${xEnd}px, ${normalizedBox.y}..${yEnd}px) keluar dari envelope ${xMin}..${xMax}px × ${yMin}..${yMax}px.`;
      }
    }

    if (measuredDetail) {
      penalty += rule.weight;
      issues.push({
        rule_id: rule.id,
        rule_name: rule.name,
        severity: rule.severity,
        verification_status: rule.verification_status,
        line_start: null,
        line_end: null,
        message: rule.message,
        measured_detail: measuredDetail,
        citation: rule.citation,
        reference_path: rule.reference_path,
      });
    }
  }

  const hasHardViolation = issues.some((issue) => issue.severity === 'HARD_RULE');
  return {
    passed: !hasHardViolation,
    score: Math.max(0, 100 - Math.min(100, penalty)),
    normalizedBox,
    issues,
  };
}

/**
 * Menyusun jadwal batch upload berjeda deterministik/acak antar akun untuk mencegah spam flag.
 */
export function computeDeterministicStaggeredSchedule(
  baseIsoTimestamp: string,
  accounts: Array<{ variantId: string; handle: string; platform: 'youtube' | 'instagram' | 'tiktok' }>,
  minMinutes: number,
  maxMinutes: number,
  seedOffset = 7
): ScheduledSlot[] {
  if (accounts.length === 0) {
    return [];
  }
  const safeMin = Math.max(1, Math.min(minMinutes, maxMinutes));
  const safeMax = Math.max(safeMin, maxMinutes);
  const span = safeMax - safeMin + 1;

  let cursorMs = new Date(baseIsoTimestamp).getTime();

  return accounts.map((account, index) => {
    let appliedDelay = 0;
    if (index > 0) {
      const pseudoRandomStep = (((index * 17 + seedOffset * 13) % span) + span) % span;
      appliedDelay = safeMin + pseudoRandomStep;
      cursorMs += appliedDelay * 60_000;
    }
    return {
      variant_id: account.variantId,
      account_handle: account.handle,
      platform: account.platform,
      scheduled_at: new Date(cursorMs).toISOString(),
      applied_delay_minutes: appliedDelay,
    };
  });
}
