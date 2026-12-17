/* ============================================================
 * File      : GoogleLoginGate.tsx
 * Proyek    : ContentHub
 * Deskripsi : Gerbang login Google Identity Services (mode popup, tombol Sign in with Google)
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import React, { useEffect, useRef, useState } from 'react';
import { AlertTriangle, Lock, RefreshCw } from 'lucide-react';
import type {
  AuthConfigResponse,
  AuthSessionResponse,
} from '../../apps/web/src/lib/api/openapi.types';
import { AuthRequestError, signInWithGoogleCredential } from '../lib/api/authClient';

interface GoogleCredentialResponse {
  credential?: string;
}

interface GoogleAccountsIdApi {
  initialize(config: {
    client_id: string;
    ux_mode?: 'popup' | 'redirect';
    callback: (response: GoogleCredentialResponse) => void;
    auto_select?: boolean;
    cancel_on_tap_outside?: boolean;
  }): void;
  renderButton(
    parent: HTMLElement,
    options: {
      theme?: 'outline' | 'filled_blue' | 'filled_black';
      size?: 'large' | 'medium' | 'small';
      type?: 'standard' | 'icon';
      shape?: 'rectangular' | 'pill' | 'circle' | 'square';
      text?: 'signin_with' | 'signup_with' | 'continue_with' | 'signin';
      width?: number;
      locale?: string;
    }
  ): void;
  disableAutoSelect(): void;
}

declare global {
  interface Window {
    google?: {
      accounts?: {
        id?: GoogleAccountsIdApi;
      };
    };
  }
}

const GIS_SCRIPT_SRC = 'https://accounts.google.com/gsi/client';
let gisScriptPromise: Promise<void> | null = null;

function loadGoogleIdentityScript(): Promise<void> {
  if (typeof window === 'undefined') {
    return Promise.reject(new Error('Lingkungan browser tidak tersedia.'));
  }
  if (window.google?.accounts?.id) {
    return Promise.resolve();
  }
  if (gisScriptPromise) {
    return gisScriptPromise;
  }

  gisScriptPromise = new Promise<void>((resolve, reject) => {
    const existing = document.querySelector<HTMLScriptElement>(
      `script[src="${GIS_SCRIPT_SRC}"]`
    );
    if (existing) {
      existing.addEventListener('load', () => resolve(), { once: true });
      existing.addEventListener(
        'error',
        () => {
          gisScriptPromise = null;
          reject(new Error('Gagal memuat skrip Google Identity Services.'));
        },
        { once: true }
      );
      return;
    }

    const script = document.createElement('script');
    script.src = GIS_SCRIPT_SRC;
    script.async = true;
    script.defer = true;
    script.onload = () => resolve();
    script.onerror = () => {
      gisScriptPromise = null;
      reject(new Error('Gagal memuat skrip Google Identity Services dari accounts.google.com.'));
    };
    document.head.appendChild(script);
  });

  return gisScriptPromise;
}

interface GoogleLoginGateProps {
  config: AuthConfigResponse | null;
  configError: string | null;
  onRetryConfig: () => Promise<void>;
  onAuthenticated: (session: AuthSessionResponse) => void;
}

export const GoogleLoginGate: React.FC<GoogleLoginGateProps> = ({
  config,
  configError,
  onRetryConfig,
  onAuthenticated,
}) => {
  const buttonContainerRef = useRef<HTMLDivElement | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [gsiReady, setGsiReady] = useState(false);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [retrying, setRetrying] = useState(false);

  const clientId = config?.configured ? config.google_client_id : null;

  useEffect(() => {
    if (!clientId) {
      setGsiReady(false);
      return;
    }

    let cancelled = false;
    setErrorMessage(null);

    loadGoogleIdentityScript()
      .then(() => {
        if (cancelled) return;
        const gsi = window.google?.accounts?.id;
        if (!gsi || !buttonContainerRef.current) {
          setErrorMessage('Google Identity Services belum siap di browser ini.');
          return;
        }

        gsi.initialize({
          client_id: clientId,
          ux_mode: 'popup',
          auto_select: false,
          cancel_on_tap_outside: true,
          callback: (response: GoogleCredentialResponse) => {
            if (!response.credential) {
              setErrorMessage('Google tidak mengembalikan ID token. Coba login kembali.');
              return;
            }
            setSubmitting(true);
            setErrorMessage(null);
            void signInWithGoogleCredential(response.credential)
              .then((session) => {
                if (!cancelled) {
                  onAuthenticated(session);
                }
              })
              .catch((err: unknown) => {
                if (cancelled) return;
                if (err instanceof AuthRequestError) {
                  setErrorMessage(err.message);
                } else {
                  setErrorMessage(
                    err instanceof Error ? err.message : 'Gagal memverifikasi akun Google.'
                  );
                }
              })
              .finally(() => {
                if (!cancelled) {
                  setSubmitting(false);
                }
              });
          },
        });

        buttonContainerRef.current.replaceChildren();
        gsi.renderButton(buttonContainerRef.current, {
          theme: 'outline',
          size: 'large',
          type: 'standard',
          shape: 'rectangular',
          text: 'signin_with',
          width: 300,
        });
        setGsiReady(true);
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setGsiReady(false);
          setErrorMessage(
            err instanceof Error
              ? err.message
              : 'Gagal memuat tombol Sign in with Google.'
          );
        }
      });

    return () => {
      cancelled = true;
    };
  }, [clientId, onAuthenticated]);

  const handleRetry = async (): Promise<void> => {
    setRetrying(true);
    setErrorMessage(null);
    try {
      await onRetryConfig();
    } finally {
      setRetrying(false);
    }
  };

  return (
    <div className="min-h-screen bg-slate-50 text-slate-900 flex items-center justify-center p-6">
      <main className="w-full max-w-md border border-slate-200 bg-white">
        <div className="px-6 py-5 border-b border-slate-200 bg-slate-50/70">
          <div className="flex items-center gap-2 text-slate-900">
            <Lock className="w-4 h-4 text-blue-700 shrink-0" aria-hidden="true" />
            <h1 className="text-base font-bold tracking-tight">ContentHub — Masuk</h1>
          </div>
          <p className="text-xs text-slate-600 mt-1 leading-relaxed">
            Akses Pustaka Konten dan API dilindungi login Google untuk email yang terdaftar di
            server.
          </p>
        </div>

        <div className="p-6 space-y-4">
          {configError && (
            <div
              role="alert"
              className="flex items-start gap-2.5 p-3.5 border border-red-300 bg-red-50 text-xs text-red-900"
            >
              <AlertTriangle className="w-4 h-4 text-red-700 shrink-0 mt-0.5" aria-hidden="true" />
              <span>{configError}</span>
            </div>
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

          {!config?.configured ? (
            <div
              role="alert"
              className="border border-amber-300 bg-amber-50 p-4 space-y-2.5 text-xs text-amber-950"
            >
              <p className="font-semibold text-amber-900">
                Akses ditolak — konfigurasi autentikasi belum lengkap
              </p>
              <p className="leading-relaxed">
                Server berjalan dalam mode <strong>fail closed</strong>. Atur variabel lingkungan{' '}
                <code className="font-mono">GOOGLE_CLIENT_ID</code>,{' '}
                <code className="font-mono">ALLOWED_EMAILS</code>, dan{' '}
                <code className="font-mono">SESSION_SECRET</code> di server agar tombol login
                Google aktif.
              </p>
              <button
                type="button"
                onClick={() => void handleRetry()}
                disabled={retrying}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-amber-950 border border-amber-400 bg-white rounded hover:bg-amber-100 disabled:opacity-50"
              >
                <RefreshCw className="w-3.5 h-3.5" aria-hidden="true" />
                <span>{retrying ? 'Memeriksa...' : 'Muat Ulang Status'}</span>
              </button>
            </div>
          ) : (
            <div className="space-y-3">
              <div className="flex flex-col items-center justify-center min-h-[48px] py-2">
                <div
                  ref={buttonContainerRef}
                  data-testid="google-signin-button"
                  aria-label="Sign in with Google"
                />
                {!gsiReady && !errorMessage && (
                  <p className="text-xs text-slate-500">Memuat tombol Sign in with Google...</p>
                )}
              </div>

              {submitting && (
                <p role="status" className="text-xs text-center text-blue-800 font-medium">
                  Memverifikasi ID token Google di server...
                </p>
              )}

              <p className="text-[11px] text-slate-500 text-center leading-relaxed">
                Gunakan akun Google yang terdaftar pada daftar akses aplikasi. Popup login akan
                terbuka saat tombol diklik.
              </p>
            </div>
          )}
        </div>
      </main>
    </div>
  );
};
