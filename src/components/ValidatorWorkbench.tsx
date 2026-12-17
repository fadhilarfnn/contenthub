/* ============================================================
 * File      : ValidatorWorkbench.tsx
 * Proyek    : ContentHub
 * Deskripsi : Workbench interaktif Validator Naskah DSL (Rust WASM) &
 *             Inspektur Kanvas 9:16 UI Safe Zone (TikTok, Shorts, Reels)
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import React, { useEffect, useMemo, useState } from 'react';
import { AlertTriangle, CheckCircle2, Info, RotateCcw } from 'lucide-react';
import { DSL_SCRIPT_PRESETS } from '../data/foundationCatalog';
import {
  SAFE_ZONE_RULESET,
  type OverlayBoundingBox,
  type SafeZonePlatformKey,
} from '../lib/dsl/validator';
import {
  evaluateDslWithWasm,
  evaluateSafeZoneWithWasm,
  initDslWasm,
  isDslWasmReady,
} from '../lib/dsl/wasmBridge';

const PLATFORM_LABELS: Record<SafeZonePlatformKey, string> = {
  tiktok: 'TikTok (9:16 Verified)',
  youtube_shorts: 'YouTube Shorts (9:16 Verified)',
  instagram_reels: 'Instagram Reels (9:16 Hybrid)',
};

interface ResolutionOption {
  id: string;
  label: string;
  width: number;
  height: number;
}

const RESOLUTION_OPTIONS: ResolutionOption[] = [
  { id: '1080x1920', label: '1080×1920 (FHD)', width: 1080, height: 1920 },
  { id: '720x1280', label: '720×1280 (HD)', width: 720, height: 1280 },
  { id: '2160x3840', label: '2160×3840 (4K)', width: 2160, height: 3840 },
];

const DEFAULT_SAFE_BOX: OverlayBoundingBox = {
  x: 160,
  y: 340,
  width: 560,
  height: 320,
};

export const ValidatorWorkbench: React.FC = () => {
  const [wasmReady, setWasmReady] = useState<boolean>(isDslWasmReady);
  const [selectedPresetId, setSelectedPresetId] = useState<string>(DSL_SCRIPT_PRESETS[0].id);
  const [contentType, setContentType] = useState<'education' | 'general' | 'viral'>(
    DSL_SCRIPT_PRESETS[0].contentType
  );
  const [scriptText, setScriptText] = useState<string>(DSL_SCRIPT_PRESETS[0].script);

  const [platform, setPlatform] = useState<SafeZonePlatformKey>('tiktok');
  const [resolutionId, setResolutionId] = useState<string>('1080x1920');
  const [overlayBox, setOverlayBox] = useState<OverlayBoundingBox>(DEFAULT_SAFE_BOX);
  const [hasDisclaimer, setHasDisclaimer] = useState<boolean>(false);

  useEffect(() => {
    let active = true;
    initDslWasm().then((loaded) => {
      if (active) {
        setWasmReady(loaded);
      }
    });
    return () => {
      active = false;
    };
  }, []);

  const activeResolution = useMemo(
    () => RESOLUTION_OPTIONS.find((item) => item.id === resolutionId) ?? RESOLUTION_OPTIONS[0],
    [resolutionId]
  );

  const scriptEvaluation = useMemo(
    () => evaluateDslWithWasm(scriptText, contentType, platform),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [scriptText, contentType, platform, wasmReady]
  );

  const safeZoneEvaluation = useMemo(
    () =>
      evaluateSafeZoneWithWasm(platform, overlayBox, {
        hasDisclaimer,
        frameWidth: activeResolution.width,
        frameHeight: activeResolution.height,
      }),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [platform, overlayBox, hasDisclaimer, activeResolution, wasmReady]
  );

  const activePlatformSpec = SAFE_ZONE_RULESET.platforms[platform];
  const previewBox = safeZoneEvaluation.normalizedBox;

  const handleSelectPreset = (presetId: string): void => {
    const found = DSL_SCRIPT_PRESETS.find((item) => item.id === presetId);
    if (!found) {
      return;
    }
    setSelectedPresetId(found.id);
    setContentType(found.contentType);
    setScriptText(found.script);
  };

  const handleResolutionChange = (nextResId: string): void => {
    const nextRes = RESOLUTION_OPTIONS.find((item) => item.id === nextResId);
    if (!nextRes) {
      return;
    }
    const scaleX = nextRes.width / activeResolution.width;
    const scaleY = nextRes.height / activeResolution.height;
    setResolutionId(nextRes.id);
    setOverlayBox((prev) => ({
      x: Math.round(prev.x * scaleX),
      y: Math.round(prev.y * scaleY),
      width: Math.round(prev.width * scaleX),
      height: Math.round(prev.height * scaleY),
    }));
  };

  const updateBoxField = (field: keyof OverlayBoundingBox, rawValue: string): void => {
    const parsed = Number.parseInt(rawValue, 10);
    if (Number.isNaN(parsed)) {
      return;
    }
    const maxBound =
      field === 'x' || field === 'width' ? activeResolution.width : activeResolution.height;
    setOverlayBox((prev) => ({
      ...prev,
      [field]: Math.max(0, Math.min(maxBound, parsed)),
    }));
  };

  const applyScaledSafeBox = (baseBox: OverlayBoundingBox): void => {
    const scaleX = activeResolution.width / 1080;
    const scaleY = activeResolution.height / 1920;
    setOverlayBox({
      x: Math.round(baseBox.x * scaleX),
      y: Math.round(baseBox.y * scaleY),
      width: Math.round(baseBox.width * scaleX),
      height: Math.round(baseBox.height * scaleY),
    });
  };

  return (
    <div className="space-y-10" data-dsl-engine={scriptEvaluation.engine}>
      {/* PART A: DSL Script Validator */}
      <section aria-labelledby="dsl-validator-heading" className="space-y-4">
        <div className="flex flex-wrap items-baseline justify-between gap-4">
          <div>
            <h2 id="dsl-validator-heading" className="text-base font-semibold text-slate-900">
              01. Validator Naskah DSL Berbasis Bukti (CTML Mayer, Hook Stack &amp; Inline Overlay)
            </h2>
            <p className="text-xs text-slate-600 mt-0.5">
              Dievaluasi real-time oleh{' '}
              <code className="font-mono text-slate-800">packages/dsl-rust</code> terhadap{' '}
              <code className="font-mono text-slate-800">education.rules.json</code>,{' '}
              <code className="font-mono text-slate-800">hook-stack.rules.json</code>, dan{' '}
              <code className="font-mono text-slate-800">safe-zone.rules.json</code>.
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <label htmlFor="preset-select" className="text-xs font-medium text-slate-700">
              Contoh Naskah:
            </label>
            <select
              id="preset-select"
              value={selectedPresetId}
              onChange={(event) => handleSelectPreset(event.target.value)}
              className="px-2.5 py-1.5 text-xs border border-slate-300 rounded bg-white text-slate-900 focus:outline-2 focus:outline-blue-700"
            >
              {DSL_SCRIPT_PRESETS.map((preset) => (
                <option key={preset.id} value={preset.id}>
                  {preset.label}
                </option>
              ))}
            </select>

            <label
              htmlFor="content-type-select"
              className="text-xs font-medium text-slate-700 ml-2"
            >
              Skema:
            </label>
            <select
              id="content-type-select"
              value={contentType}
              onChange={(event) =>
                setContentType(event.target.value as 'education' | 'general' | 'viral')
              }
              className="px-2.5 py-1.5 text-xs border border-slate-300 rounded bg-white text-slate-900 focus:outline-2 focus:outline-blue-700"
            >
              <option value="education">Edukasi (Mayer + Hook)</option>
              <option value="viral">Viral / Umum (Hook Stack)</option>
              <option value="general">General (Hook Stack)</option>
            </select>
          </div>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
          {/* Editor Column */}
          <div className="lg:col-span-6 border border-slate-200 bg-white">
            <div className="flex items-center justify-between px-4 py-2.5 border-b border-slate-200 bg-slate-50 text-xs text-slate-600">
              <label htmlFor="dsl-script-textarea" className="font-medium text-slate-800">
                Editor Naskah Markdown-DSL (<code className="font-mono">script.md</code>)
              </label>
              <span className="font-mono tabular-nums">
                {scriptEvaluation.blocks.length} blok terdeteksi ·{' '}
                {scriptEvaluation.evaluatedRuleCount} aturan diperiksa
              </span>
            </div>
            <textarea
              id="dsl-script-textarea"
              rows={18}
              value={scriptText}
              onChange={(event) => setScriptText(event.target.value)}
              spellCheck={false}
              className="w-full p-4 font-mono text-xs leading-relaxed text-slate-900 bg-white focus:outline-none focus:ring-2 focus:ring-inset focus:ring-blue-700 resize-y"
            />
          </div>

          {/* Diagnostic Results Column */}
          <div className="lg:col-span-6 border border-slate-200 bg-white">
            <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 border-b border-slate-200 bg-slate-50">
              <div className="flex items-center gap-2">
                {scriptEvaluation.passed ? (
                  <CheckCircle2 className="w-4 h-4 text-emerald-700 shrink-0" aria-hidden="true" />
                ) : (
                  <AlertTriangle className="w-4 h-4 text-red-700 shrink-0" aria-hidden="true" />
                )}
                <span
                  className={`text-xs font-semibold ${
                    scriptEvaluation.passed ? 'text-emerald-800' : 'text-red-800'
                  }`}
                >
                  {scriptEvaluation.passed ? 'Validasi Lulus' : 'Validasi Ditolak (Perlu Revisi)'}
                </span>
              </div>

              <div className="flex items-center gap-3 text-xs text-slate-600 font-mono tabular-nums">
                <span>
                  Skor: <strong className="text-slate-900">{scriptEvaluation.score}/100</strong>
                </span>
                <span aria-hidden="true">·</span>
                <span>Hard Rule: {scriptEvaluation.hardFailureCount}</span>
                <span aria-hidden="true">·</span>
                <span>Guideline: {scriptEvaluation.guidelineCount}</span>
              </div>
            </div>

            {scriptEvaluation.parseDiagnostics.length > 0 && (
              <div className="px-4 py-3 border-b border-amber-200 bg-amber-50/70 space-y-1 text-xs">
                <p className="font-semibold text-amber-900">
                  Diagnostik Sintaks Parser ({scriptEvaluation.parseDiagnostics.length})
                </p>
                <ul className="space-y-1 text-amber-900">
                  {scriptEvaluation.parseDiagnostics.map((diag, idx) => (
                    <li key={`${diag.code}-${diag.line_number}-${idx}`} className="font-mono text-[11px]">
                      Baris {diag.line_number} · {diag.code}: {diag.message}
                    </li>
                  ))}
                </ul>
              </div>
            )}

            {scriptEvaluation.issues.length === 0 ? (
              <div className="p-6 text-xs text-slate-700 space-y-2">
                <p className="font-semibold text-emerald-800">
                  Seluruh aturan kontrak terpenuhi (0 pelanggaran).
                </p>
                <p className="text-slate-600">
                  Naskah mematuhi struktur pembuka 0–3 detik, prinsip Redundancy &amp; Contiguity
                  Mayer (2009), penyertaan blok [ANALOGI] setelah [KONSEP_INTI], serta arahan
                  penutup.
                </p>
              </div>
            ) : (
              <ul className="divide-y divide-slate-200 max-h-[430px] overflow-y-auto">
                {scriptEvaluation.issues.map((issue, idx) => (
                  <li
                    key={`${issue.rule_id}-${issue.line_start ?? 'na'}-${idx}`}
                    className="p-4 space-y-1.5 text-xs"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2 font-mono">
                        <span className="font-semibold text-slate-900">{issue.rule_id}</span>
                        <span aria-hidden="true" className="text-slate-400">
                          ·
                        </span>
                        <span
                          className={
                            issue.severity === 'HARD_RULE'
                              ? 'font-semibold text-red-700'
                              : 'font-medium text-amber-700'
                          }
                        >
                          {issue.severity}
                        </span>
                        <span aria-hidden="true" className="text-slate-400">
                          ·
                        </span>
                        <span
                          className={
                            issue.verification_status === '[UNVERIFIED]'
                              ? 'text-amber-800 font-medium'
                              : 'text-emerald-800'
                          }
                        >
                          {issue.verification_status}
                        </span>
                      </div>

                      {issue.line_start !== null && (
                        <span className="font-mono tabular-nums text-slate-500">
                          Baris {issue.line_start}
                          {issue.line_end && issue.line_end !== issue.line_start
                            ? `–${issue.line_end}`
                            : ''}
                        </span>
                      )}
                    </div>

                    <p className="text-slate-800 leading-relaxed">{issue.message}</p>

                    {issue.measured_detail && (
                      <p className="font-mono text-[11px] text-slate-700">
                        Pengukuran: {issue.measured_detail}
                      </p>
                    )}

                    <div className="text-slate-500 pt-0.5 space-y-0.5">
                      <p>Rujukan: {issue.citation}</p>
                      <p className="font-mono text-[11px] text-slate-500">
                        File: {issue.reference_path}
                      </p>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      </section>

      {/* PART B: 1080x1920 Platform UI Safe Zone Inspector */}
      <section aria-labelledby="safe-zone-heading" className="space-y-4">
        <div className="flex flex-wrap items-baseline justify-between gap-4">
          <div>
            <h2 id="safe-zone-heading" className="text-base font-semibold text-slate-900">
              02. Simulator Kanvas 9:16 Platform UI Safe Zone (Normalisasi Otomatis ke 1080×1920)
            </h2>
            <p className="text-xs text-slate-600 mt-0.5">
              Menguji posisi teks/elemen penting terhadap kontrak{' '}
              <code className="font-mono text-slate-800">contracts/dsl-rules/safe-zone.rules.json</code>.
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <div className="flex items-center gap-2">
              <label htmlFor="resolution-select" className="text-xs font-medium text-slate-700">
                Resolusi Sumber:
              </label>
              <select
                id="resolution-select"
                value={resolutionId}
                onChange={(event) => handleResolutionChange(event.target.value)}
                className="px-2.5 py-1.5 text-xs font-mono tabular-nums border border-slate-300 rounded bg-white text-slate-900 focus:outline-2 focus:outline-blue-700"
              >
                {RESOLUTION_OPTIONS.map((opt) => (
                  <option key={opt.id} value={opt.id}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </div>

            <div className="flex items-center gap-1 p-1 bg-slate-200/70 rounded">
              {(['tiktok', 'youtube_shorts', 'instagram_reels'] as SafeZonePlatformKey[]).map(
                (key) => (
                  <button
                    key={key}
                    type="button"
                    onClick={() => setPlatform(key)}
                    className={`px-3 py-1.5 text-xs font-medium rounded transition-colors whitespace-nowrap shrink-0 ${
                      platform === key
                        ? 'bg-white text-slate-900 shadow-xs'
                        : 'text-slate-600 hover:text-slate-900'
                    }`}
                  >
                    {PLATFORM_LABELS[key]}
                  </button>
                )
              )}
            </div>
          </div>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 border border-slate-200 bg-white p-5">
          {/* 9:16 Scaled Visual Canvas (216x384 = 1/5 scale of 1080x1920) */}
          <div className="lg:col-span-4 flex flex-col items-center justify-center">
            <div
              data-testid="safe-zone-canvas"
              className="relative w-[216px] h-[384px] bg-slate-900 border border-slate-400 overflow-hidden select-none"
              aria-label={`Pratinjau kanvas 1080x1920 untuk ${PLATFORM_LABELS[platform]}`}
            >
              {/* Top Danger Overlay */}
              <div
                style={{ height: `${activePlatformSpec.margins_pct.top}%` }}
                className="absolute inset-x-0 top-0 bg-red-500/25 border-b border-red-400/60 flex items-center justify-center text-[10px] font-mono text-red-100"
              >
                Top UI ({activePlatformSpec.margins_px.top}px)
              </div>

              {/* Bottom Danger Overlay */}
              <div
                style={{
                  height: `${
                    platform === 'instagram_reels' && hasDisclaimer
                      ? activePlatformSpec.disclaimer_bottom_margin_pct_verified ?? 40
                      : activePlatformSpec.margins_pct.bottom
                  }%`,
                }}
                className="absolute inset-x-0 bottom-0 bg-red-500/25 border-t border-red-400/60 flex items-center justify-center text-[10px] font-mono text-red-100 text-center px-2"
              >
                Bottom Caption/CTA (
                {platform === 'instagram_reels' && hasDisclaimer
                  ? activePlatformSpec.disclaimer_bottom_margin_px_verified
                  : activePlatformSpec.margins_px.bottom}
                px)
              </div>

              {/* Left Danger Overlay */}
              <div
                style={{ width: `${activePlatformSpec.margins_pct.left}%` }}
                className="absolute inset-y-0 left-0 bg-amber-500/15 border-r border-amber-300/40"
              />

              {/* Right Action Rail Danger Overlay */}
              <div
                style={{ width: `${activePlatformSpec.margins_pct.right}%` }}
                className="absolute inset-y-0 right-0 bg-amber-500/20 border-l border-amber-300/50 flex items-center justify-center"
              >
                <span className="-rotate-90 whitespace-nowrap text-[10px] font-mono text-amber-100">
                  Right Rail ({activePlatformSpec.margins_px.right}px)
                </span>
              </div>

              {/* User Text/Headline Bounding Box (Normalized 1080x1920 Coordinates) */}
              <div
                style={{
                  left: `${(previewBox.x / 1080) * 100}%`,
                  top: `${(previewBox.y / 1920) * 100}%`,
                  width: `${(previewBox.width / 1080) * 100}%`,
                  height: `${(previewBox.height / 1920) * 100}%`,
                }}
                className={`absolute z-10 shadow-sm border-2 flex items-center justify-center text-[10px] font-mono font-semibold px-1 text-center transition-colors ${
                  safeZoneEvaluation.issues.length === 0
                    ? 'border-emerald-400 bg-emerald-600/80 text-white'
                    : 'border-red-300 bg-red-700/85 text-white'
                }`}
              >
                Overlay ({previewBox.x},{previewBox.y})
              </div>
            </div>
            <p className="mt-2 text-[11px] font-mono tabular-nums text-slate-500">
              Skala 1:5 · Ternormalisasi ke 1080×1920 px
            </p>
          </div>

          {/* Controls & Safe Zone Diagnostics */}
          <div className="lg:col-span-8 space-y-5">
            <div className="flex flex-wrap items-center justify-between gap-3 pb-3 border-b border-slate-200">
              <div className="text-xs text-slate-700">
                <span className="font-semibold text-slate-900">Kotak Aman Resmi:</span>{' '}
                <span className="font-mono tabular-nums">
                  X: {activePlatformSpec.safe_box_px.x_min}..{activePlatformSpec.safe_box_px.x_max}
                  px · Y: {activePlatformSpec.safe_box_px.y_min}..
                  {platform === 'instagram_reels' && hasDisclaimer
                    ? 1152
                    : activePlatformSpec.safe_box_px.y_max}
                  px
                </span>{' '}
                <span aria-hidden="true">·</span> Status Sumber:{' '}
                <span
                  className={
                    activePlatformSpec.verification_status === 'Verified'
                      ? 'font-medium text-emerald-800'
                      : 'font-medium text-amber-800'
                  }
                >
                  {activePlatformSpec.verification_status}
                </span>
              </div>

              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => applyScaledSafeBox({ x: 520, y: 1180, width: 380, height: 240 })}
                  className="px-2.5 py-1 text-xs font-medium text-slate-700 border border-slate-300 rounded hover:bg-slate-50 whitespace-nowrap shrink-0"
                >
                  Uji Tabrakan Caption
                </button>
                <button
                  type="button"
                  onClick={() => {
                    applyScaledSafeBox(DEFAULT_SAFE_BOX);
                    setHasDisclaimer(false);
                  }}
                  className="inline-flex items-center gap-1 px-2.5 py-1 text-xs font-medium text-slate-700 border border-slate-300 rounded hover:bg-slate-50 whitespace-nowrap shrink-0"
                >
                  <RotateCcw className="w-3 h-3" aria-hidden="true" />
                  <span>Reset Posisi Aman</span>
                </button>
              </div>
            </div>

            <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
              <div>
                <label htmlFor="box-x" className="block text-xs font-medium text-slate-700 mb-1">
                  Posisi X (px)
                </label>
                <input
                  id="box-x"
                  type="number"
                  min={0}
                  max={activeResolution.width}
                  value={overlayBox.x}
                  onChange={(e) => updateBoxField('x', e.target.value)}
                  className="w-full px-2.5 py-1.5 text-xs font-mono tabular-nums border border-slate-300 rounded"
                />
              </div>
              <div>
                <label htmlFor="box-y" className="block text-xs font-medium text-slate-700 mb-1">
                  Posisi Y (px)
                </label>
                <input
                  id="box-y"
                  type="number"
                  min={0}
                  max={activeResolution.height}
                  value={overlayBox.y}
                  onChange={(e) => updateBoxField('y', e.target.value)}
                  className="w-full px-2.5 py-1.5 text-xs font-mono tabular-nums border border-slate-300 rounded"
                />
              </div>
              <div>
                <label
                  htmlFor="box-width"
                  className="block text-xs font-medium text-slate-700 mb-1"
                >
                  Lebar (px)
                </label>
                <input
                  id="box-width"
                  type="number"
                  min={40}
                  max={activeResolution.width}
                  value={overlayBox.width}
                  onChange={(e) => updateBoxField('width', e.target.value)}
                  className="w-full px-2.5 py-1.5 text-xs font-mono tabular-nums border border-slate-300 rounded"
                />
              </div>
              <div>
                <label
                  htmlFor="box-height"
                  className="block text-xs font-medium text-slate-700 mb-1"
                >
                  Tinggi (px)
                </label>
                <input
                  id="box-height"
                  type="number"
                  min={40}
                  max={activeResolution.height}
                  value={overlayBox.height}
                  onChange={(e) => updateBoxField('height', e.target.value)}
                  className="w-full px-2.5 py-1.5 text-xs font-mono tabular-nums border border-slate-300 rounded"
                />
              </div>
            </div>

            {platform === 'instagram_reels' && (
              <div className="flex items-center gap-2 pt-1">
                <input
                  id="reels-disclaimer-checkbox"
                  type="checkbox"
                  checked={hasDisclaimer}
                  onChange={(e) => setHasDisclaimer(e.target.checked)}
                  className="rounded border-slate-300 text-blue-700 focus:ring-blue-700"
                />
                <label htmlFor="reels-disclaimer-checkbox" className="text-xs text-slate-700">
                  Konten menyertakan teks Disclaimer resmi (mengaktifkan aturan terverifikasi Meta{' '}
                  <span className="font-mono">40% bottom free / 768px</span>)
                </label>
              </div>
            )}

            <div className="border-t border-slate-200 pt-4">
              {safeZoneEvaluation.issues.length === 0 ? (
                <div className="flex items-start gap-2 text-xs text-emerald-800">
                  <CheckCircle2 className="w-4 h-4 shrink-0 mt-0.5" aria-hidden="true" />
                  <div>
                    <p className="font-semibold">
                      Posisi overlay aman untuk {PLATFORM_LABELS[platform]}.
                    </p>
                    <p className="text-slate-600 mt-0.5 font-mono tabular-nums">
                      Koordinat ternormalisasi ({previewBox.x}..{previewBox.x + previewBox.width}px,{' '}
                      {previewBox.y}..{previewBox.y + previewBox.height}px) bebas dari area tertutup
                      antarmuka platform.
                    </p>
                  </div>
                </div>
              ) : (
                <ul className="space-y-3">
                  {safeZoneEvaluation.issues.map((issue) => (
                    <li key={issue.rule_id} className="text-xs space-y-1">
                      <div className="flex items-center gap-2 font-mono">
                        {issue.severity === 'HARD_RULE' ? (
                          <AlertTriangle
                            className="w-3.5 h-3.5 text-red-700 shrink-0"
                            aria-hidden="true"
                          />
                        ) : (
                          <Info
                            className="w-3.5 h-3.5 text-amber-700 shrink-0"
                            aria-hidden="true"
                          />
                        )}
                        <span className="font-semibold text-slate-900">{issue.rule_id}</span>
                        <span aria-hidden="true">·</span>
                        <span
                          className={
                            issue.severity === 'HARD_RULE' ? 'text-red-700' : 'text-amber-700'
                          }
                        >
                          {issue.severity}
                        </span>
                        <span aria-hidden="true">·</span>
                        <span className="text-slate-600">{issue.verification_status}</span>
                      </div>
                      <p className="text-slate-800">{issue.message}</p>
                      {issue.measured_detail && (
                        <p className="font-mono text-[11px] text-slate-700">
                          Pengukuran: {issue.measured_detail}
                        </p>
                      )}
                      <p className="text-slate-500">
                        Sitasi: {issue.citation} (
                        <span className="font-mono">{issue.reference_path}</span>)
                      </p>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>
        </div>
      </section>
    </div>
  );
};
