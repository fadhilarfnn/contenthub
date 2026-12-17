/* ============================================================
 * File      : OpenApiExplorerSection.tsx
 * Proyek    : ContentHub
 * Deskripsi : Eksplorer kontrak tunggal contracts/openapi.yaml & skema tabel PostgreSQL
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import React, { useMemo, useState } from 'react';
import { Search } from 'lucide-react';
import { OPENAPI_ENDPOINTS, type OpenApiEndpointItem } from '../data/foundationCatalog';

type TagFilter = 'ALL' | OpenApiEndpointItem['tag'];

const TAG_OPTIONS: TagFilter[] = [
  'ALL',
  'Auth',
  'Accounts',
  'Library',
  'Validator',
  'Scheduler',
  'Analytics',
];

export const OpenApiExplorerSection: React.FC = () => {
  const [activeTag, setActiveTag] = useState<TagFilter>('ALL');
  const [searchQuery, setSearchQuery] = useState<string>('');

  const filteredEndpoints = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return OPENAPI_ENDPOINTS.filter((item) => {
      if (activeTag !== 'ALL' && item.tag !== activeTag) {
        return false;
      }
      if (!q) {
        return true;
      }
      return (
        item.path.toLowerCase().includes(q) ||
        item.operationId.toLowerCase().includes(q) ||
        item.summary.toLowerCase().includes(q) ||
        item.schemaRef.toLowerCase().includes(q)
      );
    });
  }, [activeTag, searchQuery]);

  return (
    <section aria-labelledby="openapi-heading" className="space-y-4">
      <div className="flex flex-wrap items-baseline justify-between gap-4">
        <div>
          <h2 id="openapi-heading" className="text-base font-semibold text-slate-900">
            Kontrak API Tunggal (<code className="font-mono text-sm">contracts/openapi.yaml</code> — OpenAPI 3.1.0)
          </h2>
          <p className="text-xs text-slate-600 mt-0.5">
            Sumber kebenaran tunggal antara server Express (<code className="font-mono text-slate-800">server/</code>) dan{' '}
            <code className="font-mono text-slate-800">apps/web/src/lib/api/openapi.types.ts</code>.
          </p>
        </div>
        <p className="text-xs font-mono tabular-nums text-slate-600">
          {filteredEndpoints.length} dari {OPENAPI_ENDPOINTS.length} endpoint ditampilkan
        </p>
      </div>

      {/* Filter Bar */}
      <div className="flex flex-wrap items-center justify-between gap-4 border border-slate-200 bg-white p-3.5">
        <div className="flex flex-wrap items-center gap-1 p-1 bg-slate-100 rounded">
          {TAG_OPTIONS.map((tag) => (
            <button
              key={tag}
              type="button"
              onClick={() => setActiveTag(tag)}
              className={`px-3 py-1.5 text-xs font-medium rounded transition-colors whitespace-nowrap shrink-0 ${
                activeTag === tag
                  ? 'bg-white text-slate-900 shadow-xs'
                  : 'text-slate-600 hover:text-slate-900'
              }`}
            >
              {tag === 'ALL' ? 'Semua Modul' : tag}
            </button>
          ))}
        </div>

        <div className="relative flex-1 min-w-[240px] max-w-sm">
          <label htmlFor="openapi-search" className="sr-only">
            Cari path endpoint atau operationId
          </label>
          <Search
            className="w-3.5 h-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none"
            aria-hidden="true"
          />
          <input
            id="openapi-search"
            type="search"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="Cari /contents, batch-schedule, hook-matrix..."
            className="w-full pl-8 pr-3 py-1.5 text-xs border border-slate-300 rounded bg-white text-slate-900 focus:outline-2 focus:outline-blue-700"
          />
        </div>
      </div>

      {filteredEndpoints.length === 0 ? (
        <div className="border border-slate-200 bg-white p-8 text-center space-y-3">
          <p className="text-sm font-medium text-slate-900">
            Endpoint tidak ditemukan untuk filter saat ini.
          </p>
          <button
            type="button"
            onClick={() => {
              setActiveTag('ALL');
              setSearchQuery('');
            }}
            className="px-3 py-1.5 text-xs font-medium text-white bg-blue-700 rounded hover:bg-blue-800 transition-colors"
          >
            Tampilkan Semua Endpoint
          </button>
        </div>
      ) : (
        <div className="border border-slate-200 bg-white overflow-x-auto">
          <table className="w-full text-left border-collapse text-sm">
            <caption className="sr-only">
              Daftar endpoint REST OpenAPI 3.1.0 ContentHub beserta batas eksekusi dan skema respons
            </caption>
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50 text-xs font-semibold text-slate-700">
                <th scope="col" className="py-2.5 px-4">
                  Metode
                </th>
                <th scope="col" className="py-2.5 px-4">
                  Path & Operation ID
                </th>
                <th scope="col" className="py-2.5 px-4">
                  Modul
                </th>
                <th scope="col" className="py-2.5 px-4">
                  Ringkasan & Batas Eksekusi
                </th>
                <th scope="col" className="py-2.5 px-4 text-right">
                  Respons & Skema
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200">
              {filteredEndpoints.map((ep) => (
                <tr key={`${ep.method}-${ep.path}`} className="hover:bg-slate-50/80 align-top">
                  <td className="py-3 px-4 font-mono text-xs font-semibold whitespace-nowrap">
                    <span
                      className={
                        ep.method === 'GET'
                          ? 'text-blue-800'
                          : ep.method === 'POST'
                          ? 'text-emerald-800'
                          : ep.method === 'PATCH'
                          ? 'text-amber-800'
                          : 'text-red-800'
                      }
                    >
                      {ep.method}
                    </span>
                  </td>
                  <td className="py-3 px-4 font-mono text-xs whitespace-nowrap">
                    <p className="font-medium text-slate-900">{ep.path}</p>
                    <p className="text-[11px] text-slate-500">{ep.operationId}</p>
                  </td>
                  <td className="py-3 px-4 text-xs text-slate-700 whitespace-nowrap">{ep.tag}</td>
                  <td className="py-3 px-4 text-xs space-y-1 max-w-md">
                    <p className="text-slate-800">{ep.summary}</p>
                    <p className="text-[11px] font-mono text-slate-500">
                      Boundary: {ep.executionBoundary}
                    </p>
                  </td>
                  <td className="py-3 px-4 text-right font-mono tabular-nums text-xs whitespace-nowrap">
                    <p className="text-slate-900">{ep.responseCode}</p>
                    <p className="text-[11px] text-slate-500">{ep.schemaRef}</p>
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
