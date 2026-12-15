'use client';

import { useEffect, useState } from 'react';

const CHECKS = [
  'Order sungguhan dikirim ke exchange memakai API key di Pengaturan.',
  'Pastikan sudah paper trading beberapa minggu dan hasilnya sesuai backtest.',
  'Mulai dengan ukuran posisi kecil. API key tanpa izin withdraw.',
];

export default function LiveConfirm({
  name,
  onCancel,
  onConfirm,
}: {
  name: string;
  onCancel: () => void;
  onConfirm: (text: string) => void;
}) {
  const [text, setText] = useState('');
  const ok = text === 'LIVE';

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onCancel();
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onCancel]);

  return (
    <div
      onClick={onCancel}
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-sm"
    >
      <form
        onClick={(e) => e.stopPropagation()}
        onSubmit={(e) => {
          e.preventDefault();
          if (ok) onConfirm(text);
        }}
        className="relative w-full max-w-md overflow-hidden rounded-2xl border border-neg/50 bg-panel p-6 shadow-2xl shadow-neg/20"
      >
        <div className="absolute inset-x-0 top-0 h-1 bg-gradient-to-r from-neg to-warn" />

        <div className="flex items-start gap-4">
          <span className="flex size-12 shrink-0 items-center justify-center rounded-2xl bg-neg/15 text-neg">
            <svg viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M12 9v4m0 4h.01M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z" />
            </svg>
          </span>
          <div>
            <h3 className="m-0 text-lg font-bold text-fg">
              Start bot <span className="text-neg">{name}</span> dengan uang asli?
            </h3>
            <p className="m-0 mt-1 text-sm text-muted">Trading live tidak bisa dibatalkan setelah order terisi.</p>
          </div>
        </div>

        <ul className="m-0 mt-5 flex list-none flex-col gap-2.5 p-0">
          {CHECKS.map((c) => (
            <li key={c} className="flex gap-2.5 rounded-xl bg-panel-2/70 px-3.5 py-2.5 text-sm text-fg">
              <svg viewBox="0 0 24 24" className="mt-0.5 size-4 shrink-0 text-warn" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                <path d="M20 6 9 17l-5-5" />
              </svg>
              {c}
            </li>
          ))}
        </ul>

        <label className="mt-5 flex flex-col gap-1.5">
          <span className="text-sm text-muted">
            Ketik <b className="font-mono text-neg">LIVE</b> untuk konfirmasi
          </span>
          <input
            autoFocus
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder="LIVE"
            className={`w-full rounded-xl border bg-panel-2 px-4 py-3 text-center font-mono text-lg font-bold tracking-[0.4em] text-fg outline-none transition placeholder:text-muted/40 focus:ring-2 ${
              ok ? 'border-neg focus:ring-neg/30' : 'border-line focus:border-accent focus:ring-accent/30'
            }`}
          />
        </label>

        <div className="mt-6 flex justify-end gap-2">
          <button
            type="button"
            onClick={onCancel}
            className="cursor-pointer rounded-xl border border-line bg-panel-2 px-5 py-2.5 text-sm font-medium text-fg transition hover:border-accent hover:text-accent"
          >
            Batal
          </button>
          <button
            type="submit"
            disabled={!ok}
            className="cursor-pointer rounded-xl bg-gradient-to-r from-neg to-[#f97316] px-5 py-2.5 text-sm font-semibold text-white shadow-lg shadow-neg/30 transition hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-40 disabled:shadow-none"
          >
            Start live
          </button>
        </div>
      </form>
    </div>
  );
}
