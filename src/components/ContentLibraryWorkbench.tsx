/* ============================================================
 * File      : ContentLibraryWorkbench.tsx
 * Proyek    : ContentHub
 * Deskripsi : Pustaka Konten terhubung PostgreSQL online (DATABASE_URL) via Express API & validasi WASM packages/dsl-rust
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  FolderPlus,
  Plus,
  RefreshCw,
  Save,
  ShieldCheck,
} from 'lucide-react';
import type {
  ContentSeries,
  MasterContent,
  ValidationRunResult,
} from '../../apps/web/src/lib/api/openapi.types';
import { DSL_SCRIPT_PRESETS } from '../data/foundationCatalog';
import { DriveAssetsSection } from './DriveAssetsSection';
import {
  LibraryApiError,
  createContent,
  createSeries,
  isBackendOutageError,
  listContents,
  listContentValidations,
  listSeries,
  updateContent,
  validateContentDsl,
  type BackendFailureInfo,
} from '../lib/api/libraryClient';

const STATUS_LABELS: Record<string, string> = {
  idea: 'Ide',
  drafting_dsl: 'Draft DSL',
  validation_passed: 'Lulus Validasi',
  production: 'Produksi',
  ui_check: 'Cek UI',
  scheduled: 'Terjadwal',
  published: 'Terbit',
  analyzed: 'Teranalisis',
  failed: 'Gagal',
};

const CONTENT_TYPE_LABELS: Record<'education' | 'general' | 'viral', string> = {
  education: 'Edukasi (Mayer + Hook)',
  viral: 'Viral (Hook Stack)',
  general: 'Umum (Hook Stack)',
};

interface ContentLibraryWorkbenchProps {
  onOpenLocalValidator?: () => void;
  initialSelectedContentId?: string | null;
  onInitialSelectionHandled?: () => void;
}

export const ContentLibraryWorkbench: React.FC<ContentLibraryWorkbenchProps> = ({
  onOpenLocalValidator,
  initialSelectedContentId,
  onInitialSelectionHandled,
}) => {
  const [seriesList, setSeriesList] = useState<ContentSeries[]>([]);
  const [contents, setContents] = useState<MasterContent[]>([]);
  const [selectedSeriesFilter, setSelectedSeriesFilter] = useState<string>('');
  const [selectedContentId, setSelectedContentId] = useState<string | null>(null);
  const [validationHistory, setValidationHistory] = useState<ValidationRunResult[]>([]);

  // Form Buat Seri
  const [seriesName, setSeriesName] = useState<string>('');
  const [seriesDesc, setSeriesDesc] = useState<string>('');
  const [creatingSeries, setCreatingSeries] = useState<boolean>(false);

  // Form Buat Naskah Baru
  const [showNewContentForm, setShowNewContentForm] = useState<boolean>(false);
  const [newTitle, setNewTitle] = useState<string>('');
  const [newSeriesId, setNewSeriesId] = useState<string>('');
  const [newContentType, setNewContentType] = useState<'education' | 'general' | 'viral'>(
    'education'
  );
  const [newScript, setNewScript] = useState<string>(DSL_SCRIPT_PRESETS[0].script);
  const [creatingContent, setCreatingContent] = useState<boolean>(false);

  // Editor Naskah Terpilih
  const [editTitle, setEditTitle] = useState<string>('');
  const [editSeriesId, setEditSeriesId] = useState<string>('');
  const [editContentType, setEditContentType] = useState<'education' | 'general' | 'viral'>(
    'education'
  );
  const [editScript, setEditScript] = useState<string>('');
  const [validationPlatform, setValidationPlatform] = useState<
    'tiktok' | 'youtube_shorts' | 'instagram_reels'
  >('tiktok');

  // Status UI
  const [loading, setLoading] = useState<boolean>(true);
  const [saving, setSaving] = useState<boolean>(false);
  const [validating, setValidating] = useState<boolean>(false);
  const [backendOutage, setBackendOutage] = useState<BackendFailureInfo | null>(null);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [editorErrorMessage, setEditorErrorMessage] = useState<string | null>(null);
  const [noticeMessage, setNoticeMessage] = useState<string | null>(null);

  const reportError = useCallback((err: unknown, fallbackMessage: string) => {
    if (err instanceof LibraryApiError && isBackendOutageError(err)) {
      setBackendOutage({
        code: err.code,
        status: err.status,
        title: err.title,
        message: err.message,
        details: err.details,
      });
      setErrorMessage(null);
      return;
    }
    setErrorMessage(err instanceof Error ? err.message : fallbackMessage);
  }, []);

  const loadLibrary = useCallback(
    async (preserveSelectionId?: string | null) => {
      setLoading(true);
      setErrorMessage(null);
      setEditorErrorMessage(null);
      try {
        const [loadedSeries, loadedContents] = await Promise.all([
          listSeries(),
          listContents(selectedSeriesFilter ? { seriesId: selectedSeriesFilter } : undefined),
        ]);
        setBackendOutage(null);
        setSeriesList(loadedSeries);
        setContents(loadedContents);

        const targetId =
          preserveSelectionId !== undefined ? preserveSelectionId : selectedContentId;
        const stillExists = targetId ? loadedContents.find((item) => item.id === targetId) : null;

        if (stillExists) {
          setSelectedContentId(stillExists.id);
        } else if (loadedContents.length > 0) {
          setSelectedContentId(loadedContents[0].id);
        } else {
          setSelectedContentId(null);
        }
      } catch (err) {
        reportError(err, 'Gagal memuat Pustaka Konten dari server Express.');
      } finally {
        setLoading(false);
      }
    },
    [selectedSeriesFilter, selectedContentId, reportError]
  );

  useEffect(() => {
    void loadLibrary();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedSeriesFilter]);

  useEffect(() => {
    if (!initialSelectedContentId) {
      return;
    }
    if (selectedSeriesFilter !== '') {
      setSelectedSeriesFilter('');
      return;
    }
    const found = contents.find((item) => item.id === initialSelectedContentId);
    if (found) {
      setSelectedContentId(found.id);
      onInitialSelectionHandled?.();
    } else if (!loading) {
      void loadLibrary(initialSelectedContentId).finally(() => {
        onInitialSelectionHandled?.();
      });
    }
  }, [
    initialSelectedContentId,
    selectedSeriesFilter,
    contents,
    loading,
    loadLibrary,
    onInitialSelectionHandled,
  ]);

  const selectedContent = useMemo(
    () => contents.find((item) => item.id === selectedContentId) ?? null,
    [contents, selectedContentId]
  );

  useEffect(() => {
    if (!selectedContent) {
      setValidationHistory([]);
      return;
    }
    setEditTitle(selectedContent.title);
    setEditSeriesId(selectedContent.series_id ?? '');
    setEditContentType(selectedContent.content_type);
    setEditScript(selectedContent.script_dsl);
    setEditorErrorMessage(null);

    let active = true;
    listContentValidations(selectedContent.id)
      .then((runs) => {
        if (active) {
          setValidationHistory(runs);
        }
      })
      .catch(() => {
        if (active) {
          setValidationHistory([]);
        }
      });
    return () => {
      active = false;
    };
  }, [selectedContent]);

  const handleCreateSeries = async (event: React.FormEvent): Promise<void> => {
    event.preventDefault();
    const trimmed = seriesName.trim();
    if (trimmed.length < 2) {
      setErrorMessage('Nama seri minimal 2 karakter.');
      return;
    }
    setCreatingSeries(true);
    setErrorMessage(null);
    setNoticeMessage(null);
    try {
      const created = await createSeries({
        name: trimmed,
        description: seriesDesc.trim() || undefined,
      });
      setSeriesName('');
      setSeriesDesc('');
      setSeriesList((prev) => [created, ...prev]);
      setNewSeriesId(created.id);
      setNoticeMessage(`Seri "${created.name}" tersimpan ke PostgreSQL.`);
    } catch (err) {
      reportError(err, 'Gagal membuat seri.');
    } finally {
      setCreatingSeries(false);
    }
  };

  const handleCreateContent = async (event: React.FormEvent): Promise<void> => {
    event.preventDefault();
    const trimmedTitle = newTitle.trim();
    if (trimmedTitle.length < 3) {
      setErrorMessage('Judul konten minimal 3 karakter.');
      return;
    }
    setCreatingContent(true);
    setErrorMessage(null);
    setNoticeMessage(null);
    try {
      const created = await createContent({
        title: trimmedTitle,
        series_id: newSeriesId || null,
        content_type: newContentType,
        script_dsl: newScript,
      });
      setBackendOutage(null);
      setNewTitle('');
      setShowNewContentForm(false);
      await loadLibrary(created.id);
      setNoticeMessage(`Naskah "${created.title}" tersimpan ke PostgreSQL.`);
    } catch (err) {
      reportError(err, 'Gagal menyimpan naskah baru.');
    } finally {
      setCreatingContent(false);
    }
  };

  const handleSaveSelected = async (): Promise<MasterContent | null> => {
    if (!selectedContent) {
      return null;
    }
    const trimmedTitle = editTitle.trim();
    if (trimmedTitle.length < 3) {
      setErrorMessage('Judul konten minimal 3 karakter.');
      return null;
    }
    setSaving(true);
    setErrorMessage(null);
    setEditorErrorMessage(null);
    setNoticeMessage(null);
    try {
      const updated = await updateContent(selectedContent.id, {
        version: selectedContent.version,
        title: trimmedTitle,
        series_id: editSeriesId || null,
        content_type: editContentType,
        script_dsl: editScript,
      });
      setBackendOutage(null);
      setContents((prev) => prev.map((item) => (item.id === updated.id ? updated : item)));
      setNoticeMessage(`Perubahan naskah "${updated.title}" tersimpan ke PostgreSQL.`);
      return updated;
    } catch (err) {
      if (err instanceof LibraryApiError && err.status === 409) {
        setEditorErrorMessage('Naskah ini sudah diubah orang lain');
        return null;
      }
      reportError(err, 'Gagal menyimpan perubahan naskah.');
      return null;
    } finally {
      setSaving(false);
    }
  };

  const handleSaveAndValidate = async (): Promise<void> => {
    if (!selectedContent) {
      return;
    }
    const saved = await handleSaveSelected();
    if (!saved) {
      return;
    }

    setValidating(true);
    setErrorMessage(null);
    setEditorErrorMessage(null);
    setNoticeMessage(null);
    try {
      const result = await validateContentDsl(saved.id, validationPlatform, saved.version);
      setBackendOutage(null);
      setValidationHistory((prev) => [result, ...prev]);
      await loadLibrary(saved.id);
      setNoticeMessage(
        result.passed
          ? `Validasi Rust DSL lulus (${result.score}/100) dan jejak audit tersimpan di PostgreSQL.`
          : `Validasi Rust DSL menemukan ${result.issues.length} isu (${result.score}/100) dan tersimpan di PostgreSQL.`
      );
    } catch (err) {
      if (err instanceof LibraryApiError && err.status === 409) {
        setEditorErrorMessage('Naskah ini sudah diubah orang lain');
        return;
      }
      reportError(err, 'Gagal memvalidasi naskah dengan packages/dsl-rust.');
    } finally {
      setValidating(false);
    }
  };

  const hasCurrentValidation =
    selectedContent?.latest_validation_score !== null &&
    selectedContent?.latest_validation_score !== undefined;
  const latestRun = hasCurrentValidation ? (validationHistory[0] ?? null) : null;

  return (
    <div className="space-y-6">
      {backendOutage && (
        <section
          role="alert"
          aria-live="assertive"
          className="border border-red-300 bg-red-50 p-4 space-y-3 text-xs text-red-950"
        >
          <div className="flex items-start gap-2.5">
            <AlertTriangle className="w-4 h-4 text-red-700 shrink-0 mt-0.5" aria-hidden="true" />
            <div className="space-y-1 min-w-0">
              <p className="font-semibold text-red-900">
                {backendOutage.title}
                <span className="ml-2 font-mono text-[11px] font-normal text-red-700">
                  [{backendOutage.code}
                  {backendOutage.status > 0 ? ` · HTTP ${backendOutage.status}` : ''}]
                </span>
              </p>
              <p className="text-red-900 leading-relaxed">{backendOutage.message}</p>
              {backendOutage.details && (
                <p className="font-mono text-[11px] text-red-800 break-all">
                  Detail teknis: {backendOutage.details}
                </p>
              )}
              <p className="text-red-800 leading-relaxed pt-1">
                Antarmuka web tetap terbuka. Anda tetap dapat menggunakan tab{' '}
                <strong>Validator DSL &amp; UI</strong> (berjalan lokal di browser via WebAssembly
                tanpa API/PostgreSQL) serta meninjau Ikhtisar, Referensi Primer, dan Kontrak OpenAPI.
              </p>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2 pl-6">
            <button
              type="button"
              onClick={() => void loadLibrary()}
              disabled={loading}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-white bg-red-700 rounded hover:bg-red-800 disabled:opacity-50 whitespace-nowrap"
            >
              <RefreshCw className="w-3.5 h-3.5" aria-hidden="true" />
              <span>{loading ? 'Mencoba ulang...' : 'Coba Hubungkan Ulang'}</span>
            </button>
            {onOpenLocalValidator && (
              <button
                type="button"
                onClick={onOpenLocalValidator}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-red-900 border border-red-300 bg-white rounded hover:bg-red-100 whitespace-nowrap"
              >
                <ShieldCheck className="w-3.5 h-3.5" aria-hidden="true" />
                <span>Buka Validator Lokal (WASM)</span>
              </button>
            )}
          </div>
        </section>
      )}

      {errorMessage && (
        <div
          role="alert"
          className="flex items-start gap-2.5 p-3.5 border border-red-300 bg-red-50 text-xs text-red-900"
        >
          <AlertTriangle className="w-4 h-4 text-red-700 shrink-0 mt-0.5" aria-hidden="true" />
          <span>{errorMessage}</span>
        </div>
      )}

      {noticeMessage && (
        <div
          role="status"
          className="flex items-start gap-2.5 p-3.5 border border-emerald-300 bg-emerald-50 text-xs text-emerald-900"
        >
          <CheckCircle2 className="w-4 h-4 text-emerald-700 shrink-0 mt-0.5" aria-hidden="true" />
          <span>{noticeMessage}</span>
        </div>
      )}

      {/* Row 1: Series Sidebar + MasterContent Table */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        {/* Series Panel */}
        <section
          aria-labelledby="series-panel-heading"
          className="lg:col-span-4 border border-slate-200 bg-white"
        >
          <div className="px-4 py-3 border-b border-slate-200 bg-slate-50 flex items-center justify-between">
            <h2 id="series-panel-heading" className="text-xs font-semibold text-slate-900">
              01. Seri Konten (PostgreSQL)
            </h2>
            <span className="text-xs font-mono tabular-nums text-slate-500">
              {seriesList.length} seri
            </span>
          </div>

          <form
            onSubmit={handleCreateSeries}
            className="p-4 border-b border-slate-200 space-y-2.5 bg-slate-50/40"
          >
            <div>
              <label htmlFor="new-series-name" className="block text-xs font-medium text-slate-700 mb-1">
                Nama Seri Baru
              </label>
              <input
                id="new-series-name"
                type="text"
                required
                minLength={2}
                maxLength={150}
                placeholder="Mis. Bedah Arsitektur Backend"
                value={seriesName}
                onChange={(e) => setSeriesName(e.target.value)}
                className="w-full px-2.5 py-1.5 text-xs border border-slate-300 rounded bg-white text-slate-900 focus:outline-2 focus:outline-blue-700"
              />
            </div>
            <div>
              <label htmlFor="new-series-desc" className="block text-xs font-medium text-slate-700 mb-1">
                Deskripsi Singkat (Opsional)
              </label>
              <input
                id="new-series-desc"
                type="text"
                placeholder="Fokus topik seri konten"
                value={seriesDesc}
                onChange={(e) => setSeriesDesc(e.target.value)}
                className="w-full px-2.5 py-1.5 text-xs border border-slate-300 rounded bg-white text-slate-900 focus:outline-2 focus:outline-blue-700"
              />
            </div>
            <button
              type="submit"
              disabled={creatingSeries}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-white bg-blue-700 rounded hover:bg-blue-800 disabled:opacity-50 whitespace-nowrap"
            >
              <FolderPlus className="w-3.5 h-3.5" aria-hidden="true" />
              <span>{creatingSeries ? 'Menyimpan...' : 'Simpan Seri'}</span>
            </button>
          </form>

          <ul className="divide-y divide-slate-200 max-h-[280px] overflow-y-auto">
            <li>
              <button
                type="button"
                onClick={() => setSelectedSeriesFilter('')}
                className={`w-full text-left px-4 py-2.5 text-xs flex items-center justify-between transition-colors ${
                  selectedSeriesFilter === ''
                    ? 'bg-blue-50 font-semibold text-blue-900'
                    : 'text-slate-700 hover:bg-slate-50'
                }`}
              >
                <span>Semua Seri</span>
                <span className="font-mono tabular-nums text-slate-500">{contents.length}</span>
              </button>
            </li>
            {seriesList.length === 0 ? (
              <li className="px-4 py-4 text-xs text-slate-500">
                Belum ada seri tersimpan. Buat seri pertama di formulir atas.
              </li>
            ) : (
              seriesList.map((series) => (
                <li key={series.id}>
                  <button
                    type="button"
                    onClick={() => setSelectedSeriesFilter(series.id)}
                    className={`w-full text-left px-4 py-2.5 text-xs transition-colors ${
                      selectedSeriesFilter === series.id
                        ? 'bg-blue-50 font-semibold text-blue-900'
                        : 'text-slate-700 hover:bg-slate-50'
                    }`}
                  >
                    <p className="truncate">{series.name}</p>
                    {series.description && (
                      <p className="text-[11px] text-slate-500 font-normal truncate mt-0.5">
                        {series.description}
                      </p>
                    )}
                  </button>
                </li>
              ))
            )}
          </ul>
        </section>

        {/* MasterContent List Panel */}
        <section
          aria-labelledby="contents-list-heading"
          className="lg:col-span-8 border border-slate-200 bg-white"
        >
          <div className="px-4 py-3 border-b border-slate-200 bg-slate-50 flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 id="contents-list-heading" className="text-xs font-semibold text-slate-900">
                02. Daftar Naskah Konten (MasterContent)
              </h2>
              <p className="text-[11px] text-slate-500 mt-0.5">
                Disimpan ke PostgreSQL (<code className="font-mono">DATABASE_URL</code>) lewat{' '}
                <code className="font-mono">server.ts</code> (Express) dan divalidasi dengan WASM{' '}
                <code className="font-mono">packages/dsl-rust</code>.
              </p>
            </div>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => void loadLibrary()}
                disabled={loading}
                aria-label="Muat ulang daftar konten"
                className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs font-medium text-slate-700 border border-slate-300 rounded hover:bg-slate-100 whitespace-nowrap"
              >
                <RefreshCw className="w-3.5 h-3.5" aria-hidden="true" />
                <span>Muat Ulang</span>
              </button>
              <button
                type="button"
                onClick={() => setShowNewContentForm((prev) => !prev)}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-white bg-blue-700 rounded hover:bg-blue-800 whitespace-nowrap"
              >
                <Plus className="w-3.5 h-3.5" aria-hidden="true" />
                <span>{showNewContentForm ? 'Tutup Form' : 'Naskah Baru'}</span>
              </button>
            </div>
          </div>

          {showNewContentForm && (
            <form
              onSubmit={handleCreateContent}
              className="p-4 border-b border-slate-200 bg-slate-50/50 space-y-3"
            >
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <div className="sm:col-span-1">
                  <label htmlFor="new-content-title" className="block text-xs font-medium text-slate-700 mb-1">
                    Judul Naskah
                  </label>
                  <input
                    id="new-content-title"
                    type="text"
                    required
                    minLength={3}
                    maxLength={200}
                    placeholder="Mis. Kenapa Connection Pool Penting"
                    value={newTitle}
                    onChange={(e) => setNewTitle(e.target.value)}
                    className="w-full px-2.5 py-1.5 text-xs border border-slate-300 rounded bg-white text-slate-900"
                  />
                </div>
                <div>
                  <label htmlFor="new-content-series" className="block text-xs font-medium text-slate-700 mb-1">
                    Seri Konten
                  </label>
                  <select
                    id="new-content-series"
                    value={newSeriesId}
                    onChange={(e) => setNewSeriesId(e.target.value)}
                    className="w-full px-2.5 py-1.5 text-xs border border-slate-300 rounded bg-white text-slate-900"
                  >
                    <option value="">Tanpa Seri</option>
                    {seriesList.map((series) => (
                      <option key={series.id} value={series.id}>
                        {series.name}
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label htmlFor="new-content-type" className="block text-xs font-medium text-slate-700 mb-1">
                    Skema Validasi
                  </label>
                  <select
                    id="new-content-type"
                    value={newContentType}
                    onChange={(e) =>
                      setNewContentType(e.target.value as 'education' | 'general' | 'viral')
                    }
                    className="w-full px-2.5 py-1.5 text-xs border border-slate-300 rounded bg-white text-slate-900"
                  >
                    <option value="education">Edukasi (Mayer + Hook)</option>
                    <option value="viral">Viral (Hook Stack)</option>
                    <option value="general">Umum (Hook Stack)</option>
                  </select>
                </div>
              </div>

              <div>
                <div className="flex items-center justify-between mb-1">
                  <label htmlFor="new-content-script" className="text-xs font-medium text-slate-700">
                    Naskah Markdown-DSL
                  </label>
                  <div className="flex items-center gap-2 text-[11px]">
                    <button
                      type="button"
                      onClick={() => setNewScript(DSL_SCRIPT_PRESETS[0].script)}
                      className="text-blue-700 hover:underline"
                    >
                      Isi Contoh Patuh
                    </button>
                    <span aria-hidden="true" className="text-slate-400">
                      ·
                    </span>
                    <button
                      type="button"
                      onClick={() => setNewScript(DSL_SCRIPT_PRESETS[1].script)}
                      className="text-blue-700 hover:underline"
                    >
                      Isi Contoh Melanggar
                    </button>
                  </div>
                </div>
                <textarea
                  id="new-content-script"
                  rows={8}
                  value={newScript}
                  onChange={(e) => setNewScript(e.target.value)}
                  spellCheck={false}
                  className="w-full p-3 font-mono text-xs leading-relaxed border border-slate-300 rounded bg-white text-slate-900"
                />
              </div>

              <div className="flex items-center justify-end gap-2">
                <button
                  type="button"
                  onClick={() => setShowNewContentForm(false)}
                  className="px-3 py-1.5 text-xs font-medium text-slate-700 border border-slate-300 rounded hover:bg-slate-100"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={creatingContent}
                  className="px-3.5 py-1.5 text-xs font-medium text-white bg-blue-700 rounded hover:bg-blue-800 disabled:opacity-50"
                >
                  {creatingContent ? 'Menyimpan...' : 'Simpan Naskah ke PostgreSQL'}
                </button>
              </div>
            </form>
          )}

          {loading ? (
            <div className="p-6 text-xs text-slate-500">Memuat data dari PostgreSQL...</div>
          ) : backendOutage && contents.length === 0 ? (
            <div className="p-6 text-xs text-slate-600 space-y-2">
              <p className="font-medium text-slate-800">
                Daftar naskah tidak dapat dimuat karena backend API atau database sedang mati.
              </p>
              <p>
                Lihat pesan error di atas untuk detail koneksi, atau buka tab{' '}
                <strong>Validator DSL &amp; UI</strong> untuk tetap menguji naskah secara lokal.
              </p>
            </div>
          ) : contents.length === 0 ? (
            <div className="p-6 text-xs text-slate-600 space-y-2">
              <p className="font-medium text-slate-800">
                Belum ada naskah tersimpan pada filter ini.
              </p>
              <p>
                Klik tombol <strong>Naskah Baru</strong> untuk menyimpan naskah DSL pertama ke
                PostgreSQL lalu validasi menggunakan engine Rust WASM di server.
              </p>
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/70 text-slate-600">
                    <th className="py-2.5 px-4 font-semibold">Judul Naskah</th>
                    <th className="py-2.5 px-3 font-semibold">Seri</th>
                    <th className="py-2.5 px-3 font-semibold">Skema</th>
                    <th className="py-2.5 px-3 font-semibold">Status</th>
                    <th className="py-2.5 px-4 font-semibold text-right">Skor Terakhir</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200">
                  {contents.map((item) => {
                    const isSelected = item.id === selectedContentId;
                    return (
                      <tr
                        key={item.id}
                        className={isSelected ? 'bg-blue-50/70' : 'hover:bg-slate-50'}
                      >
                        <td className="py-2.5 px-4">
                          <button
                            type="button"
                            onClick={() => setSelectedContentId(item.id)}
                            className="text-left font-medium text-slate-900 hover:text-blue-700 focus:outline-none focus:underline"
                          >
                            {item.title}
                          </button>
                        </td>
                        <td className="py-2.5 px-3 text-slate-600">
                          {item.series_name ?? '—'}
                        </td>
                        <td className="py-2.5 px-3 font-mono text-slate-600">
                          {item.content_type}
                        </td>
                        <td className="py-2.5 px-3">
                          <span
                            className={
                              item.status === 'validation_passed'
                                ? 'font-medium text-emerald-800'
                                : 'text-slate-700'
                            }
                          >
                            {STATUS_LABELS[item.status] ?? item.status}
                          </span>
                        </td>
                        <td className="py-2.5 px-4 text-right font-mono tabular-nums">
                          {item.latest_validation_score !== null &&
                          item.latest_validation_score !== undefined ? (
                            <span
                              className={
                                item.latest_validation_passed
                                  ? 'font-semibold text-emerald-800'
                                  : 'font-semibold text-red-700'
                              }
                            >
                              {item.latest_validation_score}/100
                            </span>
                          ) : (
                            <span className="text-slate-400">Belum divalidasi</span>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </div>

      {/* Row 2: Selected Content Editor + Persisted Rust DSL Validation Audit */}
      {selectedContent && (
        <section
          aria-labelledby="editor-audit-heading"
          className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start"
        >
          {/* Script Editor */}
          <div className="lg:col-span-6 border border-slate-200 bg-white">
            <div className="px-4 py-3 border-b border-slate-200 bg-slate-50 flex flex-wrap items-center justify-between gap-2">
              <h2 id="editor-audit-heading" className="text-xs font-semibold text-slate-900">
                03. Editor Naskah Tersimpan
              </h2>
              <span className="font-mono text-[11px] text-slate-500">
                Status: {STATUS_LABELS[selectedContent.status] ?? selectedContent.status}
              </span>
            </div>

            <div className="p-4 space-y-3">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div className="sm:col-span-2">
                  <label htmlFor="edit-content-title" className="block text-xs font-medium text-slate-700 mb-1">
                    Judul Naskah
                  </label>
                  <input
                    id="edit-content-title"
                    type="text"
                    value={editTitle}
                    onChange={(e) => setEditTitle(e.target.value)}
                    className="w-full px-2.5 py-1.5 text-xs border border-slate-300 rounded bg-white text-slate-900"
                  />
                </div>
                <div>
                  <label htmlFor="edit-content-series" className="block text-xs font-medium text-slate-700 mb-1">
                    Seri Konten
                  </label>
                  <select
                    id="edit-content-series"
                    value={editSeriesId}
                    onChange={(e) => setEditSeriesId(e.target.value)}
                    className="w-full px-2.5 py-1.5 text-xs border border-slate-300 rounded bg-white text-slate-900"
                  >
                    <option value="">Tanpa Seri</option>
                    {seriesList.map((series) => (
                      <option key={series.id} value={series.id}>
                        {series.name}
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label htmlFor="edit-content-type" className="block text-xs font-medium text-slate-700 mb-1">
                    Skema Validasi
                  </label>
                  <select
                    id="edit-content-type"
                    value={editContentType}
                    onChange={(e) =>
                      setEditContentType(e.target.value as 'education' | 'general' | 'viral')
                    }
                    className="w-full px-2.5 py-1.5 text-xs border border-slate-300 rounded bg-white text-slate-900"
                  >
                    {(['education', 'viral', 'general'] as const).map((typeKey) => (
                      <option key={typeKey} value={typeKey}>
                        {CONTENT_TYPE_LABELS[typeKey]}
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              <div>
                <div className="flex items-center justify-between mb-1">
                  <label htmlFor="edit-content-script" className="text-xs font-medium text-slate-700">
                    Isi Naskah Markdown-DSL
                  </label>
                  <div className="flex items-center gap-2 text-[11px]">
                    <label htmlFor="validate-platform-select" className="text-slate-600">
                      Platform Overlay:
                    </label>
                    <select
                      id="validate-platform-select"
                      value={validationPlatform}
                      onChange={(e) =>
                        setValidationPlatform(
                          e.target.value as 'tiktok' | 'youtube_shorts' | 'instagram_reels'
                        )
                      }
                      className="px-2 py-0.5 text-[11px] border border-slate-300 rounded bg-white text-slate-800"
                    >
                      <option value="tiktok">TikTok</option>
                      <option value="youtube_shorts">YouTube Shorts</option>
                      <option value="instagram_reels">Instagram Reels</option>
                    </select>
                  </div>
                </div>
                <textarea
                  id="edit-content-script"
                  rows={16}
                  value={editScript}
                  onChange={(e) => setEditScript(e.target.value)}
                  spellCheck={false}
                  className="w-full p-3 font-mono text-xs leading-relaxed border border-slate-300 rounded bg-white text-slate-900 focus:outline-none focus:ring-2 focus:ring-blue-700"
                />
              </div>

              {editorErrorMessage && (
                <div
                  role="alert"
                  className="flex items-start gap-2.5 p-3 border border-red-300 bg-red-50 text-xs text-red-900"
                >
                  <AlertTriangle className="w-4 h-4 text-red-700 shrink-0 mt-0.5" aria-hidden="true" />
                  <span>{editorErrorMessage}</span>
                </div>
              )}

              <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                <button
                  type="button"
                  onClick={() => void handleSaveSelected()}
                  disabled={saving || validating}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-slate-800 border border-slate-300 rounded hover:bg-slate-50 disabled:opacity-50 whitespace-nowrap"
                >
                  <Save className="w-3.5 h-3.5" aria-hidden="true" />
                  <span>{saving ? 'Menyimpan...' : 'Simpan Draft'}</span>
                </button>

                <button
                  type="button"
                  onClick={() => void handleSaveAndValidate()}
                  disabled={saving || validating}
                  className="inline-flex items-center gap-1.5 px-3.5 py-1.5 text-xs font-medium text-white bg-blue-700 rounded hover:bg-blue-800 disabled:opacity-50 whitespace-nowrap"
                >
                  <ShieldCheck className="w-3.5 h-3.5" aria-hidden="true" />
                  <span>
                    {validating ? 'Memvalidasi Rust DSL...' : 'Simpan & Validasi Rust DSL'}
                  </span>
                </button>
              </div>
            </div>
          </div>

          {/* Persisted Validation Audit Results */}
          <div className="lg:col-span-6 border border-slate-200 bg-white">
            <div className="px-4 py-3 border-b border-slate-200 bg-slate-50 flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                {latestRun ? (
                  latestRun.passed ? (
                    <CheckCircle2 className="w-4 h-4 text-emerald-700 shrink-0" aria-hidden="true" />
                  ) : (
                    <AlertTriangle className="w-4 h-4 text-red-700 shrink-0" aria-hidden="true" />
                  )
                ) : null}
                <h3 className="text-xs font-semibold text-slate-900">
                  04. Hasil Validasi Server (WASM packages/dsl-rust → PostgreSQL)
                </h3>
              </div>

              {latestRun && (
                <div className="flex items-center gap-2.5 text-xs font-mono tabular-nums text-slate-600">
                  <span>
                    Skor: <strong className="text-slate-900">{latestRun.score}/100</strong>
                  </span>
                  <span aria-hidden="true">·</span>
                  <span>Hard: {latestRun.hard_failure_count ?? 0}</span>
                  <span aria-hidden="true">·</span>
                  <span>Guideline: {latestRun.guideline_count ?? 0}</span>
                </div>
              )}
            </div>

            {!latestRun ? (
              <div className="p-6 text-xs text-slate-600 space-y-2">
                <p className="font-medium text-slate-800">
                  {validationHistory.length > 0
                    ? 'Belum divalidasi untuk versi naskah atau skema saat ini.'
                    : 'Naskah ini belum pernah divalidasi di server.'}
                </p>
                <p>
                  Klik <strong>Simpan &amp; Validasi Rust DSL</strong> untuk mengeksekusi WASM{' '}
                  <code className="font-mono">packages/dsl-rust</code> di server Express dan
                  menyimpan hasil audit ke PostgreSQL.
                </p>
              </div>
            ) : (
              <div>
                <div className="px-4 py-2.5 border-b border-slate-200 bg-slate-50/50 flex flex-wrap items-center justify-between gap-2 text-[11px] font-mono text-slate-600">
                  <span>
                    Status:{' '}
                    <strong
                      className={latestRun.passed ? 'text-emerald-800' : 'text-red-700'}
                    >
                      {latestRun.passed ? 'LULUS' : 'DITOLAK'}
                    </strong>{' '}
                    · Ruleset v{latestRun.ruleset_version}
                  </span>
                  <span>Total Riwayat Uji: {validationHistory.length}</span>
                </div>

                {latestRun.issues.length === 0 ? (
                  <div className="p-6 text-xs text-emerald-900 space-y-1.5">
                    <p className="font-semibold">
                      0 pelanggaran aturan kontrak — status naskah diperbarui menjadi Lulus
                      Validasi.
                    </p>
                    <p className="text-slate-600">
                      Jejak audit validasi telah disimpan secara permanen ke tabel{' '}
                      <code className="font-mono">validation_runs</code> di PostgreSQL.
                    </p>
                  </div>
                ) : (
                  <ul className="divide-y divide-slate-200 max-h-[420px] overflow-y-auto">
                    {latestRun.issues.map((issue, idx) => (
                      <li
                        key={`${issue.rule_id}-${issue.line_start ?? 'na'}-${idx}`}
                        className="p-4 space-y-1.5 text-xs"
                      >
                        <div className="flex flex-wrap items-center justify-between gap-2 font-mono">
                          <div className="flex items-center gap-2">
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
                            <span className="tabular-nums text-slate-500">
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
                        <p className="text-slate-500 text-[11px]">
                          Rujukan: {issue.citation} (
                          <span className="font-mono">{issue.reference_path}</span>)
                        </p>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            )}
          </div>
        </section>
      )}

      {selectedContent && (
        <DriveAssetsSection
          contentId={selectedContent.id}
          contentVersion={selectedContent.version}
          isValidationPassed={selectedContent.latest_validation_passed === true}
          onVersionUpdated={(contentId, nextVersion) => {
            setContents((prev) =>
              prev.map((item) =>
                item.id === contentId ? { ...item, version: nextVersion } : item
              )
            );
          }}
          onReloadContent={() => loadLibrary(selectedContent.id)}
        />
      )}
    </div>
  );
};
