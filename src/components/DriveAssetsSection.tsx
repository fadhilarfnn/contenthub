/* ============================================================
 * File      : DriveAssetsSection.tsx
 * Proyek    : ContentHub
 * Deskripsi : Bagian "Video Drive" pada detail naskah Pustaka Konten untuk
 *             melihat aset tertaut (PostgreSQL) & menautkan video Google Drive (read-only)
 * ============================================================ */

import React, { useCallback, useEffect, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Film,
  FolderOpen,
  Link2,
  RefreshCw,
  X,
} from 'lucide-react';
import type {
  DriveAsset,
  DriveFileMetadata,
} from '../../apps/web/src/lib/api/openapi.types';
import {
  LibraryApiError,
  formatDriveAssetError,
  formatFileSizeBytes,
  linkContentDriveAsset,
  listContentAssets,
  listDriveVideoFiles,
} from '../lib/api/libraryClient';

interface DriveAssetsSectionProps {
  contentId: string;
  contentVersion: number;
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

export const DriveAssetsSection: React.FC<DriveAssetsSectionProps> = ({
  contentId,
  contentVersion,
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

  useEffect(() => {
    let active = true;
    setLoadingAssets(true);
    setAssetsError(null);
    setPickerOpen(false);
    setDriveFiles([]);
    setDriveError(null);
    setHasVersionConflict(false);
    setDriveNotice(null);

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
  }, [contentId]);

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
          <div className="overflow-x-auto border border-slate-200">
            <table className="w-full text-left border-collapse text-xs">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/70 text-slate-600">
                  <th className="py-2 px-3 font-semibold">Nama File</th>
                  <th className="py-2 px-3 font-semibold">Tipe</th>
                  <th className="py-2 px-3 font-semibold text-right">Ukuran</th>
                  <th className="py-2 px-3 font-semibold text-right">Ditautkan</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200">
                {assets.map((asset) => (
                  <tr key={asset.id} className="hover:bg-slate-50">
                    <td className="py-2 px-3 font-medium text-slate-900">{asset.file_name}</td>
                    <td className="py-2 px-3 font-mono text-[11px] text-slate-600">
                      {asset.mime_type}
                    </td>
                    <td className="py-2 px-3 font-mono tabular-nums text-right text-slate-700">
                      {formatFileSizeBytes(asset.file_size_bytes)}
                    </td>
                    <td className="py-2 px-3 text-right text-slate-600 whitespace-nowrap">
                      {formatDateTimeID(asset.last_synced_at)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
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
