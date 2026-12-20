/* ============================================================
 * File      : App.tsx
 * Proyek    : ContentHub
 * Deskripsi : Shell utama aplikasi web ContentHub Phase 0 (ScaffolDev Data-Utility Workspace)
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import React, { useCallback, useEffect, useState } from 'react';
import {
  BarChart3,
  BookOpenCheck,
  FileCode2,
  FolderKanban,
  LayoutGrid,
  LogOut,
  ShieldCheck,
  Users,
} from 'lucide-react';
import type {
  AuthConfigResponse,
  AuthSessionResponse,
  AuthUser,
} from '../apps/web/src/lib/api/openapi.types';
import { ContentLibraryWorkbench } from './components/ContentLibraryWorkbench';
import { DashboardSection } from './components/DashboardSection';
import { GoogleLoginGate } from './components/GoogleLoginGate';
import { OverviewSection } from './components/OverviewSection';
import { SocialAccountsSection } from './components/SocialAccountsSection';
import { ValidatorWorkbench } from './components/ValidatorWorkbench';
import { ReferenceIndexSection } from './components/ReferenceIndexSection';
import { OpenApiExplorerSection } from './components/OpenApiExplorerSection';
import {
  fetchAuthConfig,
  fetchAuthSession,
  logoutSession,
  onUnauthorizedSession,
} from './lib/api/authClient';

type ActiveWorkspaceTab =
  | 'dashboard'
  | 'library'
  | 'accounts'
  | 'validator'
  | 'overview'
  | 'references'
  | 'openapi';

interface NavItem {
  id: ActiveWorkspaceTab;
  label: string;
  breadcrumb: string;
  description: string;
  icon: React.ComponentType<{ className?: string; 'aria-hidden'?: boolean }>;
}

const WORKSPACE_NAV_ITEMS: NavItem[] = [
  {
    id: 'dashboard',
    label: 'Dashboard Progres',
    breadcrumb: 'Ringkasan Progres Konten (Read-Only)',
    description:
      'Pantau jumlah naskah per status turunan, progres per seri, 5 naskah terakhir diubah, dan rata-rata skor validasi aktif tanpa fitur upload.',
    icon: BarChart3,
  },
  {
    id: 'library',
    label: 'Pustaka Konten',
    breadcrumb: 'Series & Naskah (PostgreSQL + Rust WASM)',
    description:
      'Simpan Series dan naskah MasterContent ke PostgreSQL online (DATABASE_URL) melalui API Express TypeScript lalu validasi di server menggunakan WebAssembly packages/dsl-rust.',
    icon: FolderKanban,
  },
  {
    id: 'accounts',
    label: 'Akun Sosial',
    breadcrumb: 'Multi-Akun Instagram (AES-256-GCM)',
    description:
      'Kelola akun Instagram tujuan unggah Reels. Token divalidasi langsung ke Graph API dan disimpan terenkripsi tanpa pernah dikirim kembali ke browser.',
    icon: Users,
  },
  {
    id: 'validator',
    label: 'Validator DSL & UI',
    breadcrumb: 'Evaluator Kontrak Ruleset JSON',
    description:
      'Uji coba cepat naskah Markdown-DSL dan batas piksel UI Safe Zone 9:16 secara lokal di browser lewat WebAssembly packages/dsl-rust.',
    icon: ShieldCheck,
  },
  {
    id: 'overview',
    label: 'Ikhtisar Monorepo',
    breadcrumb: 'Arsitektur & Batas Modul',
    description:
      'Ringkasan batas modul monorepo ContentHub sesuai AGENT.md dan kontrak ruleset JSON terverifikasi.',
    icon: LayoutGrid,
  },
  {
    id: 'references',
    label: 'Referensi Primer',
    breadcrumb: 'docs/references/INDEX.md',
    description:
      'Daftar sumber primer pedagogi Mayer CTML, spesifikasi Safe Zone resmi platform, dan status verifikasinya.',
    icon: BookOpenCheck,
  },
  {
    id: 'openapi',
    label: 'Kontrak OpenAPI',
    breadcrumb: 'contracts/openapi.yaml',
    description:
      'Single Source of Truth seluruh endpoint REST antara server Express TypeScript (port 3000) dan aplikasi web Vite + React.',
    icon: FileCode2,
  },
];

export function App(): React.ReactElement {
  const [activeTab, setActiveTab] = useState<ActiveWorkspaceTab>('dashboard');
  const [pendingContentId, setPendingContentId] = useState<string | null>(null);
  const [authLoading, setAuthLoading] = useState<boolean>(true);
  const [authConfig, setAuthConfig] = useState<AuthConfigResponse | null>(null);
  const [authConfigError, setAuthConfigError] = useState<string | null>(null);
  const [currentUser, setCurrentUser] = useState<AuthUser | null>(null);
  const [loggingOut, setLoggingOut] = useState<boolean>(false);

  const bootstrapAuth = useCallback(async () => {
    setAuthLoading(true);
    setAuthConfigError(null);
    try {
      const [configRes, sessionRes] = await Promise.all([
        fetchAuthConfig(),
        fetchAuthSession(),
      ]);
      setAuthConfig(configRes);
      setCurrentUser(sessionRes.authenticated ? sessionRes.user : null);
    } catch (err) {
      setAuthConfig({ configured: false, google_client_id: null });
      setCurrentUser(null);
      setAuthConfigError(
        err instanceof Error ? err.message : 'Gagal menghubungi server autentikasi.'
      );
    } finally {
      setAuthLoading(false);
    }
  }, []);

  useEffect(() => {
    void bootstrapAuth();
  }, [bootstrapAuth]);

  useEffect(() => {
    return onUnauthorizedSession(() => {
      setCurrentUser(null);
    });
  }, []);

  const handleAuthenticated = useCallback((session: AuthSessionResponse) => {
    setCurrentUser(session.authenticated ? session.user : null);
  }, []);

  const handleLogout = useCallback(async () => {
    setLoggingOut(true);
    try {
      await logoutSession();
      window.google?.accounts?.id?.disableAutoSelect();
      setCurrentUser(null);
    } catch {
      setCurrentUser(null);
    } finally {
      setLoggingOut(false);
    }
  }, []);

  if (authLoading) {
    return (
      <div className="min-h-screen bg-slate-50 text-slate-900 flex items-center justify-center p-6">
        <p className="text-xs text-slate-600 font-mono">Memeriksa sesi autentikasi...</p>
      </div>
    );
  }

  if (!currentUser) {
    return (
      <GoogleLoginGate
        config={authConfig}
        configError={authConfigError}
        onRetryConfig={bootstrapAuth}
        onAuthenticated={handleAuthenticated}
      />
    );
  }

  const currentNav =
    WORKSPACE_NAV_ITEMS.find((item) => item.id === activeTab) ?? WORKSPACE_NAV_ITEMS[0];

  return (
    <div className="min-h-screen bg-slate-50 text-slate-900 flex flex-col md:flex-row">
      {/* Sidebar Navigation (240px-264px Data-Utility Workspace Canvas) */}
      <aside className="w-full md:w-64 shrink-0 border-b md:border-b-0 md:border-r border-slate-200 bg-white flex flex-col justify-between">
        <div>
          <div className="px-5 py-4 border-b border-slate-200">
            <a
              href="#top"
              onClick={(e) => {
                e.preventDefault();
                setActiveTab('dashboard');
              }}
              className="text-base font-bold tracking-tight text-slate-900 whitespace-nowrap"
            >
              ContentHub
            </a>
            <p className="text-xs text-slate-500 mt-0.5">
              Series, Naskah &amp; Rust DSL Engine
            </p>
          </div>

          <nav
            aria-label="Navigasi Modul ContentHub"
            className="p-3 grid grid-cols-2 md:grid-cols-1 gap-1.5"
          >
            {WORKSPACE_NAV_ITEMS.map((item) => {
              const Icon = item.icon;
              const isActive = activeTab === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => setActiveTab(item.id)}
                  aria-current={isActive ? 'page' : undefined}
                  className={`w-full min-h-[44px] md:min-h-[38px] flex items-center gap-2 px-3 py-2 text-xs font-medium rounded transition-colors whitespace-nowrap ${
                    isActive
                      ? 'bg-blue-700 text-white'
                      : 'text-slate-700 hover:bg-slate-100 hover:text-slate-900'
                  }`}
                >
                  <Icon className="w-4 h-4 shrink-0" aria-hidden={true} />
                  <span className="truncate">{item.label}</span>
                </button>
              );
            })}
          </nav>
        </div>

        <div className="p-4 border-t border-slate-200 text-xs text-slate-600 space-y-2.5">
          <div className="space-y-0.5 min-w-0">
            <p className="text-[11px] text-slate-500">Masuk sebagai</p>
            <p className="font-mono text-[11px] font-medium text-slate-900 truncate" title={currentUser.email}>
              {currentUser.email}
            </p>
          </div>
          <button
            type="button"
            onClick={() => void handleLogout()}
            disabled={loggingOut}
            className="w-full inline-flex items-center justify-center gap-1.5 px-3 py-1.5 text-xs font-medium text-slate-700 border border-slate-300 rounded bg-white hover:bg-slate-100 disabled:opacity-50"
          >
            <LogOut className="w-3.5 h-3.5" aria-hidden="true" />
            <span>{loggingOut ? 'Keluar...' : 'Logout'}</span>
          </button>
          <div className="hidden md:block pt-2 border-t border-slate-100 text-slate-500 space-y-0.5">
            <p className="font-medium text-slate-700">Kepatuhan Arsitektur</p>
            <p>AGENT.md · Bagian 1–7</p>
            <p className="font-mono text-[11px]">scaffoldev:data-utility</p>
          </div>
        </div>
      </aside>

      {/* Main Content Area */}
      <div className="flex-1 min-w-0 flex flex-col">
        {/* Top Bar Contract: Contextual Breadcrumb on left, 1 primary action on right */}
        <header className="flex items-center justify-between gap-8 px-6 py-3.5 border-b border-slate-200 bg-white">
          <div className="flex items-center gap-2 text-xs text-slate-600 min-w-0">
            <span className="font-medium text-slate-900 whitespace-nowrap">ContentHub</span>
            <span aria-hidden="true">/</span>
            <span className="truncate">{currentNav.breadcrumb}</span>
          </div>

          <div className="shrink-0">
            <button
              type="button"
              onClick={() =>
                setActiveTab(activeTab === 'library' ? 'validator' : 'library')
              }
              className="px-3.5 py-1.5 text-xs font-medium text-white bg-blue-700 rounded hover:bg-blue-800 transition-colors whitespace-nowrap shrink-0"
            >
              {activeTab === 'library' ? 'Buka Simulator DSL & UI' : 'Kembali ke Pustaka Konten'}
            </button>
          </div>
        </header>

        <main className="flex-1 p-6 lg:p-8 max-w-6xl w-full mx-auto space-y-6">
          <div>
            <h1 className="text-xl sm:text-2xl font-bold tracking-tight text-slate-900">
              {currentNav.label}
            </h1>
            <p className="text-sm text-slate-600 mt-1 max-w-3xl">
              {currentNav.description}
            </p>
          </div>

          {activeTab === 'dashboard' && (
            <DashboardSection
              onSelectContent={(contentId) => {
                setPendingContentId(contentId);
                setActiveTab('library');
              }}
              onOpenLibrary={() => setActiveTab('library')}
            />
          )}
          {activeTab === 'library' && (
            <ContentLibraryWorkbench
              onOpenLocalValidator={() => setActiveTab('validator')}
              initialSelectedContentId={pendingContentId}
              onInitialSelectionHandled={() => setPendingContentId(null)}
            />
          )}
          {activeTab === 'accounts' && <SocialAccountsSection />}
          {activeTab === 'overview' && (
            <OverviewSection onNavigate={(target) => setActiveTab(target)} />
          )}
          {activeTab === 'validator' && <ValidatorWorkbench />}
          {activeTab === 'references' && <ReferenceIndexSection />}
          {activeTab === 'openapi' && <OpenApiExplorerSection />}
        </main>

        <footer className="px-6 py-4 border-t border-slate-200 bg-white text-xs text-slate-500 flex flex-wrap items-center justify-between gap-4">
          <span>ContentHub · Vite + React · Go / Express API · Rust DSL · PostgreSQL</span>
          <span>Kontrak Tunggal: contracts/openapi.yaml v1.6.0 · contracts/dsl-rules/*.json</span>
        </footer>
      </div>
    </div>
  );
}

export default App;
