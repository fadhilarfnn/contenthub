/* ============================================================
 * File      : DriveAssetsSection.tsx
 * Proyek    : ContentHub
 * Deskripsi : Bagian "Video Drive" pada detail naskah Pustaka Konten untuk
 *             melihat aset tertaut (PostgreSQL), menautkan video Google Drive (read-only),
 *             dan mengunggah video tertaut ke Instagram Reels (spike 1 akun uji).
 * ============================================================ */

import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Film,
  FolderOpen,
  Link2,
  Loader2,
  RefreshCw,
  Upload,
  X,
} from 'lucide-react';
import type {
  DriveAsset,
  DriveFileMetadata,
  ManagedSocialAccount,
  PublicationRecord,
} from '../../apps/web/src/lib/api/openapi.types';
import {
  LibraryApiError,
  createContentPublication,
  formatDriveAssetError,
  formatFileSizeBytes,
  formatPublicationError,
  formatSocialAccountError,
  getPublicationStatus,
  linkContentDriveAsset,
  listContentAssets,
  listDriveVideoFiles,
  listSocialAccounts,
} from '../lib/api/libraryClient';

const MAX_INSTAGRAM_CAPTION_LENGTH = 2200;
const PUBLICATION_POLL_INTERVAL_MS = 2500;

interface DriveAssetsSectionProps {
  contentId: string;
  contentVersion: number;
  isValidationPassed?: boolean;
  onVersionUpdated: (contentId: string, nextVersion: number) => void;
  onReloadContent: () => Promise<void>;
}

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

function isActivePublication(pub: PublicationRecord | undefined): boolean {
  return pub?.status === 'queued' || pub?.status === 'processing';
}

export const DriveAssetsSection: React.FC<DriveAssetsSectionProps> = ({
  contentId,
  contentVersion,
  isValidationPassed = false,
  onVersionUpdated,
  onReloadContent,
}) => {
  const [assets, setAssets] = useState<DriveAsset[]>([]);
  const [loadingAssets, setLoadingAssets] = useState<boolean>(true);
  const [assetsError, setAssetsError] = useState<string | null>(null);

  const [pickerOpen, setPickerOpen] = useState<boolean>(false);
  const [loadingDriveFiles, setLoadingDriveFiles] = useState<boolean>(false);
  const [driveFiles, setDriveFiles] = useState<DriveFileMetadata[]>([]);
  const [linkingFileId, setLinkingFileId] = useState<string | null>(null);
  const [driveError, setDriveError] = useState<string | null>(null);
  const [hasVersionConflict, setHasVersionConflict] = useState<boolean>(false);
  const [driveNotice, setDriveNotice] = useState<string | null>(null);

  // State unggah Instagram Reels per aset
  const [uploadAssetId, setUploadAssetId] = useState<string | null>(null);
  const [activeAccounts, setActiveAccounts] = useState<ManagedSocialAccount[]>([]);
  const [loadingAccounts, setLoadingAccounts] = useState<boolean>(false);
  const [accountsError, setAccountsError] = useState<string | null>(null);
  const [selectedAccountId, setSelectedAccountId] = useState<string>('');
  const [captionDraft, setCaptionDraft] = useState<string>('');
  const [confirmedLivePost, setConfirmedLivePost] = useState<boolean>(false);
  const [submittingAssetId, setSubmittingAssetId] = useState<string | null>(null);
  const [uploadErrorsByAsset, setUploadErrorsByAsset] = useState<Record<string, string>>({});
  const [publicationsByAsset, setPublicationsByAsset] = useState<Record<string, PublicationRecord>>(
    {}
  );

  const pollTimersRef = useRef<Record<string, ReturnType<typeof setInterval>>>({});

  const stopPollingAsset = useCallback((assetId: string) => {
    const timer = pollTimersRef.current[assetId];
    if (timer) {
      clearInterval(timer);
      delete pollTimersRef.current[assetId];
    }
  }, []);

  const stopAllPolling = useCallback(() => {
    for (const key of Object.keys(pollTimersRef.current)) {
      clearInterval(pollTimersRef.current[key]);
      delete pollTimersRef.current[key];
    }
  }, []);

  const startPollingPublication = useCallback(
    (assetId: string, publicationId: string) => {
      stopPollingAsset(assetId);
      pollTimersRef.current[assetId] = setInterval(() => {
        void getPublicationStatus(publicationId)
          .then((latest) => {
            setPublicationsByAsset((prev) => ({ ...prev, [assetId]: latest }));
            if (latest.status === 'published' || latest.status === 'failed') {
              stopPollingAsset(assetId);
            }
          })
          .catch((err) => {
            stopPollingAsset(assetId);
            setUploadErrorsByAsset((prev) => ({
              ...prev,
              [assetId]: formatPublicationError(
                err,
                'Gagal memeriksa status publikasi Instagram.'
              ),
            }));
          });
      }, PUBLICATION_POLL_INTERVAL_MS);
    },
    [stopPollingAsset]
  );

  useEffect(() => {
    return () => {
      stopAllPolling();
    };
  }, [stopAllPolling]);

  useEffect(() => {
    let active = true;
    stopAllPolling();
    setLoadingAssets(true);
    setAssetsError(null);
    setPickerOpen(false);
    setDriveFiles([]);
    setDriveError(null);
    setHasVersionConflict(false);
    setDriveNotice(null);
    setUploadAssetId(null);
    setCaptionDraft('');
    setConfirmedLivePost(false);
    setUploadErrorsByAsset({});
    setPublicationsByAsset({});

    listContentAssets(contentId)
      .then((items) => {
        if (active) {
          setAssets(items);
        }
      })
      .catch((err) => {
        if (active) {
          setAssets([]);
          setAssetsError(
            formatDriveAssetError(err, 'Gagal memuat daftar video Drive yang tertaut.')
          );
        }
      })
      .finally(() => {
        if (active) {
          setLoadingAssets(false);
        }
      });

    return () => {
      active = false;
    };
  }, [contentId, stopAllPolling]);

  const loadDrivePickerFiles = useCallback(async () => {
    setLoadingDriveFiles(true);
    setDriveError(null);
    setHasVersionConflict(false);
    try {
      const files = await listDriveVideoFiles();
      setDriveFiles(files);
    } catch (err) {
      setDriveFiles([]);
      setDriveError(
        formatDriveAssetError(err, 'Gagal memuat daftar video dari Google Drive.')
      );
    } finally {
      setLoadingDriveFiles(false);
    }
  }, []);

  const handleOpenPicker = (): void => {
    setPickerOpen(true);
    setDriveNotice(null);
    void loadDrivePickerFiles();
  };

  const handleSelectVideo = async (file: DriveFileMetadata): Promise<void> => {
    setLinkingFileId(file.id);
    setDriveError(null);
    setHasVersionConflict(false);
    setDriveNotice(null);

    try {
      const linked = await linkContentDriveAsset(contentId, {
        drive_file_id: file.id,
        version: contentVersion,
      });

      const savedAsset: DriveAsset = {
        id: linked.id,
        master_content_id: linked.master_content_id,
        drive_file_id: linked.drive_file_id,
        file_name: linked.file_name,
        asset_role: linked.asset_role,
        mime_type: linked.mime_type,
        file_size_bytes: linked.file_size_bytes,
        thumbnail_url: linked.thumbnail_url,
        last_synced_at: linked.last_synced_at,
      };

      setAssets((prev) => {
        const remaining = prev.filter(
          (item) => item.id !== savedAsset.id && item.drive_file_id !== savedAsset.drive_file_id
        );
        return [savedAsset, ...remaining];
      });
      onVersionUpdated(contentId, linked.content_version);
      setPickerOpen(false);
      setDriveNotice(`Video "${linked.file_name}" berhasil ditautkan ke naskah.`);
    } catch (err) {
      const conflict =
        err instanceof LibraryApiError &&
        err.status === 409 &&
        err.serverCode !== 'ASSET_ALREADY_LINKED';
      setHasVersionConflict(conflict);
      setDriveError(formatDriveAssetError(err, 'Gagal menautkan video Google Drive ke naskah.'));
    } finally {
      setLinkingFileId(null);
    }
  };

  const loadActiveAccounts = useCallback(async () => {
    setLoadingAccounts(true);
    setAccountsError(null);
    try {
      const items = await listSocialAccounts();
      const activeOnly = items.filter((item) => item.status === 'active');
      setActiveAccounts(activeOnly);
      setSelectedAccountId((prev) =>
        activeOnly.some((item) => item.id === prev) ? prev : (activeOnly[0]?.id ?? '')
      );
    } catch (err) {
      setActiveAccounts([]);
      setSelectedAccountId('');
      setAccountsError(
        formatSocialAccountError(err, 'Gagal memuat daftar akun Instagram aktif.')
      );
    } finally {
      setLoadingAccounts(false);
    }
  }, []);

  const handleOpenUploadForm = (assetId: string): void => {
    setUploadAssetId(assetId);
    setCaptionDraft('');
    setConfirmedLivePost(false);
    setUploadErrorsByAsset((prev) => {
      const next = { ...prev };
      delete next[assetId];
      return next;
    });
    void loadActiveAccounts();
  };

  const handleCloseUploadForm = (): void => {
    setUploadAssetId(null);
    setCaptionDraft('');
    setConfirmedLivePost(false);
  };

  const handleSubmitInstagramUpload = async (asset: DriveAsset): Promise<void> => {
    if (!confirmedLivePost || !selectedAccountId) {
      return;
    }
    setSubmittingAssetId(asset.id);
    setUploadErrorsByAsset((prev) => {
      const next = { ...prev };
      delete next[asset.id];
      return next;
    });

    try {
      const trimmedCaption = captionDraft.trim();
      const created = await createContentPublication(contentId, {
        platform: 'instagram',
        asset_id: asset.id,
        account_id: selectedAccountId,
        ...(trimmedCaption ? { caption: trimmedCaption } : {}),
      });
      setPublicationsByAsset((prev) => ({ ...prev, [asset.id]: created }));
      handleCloseUploadForm();
      if (isActivePublication(created)) {
        startPollingPublication(asset.id, created.id);
      }
    } catch (err) {
      setUploadErrorsByAsset((prev) => ({
        ...prev,
        [asset.id]: formatPublicationError(err, 'Gagal memulai unggahan ke Instagram Reels.'),
      }));
    } finally {
      setSubmittingAssetId(null);
    }
  };

  const isContentReadyForUpload =
    isValidationPassed && assets.some((a) => a.mime_type.toLowerCase().startsWith('video/'));

  return (
    <section
      aria-labelledby="video-drive-heading"
      className="border border-slate-200 bg-white"
    >
      <div className="px-4 py-3 border-b border-slate-200 bg-slate-50 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Film className="w-4 h-4 text-slate-700 shrink-0" aria-hidden="true" />
          <h3 id="video-drive-heading" className="text-xs font-semibold text-slate-900">
            05. Video Drive
          </h3>
          <span className="font-mono text-[11px] tabular-nums text-slate-500">
            ({assets.length} tertaut)
          </span>
        </div>

        <button
          type="button"
          onClick={handleOpenPicker}
          disabled={loadingDriveFiles || linkingFileId !== null}
          className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-white bg-blue-700 rounded hover:bg-blue-800 disabled:opacity-50 whitespace-nowrap"
        >
          <FolderOpen className="w-3.5 h-3.5" aria-hidden="true" />
          <span>{loadingDriveFiles ? 'Memuat Drive...' : 'Pilih dari Drive'}</span>
        </button>
      </div>

      <div className="p-4 space-y-3">
        {driveNotice && (
          <div
            role="status"
            className="flex items-start gap-2.5 p-3 border border-emerald-300 bg-emerald-50 text-xs text-emerald-900"
          >
            <CheckCircle2 className="w-4 h-4 text-emerald-700 shrink-0 mt-0.5" aria-hidden="true" />
            <span>{driveNotice}</span>
          </div>
        )}

        {(assetsError || driveError) && (
          <div
            role="alert"
            className="flex flex-wrap items-start justify-between gap-2 p-3 border border-red-300 bg-red-50 text-xs text-red-900"
          >
            <div className="flex items-start gap-2.5 min-w-0">
              <AlertTriangle className="w-4 h-4 text-red-700 shrink-0 mt-0.5" aria-hidden="true" />
              <span>{driveError ?? assetsError}</span>
            </div>
            {hasVersionConflict && (
              <button
                type="button"
                onClick={() => void onReloadContent()}
                className="inline-flex items-center gap-1 px-2.5 py-1 text-[11px] font-medium text-red-900 bg-white border border-red-300 rounded hover:bg-red-100 whitespace-nowrap"
              >
                <RefreshCw className="w-3 h-3" aria-hidden="true" />
                <span>Muat Ulang Naskah</span>
              </button>
            )}
          </div>
        )}

        {loadingAssets ? (
          <p className="text-xs text-slate-500">Memuat daftar video tertaut...</p>
        ) : assets.length === 0 ? (
          <p className="text-xs text-slate-600">
            Belum ada video Google Drive yang ditautkan ke naskah ini. Klik{' '}
            <strong>Pilih dari Drive</strong> untuk menautkan video.
          </p>
        ) : (
          <div className="divide-y divide-slate-200 border border-slate-200">
            {assets.map((asset) => {
              const isVideo = asset.mime_type.toLowerCase().startsWith('video/');
              const pub = publicationsByAsset[asset.id];
              const pubActive = isActivePublication(pub);
              const isFormOpen = uploadAssetId === asset.id;
              const isSubmittingThis = submittingAssetId === asset.id;
              const assetError = uploadErrorsByAsset[asset.id];

              return (
                <div key={asset.id} className="p-3.5 space-y-2.5 bg-white">
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <div className="min-w-0">
                      <p className="text-xs font-semibold text-slate-900 break-all">
                        {asset.file_name}
                      </p>
                      <p className="text-[11px] text-slate-500 font-mono mt-0.5 tabular-nums">
                        {asset.mime_type} · {formatFileSizeBytes(asset.file_size_bytes)} · Ditautkan{' '}
                        {formatDateTimeID(asset.last_synced_at)}
                      </p>
                    </div>

                    <div className="flex flex-wrap items-center gap-2 shrink-0">
                      {pub && pubActive && (
                        <span
                          role="status"
                          className="inline-flex items-center gap-1.5 px-2.5 py-1 text-[11px] font-medium text-blue-900 bg-blue-50 border border-blue-200 rounded"
                        >
                          <Loader2 className="w-3 h-3 animate-spin" aria-hidden="true" />
                          <span>Memproses...</span>
                        </span>
                      )}
                      {pub?.status === 'published' && (
                        <span
                          role="status"
                          className="inline-flex items-center gap-1.5 px-2.5 py-1 text-[11px] font-medium text-emerald-900 bg-emerald-50 border border-emerald-200 rounded"
                        >
                          <CheckCircle2 className="w-3 h-3 text-emerald-700" aria-hidden="true" />
                          <span>Berhasil diunggah</span>
                        </span>
                      )}
                      {pub?.status === 'failed' && (
                        <span
                          role="status"
                          className="inline-flex items-center gap-1.5 px-2.5 py-1 text-[11px] font-medium text-red-900 bg-red-50 border border-red-200 rounded"
                        >
                          <AlertTriangle className="w-3 h-3 text-red-700" aria-hidden="true" />
                          <span>Gagal</span>
                        </span>
                      )}

                      {isVideo && (
                        <button
                          type="button"
                          onClick={() =>
                            isFormOpen ? handleCloseUploadForm() : handleOpenUploadForm(asset.id)
                          }
                          disabled={pubActive || isSubmittingThis}
                          className="inline-flex items-center gap-1.5 px-2.5 py-1.5 text-[11px] font-medium text-slate-800 bg-white border border-slate-300 rounded hover:bg-slate-50 disabled:opacity-50 whitespace-nowrap"
                        >
                          <Upload className="w-3 h-3" aria-hidden="true" />
                          <span>
                            {pubActive ? 'Sedang Mengunggah...' : 'Unggah ke Instagram'}
                          </span>
                        </button>
                      )}
                    </div>
                  </div>

                  {pub?.status === 'published' && pub.media_id && (
                    <p className="text-[11px] text-emerald-800 font-mono">
                      Instagram Media ID: {pub.media_id}
                    </p>
                  )}

                  {pub?.status === 'failed' && (
                    <div
                      role="alert"
                      className="flex items-start gap-2 p-2.5 border border-red-200 bg-red-50 text-[11px] text-red-900"
                    >
                      <AlertTriangle
                        className="w-3.5 h-3.5 text-red-700 shrink-0 mt-0.5"
                        aria-hidden="true"
                      />
                      <span>
                        {pub.error_message || 'Unggahan Instagram Reels gagal.'}
                        {pub.error_code ? ` (${pub.error_code})` : ''}
                      </span>
                    </div>
                  )}

                  {assetError && (
                    <div
                      role="alert"
                      className="flex items-start gap-2 p-2.5 border border-red-200 bg-red-50 text-[11px] text-red-900"
                    >
                      <AlertTriangle
                        className="w-3.5 h-3.5 text-red-700 shrink-0 mt-0.5"
                        aria-hidden="true"
                      />
                      <span>{assetError}</span>
                    </div>
                  )}

                  {isFormOpen && (
                    <div className="border border-amber-300 bg-amber-50/60 p-3 space-y-3">
                      <div className="flex items-start gap-2 text-xs text-amber-950">
                        <AlertTriangle
                          className="w-4 h-4 text-amber-700 shrink-0 mt-0.5"
                          aria-hidden="true"
                        />
                        <div className="space-y-1">
                          <p className="font-semibold">
                            Ini akan benar-benar memposting ke akun Instagram
                          </p>
                          {!isContentReadyForUpload && (
                            <p className="text-[11px] text-amber-900">
                              Catatan: naskah ini belum berstatus siap_unggah (validasi terakhir
                              belum lolos). Server akan menolak unggahan sampai validasi lolos.
                            </p>
                          )}
                        </div>
                      </div>

                      <div className="space-y-1">
                        <label
                          htmlFor={`ig-account-${asset.id}`}
                          className="block text-[11px] font-medium text-slate-800"
                        >
                          Akun Instagram Tujuan
                        </label>
                        {loadingAccounts ? (
                          <p className="text-[11px] text-slate-500">Memuat daftar akun aktif...</p>
                        ) : accountsError ? (
                          <p className="text-[11px] text-red-800">{accountsError}</p>
                        ) : activeAccounts.length === 0 ? (
                          <p className="text-[11px] text-amber-900">
                            Belum ada akun Instagram aktif. Tambahkan akun terlebih dahulu di tab{' '}
                            <strong>Akun Sosial</strong>.
                          </p>
                        ) : (
                          <select
                            id={`ig-account-${asset.id}`}
                            value={selectedAccountId}
                            onChange={(e) => setSelectedAccountId(e.target.value)}
                            className="w-full px-2.5 py-2 text-xs bg-white border border-slate-300 rounded focus:outline-none focus:border-blue-600"
                          >
                            {activeAccounts.map((acc) => (
                              <option key={acc.id} value={acc.id}>
                                @{acc.display_name} ({acc.external_account_id})
                              </option>
                            ))}
                          </select>
                        )}
                      </div>

                      <div className="space-y-1">
                        <label
                          htmlFor={`ig-caption-${asset.id}`}
                          className="block text-[11px] font-medium text-slate-800"
                        >
                          Caption Instagram Reels (opsional)
                        </label>
                        <textarea
                          id={`ig-caption-${asset.id}`}
                          rows={3}
                          maxLength={MAX_INSTAGRAM_CAPTION_LENGTH}
                          value={captionDraft}
                          onChange={(e) => setCaptionDraft(e.target.value)}
                          placeholder="Tulis caption dan hashtag untuk Instagram Reels..."
                          className="w-full px-2.5 py-2 text-xs bg-white border border-slate-300 rounded focus:outline-none focus:border-blue-600"
                        />
                        <p className="text-[10px] font-mono tabular-nums text-slate-500 text-right">
                          {captionDraft.length}/{MAX_INSTAGRAM_CAPTION_LENGTH}
                        </p>
                      </div>

                      <label className="flex items-start gap-2 text-[11px] text-slate-900 cursor-pointer select-none">
                        <input
                          type="checkbox"
                          checked={confirmedLivePost}
                          onChange={(e) => setConfirmedLivePost(e.target.checked)}
                          className="mt-0.5 rounded border-slate-400"
                        />
                        <span>
                          Saya paham dan mengonfirmasi: ini akan benar-benar memposting ke akun
                          Instagram.
                        </span>
                      </label>

                      <div className="flex flex-wrap items-center gap-2">
                        <button
                          type="button"
                          onClick={() => void handleSubmitInstagramUpload(asset)}
                          disabled={!confirmedLivePost || !selectedAccountId || isSubmittingThis}
                          className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-white bg-slate-900 rounded hover:bg-slate-800 disabled:opacity-50 whitespace-nowrap"
                        >
                          {isSubmittingThis ? (
                            <Loader2 className="w-3.5 h-3.5 animate-spin" aria-hidden="true" />
                          ) : (
                            <Upload className="w-3.5 h-3.5" aria-hidden="true" />
                          )}
                          <span>
                            {isSubmittingThis ? 'Mengirim...' : 'Konfirmasi & Unggah'}
                          </span>
                        </button>
                        <button
                          type="button"
                          onClick={handleCloseUploadForm}
                          disabled={isSubmittingThis}
                          className="inline-flex items-center gap-1 px-3 py-1.5 text-xs font-medium text-slate-700 bg-white border border-slate-300 rounded hover:bg-slate-100 disabled:opacity-50"
                        >
                          <span>Batal</span>
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}

        {pickerOpen && (
          <div className="border border-blue-200 bg-slate-50/70">
            <div className="px-3.5 py-2.5 border-b border-blue-200 bg-blue-50/60 flex items-center justify-between gap-2">
              <span className="text-xs font-semibold text-slate-900">
                Daftar Video Google Drive (Klik untuk Menautkan)
              </span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => void loadDrivePickerFiles()}
                  disabled={loadingDriveFiles || linkingFileId !== null}
                  className="inline-flex items-center gap-1 px-2 py-1 text-[11px] font-medium text-slate-700 bg-white border border-slate-300 rounded hover:bg-slate-100 disabled:opacity-50"
                >
                  <RefreshCw className="w-3 h-3" aria-hidden="true" />
                  <span>Muat Ulang</span>
                </button>
                <button
                  type="button"
                  onClick={() => setPickerOpen(false)}
                  aria-label="Tutup daftar Google Drive"
                  className="inline-flex items-center gap-1 px-2 py-1 text-[11px] font-medium text-slate-700 bg-white border border-slate-300 rounded hover:bg-slate-100"
                >
                  <X className="w-3 h-3" aria-hidden="true" />
                  <span>Tutup</span>
                </button>
              </div>
            </div>

            {loadingDriveFiles ? (
              <div className="p-4 text-xs text-slate-500">
                Mengambil metadata video dari Google Drive...
              </div>
            ) : driveFiles.length === 0 ? (
              <div className="p-4 text-xs text-slate-600">
                {driveError
                  ? 'Daftar video tidak tersedia.'
                  : 'Tidak ada file video di folder Google Drive.'}
              </div>
            ) : (
              <ul className="divide-y divide-slate-200 max-h-[260px] overflow-y-auto bg-white">
                {driveFiles.map((file) => {
                  const isLinkingThis = linkingFileId === file.id;
                  const alreadyLinkedHere = assets.some((a) => a.drive_file_id === file.id);
                  return (
                    <li key={file.id}>
                      <button
                        type="button"
                        onClick={() => void handleSelectVideo(file)}
                        disabled={linkingFileId !== null}
                        className="w-full text-left px-3.5 py-2.5 text-xs hover:bg-blue-50/70 disabled:opacity-50 flex flex-wrap items-center justify-between gap-3 transition-colors"
                      >
                        <div className="min-w-0">
                          <p className="font-medium text-slate-900 truncate">{file.name}</p>
                          <p className="text-[11px] text-slate-500 font-mono mt-0.5">
                            {file.mime_type} · Diubah: {formatDateTimeID(file.modified_time)}
                          </p>
                        </div>
                        <div className="flex items-center gap-3 shrink-0">
                          <span className="font-mono tabular-nums text-[11px] text-slate-600">
                            {formatFileSizeBytes(file.size_bytes)}
                          </span>
                          <span className="inline-flex items-center gap-1 px-2 py-1 text-[11px] font-medium text-blue-800 bg-blue-50 border border-blue-200 rounded">
                            <Link2 className="w-3 h-3" aria-hidden="true" />
                            <span>
                              {isLinkingThis
                                ? 'Menautkan...'
                                : alreadyLinkedHere
                                  ? 'Perbarui Tautan'
                                  : 'Tautkan'}
                            </span>
                          </span>
                        </div>
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}
          </div>
        )}
      </div>
    </section>
  );
};
