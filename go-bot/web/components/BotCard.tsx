'use client';

import { useState } from 'react';
import type { BotInfo, Snapshot } from '@/lib/api';
import { fmtMoney, fmtMoneySigned, fmtPct, fmtQty, fmtTime, pnlClass, splitSymbol } from '@/lib/format';

const LABELS: Record<string, { title: string; desc: string }> = {
  trend: { title: 'Trend', desc: 'EMA200 + breakout, keluar via trailing stop' },
  dca: { title: 'DCA', desc: 'Beli rutin nominal tetap, tidak pernah jual' },
};

type Props = {
  bot: BotInfo;
  allowLive: boolean;
  selected: boolean;
  busy: boolean;
  onSelect: () => void;
  onStart: (mode: 'paper' | 'live') => void;
  onStop: () => void;
};

export default function BotCard({ bot, allowLive, selected, busy, onSelect, onStart, onStop }: Props) {
  const [mode, setMode] = useState<'paper' | 'live'>('paper');
  const label = LABELS[bot.name] ?? { title: bot.name, desc: '' };
  const live = bot.running && bot.mode === 'live';
  const status = bot.stopping ? 'Menghentikan…' : bot.running ? 'Berjalan' : 'Berhenti';
  const statusStyle = bot.stopping
    ? 'border-warn/40 bg-warn/10 text-warn'
    : bot.running
      ? 'border-pos/40 bg-pos/10 text-pos'
      : 'border-line bg-panel-2 text-muted';
  const dotStyle = bot.stopping ? 'bg-warn' : bot.running ? 'bg-pos' : 'bg-muted';

  return (
    <section
      onClick={onSelect}
      className={`relative flex cursor-pointer flex-col gap-5 overflow-hidden rounded-2xl border bg-panel/85 p-6 shadow-[var(--shadow)] backdrop-blur transition duration-200 hover:-translate-y-0.5 ${
        selected
          ? 'border-accent shadow-accent/25 ring-1 ring-accent'
          : 'border-line hover:border-accent/50'
      }`}
    >
      {bot.running && (
        <div
          className={`absolute inset-x-0 top-0 h-1 bg-gradient-to-r ${
            live ? 'from-neg to-warn' : 'from-accent to-accent-2'
          }`}
        />
      )}

      <header className="flex items-start justify-between gap-4">
        <div className="flex items-center gap-3">
          <div
            className={`flex size-11 shrink-0 items-center justify-center rounded-xl text-white shadow-md ${
              bot.name === 'dca'
                ? 'bg-gradient-to-br from-accent-2 to-[#3b82f6] shadow-accent-2/30'
                : 'bg-gradient-to-br from-accent to-[#ec4899] shadow-accent/30'
            }`}
          >
            {bot.name === 'dca' ? (
              <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <path d="M12 2 2 7l10 5 10-5-10-5zM2 17l10 5 10-5M2 12l10 5 10-5" />
              </svg>
            ) : (
              <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <path d="M3 17l6-6 4 4 8-8M14 7h7v7" />
              </svg>
            )}
          </div>
          <div>
            <h2 className="m-0 text-lg font-semibold text-fg">{label.title}</h2>
            <p className="m-0 text-xs text-muted">{label.desc}</p>
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          <span className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-semibold ${statusStyle}`}>
            <span className="relative flex size-2">
              {bot.running && !bot.stopping && (
                <span className={`absolute inline-flex size-full animate-ping rounded-full opacity-70 ${dotStyle}`} />
              )}
              <span className={`relative inline-flex size-2 rounded-full ${dotStyle}`} />
            </span>
            {status}
          </span>
          {bot.running && (
            <span
              className={`rounded-full px-2.5 py-1 text-xs font-bold tracking-wide ${
                live ? 'bg-neg text-white shadow-md shadow-neg/40' : 'border border-line bg-panel-2 text-muted'
              }`}
            >
              {bot.mode.toUpperCase()}
            </span>
          )}
        </div>
      </header>

      {bot.snapshot ? (
        bot.name === 'dca' ? <DcaStats s={bot.snapshot} /> : <TrendStats s={bot.snapshot} />
      ) : (
        <div className="rounded-xl border border-dashed border-line px-4 py-6 text-center text-sm text-muted">
          Belum ada data. Start bot untuk mulai.
        </div>
      )}

      {bot.lastError && (
        <p className="m-0 rounded-lg border border-neg/30 bg-neg/10 px-3 py-2 text-xs text-neg">{bot.lastError}</p>
      )}

      <div className="mt-auto flex flex-wrap items-center gap-2" onClick={(e) => e.stopPropagation()}>
        {bot.running ? (
          <button
            disabled={bot.stopping || busy}
            onClick={onStop}
            className="cursor-pointer rounded-xl bg-gradient-to-r from-neg to-[#f97316] px-6 py-2.5 text-sm font-semibold text-white shadow-lg shadow-neg/30 transition hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-45"
          >
            Stop
          </button>
        ) : (
          <>
            <select
              value={mode}
              onChange={(e) => setMode(e.target.value as 'paper' | 'live')}
              className="min-w-44 cursor-pointer rounded-xl border border-line bg-panel-2 px-3 py-2.5 text-sm text-fg outline-none transition focus:border-accent focus:ring-2 focus:ring-accent/30"
            >
              <option value="paper">Paper (simulasi)</option>
              <option value="live" disabled={!allowLive}>
                Live (uang asli){allowLive ? '' : ' — nonaktif'}
              </option>
            </select>
            <button
              disabled={busy}
              onClick={() => onStart(mode)}
              className="cursor-pointer rounded-xl bg-gradient-to-r from-accent to-accent-2 px-6 py-2.5 text-sm font-semibold text-white shadow-lg shadow-accent/30 transition hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-45"
            >
              Start
            </button>
          </>
        )}
      </div>
    </section>
  );
}

function Stat({ k, v, cls, wide }: { k: string; v: string; cls?: string; wide?: boolean }) {
  const color = cls === 'pos' ? 'text-pos' : cls === 'neg' ? 'text-neg' : 'text-fg';
  return (
    <div className={`rounded-xl border border-line/60 bg-panel-2/60 px-3.5 py-3 ${wide ? 'col-span-2' : ''}`}>
      <dt className="text-[11px] font-medium uppercase tracking-wider text-muted">{k}</dt>
      <dd className={`m-0 mt-1 truncate text-base font-semibold tabular-nums ${color}`}>{v}</dd>
    </div>
  );
}

const GRID = 'm-0 grid grid-cols-2 gap-3 sm:grid-cols-3';

function TrendStats({ s }: { s: Snapshot }) {
  const d = s.priceDecimals;
  const { base, quote } = splitSymbol(s.symbol);
  return (
    <dl className={GRID}>
      <Stat k={`Harga ${s.symbol}`} v={fmtMoney(s.price, quote, d)} />
      <Stat
        k="Posisi"
        v={s.inPosition ? `${fmtQty(s.qty)} ${base}${s.pendingExit ? ' (jual tertunda)' : ''}` : 'Kosong'}
      />
      {s.inPosition && (
        <>
          <Stat k="Harga beli" v={fmtMoney(s.entryPrice, quote, d)} />
          <Stat k="Trailing stop" v={fmtMoney(s.stop, quote, d)} />
          <Stat
            k="PnL berjalan"
            v={`${fmtMoneySigned(s.unrealizedPnl, quote)} (${fmtPct(s.unrealizedPct)})`}
            cls={pnlClass(s.unrealizedPnl)}
            wide
          />
        </>
      )}
      {s.mode === 'paper' && <Stat k="Equity (paper)" v={fmtMoney(s.equity, quote)} />}
      <Stat k="Candle terakhir" v={fmtTime(s.lastBar)} />
    </dl>
  );
}

function DcaStats({ s }: { s: Snapshot }) {
  const d = s.priceDecimals;
  const { base, quote } = splitSymbol(s.symbol);
  return (
    <dl className={GRID}>
      <Stat k={`Harga ${s.symbol}`} v={fmtMoney(s.price, quote, d)} />
      <Stat k="Total dimiliki" v={`${fmtQty(s.qty)} ${base}`} />
      <Stat k="Total disetor" v={fmtMoney(s.invested, quote)} />
      <Stat k="Nilai sekarang" v={fmtMoney(s.positionValue, quote)} />
      <Stat
        k="PnL"
        v={`${fmtMoneySigned(s.unrealizedPnl, quote)} (${fmtPct(s.unrealizedPct)})`}
        cls={pnlClass(s.unrealizedPnl)}
        wide
      />
      <Stat k="Harga rata-rata" v={s.qty > 0 ? fmtMoney(s.invested / s.qty, quote, d) : '-'} />
      {s.mode === 'paper' && <Stat k="Sisa kas (paper)" v={fmtMoney(s.cash, quote)} />}
      <Stat k="Beli terakhir" v={fmtTime(s.lastDca)} />
    </dl>
  );
}
