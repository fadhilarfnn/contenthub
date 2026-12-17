/* ============================================================
 * File      : ReferenceIndexSection.tsx
 * Proyek    : ContentHub
 * Deskripsi : Katalog interaktif docs/references/INDEX.md beserta filter status verifikasi
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import React, { useMemo, useState } from 'react';
import { AlertTriangle, CheckCircle2, ExternalLink, Search } from 'lucide-react';
import { REFERENCE_CATALOG } from '../data/foundationCatalog';

type StatusFilter = 'ALL' | 'Verified' | '[UNVERIFIED]';

export const ReferenceIndexSection: React.FC = () => {
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('ALL');
  const [query, setQuery] = useState<string>('');

  const filteredReferences = useMemo(() => {
    const normalizedQuery = query.trim().toLowerCase();
    return REFERENCE_CATALOG.filter((entry) => {
      if (statusFilter !== 'ALL' && entry.status !== statusFilter) {
        return false;
      }
      if (!normalizedQuery) {
        return true;
      }
      return (
        entry.refId.toLowerCase().includes(normalizedQuery) ||
        entry.title.toLowerCase().includes(normalizedQuery) ||
        entry.authorOrOrg.toLowerCase().includes(normalizedQuery) ||
        entry.localPath.toLowerCase().includes(normalizedQuery) ||
        entry.verificationNotes.toLowerCase().includes(normalizedQuery)
      );
    });
  }, [statusFilter, query]);

  return (
    <section aria-labelledby="ref-index-heading" className="space-y-4">
      <div className="flex flex-wrap items-baseline justify-between gap-4">
        <div>
          <h2 id="ref-index-heading" className="text-base font-semibold text-slate-900">
            Katalog Sumber Rujukan Primer (<code className="font-mono text-sm">docs/references/INDEX.md</code>)
          </h2>
          <p className="text-xs text-slate-600 mt-0.5">
            Seluruh aturan DSL dan batas UI Safe Zone merujuk pada bukti primer di bawah ini sesuai Bagian 5 AGENT.md.
          </p>
        </div>
        <p className="text-xs font-mono tabular-nums text-slate-600">
          Menampilkan {filteredReferences.length} dari {REFERENCE_CATALOG.length} entri
        </p>
      </div>

      {/* Filter & Search Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-4 border border-slate-200 bg-white p-3.5">
        <div className="flex items-center gap-1 p-1 bg-slate-100 rounded">
          {(['ALL', 'Verified', '[UNVERIFIED]'] as StatusFilter[]).map((option) => (
            <button
              key={option}
              type="button"
              onClick={() => setStatusFilter(option)}
              className={`px-3 py-1.5 text-xs font-medium rounded transition-colors whitespace-nowrap shrink-0 ${
                statusFilter === option
                  ? 'bg-white text-slate-900 shadow-xs'
                  : 'text-slate-600 hover:text-slate-900'
              }`}
            >
              {option === 'ALL' ? 'Semua Status' : option}
            </button>
          ))}
        </div>

        <div className="relative flex-1 min-w-[240px] max-w-sm">
          <label htmlFor="reference-search" className="sr-only">
            Cari ID referensi, penulis, atau platform
          </label>
          <Search
            className="w-3.5 h-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none"
            aria-hidden="true"
          />
          <input
            id="reference-search"
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Cari Ref ID, Mayer, TikTok, Reels..."
            className="w-full pl-8 pr-3 py-1.5 text-xs border border-slate-300 rounded bg-white text-slate-900 focus:outline-2 focus:outline-blue-700"
          />
        </div>
      </div>

      {/* Table or Empty State */}
      {filteredReferences.length === 0 ? (
        <div className="border border-slate-200 bg-white p-8 text-center space-y-3">
          <p className="text-sm font-medium text-slate-900">
            Tidak ada sumber referensi yang cocok dengan pencarian Anda.
          </p>
          <p className="text-xs text-slate-600">
            Ubah kata kunci pencarian atau tampilkan kembali seluruh status verifikasi.
          </p>
          <button
            type="button"
            onClick={() => {
              setQuery('');
              setStatusFilter('ALL');
            }}
            className="px-3 py-1.5 text-xs font-medium text-white bg-blue-700 rounded hover:bg-blue-800 transition-colors"
          >
            Reset Filter Referensi
          </button>
        </div>
      ) : (
        <div className="border border-slate-200 bg-white overflow-x-auto">
          <table className="w-full text-left border-collapse text-sm">
            <caption className="sr-only">
              Tabel indeks sumber referensi primer ContentHub beserta status verifikasi
            </caption>
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50 text-xs font-semibold text-slate-700">
                <th scope="col" className="py-2.5 px-4">
                  Ref ID
                </th>
                <th scope="col" className="py-2.5 px-4">
                  Kategori
                </th>
                <th scope="col" className="py-2.5 px-4">
                  Dokumen & Organisasi
                </th>
                <th scope="col" className="py-2.5 px-4">
                  File Lokal & Bukti Verifikasi
                </th>
                <th scope="col" className="py-2.5 px-4">
                  Status
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200">
              {filteredReferences.map((entry) => (
                <tr key={entry.refId} className="hover:bg-slate-50/80 align-top">
                  <td className="py-3.5 px-4 font-mono text-xs font-semibold text-slate-900 whitespace-nowrap">
                    {entry.refId}
                  </td>
                  <td className="py-3.5 px-4 text-xs text-slate-700 whitespace-nowrap">
                    {entry.category}
                  </td>
                  <td className="py-3.5 px-4 text-xs space-y-1 max-w-md">
                    <p className="font-medium text-slate-900">{entry.title}</p>
                    <p className="text-slate-600">
                      {entry.authorOrOrg} · <span className="font-mono tabular-nums">{entry.year}</span>
                    </p>
                    {entry.sourceUrl.startsWith('http') && (
                      <a
                        href={entry.sourceUrl}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex items-center gap-1 text-blue-700 underline hover:text-blue-900"
                      >
                        <span>Sumber Primer Resmi</span>
                        <ExternalLink className="w-3 h-3" aria-hidden="true" />
                      </a>
                    )}
                  </td>
                  <td className="py-3.5 px-4 text-xs space-y-1 max-w-md">
                    <p className="font-mono text-[11px] text-slate-800">{entry.localPath}</p>
                    <p className="text-slate-600 leading-relaxed">{entry.verificationNotes}</p>
                    <p className="text-[11px] text-slate-500">
                      Dipakai di: <span className="font-mono">{entry.usedIn.join(', ')}</span>
                    </p>
                  </td>
                  <td className="py-3.5 px-4 text-xs whitespace-nowrap">
                    {entry.status === 'Verified' ? (
                      <span className="inline-flex items-center gap-1.5 font-medium text-emerald-800">
                        <CheckCircle2 className="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
                        <span>Verified</span>
                      </span>
                    ) : (
                      <span className="inline-flex items-center gap-1.5 font-mono font-semibold text-amber-800">
                        <AlertTriangle className="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
                        <span>[UNVERIFIED]</span>
                      </span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
};
