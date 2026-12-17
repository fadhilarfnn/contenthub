/* ============================================================
 * File      : OverviewSection.tsx
 * Proyek    : ContentHub
 * Deskripsi : Ikhtisar Fondasi Monorepo Phase 0, status ScaffolDev, & simulasi Staggered Scheduler
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import React, { useMemo, useState } from 'react';
import { ArrowRight, CalendarClock, CheckCircle2, FolderTree, RefreshCw } from 'lucide-react';
import {
  MONOREPO_MODULES,
  OPENAPI_ENDPOINTS,
  REFERENCE_CATALOG,
} from '../data/foundationCatalog';
import {
  EDUCATION_RULESET,
  HOOK_STACK_RULESET,
  SAFE_ZONE_RULESET,
  computeDeterministicStaggeredSchedule,
} from '../lib/dsl/validator';

interface OverviewSectionProps {
  onNavigate: (tab: 'validator' | 'references' | 'openapi') => void;
}

const DEMO_BATCH_ACCOUNTS: Array<{
  variantId: string;
  handle: string;
  platform: 'tiktok' | 'instagram' | 'youtube';
}> = [
  { variantId: 'var-tt-01', handle: '@contenthub.edukasi', platform: 'tiktok' },
  { variantId: 'var-ig-02', handle: '@contenthub.reels', platform: 'instagram' },
  { variantId: 'var-yt-03', handle: '@ContentHubShorts', platform: 'youtube' },
  { variantId: 'var-tt-04', handle: '@contenthub.engineering', platform: 'tiktok' },
];

export const OverviewSection: React.FC<OverviewSectionProps> = ({ onNavigate }) => {
  const [minDelay, setMinDelay] = useState<number>(15);
  const [maxDelay, setMaxDelay] = useState<number>(45);
  const [seedOffset, setSeedOffset] = useState<number>(7);

  const totalRulesCount =
    EDUCATION_RULESET.rules.length +
    HOOK_STACK_RULESET.rules.length +
    SAFE_ZONE_RULESET.rules.length;

  const verifiedRefsCount = REFERENCE_CATALOG.filter((item) => item.status === 'Verified').length;
  const unverifiedRefsCount = REFERENCE_CATALOG.filter(
    (item) => item.status === '[UNVERIFIED]'
  ).length;

  const scheduledSlots = useMemo(
    () =>
      computeDeterministicStaggeredSchedule(
        '2026-12-17T02:00:00.000Z',
        DEMO_BATCH_ACCOUNTS,
        minDelay,
        maxDelay,
        seedOffset
      ),
    [minDelay, maxDelay, seedOffset]
  );

  return (
    <div className="space-y-8">
      {/* KPI Ledger Strip (Data-Utility: single-level border, explicit units & context) */}
      <section aria-labelledby="kpi-heading">
        <div className="flex flex-wrap items-baseline justify-between gap-4 mb-3">
          <h2 id="kpi-heading" className="text-base font-semibold text-slate-900">
            01. Ringkasan Fondasi Monorepo (Phase 0)
          </h2>
          <p className="text-xs text-slate-600">
            Standar Scaffolding: ScaffolDev v0.2.0 (<code className="font-mono text-slate-800">data-utility</code>) · Tanggal Sinkronisasi 2026-12-16
          </p>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 border border-slate-200 bg-white divide-y sm:divide-y-0 sm:divide-x divide-slate-200">
          <div className="p-5">
            <p className="text-xs font-medium text-slate-600">Aturan Kontrak DSL & UI</p>
            <div className="mt-2 flex items-baseline gap-2">
              <span className="text-2xl font-semibold font-mono tabular-nums text-slate-900">
                {totalRulesCount}
              </span>
              <span className="text-xs text-slate-500">aturan JSON aktif</span>
            </div>
            <p className="mt-1.5 text-xs text-slate-500">
              {EDUCATION_RULESET.rules.length} Pedagogi · {HOOK_STACK_RULESET.rules.length} Hook ·{' '}
              {SAFE_ZONE_RULESET.rules.length} Safe Zone
            </p>
          </div>

          <div className="p-5">
            <p className="text-xs font-medium text-slate-600">Sumber Rujukan Primer</p>
            <div className="mt-2 flex items-baseline gap-2">
              <span className="text-2xl font-semibold font-mono tabular-nums text-slate-900">
                {verifiedRefsCount}/{REFERENCE_CATALOG.length}
              </span>
              <span className="text-xs text-slate-500">dokumen terverifikasi</span>
            </div>
            <p className="mt-1.5 text-xs text-amber-700">
              {unverifiedRefsCount} entri ditandai [UNVERIFIED] di INDEX.md
            </p>
          </div>

          <div className="p-5">
            <p className="text-xs font-medium text-slate-600">Kontrak Endpoint OpenAPI</p>
            <div className="mt-2 flex items-baseline gap-2">
              <span className="text-2xl font-semibold font-mono tabular-nums text-slate-900">
                {OPENAPI_ENDPOINTS.length}
              </span>
              <span className="text-xs text-slate-500">operasi REST v3.1</span>
            </div>
            <p className="mt-1.5 text-xs text-slate-500">
              Accounts · Library · Validator · Scheduler · Analytics
            </p>
          </div>

          <div className="p-5">
            <p className="text-xs font-medium text-slate-600">Modul Arsitektur Terisolasi</p>
            <div className="mt-2 flex items-baseline gap-2">
              <span className="text-2xl font-semibold font-mono tabular-nums text-slate-900">
                {MONOREPO_MODULES.length}
              </span>
              <span className="text-xs text-slate-500">lapisan monorepo</span>
            </div>
            <p className="mt-1.5 text-xs text-emerald-700 flex items-center gap-1">
              <CheckCircle2 className="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
              <span>Skill scafoldev tertaut lokal</span>
            </p>
          </div>
        </div>
      </section>

      {/* Monorepo Architecture Boundaries Table */}
      <section aria-labelledby="modules-heading">
        <div className="flex flex-wrap items-center justify-between gap-4 mb-3">
          <div>
            <h2 id="modules-heading" className="text-base font-semibold text-slate-900">
              02. Batas Modul Monorepo & Prinsip Rekayasa Perangkat Lunak
            </h2>
            <p className="text-xs text-slate-600 mt-0.5">
              Mengacu pada Bagian 2 dan Bagian 6 AGENT.md (Robert C. Martin & John Ousterhout).
            </p>
          </div>
          <div className="flex items-center gap-4 text-xs">
            <button
              type="button"
              onClick={() => onNavigate('validator')}
              className="inline-flex items-center gap-1.5 font-medium text-blue-700 hover:underline focus-visible:outline-2 focus-visible:outline-blue-700 whitespace-nowrap shrink-0"
            >
              <span>Uji Validator DSL</span>
              <ArrowRight className="w-3.5 h-3.5" aria-hidden="true" />
            </button>
            <button
              type="button"
              onClick={() => onNavigate('references')}
              className="inline-flex items-center gap-1.5 font-medium text-blue-700 hover:underline focus-visible:outline-2 focus-visible:outline-blue-700 whitespace-nowrap shrink-0"
            >
              <span>Buka INDEX.md</span>
              <ArrowRight className="w-3.5 h-3.5" aria-hidden="true" />
            </button>
          </div>
        </div>

        <div className="border border-slate-200 bg-white overflow-x-auto">
          <table className="w-full text-left border-collapse text-sm">
            <caption className="sr-only">
              Daftar direktori modul monorepo ContentHub beserta peran arsitektur dan file inti
            </caption>
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50 text-xs font-semibold text-slate-700">
                <th scope="col" className="py-2.5 px-4">
                  Direktori
                </th>
                <th scope="col" className="py-2.5 px-4">
                  Stack Teknologi
                </th>
                <th scope="col" className="py-2.5 px-4">
                  Tanggung Jawab & Batas Modul
                </th>
                <th scope="col" className="py-2.5 px-4">
                  Prinsip Clean Code / Deep Module
                </th>
                <th scope="col" className="py-2.5 px-4 text-right">
                  Artefak Inti
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200">
              {MONOREPO_MODULES.map((mod) => (
                <tr key={mod.path} className="hover:bg-slate-50/80 transition-colors align-top">
                  <td className="py-3 px-4 font-mono text-xs font-medium text-slate-900 whitespace-nowrap">
                    <span className="inline-flex items-center gap-1.5">
                      <FolderTree className="w-3.5 h-3.5 text-slate-500 shrink-0" aria-hidden="true" />
                      {mod.path}
                    </span>
                  </td>
                  <td className="py-3 px-4 text-xs text-slate-700">{mod.stack}</td>
                  <td className="py-3 px-4 text-xs text-slate-700 max-w-md">{mod.boundaryRole}</td>
                  <td className="py-3 px-4 text-xs text-slate-600 max-w-sm">
                    {mod.cleanCodePrinciple}
                  </td>
                  <td className="py-3 px-4 text-right font-mono tabular-nums text-xs text-slate-700 whitespace-nowrap">
                    {mod.keyFiles.length} file
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {/* Interactive Staggered Batch Upload Simulator */}
      <section aria-labelledby="scheduler-heading">
        <div className="flex flex-wrap items-baseline justify-between gap-4 mb-3">
          <div>
            <h2 id="scheduler-heading" className="text-base font-semibold text-slate-900">
              03. Simulasi Anti-Shadowban Staggered Batch Scheduler
            </h2>
            <p className="text-xs text-slate-600 mt-0.5">
              Memverifikasi kontrak <code className="font-mono text-slate-800">POST /variants/batch-schedule</code> dan logika <code className="font-mono text-slate-800">internal/scheduler/stagger.go</code>.
            </p>
          </div>
          <button
            type="button"
            onClick={() => setSeedOffset((prev) => prev + 5)}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-slate-700 bg-white border border-slate-300 rounded hover:bg-slate-50 transition-colors whitespace-nowrap shrink-0"
          >
            <RefreshCw className="w-3.5 h-3.5" aria-hidden="true" />
            <span>Acak Ulang Jitter</span>
          </button>
        </div>

        <div className="border border-slate-200 bg-white p-5 space-y-5">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div>
              <label
                htmlFor="stagger-min-input"
                className="block text-xs font-medium text-slate-700 mb-1"
              >
                Jeda Minimum Antar Akun (menit)
              </label>
              <input
                id="stagger-min-input"
                type="number"
                min={5}
                max={120}
                value={minDelay}
                onChange={(event) => {
                  const next = Number.parseInt(event.target.value, 10);
                  if (!Number.isNaN(next)) {
                    setMinDelay(Math.max(1, next));
                  }
                }}
                className="w-full px-3 py-1.5 text-sm font-mono tabular-nums border border-slate-300 rounded bg-white text-slate-900 focus:outline-2 focus:outline-blue-700"
              />
            </div>

            <div>
              <label
                htmlFor="stagger-max-input"
                className="block text-xs font-medium text-slate-700 mb-1"
              >
                Jeda Maksimum Antar Akun (menit)
              </label>
              <input
                id="stagger-max-input"
                type="number"
                min={5}
                max={180}
                value={maxDelay}
                onChange={(event) => {
                  const next = Number.parseInt(event.target.value, 10);
                  if (!Number.isNaN(next)) {
                    setMaxDelay(Math.max(minDelay, next));
                  }
                }}
                className="w-full px-3 py-1.5 text-sm font-mono tabular-nums border border-slate-300 rounded bg-white text-slate-900 focus:outline-2 focus:outline-blue-700"
              />
            </div>

            <div className="flex flex-col justify-end">
              <p className="text-xs text-slate-600">
                Basis Waktu Mulai (UTC):{' '}
                <span className="font-mono tabular-nums font-medium text-slate-900">
                  2026-12-17 02:00Z
                </span>
              </p>
              <p className="text-xs text-slate-500 mt-1">
                Rentang aktif: <span className="font-mono tabular-nums">{minDelay}–{Math.max(minDelay, maxDelay)} mnt</span> per akun
              </p>
            </div>
          </div>

          <div className="overflow-x-auto border-t border-slate-200 pt-4">
            <table className="w-full text-left border-collapse text-sm">
              <caption className="sr-only">
                Jadwal keberangkatan batch upload multi-akun dengan jeda anti-spam
              </caption>
              <thead>
                <tr className="border-b border-slate-200 text-xs font-semibold text-slate-700">
                  <th scope="col" className="py-2 pr-4">
                    Urutan
                  </th>
                  <th scope="col" className="py-2 px-4">
                    ID Varian
                  </th>
                  <th scope="col" className="py-2 px-4">
                    Akun Tujuan
                  </th>
                  <th scope="col" className="py-2 px-4">
                    Platform
                  </th>
                  <th scope="col" className="py-2 px-4 text-right">
                    Jeda Diterapkan
                  </th>
                  <th scope="col" className="py-2 pl-4 text-right">
                    Waktu Eksekusi (UTC)
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {scheduledSlots.map((slot, index) => (
                  <tr key={slot.variant_id} className="hover:bg-slate-50">
                    <td className="py-2.5 pr-4 font-mono tabular-nums text-xs text-slate-600">
                      #{index + 1}
                    </td>
                    <td className="py-2.5 px-4 font-mono text-xs text-slate-900">
                      {slot.variant_id}
                    </td>
                    <td className="py-2.5 px-4 text-xs font-medium text-slate-900">
                      {slot.account_handle}
                    </td>
                    <td className="py-2.5 px-4 text-xs text-slate-600 capitalize">
                      {slot.platform}
                    </td>
                    <td className="py-2.5 px-4 text-right font-mono tabular-nums text-xs text-slate-700">
                      +{slot.applied_delay_minutes} mnt
                    </td>
                    <td className="py-2.5 pl-4 text-right font-mono tabular-nums text-xs text-slate-900">
                      <span className="inline-flex items-center justify-end gap-1.5">
                        <CalendarClock className="w-3.5 h-3.5 text-slate-400" aria-hidden="true" />
                        {slot.scheduled_at.slice(0, 16).replace('T', ' ')}Z
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </section>
    </div>
  );
};
