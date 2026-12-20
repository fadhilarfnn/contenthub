/* ============================================================
 * File      : SocialAccountsSection.tsx
 * Proyek    : ContentHub
 * Deskripsi : Tab "Akun Sosial" untuk mengelola multi-akun Instagram
 *             (token terenkripsi AES-256-GCM di backend, tidak pernah
 *             dikembalikan ke browser atau disimpan di state setelah simpan).
 * ============================================================ */

import React, { useCallback, useEffect, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Loader2,
  Plus,
  RefreshCw,
  Trash2,
  Users,
} from 'lucide-react';
import type { ManagedSocialAccount } from '../../apps/web/src/lib/api/openapi.types';
import {
  createSocialAccount,
  disableSocialAccount,
  formatSocialAccountError,
  listSocialAccounts,
} from '../lib/api/libraryClient';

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

export const SocialAccountsSection: React.FC = () => {
  const [accounts, setAccounts] = useState<ManagedSocialAccount[]>([]);
  const [loading, setLoading] = useState<boolean>(true);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [externalAccountId, setExternalAccountId] = useState<string>('');
  const [label, setLabel] = useState<string>('');
  const [accessToken, setAccessToken] = useState<string>('');
  const [saving, setSaving] = useState<boolean>(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [warningNotice, setWarningNotice] = useState<string | null>(null);

  const [confirmDisableId, setConfirmDisableId] = useState<string | null>(null);
  const [disablingId, setDisablingId] = useState<string | null>(null);

  const loadAccounts = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    try {
      const items = await listSocialAccounts();
      setAccounts(items);
    } catch (err) {
      setAccounts([]);
      setLoadError(
        formatSocialAccountError(err, 'Gagal memuat daftar akun sosial media.')
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAccounts();
  }, [loadAccounts]);

  const handleSubmit = async (event: React.FormEvent): Promise<void> => {
    event.preventDefault();
    const trimmedId = externalAccountId.trim();
    const trimmedToken = accessToken.trim();
    if (!trimmedId || !trimmedToken) {
      setFormError('ID akun Instagram dan access token wajib diisi.');
      return;
    }

    setSaving(true);
    setFormError(null);
    setNotice(null);
    setWarningNotice(null);
    try {
      const trimmedLabel = label.trim();
      const created = await createSocialAccount({
        platform: 'instagram',
        external_account_id: trimmedId,
        access_token: trimmedToken,
        ...(trimmedLabel ? { label: trimmedLabel } : {}),
      });
      // Kosongkan token segera dari state browser setelah berhasil disimpan.
      setAccessToken('');
      setExternalAccountId('');
      setLabel('');
      setAccounts((prev) => [created, ...prev.filter((item) => item.id !== created.id)]);
      const formattedName = created.display_name.includes(' ')
        ? created.display_name
        : `@${created.display_name}`;
      setNotice(
        `Akun Instagram ${formattedName} berhasil diverifikasi dan disimpan terenkripsi.`
      );
      if (created.warning) {
        setWarningNotice(created.warning);
      }
    } catch (err) {
      setFormError(
        formatSocialAccountError(err, 'Gagal memvalidasi atau menyimpan akun Instagram.')
      );
    } finally {
      setSaving(false);
    }
  };

  const handleConfirmDisable = async (account: ManagedSocialAccount): Promise<void> => {
    setDisablingId(account.id);
    setLoadError(null);
    setNotice(null);
    try {
      const updated = await disableSocialAccount(account.id);
      setAccounts((prev) => prev.map((item) => (item.id === updated.id ? updated : item)));
      setConfirmDisableId(null);
      setNotice(
        `Akun @${updated.display_name} dinonaktifkan dan tokennya sudah dihapus. Publikasi lama tetap tersimpan.`
      );
    } catch (err) {
      setLoadError(
        formatSocialAccountError(err, 'Gagal menonaktifkan akun sosial media.')
      );
    } finally {
      setDisablingId(null);
    }
  };

  return (
    <div className="space-y-6">
      {notice && (
        <div
          role="status"
          className="flex items-start gap-2.5 p-3 border border-emerald-300 bg-emerald-50 text-xs text-emerald-900"
        >
          <CheckCircle2 className="w-4 h-4 text-emerald-700 shrink-0 mt-0.5" aria-hidden="true" />
          <span>{notice}</span>
        </div>
      )}

      {warningNotice && (
        <div
          role="status"
          className="flex items-start gap-2.5 p-3 border border-amber-300 bg-amber-50 text-xs text-amber-950"
        >
          <AlertTriangle className="w-4 h-4 text-amber-700 shrink-0 mt-0.5" aria-hidden="true" />
          <span>{warningNotice}</span>
        </div>
      )}

      {/* Form Tambah Akun Instagram */}
      <section className="border border-slate-200 bg-white">
        <div className="px-4 py-3 border-b border-slate-200 bg-slate-50 flex items-center gap-2">
          <Plus className="w-4 h-4 text-slate-700 shrink-0" aria-hidden="true" />
          <h2 className="text-xs font-semibold text-slate-900">Tambah akun Instagram</h2>
        </div>

        <form onSubmit={(e) => void handleSubmit(e)} className="p-4 space-y-4">
          {formError && (
            <div
              role="alert"
              className="flex items-start gap-2.5 p-3 border border-red-300 bg-red-50 text-xs text-red-900"
            >
              <AlertTriangle className="w-4 h-4 text-red-700 shrink-0 mt-0.5" aria-hidden="true" />
              <span>{formError}</span>
            </div>
          )}

          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            <div className="space-y-1">
              <label
                htmlFor="ig-external-account-id"
                className="block text-xs font-medium text-slate-800"
              >
                ID Akun Instagram (IG User ID)
              </label>
              <input
                id="ig-external-account-id"
                type="text"
                autoComplete="off"
                value={externalAccountId}
                onChange={(e) => setExternalAccountId(e.target.value)}
                placeholder="Contoh: 17841400001234567"
                disabled={saving}
                className="w-full px-3 py-2 text-xs font-mono bg-white border border-slate-300 rounded focus:outline-none focus:border-blue-600 disabled:bg-slate-50"
              />
            </div>

            <div className="space-y-1">
              <label
                htmlFor="ig-account-label"
                className="block text-xs font-medium text-slate-800"
              >
                Label / Nama Tampilan (opsional)
              </label>
              <input
                id="ig-account-label"
                type="text"
                maxLength={100}
                autoComplete="off"
                value={label}
                onChange={(e) => setLabel(e.target.value)}
                placeholder="Dipakai jika username gagal diambil"
                disabled={saving}
                className="w-full px-3 py-2 text-xs bg-white border border-slate-300 rounded focus:outline-none focus:border-blue-600 disabled:bg-slate-50"
              />
            </div>

            <div className="space-y-1">
              <label
                htmlFor="ig-access-token"
                className="block text-xs font-medium text-slate-800"
              >
                Access Token (System User / Page-linked)
              </label>
              <input
                id="ig-access-token"
                type="password"
                autoComplete="new-password"
                value={accessToken}
                onChange={(e) => setAccessToken(e.target.value)}
                placeholder="Tempel token akses Instagram..."
                disabled={saving}
                className="w-full px-3 py-2 text-xs font-mono bg-white border border-slate-300 rounded focus:outline-none focus:border-blue-600 disabled:bg-slate-50"
              />
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="text-[11px] text-slate-500">
              Server akan menguji token langsung ke Instagram Graph API sebelum menyimpan secara
              terenkripsi (AES-256-GCM). Token tidak pernah dikembalikan ke browser.
            </p>
            <button
              type="submit"
              disabled={saving || !externalAccountId.trim() || !accessToken.trim()}
              className="inline-flex items-center gap-1.5 px-3.5 py-2 text-xs font-medium text-white bg-blue-700 rounded hover:bg-blue-800 disabled:opacity-50 whitespace-nowrap"
            >
              {saving ? (
                <Loader2 className="w-3.5 h-3.5 animate-spin" aria-hidden="true" />
              ) : (
                <Plus className="w-3.5 h-3.5" aria-hidden="true" />
              )}
              <span>{saving ? 'Menguji & Menyimpan...' : 'Uji & Simpan'}</span>
            </button>
          </div>
        </form>
      </section>

      {/* Daftar Akun Sosial */}
      <section className="border border-slate-200 bg-white">
        <div className="px-4 py-3 border-b border-slate-200 bg-slate-50 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Users className="w-4 h-4 text-slate-700 shrink-0" aria-hidden="true" />
            <h2 className="text-xs font-semibold text-slate-900">Daftar Akun Terdaftar</h2>
            <span className="font-mono text-[11px] tabular-nums text-slate-500">
              ({accounts.length})
            </span>
          </div>

          <button
            type="button"
            onClick={() => void loadAccounts()}
            disabled={loading}
            className="inline-flex items-center gap-1 px-2.5 py-1 text-[11px] font-medium text-slate-700 bg-white border border-slate-300 rounded hover:bg-slate-100 disabled:opacity-50"
          >
            <RefreshCw className="w-3 h-3" aria-hidden="true" />
            <span>Muat Ulang</span>
          </button>
        </div>

        <div className="p-4 space-y-3">
          {loadError && (
            <div
              role="alert"
              className="flex items-start gap-2.5 p-3 border border-red-300 bg-red-50 text-xs text-red-900"
            >
              <AlertTriangle className="w-4 h-4 text-red-700 shrink-0 mt-0.5" aria-hidden="true" />
              <span>{loadError}</span>
            </div>
          )}

          {loading ? (
            <p className="text-xs text-slate-500">Memuat daftar akun sosial media...</p>
          ) : accounts.length === 0 ? (
            <p className="text-xs text-slate-600">
              Belum ada akun sosial media yang terdaftar. Tambahkan akun Instagram di form di atas.
            </p>
          ) : (
            <div className="divide-y divide-slate-200 border border-slate-200">
              {accounts.map((account) => {
                const isConfirming = confirmDisableId === account.id;
                const isDisabling = disablingId === account.id;
                return (
                  <div key={account.id} className="p-3.5 space-y-2.5 bg-white">
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="text-xs font-semibold text-slate-900">
                            {account.display_name.includes(' ')
                              ? account.display_name
                              : `@${account.display_name}`}
                          </span>
                          <span className="px-2 py-0.5 text-[10px] font-mono uppercase border border-slate-200 bg-slate-50 text-slate-700 rounded">
                            {account.platform}
                          </span>
                          {account.status === 'active' ? (
                            <span className="px-2 py-0.5 text-[10px] font-medium border border-emerald-200 bg-emerald-50 text-emerald-800 rounded">
                              Aktif
                            </span>
                          ) : (
                            <span className="px-2 py-0.5 text-[10px] font-medium border border-slate-300 bg-slate-100 text-slate-600 rounded">
                              Nonaktif
                            </span>
                          )}
                        </div>
                        <p className="text-[11px] text-slate-500 font-mono mt-1 tabular-nums">
                          ID: {account.external_account_id} · Diperbarui{' '}
                          {formatDateTimeID(account.updated_at)}
                        </p>
                      </div>

                      {account.status === 'active' && (
                        <button
                          type="button"
                          onClick={() =>
                            setConfirmDisableId(isConfirming ? null : account.id)
                          }
                          disabled={isDisabling}
                          className="inline-flex items-center gap-1 px-2.5 py-1.5 text-[11px] font-medium text-red-800 bg-white border border-red-200 rounded hover:bg-red-50 disabled:opacity-50 whitespace-nowrap"
                        >
                          <Trash2 className="w-3 h-3" aria-hidden="true" />
                          <span>Hapus</span>
                        </button>
                      )}
                    </div>

                    {isConfirming && (
                      <div className="border border-amber-300 bg-amber-50 p-3 flex flex-wrap items-center justify-between gap-3">
                        <p className="text-[11px] text-amber-950">
                          Hapus token akun <strong>@{account.display_name}</strong>? Status akan
                          diubah menjadi nonaktif dan token dihapus. Riwayat publikasi lama tetap
                          tersimpan.
                        </p>
                        <div className="flex items-center gap-2 shrink-0">
                          <button
                            type="button"
                            onClick={() => void handleConfirmDisable(account)}
                            disabled={isDisabling}
                            className="inline-flex items-center gap-1 px-2.5 py-1 text-[11px] font-medium text-white bg-red-700 rounded hover:bg-red-800 disabled:opacity-50"
                          >
                            {isDisabling && (
                              <Loader2 className="w-3 h-3 animate-spin" aria-hidden="true" />
                            )}
                            <span>{isDisabling ? 'Menghapus...' : 'Konfirmasi Hapus'}</span>
                          </button>
                          <button
                            type="button"
                            onClick={() => setConfirmDisableId(null)}
                            disabled={isDisabling}
                            className="px-2.5 py-1 text-[11px] font-medium text-slate-700 bg-white border border-slate-300 rounded hover:bg-slate-100"
                          >
                            Batal
                          </button>
                        </div>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </section>
    </div>
  );
};
