'use client';

import { useState } from 'react';
import { setToken } from '@/lib/api';

export default function TokenForm({ onDone }: { onDone: () => void }) {
  const [token, setTok] = useState('');
  return (
    <div className="relative flex min-h-screen items-center justify-center overflow-hidden p-4">
      <div className="pointer-events-none absolute top-1/4 left-1/4 size-96 rounded-full bg-accent/25 blur-3xl" />
      <div className="pointer-events-none absolute right-1/4 bottom-1/4 size-96 rounded-full bg-accent-2/20 blur-3xl" />

      <form
        onSubmit={(e) => {
          e.preventDefault();
          setToken(token);
          onDone();
        }}
        className="relative flex w-full max-w-sm flex-col gap-5 rounded-3xl border border-line bg-panel/85 p-8 shadow-2xl backdrop-blur-xl"
      >
        <div className="flex flex-col items-center gap-3 text-center">
          <div className="flex size-14 items-center justify-center rounded-2xl bg-gradient-to-br from-accent to-accent-2 text-2xl font-bold text-white shadow-lg shadow-accent/40">
            ₿
          </div>
          <div>
            <h2 className="m-0 bg-gradient-to-r from-accent to-accent-2 bg-clip-text text-2xl font-bold text-transparent">
              Trading Bot
            </h2>
            <p className="m-0 mt-1 text-sm text-muted">Masukkan token dashboard untuk melanjutkan.</p>
          </div>
        </div>

        <label className="flex flex-col gap-1.5">
          <span className="text-[11px] font-medium uppercase tracking-wider text-muted">Token</span>
          <input
            type="password"
            autoFocus
            value={token}
            onChange={(e) => setTok(e.target.value)}
            className="w-full rounded-xl border border-line bg-panel-2 px-4 py-3 font-mono text-sm text-fg outline-none transition focus:border-accent focus:ring-2 focus:ring-accent/30"
          />
        </label>

        <button
          type="submit"
          disabled={!token.trim()}
          className="cursor-pointer rounded-xl bg-gradient-to-r from-accent to-accent-2 py-3 text-sm font-semibold text-white shadow-lg shadow-accent/30 transition hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-50"
        >
          Masuk
        </button>

        <p className="m-0 text-center text-xs text-muted">
          Token ada di file <code className="rounded bg-panel-2 px-1.5 py-0.5 font-mono">dashboard_token</code> di folder
          data server, atau di log saat server pertama kali dijalankan.
        </p>
      </form>
    </div>
  );
}
