/* ============================================================
 * File      : DashboardSection.tsx
 * Proyek    : ContentHub
 * Deskripsi : Dashboard progres konten read-only (Phase 4 bagian awal) berbasis
 *             GET /api/v1/dashboard/summary tanpa upload otomatis
 * Dibuat    : scaffoldev v0.2.0, 2026-12-19
 * ============================================================ */

import React, { useCallback, useEffect, useState } from 'react';
import {
  AlertTriangle,
  ArrowRight,
  CheckCircle2,
  Clock,
  FileText,
  Film,
  FolderKanban,
  RefreshCw,
} from 'lucide-react';
import type {
  DashboardSummaryResponse,
  DerivedContentStatus,
} from '../../apps/web/src/lib/api/openapi.types';
import { LibraryApiError, getDashboardSummary } from '../lib/api/libraryClient';

interface DashboardSectionProps {
  onSelectContent: (contentId: string) => void;
  onOpenLibrary: () => void;
}

interface StatusCardMeta {
  key: DerivedContentStatus;
  label: string;
  description: string;
  badgeClass: string;
  countClass: string;
}

const DERIVED_STATUS_META: StatusCardMeta[] = [
  {
    key: 'draft',
    label: 'Draft',
    description: 'Belum pernah divalidasi atau naskah telah berubah',
    badgeClass: 'bg-slate-100 text-slate-800 border-slate-300',
    countClass: 'text-slate-900',
  },
  {
    key: 'perlu_perbaikan',
    label: 'Perlu Perbaikan',
    description: 'Validasi aktif gagal dan perlu revisi naskah',
    badgeClass: 'bg-red-50 text-red-800 border-red-200',
    countClass: 'text-red-700',
  },
  {
    key: 'tervalidasi',
    label: 'Tervalidasi',
    description: 'Lulus validasi DSL, belum ada video Drive tertaut',
    badgeClass: 'bg-blue-50 text-blue-800 border-blue-200',
    countClass: 'text-blue-700',
  },
  {
    key: 'siap_unggah',
    label: 'Siap Unggah',
    description: 'Lulus validasi DSL dan memiliki minimal 1 video Drive',
    badgeClass: 'bg-emerald-50 text-emerald-800 border-emerald-200',
    countClass: 'text-emerald-700',
  },
];

const STATUS_META_MAP: Record<DerivedContentStatus, StatusCardMeta> = {
  draft: DERIVED_STATUS_META[0],
  perlu_perbaikan: DERIVED_STATUS_META[1],
  tervalidasi: DERIVED_STATUS_META[2],
  siap_unggah: DERIVED_STATUS_META[3],
};

function formatDateTimeID(isoString: string): string {
  const date = new Date(isoString);
  if (Number.isNaN(date.getTime())) {
    return isoString;
  }
  return date.toLocaleString('id-ID', {
    dateStyle: 'medium',
    timeStyle: 'short',
  });
}

export const DashboardSection: React.FC<DashboardSectionProps> = ({
  onSelectContent,
  onOpenLibrary,
}) => {
  const [summary, setSummary] = useState<DashboardSummaryResponse | null>(null);
  const [loading, setLoading] = useState<boolean>(true);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [errorStatus, setErrorStatus] = useState<number>(0);

  const loadSummary = useCallback(async () => {
    setLoading(true);
    setErrorMessage(null);
    setErrorStatus(0);
    try {
      const data = await getDashboardSummary();
      setSummary(data);
    } catch (err) {
      setSummary(null);
      if (err instanceof LibraryApiError) {
        setErrorStatus(err.status);
        if (err.status === 404) {
          setErrorMessage(
            'Endpoint /api/v1/dashboard/summary belum tersedia pada backend yang sedang berjalan. Jalankan aplikasi dengan backend Go (npm run dev:go).'
          );
        } else {
          setErrorMessage(err.message);
        }
      } else {
        setErrorMessage(
          err instanceof Error
            ? err.message
            : 'Gagal memuat ringkasan progres konten dari server.'
        );
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadSummary();
  }, [loadSummary]);

  if (loading && !summary) {
    return (
      <section
        aria-live="polite"
        className="border border-slate-200 bg-white p-8 text-xs text-slate-600 flex items-center gap-2.5"
      >
        <RefreshCw className="w-4 h-4 animate-spin text-slate-500" aria-hidden="true" />
        <span>Memuat ringkasan progres konten...</span>
      </section>
    );
  }

  if (errorMessage) {
    return (
      <section
        role="alert"
        aria-live="assertive"
        className="border border-red-300 bg-red-50 p-5 space-y-3 text-xs text-red-950"
      >
        <div className="flex items-start gap-2.5">
          <AlertTriangle className="w-4 h-4 text-red-700 shrink-0 mt-0.5" aria-hidden="true" />
          <div className="space-y-1">
            <p className="font-semibold text-red-900">
              Gagal memuat Dashboard Progres
              {errorStatus > 0 && (
                <span className="ml-2 font-mono text-[11px] font-normal text-red-700">
                  [HTTP {errorStatus}]
                </span>
              )}
            </p>
            <p className="text-red-900 leading-relaxed">{errorMessage}</p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2 pl-6">
          <button
            type="button"
            onClick={() => void loadSummary()}
            disabled={loading}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-white bg-red-700 rounded hover:bg-red-800 disabled:opacity-50"
          >
            <RefreshCw className="w-3.5 h-3.5" aria-hidden="true" />
            <span>{loading ? 'Memuat...' : 'Coba Lagi'}</span>
          </button>
          <button
            type="button"
            onClick={onOpenLibrary}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-red-900 bg-white border border-red-300 rounded hover:bg-red-100"
          >
            <FolderKanban className="w-3.5 h-3.5" aria-hidden="true" />
            <span>Buka Pustaka Konten</span>
          </button>
        </div>
      </section>
    );
  }

  if (!summary) {
    return null;
  }

  const isEmpty = summary.total_contents === 0 && summary.by_series.length === 0;

  return (
    <div className="space-y-6">
      {/* Toolbar Ringkasan */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-xs text-slate-600">
          Status diturunkan otomatis dari validasi DSL aktif dan aset video Google Drive (read-only).
        </p>
        <button
          type="button"
          onClick={() => void loadSummary()}
          disabled={loading}
          className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-slate-700 bg-white border border-slate-300 rounded hover:bg-slate-100 disabled:opacity-50"
        >
          <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} aria-hidden="true" />
          <span>{loading ? 'Memperbarui...' : 'Muat Ulang'}</span>
        </button>
      </div>

      {/* Ringkasan Utama: Total Naskah & Rata-Rata Skor Validasi Aktif */}
      <section
        aria-labelledby="dashboard-totals-heading"
        className="grid grid-cols-1 md:grid-cols-2 border border-slate-200 bg-white divide-y md:divide-y-0 md:divide-x divide-slate-200"
      >
        <div className="p-5 flex items-start justify-between gap-4">
          <div>
            <p id="dashboard-totals-heading" className="text-xs font-medium text-slate-600">
              Total Naskah Konten
            </p>
            <p className="mt-2 text-2xl font-bold font-mono tabular-nums text-slate-900">
              {summary.total_contents}
            </p>
            <p className="mt-1 text-[11px] text-slate-500">
              Tersebar pada {summary.by_series.length} kelompok seri (termasuk Tanpa Seri bila ada)
            </p>
          </div>
          <FileText className="w-5 h-5 text-slate-400 shrink-0" aria-hidden="true" />
        </div>

        <div className="p-5 flex items-start justify-between gap-4">
          <div>
            <p className="text-xs font-medium text-slate-600">
              Rata-Rata Skor Validasi Aktif
            </p>
            <p className="mt-2 text-2xl font-bold font-mono tabular-nums text-slate-900">
              {summary.average_validation_score !== null
                ? `${summary.average_validation_score.toFixed(1)}/100`
                : '—'}
            </p>
            <p className="mt-1 text-[11px] text-slate-500">
              {summary.active_validated_count > 0
                ? `Dihitung dari ${summary.active_validated_count} naskah dengan validasi berlaku (skor lama diabaikan)`
                : 'Belum ada naskah dengan skor validasi aktif'}
            </p>
          </div>
          <CheckCircle2 className="w-5 h-5 text-slate-400 shrink-0" aria-hidden="true" />
        </div>
      </section>

      {/* Kartu Ringkasan per Status Turunan */}
      <section aria-labelledby="dashboard-status-heading" className="space-y-2.5">
        <h2 id="dashboard-status-heading" className="text-xs font-semibold text-slate-900">
          01. Ringkasan per Status Progres
        </h2>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
          {DERIVED_STATUS_META.map((meta) => {
            const count = summary.status_counts[meta.key];
            return (
              <div
                key={meta.key}
                className="border border-slate-200 bg-white p-4 space-y-2"
              >
                <div className="flex items-center justify-between gap-2">
                  <span
                    className={`inline-flex px-2 py-0.5 text-[11px] font-medium border rounded ${meta.badgeClass}`}
                  >
                    {meta.label}
                  </span>
                  <span className="font-mono text-[11px] text-slate-400">{meta.key}</span>
                </div>
                <p className={`text-2xl font-bold font-mono tabular-nums ${meta.countClass}`}>
                  {count}
                </p>
                <p className="text-[11px] text-slate-600 leading-relaxed">
                  {meta.description}
                </p>
              </div>
            );
          })}
        </div>
      </section>

      {isEmpty ? (
        <section className="border border-slate-200 bg-white p-8 text-center space-y-3">
          <FolderKanban className="w-7 h-7 text-slate-400 mx-auto" aria-hidden="true" />
          <div className="space-y-1">
            <p className="text-sm font-semibold text-slate-900">
              Belum ada seri maupun naskah konten
            </p>
            <p className="text-xs text-slate-600 max-w-md mx-auto">
              Mulai buat seri atau naskah pertama Anda di Pustaka Konten untuk melihat progres validasi dan kesiapan video di sini.
            </p>
          </div>
          <button
            type="button"
            onClick={onOpenLibrary}
            className="inline-flex items-center gap-1.5 px-3.5 py-2 text-xs font-medium text-white bg-blue-700 rounded hover:bg-blue-800"
          >
            <span>Buka Pustaka Konten</span>
            <ArrowRight className="w-3.5 h-3.5" aria-hidden="true" />
          </button>
        </section>
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
          {/* Tabel Progres per Seri */}
          <section
            aria-labelledby="dashboard-series-heading"
            className="lg:col-span-6 border border-slate-200 bg-white"
          >
            <div className="px-4 py-3 border-b border-slate-200 bg-slate-50 flex items-center justify-between">
              <h2 id="dashboard-series-heading" className="text-xs font-semibold text-slate-900">
                02. Progres per Seri
              </h2>
              <span className="font-mono text-[11px] tabular-nums text-slate-500">
                {summary.by_series.length} seri
              </span>
            </div>

            {summary.by_series.length === 0 ? (
              <div className="p-5 text-xs text-slate-600">
                Belum ada seri konten terdaftar.
              </div>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left border-collapse text-xs">
                  <thead>
                    <tr className="border-b border-slate-200 bg-slate-50/70 text-slate-600">
                      <th className="py-2.5 px-4 font-semibold">Seri</th>
                      <th className="py-2.5 px-2 font-semibold text-right">Total</th>
                      <th className="py-2.5 px-2 font-semibold text-right">Draft</th>
                      <th className="py-2.5 px-2 font-semibold text-right">Perbaikan</th>
                      <th className="py-2.5 px-2 font-semibold text-right">Valid</th>
                      <th className="py-2.5 px-4 font-semibold text-right">Siap</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-200">
                    {summary.by_series.map((row) => (
                      <tr key={row.series_id ?? 'tanpa-seri'} className="hover:bg-slate-50">
                        <td className="py-2.5 px-4 font-medium text-slate-900">
                          {row.series_name}
                        </td>
                        <td className="py-2.5 px-2 text-right font-mono tabular-nums font-semibold text-slate-900">
                          {row.total_contents}
                        </td>
                        <td className="py-2.5 px-2 text-right font-mono tabular-nums text-slate-600">
                          {row.status_counts.draft}
                        </td>
                        <td className="py-2.5 px-2 text-right font-mono tabular-nums text-red-700">
                          {row.status_counts.perlu_perbaikan}
                        </td>
                        <td className="py-2.5 px-2 text-right font-mono tabular-nums text-blue-700">
                          {row.status_counts.tervalidasi}
                        </td>
                        <td className="py-2.5 px-4 text-right font-mono tabular-nums text-emerald-700">
                          {row.status_counts.siap_unggah}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          {/* 5 Naskah Terakhir Diubah */}
          <section
            aria-labelledby="dashboard-recent-heading"
            className="lg:col-span-6 border border-slate-200 bg-white"
          >
            <div className="px-4 py-3 border-b border-slate-200 bg-slate-50 flex items-center justify-between">
              <div className="flex items-center gap-2">
                <Clock className="w-3.5 h-3.5 text-slate-600" aria-hidden="true" />
                <h2 id="dashboard-recent-heading" className="text-xs font-semibold text-slate-900">
                  03. 5 Naskah Terakhir Diubah
                </h2>
              </div>
              <span className="font-mono text-[11px] tabular-nums text-slate-500">
                {summary.recent_contents.length} item
              </span>
            </div>

            {summary.recent_contents.length === 0 ? (
              <div className="p-5 space-y-3 text-xs text-slate-600">
                <p>Belum ada naskah yang dapat ditampilkan.</p>
                <button
                  type="button"
                  onClick={onOpenLibrary}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-white bg-blue-700 rounded hover:bg-blue-800"
                >
                  <span>Buat Naskah di Pustaka Konten</span>
                </button>
              </div>
            ) : (
              <ul className="divide-y divide-slate-200">
                {summary.recent_contents.map((item) => {
                  const meta = STATUS_META_MAP[item.derived_status] ?? DERIVED_STATUS_META[0];
                  return (
                    <li key={item.id}>
                      <button
                        type="button"
                        onClick={() => onSelectContent(item.id)}
                        className="w-full text-left px-4 py-3 hover:bg-blue-50/60 transition-colors flex items-start justify-between gap-3 group"
                      >
                        <div className="min-w-0 space-y-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-xs font-semibold text-slate-900 group-hover:text-blue-700 truncate">
                              {item.title}
                            </span>
                            <span
                              className={`inline-flex px-1.5 py-0.5 text-[10px] font-medium border rounded ${meta.badgeClass}`}
                            >
                              {meta.label}
                            </span>
                          </div>
                          <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-slate-500">
                            <span>{item.series_name ?? 'Tanpa Seri'}</span>
                            <span aria-hidden="true">·</span>
                            <span className="font-mono">{item.content_type}</span>
                            <span aria-hidden="true">·</span>
                            <span className="inline-flex items-center gap-1 font-mono tabular-nums">
                              <Film className="w-3 h-3" aria-hidden="true" />
                              {item.video_asset_count} video
                            </span>
                            <span aria-hidden="true">·</span>
                            <span>{formatDateTimeID(item.updated_at)}</span>
                          </div>
                        </div>

                        <div className="shrink-0 flex items-center gap-2 pt-0.5">
                          <span className="font-mono tabular-nums text-xs font-semibold text-slate-800">
                            {item.latest_validation_score !== null
                              ? `${item.latest_validation_score}/100`
                              : '—'}
                          </span>
                          <ArrowRight
                            className="w-3.5 h-3.5 text-slate-400 group-hover:text-blue-700"
                            aria-hidden="true"
                          />
                        </div>
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}
          </section>
        </div>
      )}
    </div>
  );
};
