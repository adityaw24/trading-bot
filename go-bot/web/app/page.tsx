'use client';

import { useCallback, useEffect, useState } from 'react';
import { api, ApiError, errMsg, initToken, type BotInfo, type Info } from '@/lib/api';
import BotCard from '@/components/BotCard';
import HistoryView from '@/components/HistoryView';
import LiveConfirm from '@/components/LiveConfirm';
import ForecastView from '@/components/ForecastView';
import LogView from '@/components/LogView';
import ManualTrade from '@/components/ManualTrade';
import PortfolioView from '@/components/PortfolioView';
import SettingsView from '@/components/SettingsView';
import TokenForm from '@/components/TokenForm';

type Tab = 'dashboard' | 'simulate' | 'history' | 'portfolio' | 'forecast' | 'settings';
const TABS: { id: Tab; label: string }[] = [
  { id: 'dashboard', label: 'Dashboard' },
  { id: 'simulate', label: 'Simulasi' },
  { id: 'history', label: 'Riwayat & Grafik' },
  { id: 'portfolio', label: 'Portofolio IDX' },
  { id: 'forecast', label: 'Forecast' },
  { id: 'settings', label: 'Pengaturan' },
];

export default function Home() {
  const [tab, setTab] = useState<Tab>('dashboard');
  const [info, setInfo] = useState<Info | null>(null);
  const [bots, setBots] = useState<BotInfo[]>([]);
  const [selected, setSelected] = useState('trend');
  const [needToken, setNeedToken] = useState(false);
  const [connError, setConnError] = useState('');
  const [actionError, setActionError] = useState('');
  const [busy, setBusy] = useState(false);
  const [confirmLive, setConfirmLive] = useState<string | null>(null);
  const [theme, setTheme] = useState<'dark' | 'light'>('dark');

  useEffect(() => {
    const saved = localStorage.getItem('theme');
    if (saved === 'light' || saved === 'dark') setTheme(saved);
    else if (window.matchMedia('(prefers-color-scheme: light)').matches) setTheme('light');
  }, []);

  useEffect(() => {
    document.documentElement.dataset.theme = theme;
  }, [theme]);

  const toggleTheme = () => {
    const next = theme === 'dark' ? 'light' : 'dark';
    setTheme(next);
    localStorage.setItem('theme', next);
  };

  const refresh = useCallback(async () => {
    try {
      const [i, b] = await Promise.all([api.info(), api.bots()]);
      setInfo(i);
      setBots(b.bots);
      setNeedToken(false);
      setConnError('');
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) setNeedToken(true);
      else setConnError(`Tidak terhubung ke bot: ${errMsg(e)}`);
    }
  }, []);

  useEffect(() => {
    initToken();
    refresh();
    const id = setInterval(refresh, 3000);
    return () => clearInterval(id);
  }, [refresh]);

  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    setActionError('');
    try {
      await fn();
      await refresh();
    } catch (e) {
      setActionError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  if (needToken) return <TokenForm onDone={refresh} />;

  return (
    <div className="min-h-screen">
      <header className="sticky top-0 z-20 border-b border-line/70 bg-bg/75 backdrop-blur-xl">
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6 lg:px-8">
          <div className="flex items-center gap-3">
            <div className="flex size-10 items-center justify-center rounded-xl bg-gradient-to-br from-accent to-accent-2 text-xl font-bold text-white shadow-lg shadow-accent/40">
              ₿
            </div>
            <div>
              <h1 className="bg-gradient-to-r from-accent to-accent-2 bg-clip-text text-lg font-bold leading-tight text-transparent">
                Trading Bot
              </h1>
              {info?.symbol && (
                <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-xs">
                  <span className="rounded-md bg-accent/15 px-2 py-0.5 font-semibold text-accent">{info.symbol}</span>
                  <span className="rounded-md bg-panel-2 px-2 py-0.5 text-muted">{info.exchange}</span>
                  <span className="rounded-md bg-panel-2 px-2 py-0.5 text-muted">{info.timeframe}</span>
                </div>
              )}
            </div>
            <span
              className={`ml-1 hidden items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium sm:inline-flex ${
                connError ? 'border-neg/40 bg-neg/10 text-neg' : 'border-pos/40 bg-pos/10 text-pos'
              }`}
            >
              <span className="relative flex size-2">
                {!connError && <span className="absolute inline-flex size-full animate-ping rounded-full bg-pos opacity-70" />}
                <span className={`relative inline-flex size-2 rounded-full ${connError ? 'bg-neg' : 'bg-pos'}`} />
              </span>
              {connError ? 'terputus' : `${bots.filter((b) => b.running).length} bot berjalan`}
            </span>
            {info && (
              <span
                className={`hidden items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium sm:inline-flex ${
                  info.allowLive ? 'border-neg/40 bg-neg/10 text-neg' : 'border-line bg-panel-2 text-muted'
                }`}
              >
                {info.allowLive ? 'live diizinkan' : 'live nonaktif'}
              </span>
            )}
          </div>
          <div className="flex items-center gap-2">
            <nav className="flex gap-1 rounded-xl border border-line bg-panel/80 p-1 shadow-sm">
              {TABS.map((t) => (
                <button
                  key={t.id}
                  onClick={() => setTab(t.id)}
                  className={`cursor-pointer rounded-lg px-3.5 py-1.5 text-sm font-medium transition ${
                    tab === t.id
                      ? 'bg-gradient-to-r from-accent to-accent-2 text-white shadow-md shadow-accent/30'
                      : 'text-muted hover:bg-panel-2 hover:text-fg'
                  }`}
                >
                  {t.label}
                </button>
              ))}
            </nav>
            <button
              onClick={toggleTheme}
              title={theme === 'dark' ? 'Ganti ke tema terang' : 'Ganti ke tema gelap'}
              aria-label="Ganti tema"
              className="flex size-10 cursor-pointer items-center justify-center rounded-xl border border-line bg-panel/80 text-muted shadow-sm transition hover:border-accent hover:text-accent"
            >
              {theme === 'dark' ? (
                <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                  <circle cx="12" cy="12" r="4" />
                  <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
                </svg>
              ) : (
                <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" />
                </svg>
              )}
            </button>
          </div>
        </div>
        <div className="h-px bg-gradient-to-r from-transparent via-accent/70 to-transparent" />
      </header>

      <div className="px-4 pt-6 pb-10 sm:px-6 lg:px-8">
      {connError && (
        <div className="mb-4 rounded-xl border border-neg/40 bg-neg/10 px-4 py-2.5 text-sm text-neg">{connError}</div>
      )}
      {info?.configError && (
        <div className="mb-4 rounded-xl border border-neg/40 bg-neg/10 px-4 py-2.5 text-sm text-neg">
          Pengaturan tidak valid: {info.configError}. Perbaiki di tab Pengaturan.
        </div>
      )}
      {actionError && (
        <div
          className="mb-4 cursor-pointer rounded-xl border border-neg/40 bg-neg/10 px-4 py-2.5 text-sm text-neg"
          onClick={() => setActionError('')}
          title="Klik untuk menutup"
        >
          {actionError}
        </div>
      )}

      <main className="flex flex-col gap-6">
        {tab === 'dashboard' && (
          <>
            <div className="grid gap-6 lg:grid-cols-2">
              {bots.map((b) => (
                <BotCard
                  key={b.name}
                  bot={b}
                  allowLive={info?.allowLive ?? false}
                  selected={selected === b.name}
                  busy={busy}
                  onSelect={() => setSelected(b.name)}
                  onStart={(mode) =>
                    mode === 'live' ? setConfirmLive(b.name) : run(() => api.start(b.name, 'paper'))
                  }
                  onStop={() => run(() => api.stop(b.name))}
                />
              ))}
            </div>
            <LogView name={selected} />
          </>
        )}
        {tab === 'simulate' && <ManualTrade />}
        {tab === 'history' && <HistoryView bots={bots} />}
        {tab === 'portfolio' && <PortfolioView />}
        {tab === 'forecast' && <ForecastView />}
        {tab === 'settings' && <SettingsView />}
      </main>
      </div>

      {confirmLive && (
        <LiveConfirm
          name={confirmLive}
          onCancel={() => setConfirmLive(null)}
          onConfirm={(text) => {
            const name = confirmLive;
            setConfirmLive(null);
            run(() => api.start(name, 'live', text));
          }}
        />
      )}
    </div>
  );
}
