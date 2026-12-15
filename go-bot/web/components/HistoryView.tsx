'use client';

import dynamic from 'next/dynamic';
import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  api,
  errMsg,
  type BacktestResult,
  type BotInfo,
  type ChartData,
  type Dividends,
  type Market,
  type Trade,
} from '@/lib/api';
import { fmt, fmtMoney, fmtMoneySigned, fmtPct, fmtQty, fmtTime, pnlClass, splitSymbol } from '@/lib/format';
import type { Marker } from './Charts';

const PriceChart = dynamic(() => import('./Charts').then((m) => m.PriceChart), {
  ssr: false,
  loading: () => (
    <div className="flex h-[460px] w-full animate-pulse items-center justify-center rounded-xl bg-panel-2/50 text-sm text-muted">
      Memuat grafik…
    </div>
  ),
});
const PnlChart = dynamic(() => import('./Charts').then((m) => m.PnlChart), { ssr: false });
const ReplayChart = dynamic(() => import('./Charts').then((m) => m.ReplayChart), { ssr: false });

export default function HistoryView({ bots }: { bots: BotInfo[] }) {
  const [view, setView] = useState<'bot' | 'backtest'>('bot');
  return (
    <>
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="m-0 text-2xl font-bold text-fg">{view === 'bot' ? 'Riwayat bot' : 'Backtest'}</h1>
          <p className="m-0 mt-1 text-sm text-muted">
            {view === 'bot'
              ? 'Transaksi yang benar-benar dilakukan bot (paper atau live).'
              : 'Uji strategi di data historis crypto (exchange) atau saham IDX (Yahoo). Aturannya sama dengan bot dan backtest.py.'}
          </p>
        </div>
        <Segmented
          value={view}
          onChange={(v) => setView(v as 'bot' | 'backtest')}
          options={[
            { value: 'bot', label: 'Riwayat bot' },
            { value: 'backtest', label: 'Backtest' },
          ]}
        />
      </div>
      {view === 'bot' ? <BotHistory bots={bots} /> : <BacktestPanel />}
    </>
  );
}

function BotHistory({ bots }: { bots: BotInfo[] }) {
  const [strategy, setStrategy] = useState('trend');
  const [mode, setMode] = useState<'paper' | 'live'>('paper');
  const [trades, setTrades] = useState<Trade[]>([]);
  const [chart, setChart] = useState<ChartData | null>(null);
  const [error, setError] = useState('');
  const [loadingChart, setLoadingChart] = useState(false);

  const loadChart = useCallback(async () => {
    setLoadingChart(true);
    try {
      setChart(await api.chart(365));
      setError('');
    } catch (e) {
      setError(`Grafik: ${errMsg(e)}`);
    } finally {
      setLoadingChart(false);
    }
  }, []);

  useEffect(() => {
    loadChart();
  }, [loadChart]);

  useEffect(() => {
    let alive = true;
    api
      .trades(strategy, mode)
      .then((r) => alive && setTrades(r.trades))
      .catch((e) => alive && setError(`Riwayat: ${errMsg(e)}`));
    return () => {
      alive = false;
    };
  }, [strategy, mode]);

  // Buy/sell markers snapped to the candle that contains the trade.
  const markers = useMemo<Marker[]>(() => {
    if (!chart || chart.candles.length === 0) return [];
    const tf = chart.timeframeMs / 1000;
    const times = new Set(chart.candles.map((c) => c.time / 1000));
    return trades.flatMap((t): Marker[] => {
      const sec = Math.floor(Date.parse(t.time) / 1000 / tf) * tf;
      if (!times.has(sec)) return [];
      const sell = t.side === 'sell';
      return [{ time: sec, side: sell ? 'sell' : 'buy', text: sell ? 'J' : 'B' }];
    });
  }, [chart, trades]);

  const pnlPoints = useMemo(() => {
    let cum = 0;
    let lastT = 0;
    const pts: { time: number; value: number }[] = [];
    for (const t of trades) {
      if (t.pnl === null) continue;
      cum += t.pnl;
      let sec = Math.floor(Date.parse(t.time) / 1000);
      if (sec <= lastT) sec = lastT + 1; // chart needs strictly increasing times
      lastT = sec;
      pts.push({ time: sec, value: cum });
    }
    return pts;
  }, [trades]);

  const closed = trades.filter((t) => t.pnl !== null);
  const realized = closed.reduce((sum, t) => sum + (t.pnl ?? 0), 0);
  const wins = closed.filter((t) => (t.pnl ?? 0) > 0).length;
  const bot = bots.find((b) => b.name === strategy);
  const stop = bot?.running && bot.mode === mode && bot.snapshot?.inPosition ? bot.snapshot.stop : undefined;
  const d = chart?.priceDecimals ?? 0;
  const { base, quote } = splitSymbol(chart?.symbol ?? trades[0]?.symbol);

  const realizedColor = pnlClass(realized) === 'pos' ? 'text-pos' : pnlClass(realized) === 'neg' ? 'text-neg' : 'text-fg';

  return (
    <>
      <section className={CARD}>
        <header className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <h2 className="m-0 text-lg font-semibold text-fg">Grafik harga</h2>
            {chart && (
              <>
                <span className="rounded-md bg-accent/15 px-2 py-0.5 text-xs font-semibold text-accent">{chart.symbol}</span>
                <span className="rounded-md bg-panel-2 px-2 py-0.5 text-xs text-muted">{chart.timeframe}</span>
              </>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Segmented
              value={strategy}
              onChange={setStrategy}
              options={[
                { value: 'trend', label: 'Trend' },
                { value: 'dca', label: 'DCA' },
              ]}
            />
            <Segmented
              value={mode}
              onChange={(v) => setMode(v as 'paper' | 'live')}
              options={[
                { value: 'paper', label: 'Paper' },
                { value: 'live', label: 'Live' },
              ]}
            />
            <button
              onClick={loadChart}
              disabled={loadingChart}
              className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-line bg-panel-2 px-3.5 py-2 text-sm font-medium text-fg transition hover:border-accent hover:text-accent disabled:cursor-not-allowed disabled:opacity-45"
            >
              <svg
                viewBox="0 0 24 24"
                className={`size-4 ${loadingChart ? 'animate-spin' : ''}`}
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <path d="M21 12a9 9 0 1 1-2.6-6.4M21 3v6h-6" />
              </svg>
              {loadingChart ? 'Memuat…' : 'Muat ulang'}
            </button>
          </div>
        </header>

        {error && (
          <p className="mb-4 rounded-lg border border-neg/30 bg-neg/10 px-3 py-2 text-sm text-neg">{error}</p>
        )}
        {chart && (
          <PriceChart
            candles={chart.candles}
            markers={markers}
            stop={stop}
            decimals={d}
            emaLabel={`EMA ${chart.trendLen}`}
          />
        )}
        {chart && (
          <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs text-muted">
            <Legend color="bg-warn" label={`EMA ${chart.trendLen}`} />
            <Legend color="bg-pos" label="B = beli" />
            <Legend color="bg-neg" label="J = jual" />
            {stop ? <Legend color="bg-neg" label="garis putus-putus = trailing stop" dashed /> : null}
          </div>
        )}
      </section>

      <section className={CARD}>
        <h2 className="m-0 mb-4 text-lg font-semibold text-fg">Ringkasan</h2>
        <dl className="m-0 grid grid-cols-2 gap-3 lg:grid-cols-4">
          <Tile label="Transaksi" value={String(trades.length)} accent="from-accent to-accent-2" />
          <Tile label="Trade ditutup" value={String(closed.length)} accent="from-accent-2 to-[#3b82f6]" />
          <Tile
            label="Win rate"
            value={closed.length ? `${Math.round((wins / closed.length) * 100)}%` : '-'}
            accent="from-warn to-[#f97316]"
          />
          <Tile
            label="PnL terealisasi"
            value={closed.length ? fmtMoneySigned(realized, quote) : '-'}
            valueClass={realizedColor}
            accent={realized < 0 ? 'from-neg to-[#f97316]' : 'from-pos to-accent-2'}
          />
        </dl>
        {pnlPoints.length > 1 && <PnlChart points={pnlPoints} />}
      </section>

      <section className={CARD}>
        <h2 className="m-0 mb-4 text-lg font-semibold text-fg">Riwayat transaksi</h2>
        {trades.length === 0 ? (
          <div className="rounded-xl border border-dashed border-line px-4 py-8 text-center text-sm text-muted">
            Belum ada transaksi untuk {strategy} / {mode}.
          </div>
        ) : (
          <div className="overflow-x-auto rounded-xl border border-line">
            <table className="w-full border-collapse text-sm tabular-nums [&_td]:border-0 [&_th]:border-0">
              <thead className="bg-panel-2/70">
                <tr className="text-left text-[11px] uppercase tracking-wider text-muted">
                  <th className="px-4 py-3 font-medium">Waktu</th>
                  <th className="px-4 py-3 font-medium">Aksi</th>
                  <th className="px-4 py-3 text-right font-medium">Jumlah ({base})</th>
                  <th className="px-4 py-3 text-right font-medium">Harga</th>
                  <th className="px-4 py-3 font-medium">Alasan</th>
                  <th className="px-4 py-3 text-right font-medium">PnL</th>
                </tr>
              </thead>
              <tbody>
                {[...trades].reverse().map((t, i) => {
                  const sell = t.side === 'sell';
                  const pc = t.pnl !== null ? pnlClass(t.pnl) : '';
                  return (
                    <tr key={`${t.time}-${i}`} className="border-t border-line/70 transition hover:bg-panel-2/50">
                      <td className="whitespace-nowrap px-4 py-3 text-fg">{fmtTime(t.time)}</td>
                      <td className="px-4 py-3">
                        <span
                          className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                            sell ? 'bg-neg/15 text-neg' : 'bg-pos/15 text-pos'
                          }`}
                        >
                          {sell ? 'Jual' : 'Beli'}
                        </span>
                      </td>
                      <td className="whitespace-nowrap px-4 py-3 text-right text-fg">{fmtQty(t.qty)}</td>
                      <td className="whitespace-nowrap px-4 py-3 text-right text-fg">{fmtMoney(t.price, quote, d)}</td>
                      <td className="px-4 py-3 text-muted">{t.reason}</td>
                      <td
                        className={`whitespace-nowrap px-4 py-3 text-right font-semibold ${
                          pc === 'pos' ? 'text-pos' : pc === 'neg' ? 'text-neg' : 'text-muted'
                        }`}
                      >
                        {t.pnl !== null ? fmtMoneySigned(t.pnl, quote) : '-'}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  );
}

const CARD = 'rounded-2xl border border-line bg-panel/85 p-6 shadow-[var(--shadow)] backdrop-blur';
const INPUT =
  'w-full rounded-xl border border-line bg-panel-2 px-3 py-2.5 text-sm text-fg outline-none transition focus:border-accent focus:ring-2 focus:ring-accent/30';
const LABEL = 'mb-1.5 block text-[11px] font-medium uppercase tracking-wider text-muted';

// ------------------------------------------------------------------ backtest

const isoDate = (d: Date) => d.toISOString().slice(0, 10);
function yearsAgo(n: number): string {
  const d = new Date();
  d.setUTCFullYear(d.getUTCFullYear() - n);
  return isoDate(d);
}
const fmtDate = (ms: number) => (ms ? new Date(ms).toLocaleDateString('id-ID', { dateStyle: 'medium' }) : '-');
const pct = (v: number) => fmtPct(v * 100);
const tone = (v: number) => (v > 0 ? 'text-pos' : v < 0 ? 'text-neg' : 'text-fg');

const PRESETS: { label: string; start: () => string; end?: string }[] = [
  { label: '1 tahun', start: () => yearsAgo(1) },
  { label: '3 tahun', start: () => yearsAgo(3) },
  { label: '5 tahun', start: () => yearsAgo(5) },
  { label: 'Sejak 2018', start: () => '2018-01-01' },
  { label: 'Crash 2018–2022', start: () => '2018-01-01', end: '2022-12-31' },
];

const DIV_LABEL: Record<Dividends, string> = {
  none: 'tidak dihitung',
  cash: 'disimpan sebagai kas',
  reinvest: 'diikutkan trading',
};

function BacktestPanel() {
  const [market, setMarket] = useState<Market>('crypto');
  const [symbol, setSymbol] = useState('BBCA');
  const [dividends, setDividends] = useState<Dividends>('cash');
  const [divTax, setDivTax] = useState('10');
  const [strategy, setStrategy] = useState<'trend' | 'dca'>('trend');
  const [start, setStart] = useState(() => yearsAgo(3));
  const [end, setEnd] = useState(() => isoDate(new Date()));
  const [cash, setCash] = useState('');
  const [dcaAmount, setDcaAmount] = useState('');
  const [dcaEvery, setDcaEvery] = useState('');
  const [res, setRes] = useState<BacktestResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [chartMode, setChartMode] = useState<'full' | 'replay'>('full');
  const [idx, setIdx] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [speed, setSpeed] = useState(2);

  const run = async () => {
    setLoading(true);
    setError('');
    setPlaying(false);
    try {
      const r = await api.backtest({
        strategy,
        start,
        end,
        cash: Number(cash) || 0,
        dcaAmount: Number(dcaAmount) || 0,
        dcaEvery: Number(dcaEvery) || 0,
        ...(market === 'idx'
          ? { market, symbol: symbol.trim(), dividends, divTax: (Number(divTax) || 0) / 100 }
          : { market }),
      });
      setRes(r);
      setIdx(Math.min(30, r.candles.length - 1));
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setLoading(false);
    }
  };

  const markers = useMemo<Marker[]>(() => {
    if (!res) return [];
    return res.trades.flatMap((t): Marker[] => {
      const out: Marker[] = [{ time: t.entryTime / 1000, side: 'buy', text: 'B' }];
      if (t.exitTime) out.push({ time: t.exitTime / 1000, side: 'sell', text: 'J' });
      return out;
    });
  }, [res]);

  // Profit over time: trend = value - starting cash; dca = value - amount invested so far.
  const profit = useMemo(() => {
    if (!res) return [];
    return res.equity.map((p, i) => ({
      time: p.time / 1000,
      value: p.value - (res.strategy === 'dca' ? res.benchmark[i]?.value ?? 0 : res.summary.initial),
    }));
  }, [res]);

  const lastIdx = (res?.candles.length ?? 1) - 1;

  useEffect(() => {
    if (!playing) return;
    const id = setInterval(() => setIdx((i) => Math.min(i + speed, lastIdx)), 100);
    return () => clearInterval(id);
  }, [playing, speed, lastIdx]);

  useEffect(() => {
    if (playing && idx >= lastIdx) setPlaying(false);
  }, [playing, idx, lastIdx]);

  const replay = useMemo(() => {
    if (!res || res.candles.length === 0) return null;
    const c = res.candles[Math.min(idx, res.candles.length - 1)];
    const t = c.time;
    let eq = res.strategy === 'dca' ? 0 : res.summary.initial;
    let bench = eq;
    for (let k = 0; k < res.equity.length && res.equity[k].time <= t; k++) {
      eq = res.equity[k].value;
      bench = res.benchmark[k]?.value ?? bench;
    }
    const ret = res.strategy === 'dca' ? (bench > 0 ? eq / bench - 1 : 0) : eq / res.summary.initial - 1;
    const benchRet = res.strategy === 'dca' ? 0 : bench / res.summary.initial - 1;
    const open = res.strategy === 'trend' ? res.trades.find((tr) => tr.entryTime <= t && t < tr.exitTime) : undefined;
    const events = res.trades
      .flatMap((tr) => {
        const ev = [{ time: tr.entryTime, buy: true, price: tr.entry, ret: 0 }];
        if (tr.exitTime) ev.push({ time: tr.exitTime, buy: false, price: tr.exit, ret: tr.ret });
        return ev;
      })
      .filter((e) => e.time <= t)
      .sort((a, b) => b.time - a.time)
      .slice(0, 6);
    return { c, eq, bench, ret, benchRet, open, events };
  }, [res, idx]);

  const divYears = useMemo(() => {
    const m = new Map<number, number>();
    for (const x of res?.dividends ?? []) {
      const y = new Date(x.time).getFullYear();
      m.set(y, (m.get(y) ?? 0) + x.amount);
    }
    return [...m.entries()];
  }, [res]);

  const s = res?.summary;
  const isIdx = res?.market === 'idx';
  const { base, quote } = isIdx
    ? { base: (res?.symbol ?? '').replace(/\.JK$/, ''), quote: 'IDR' }
    : splitSymbol(res?.symbol);
  const unit = isIdx ? 'lembar' : base;
  const showDiv = isIdx && s?.dividendMode !== 'none';
  const d = res?.priceDecimals ?? 0;

  return (
    <>
      <section className={CARD}>
        <div className="grid gap-5 lg:grid-cols-[auto_1fr_auto] lg:items-end">
          <div className="flex flex-wrap gap-4">
            <div>
              <span className={LABEL}>Pasar</span>
              <Segmented
                value={market}
                onChange={(v) => setMarket(v as Market)}
                options={[
                  { value: 'crypto', label: 'Crypto' },
                  { value: 'idx', label: 'Saham IDX' },
                ]}
              />
            </div>
            <div>
              <span className={LABEL}>Strategi</span>
              <Segmented
                value={strategy}
                onChange={(v) => setStrategy(v as 'trend' | 'dca')}
                options={[
                  { value: 'trend', label: 'Trend' },
                  { value: 'dca', label: 'DCA' },
                ]}
              />
            </div>
          </div>
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <label>
              <span className={LABEL}>Start</span>
              <input type="date" value={start} onChange={(e) => setStart(e.target.value)} className={INPUT} />
            </label>
            <label>
              <span className={LABEL}>End</span>
              <input type="date" value={end} onChange={(e) => setEnd(e.target.value)} className={INPUT} />
            </label>
            {strategy === 'trend' ? (
              <label className="xl:col-span-2">
                <span className={LABEL}>Modal awal</span>
                <input
                  type="number"
                  min="0"
                  value={cash}
                  onChange={(e) => setCash(e.target.value)}
                  placeholder={market === 'idx' ? 'default Rp 10.000.000' : 'default: saldo paper di Pengaturan'}
                  className={INPUT}
                />
              </label>
            ) : (
              <>
                <label>
                  <span className={LABEL}>Nominal per beli</span>
                  <input
                    type="number"
                    min="0"
                    value={dcaAmount}
                    onChange={(e) => setDcaAmount(e.target.value)}
                    placeholder={market === 'idx' ? 'default Rp 1.000.000' : 'default Pengaturan'}
                    className={INPUT}
                  />
                </label>
                <label>
                  <span className={LABEL}>Tiap (hari)</span>
                  <input
                    type="number"
                    min="1"
                    value={dcaEvery}
                    onChange={(e) => setDcaEvery(e.target.value)}
                    placeholder={market === 'idx' ? 'default 30' : 'default Pengaturan'}
                    className={INPUT}
                  />
                </label>
              </>
            )}
          </div>
          <button
            onClick={run}
            disabled={loading}
            className="inline-flex cursor-pointer items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-accent to-accent-2 px-6 py-3 text-sm font-semibold text-white shadow-lg shadow-accent/30 transition hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-60"
          >
            {loading ? (
              <svg viewBox="0 0 24 24" className="size-4 animate-spin" fill="none" stroke="currentColor" strokeWidth="2.5">
                <path d="M21 12a9 9 0 1 1-6.2-8.6" strokeLinecap="round" />
              </svg>
            ) : (
              <svg viewBox="0 0 24 24" className="size-4" fill="currentColor">
                <path d="M8 5v14l11-7z" />
              </svg>
            )}
            {loading ? 'Menghitung…' : 'Jalankan backtest'}
          </button>
        </div>
        {market === 'idx' && (
          <div className="mt-5 grid gap-4 rounded-xl border border-line/60 bg-panel-2/40 p-4 sm:grid-cols-[minmax(0,180px)_auto_minmax(0,140px)] sm:items-end">
            <label>
              <span className={LABEL}>Ticker</span>
              <input
                value={symbol}
                onChange={(e) => setSymbol(e.target.value.toUpperCase())}
                placeholder="BBCA"
                className={`${INPUT} uppercase`}
              />
            </label>
            <div>
              <span className={LABEL}>Dividen</span>
              <Segmented
                value={dividends}
                onChange={(v) => setDividends(v as Dividends)}
                options={[
                  { value: 'none', label: 'Tidak dihitung' },
                  { value: 'cash', label: 'Simpan kas' },
                  { value: 'reinvest', label: 'Ikut trading' },
                ]}
              />
            </div>
            <label>
              <span className={LABEL}>Pajak dividen (%)</span>
              <input
                type="number"
                min="0"
                max="99"
                value={divTax}
                onChange={(e) => setDivTax(e.target.value)}
                disabled={dividends === 'none'}
                className={`${INPUT} disabled:opacity-50`}
              />
            </label>
            <p className="m-0 text-xs text-muted sm:col-span-3">
              Data harian Yahoo Finance (tidak resmi). Fee beli 0,15%, jual 0,25%, 1 lot = 100 lembar. Dividen hanya
              diterima kalau saham dipegang sebelum tanggal ex-dividen.
            </p>
          </div>
        )}
        <div className="mt-4 flex flex-wrap items-center gap-2">
          <span className="text-xs text-muted">Cepat:</span>
          {PRESETS.map((p) => (
            <button
              key={p.label}
              onClick={() => {
                setStart(p.start());
                setEnd(p.end ?? isoDate(new Date()));
              }}
              className="cursor-pointer rounded-full border border-line bg-panel-2/60 px-3 py-1 text-xs font-medium text-muted transition hover:border-accent hover:text-accent"
            >
              {p.label}
            </button>
          ))}
        </div>
        {error && (
          <p className="m-0 mt-4 rounded-lg border border-neg/30 bg-neg/10 px-3 py-2 text-sm text-neg">{error}</p>
        )}
      </section>

      {!res && !loading && (
        <div className="rounded-2xl border border-dashed border-line px-6 py-14 text-center">
          <p className="m-0 text-base font-medium text-fg">Pilih rentang tanggal, lalu klik “Jalankan backtest”.</p>
          <p className="m-0 mt-1 text-sm text-muted">
            {market === 'idx'
              ? 'Data saham diambil dari Yahoo Finance.'
              : 'Data diambil dari exchange di Pengaturan.'}{' '}
            Rentang panjang bisa butuh beberapa detik.
          </p>
        </div>
      )}

      {res && s && (
        <>
          <section className={`${CARD} relative overflow-hidden`}>
            <div className="pointer-events-none absolute -top-24 -right-24 size-72 rounded-full bg-accent/20 blur-3xl" />
            <div className="pointer-events-none absolute -bottom-24 -left-24 size-72 rounded-full bg-accent-2/15 blur-3xl" />
            <div className="relative flex flex-wrap items-center justify-between gap-6">
              <div>
                <div className="flex flex-wrap items-center gap-2 text-xs">
                  <span className="rounded-md bg-accent/15 px-2 py-0.5 font-semibold text-accent">{res.symbol}</span>
                  <span className="rounded-md bg-panel-2 px-2 py-0.5 text-muted">{res.timeframe}</span>
                  <span className="rounded-md bg-panel-2 px-2 py-0.5 text-muted">
                    {res.strategy === 'dca' ? 'DCA' : 'Trend'}
                  </span>
                </div>
                <p className="m-0 mt-2 text-sm text-muted">
                  {fmtDate(res.start)} – {fmtDate(res.end)} · {fmt(s.years, 1)} tahun ·{' '}
                  {isIdx
                    ? `fee beli ${fmt(s.fee * 100, 2)}% · jual ${fmt(s.feeSell * 100, 2)}% · lot ${fmt(s.lot, 0)}`
                    : `fee ${fmt(s.fee * 100, 2)}% per sisi`}
                </p>
                {isIdx && (
                  <p className="m-0 mt-1 text-xs text-muted">
                    Dividen {DIV_LABEL[s.dividendMode]}
                    {s.dividendMode !== 'none' && `, pajak ${fmt(s.divTax * 100, 0)}%`}. Pembanding dihitung dengan cara
                    yang sama.
                  </p>
                )}
                {s.firstAvailable > Date.parse(start) && (
                  <p className="m-0 mt-1 text-xs text-warn">
                    Data {isIdx ? 'saham' : 'exchange'} baru tersedia sejak {fmtDate(s.firstAvailable)}.
                  </p>
                )}
              </div>
              <div className="flex flex-wrap gap-8">
                <Hero
                  label={res.strategy === 'dca' ? 'Return DCA' : 'Return strategi'}
                  value={pct(s.return)}
                  sub={res.strategy === 'dca' ? `nilai ${fmtMoney(s.final, quote)}` : `per tahun ${pct(s.cagr)}`}
                  cls={tone(s.return)}
                  big
                />
                <Hero
                  label={res.strategy === 'dca' ? 'Lump sum di awal' : 'Buy & hold'}
                  value={pct(res.strategy === 'dca' ? s.lumpSumReturn : s.buyHoldReturn)}
                  sub={res.strategy === 'dca' ? `nilai ${fmtMoney(s.lumpSumFinal, quote)}` : `per tahun ${pct(s.buyHoldCagr)}`}
                  cls={tone(res.strategy === 'dca' ? s.lumpSumReturn : s.buyHoldReturn)}
                />
              </div>
            </div>

            <dl className="relative m-0 mt-6 grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
              {res.strategy === 'dca' ? (
                <>
                  <Tile label="Total disetor" value={fmtMoney(s.initial, quote)} accent="from-accent to-accent-2" />
                  <Tile label="Nilai akhir" value={fmtMoney(s.final, quote)} accent="from-accent-2 to-[#3b82f6]" />
                  <Tile label="Kali beli" value={`${s.buys}× ${fmtMoney(s.dcaAmount, quote)}`} accent="from-accent to-[#ec4899]" />
                  <Tile label="Tiap" value={`${s.dcaEveryDays} hari`} accent="from-accent-2 to-accent" />
                  <Tile label="Harga rata-rata" value={fmtMoney(s.avgPrice, quote, d)} accent="from-warn to-[#f97316]" />
                  <Tile
                    label="Titik terburuk"
                    value={pct(s.worstPoint)}
                    valueClass={tone(s.worstPoint)}
                    accent="from-neg to-[#f97316]"
                  />
                </>
              ) : (
                <>
                  <Tile label="Modal akhir" value={fmtMoney(s.final, quote)} accent="from-accent to-accent-2" />
                  <Tile
                    label="Max drawdown"
                    value={pct(s.maxDrawdown)}
                    sub={`buy & hold ${pct(s.buyHoldMaxDrawdown)}`}
                    valueClass="text-neg"
                    accent="from-neg to-[#f97316]"
                  />
                  <Tile
                    label="Trade · win rate"
                    value={`${s.trades} · ${s.trades ? pct(s.winRate).replace('+', '') : '-'}`}
                    accent="from-accent-2 to-[#3b82f6]"
                  />
                  <Tile label="Waktu di pasar" value={pct(s.exposure).replace('+', '')} accent="from-accent to-[#ec4899]" />
                  <Tile
                    label="Rata-rata trade"
                    value={s.trades ? pct(s.avgTrade) : '-'}
                    valueClass={tone(s.avgTrade)}
                    accent="from-warn to-[#f97316]"
                  />
                  <Tile
                    label="Terbaik · terburuk"
                    value={s.trades ? `${pct(s.bestTrade)} · ${pct(s.worstTrade)}` : '-'}
                    accent="from-pos to-accent-2"
                  />
                </>
              )}
            </dl>
          </section>

          <section className={CARD}>
            <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
              <h2 className="m-0 text-lg font-semibold text-fg">Grafik backtest</h2>
              <Segmented
                value={chartMode}
                onChange={(v) => {
                  setChartMode(v as 'full' | 'replay');
                  setPlaying(false);
                }}
                options={[
                  { value: 'full', label: 'Grafik penuh' },
                  { value: 'replay', label: '▶ Replay' },
                ]}
              />
            </div>

            {chartMode === 'replay' && replay ? (
              <>
                <div className="mb-4 flex flex-wrap items-center gap-3 rounded-xl border border-line bg-panel-2/60 p-3">
                  <div className="flex items-center gap-1">
                    <CtrlButton title="Ke awal" onClick={() => { setPlaying(false); setIdx(0); }}>
                      <path d="M6 5v14M18 5 9 12l9 7z" />
                    </CtrlButton>
                    <CtrlButton title="Mundur 1 candle" onClick={() => { setPlaying(false); setIdx((i) => Math.max(0, i - 1)); }}>
                      <path d="M15 18l-6-6 6-6" />
                    </CtrlButton>
                    <button
                      type="button"
                      title={playing ? 'Jeda' : 'Putar'}
                      onClick={() => {
                        if (!playing && idx >= lastIdx) setIdx(0);
                        setPlaying(!playing);
                      }}
                      className="flex size-11 cursor-pointer items-center justify-center rounded-full bg-gradient-to-br from-accent to-accent-2 text-white shadow-lg shadow-accent/40 transition hover:brightness-110"
                    >
                      <svg viewBox="0 0 24 24" className="size-5" fill="currentColor">
                        {playing ? <path d="M7 5h4v14H7zM13 5h4v14h-4z" /> : <path d="M8 5v14l11-7z" />}
                      </svg>
                    </button>
                    <CtrlButton title="Maju 1 candle" onClick={() => { setPlaying(false); setIdx((i) => Math.min(lastIdx, i + 1)); }}>
                      <path d="M9 18l6-6-6-6" />
                    </CtrlButton>
                    <CtrlButton title="Ke akhir" onClick={() => { setPlaying(false); setIdx(lastIdx); }}>
                      <path d="M18 5v14M6 5l9 7-9 7z" />
                    </CtrlButton>
                  </div>
                  <Segmented
                    value={String(speed)}
                    onChange={(v) => setSpeed(Number(v))}
                    options={[1, 2, 5, 10, 20].map((n) => ({ value: String(n), label: `${n}×` }))}
                  />
                  <div className="flex min-w-48 flex-1 items-center gap-3">
                    <input
                      type="range"
                      min={0}
                      max={lastIdx}
                      value={idx}
                      onChange={(e) => {
                        setPlaying(false);
                        setIdx(Number(e.target.value));
                      }}
                      className="w-full cursor-pointer accent-accent"
                    />
                    <span className="shrink-0 text-sm font-semibold tabular-nums text-fg">{fmtDate(replay.c.time)}</span>
                  </div>
                </div>

                <div className="grid gap-4 2xl:grid-cols-[1fr_300px]">
                  <ReplayChart
                    candles={res.candles}
                    markers={markers}
                    equity={res.equity}
                    index={idx}
                    decimals={d}
                    emaLabel={`EMA ${res.trendLen}`}
                  />
                  <div className="flex flex-col gap-3">
                    <div className="grid grid-cols-2 gap-3 2xl:grid-cols-1">
                      <div className="rounded-xl border border-line/60 bg-panel-2/60 px-4 py-3">
                        <div className="text-[11px] font-medium uppercase tracking-wider text-muted">Nilai strategi</div>
                        <div className="text-xl font-bold tabular-nums text-fg">{fmtMoney(replay.eq, quote)}</div>
                        <div className={`text-sm font-semibold ${tone(replay.ret)}`}>{pct(replay.ret)}</div>
                      </div>
                      <div className="rounded-xl border border-line/60 bg-panel-2/60 px-4 py-3">
                        <div className="text-[11px] font-medium uppercase tracking-wider text-muted">
                          {res.strategy === 'dca' ? 'Total disetor' : 'Buy & hold'}
                        </div>
                        <div className="text-xl font-bold tabular-nums text-fg">{fmtMoney(replay.bench, quote)}</div>
                        {res.strategy === 'trend' && (
                          <div className={`text-sm font-semibold ${tone(replay.benchRet)}`}>{pct(replay.benchRet)}</div>
                        )}
                      </div>
                    </div>
                    {res.strategy === 'trend' && (
                      <div
                        className={`rounded-xl border px-4 py-3 text-sm ${
                          replay.open ? 'border-pos/40 bg-pos/10 text-pos' : 'border-line bg-panel-2/60 text-muted'
                        }`}
                      >
                        {replay.open ? (
                          <>
                            <div className="font-semibold">Pegang {base}</div>
                            <div className="text-xs">
                              beli {fmtMoney(replay.open.entry, quote, d)} · sekarang{' '}
                              <span className={tone(replay.c.close / replay.open.entry - 1)}>
                                {pct(replay.c.close / replay.open.entry - 1)}
                              </span>
                            </div>
                          </>
                        ) : (
                          <div className="font-semibold">Pegang kas</div>
                        )}
                      </div>
                    )}
                    <div className="flex-1 rounded-xl border border-line/60 bg-panel-2/60 px-4 py-3">
                      <div className="mb-2 text-[11px] font-medium uppercase tracking-wider text-muted">Kejadian terakhir</div>
                      {replay.events.length === 0 ? (
                        <div className="text-xs text-muted">Belum ada transaksi.</div>
                      ) : (
                        <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
                          {replay.events.map((e) => (
                            <li key={`${e.time}-${e.buy}`} className="flex items-center justify-between gap-2 text-xs">
                              <span className="flex items-center gap-1.5">
                                <span
                                  className={`rounded px-1.5 py-0.5 font-bold ${
                                    e.buy ? 'bg-pos/15 text-pos' : 'bg-neg/15 text-neg'
                                  }`}
                                >
                                  {e.buy ? 'B' : 'J'}
                                </span>
                                <span className="text-muted">{fmtDate(e.time)}</span>
                              </span>
                              <span className={`tabular-nums ${e.buy ? 'text-fg' : tone(e.ret)}`}>
                                {e.buy ? fmtMoney(e.price, quote, d) : pct(e.ret)}
                              </span>
                            </li>
                          ))}
                        </ul>
                      )}
                    </div>
                  </div>
                </div>
              </>
            ) : (
              <PriceChart candles={res.candles} markers={markers} decimals={d} emaLabel={`EMA ${res.trendLen}`} />
            )}
            <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs text-muted">
              <Legend color="bg-warn" label={`EMA ${res.trendLen}`} />
              <Legend color="bg-pos" label="B = beli" />
              {res.strategy === 'trend' && <Legend color="bg-neg" label="J = jual" />}
              {chartMode === 'replay' && <Legend color="bg-accent" label="area violet = nilai strategi (skala kiri)" />}
            </div>
            {profit.length > 1 && (
              <>
                <h3 className="m-0 mt-6 text-sm font-semibold text-fg">
                  {res.strategy === 'dca' ? 'Untung/rugi vs total setoran' : 'Profit kumulatif'}
                </h3>
                <PnlChart points={profit} />
              </>
            )}
          </section>

          <section className={CARD}>
            <h2 className="m-0 mb-4 text-lg font-semibold text-fg">
              {res.strategy === 'dca' ? `Pembelian (${res.trades.length})` : `Trade (${res.trades.length})`}
            </h2>
            {res.trades.length === 0 ? (
              <div className="rounded-xl border border-dashed border-line px-4 py-8 text-center text-sm text-muted">
                Tidak ada trade di rentang ini.
              </div>
            ) : (
              <div className="max-h-[520px] overflow-auto rounded-xl border border-line">
                <table className="w-full border-collapse text-sm tabular-nums [&_td]:border-0 [&_th]:border-0">
                  <thead className="sticky top-0 z-10 bg-panel-2">
                    <tr className="text-left text-[11px] uppercase tracking-wider text-muted">
                      <th className="px-4 py-3 font-medium">#</th>
                      <th className="px-4 py-3 font-medium">{res.strategy === 'dca' ? 'Tanggal' : 'Masuk'}</th>
                      {res.strategy === 'trend' && <th className="px-4 py-3 font-medium">Keluar</th>}
                      <th className="px-4 py-3 text-right font-medium">Harga beli</th>
                      {res.strategy === 'trend' && <th className="px-4 py-3 text-right font-medium">Harga jual</th>}
                      <th className="px-4 py-3 text-right font-medium">Jumlah ({unit})</th>
                      {res.strategy === 'trend' && (
                        <>
                          <th className="px-4 py-3 text-right font-medium">Return</th>
                          <th className="px-4 py-3 text-right font-medium">PnL</th>
                          {showDiv && <th className="px-4 py-3 text-right font-medium">Dividen</th>}
                          <th className="px-4 py-3 font-medium">Alasan</th>
                        </>
                      )}
                    </tr>
                  </thead>
                  <tbody>
                    {res.trades.map((t, i) => (
                      <tr key={`${t.entryTime}-${i}`} className="border-t border-line/70 transition hover:bg-panel-2/50">
                        <td className="px-4 py-2.5 text-muted">{i + 1}</td>
                        <td className="whitespace-nowrap px-4 py-2.5 text-fg">{fmtDate(t.entryTime)}</td>
                        {res.strategy === 'trend' && (
                          <td className="whitespace-nowrap px-4 py-2.5 text-fg">{fmtDate(t.exitTime)}</td>
                        )}
                        <td className="whitespace-nowrap px-4 py-2.5 text-right text-fg">{fmtMoney(t.entry, quote, d)}</td>
                        {res.strategy === 'trend' && (
                          <td className="whitespace-nowrap px-4 py-2.5 text-right text-fg">{fmtMoney(t.exit, quote, d)}</td>
                        )}
                        <td className="whitespace-nowrap px-4 py-2.5 text-right text-fg">{fmtQty(t.qty)}</td>
                        {res.strategy === 'trend' && (
                          <>
                            <td className={`whitespace-nowrap px-4 py-2.5 text-right font-semibold ${tone(t.ret)}`}>
                              {pct(t.ret)}
                            </td>
                            <td className={`whitespace-nowrap px-4 py-2.5 text-right ${tone(t.pnl)}`}>
                              {fmtMoneySigned(t.pnl, quote)}
                            </td>
                            {showDiv && (
                              <td className="whitespace-nowrap px-4 py-2.5 text-right text-fg">
                                {t.div ? fmtMoney(t.div, quote) : '-'}
                              </td>
                            )}
                            <td className="px-4 py-2.5">
                              <span
                                className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                                  t.reason === 'stop'
                                    ? 'bg-warn/15 text-warn'
                                    : t.reason === 'signal'
                                      ? 'bg-accent/15 text-accent'
                                      : 'bg-panel-2 text-muted'
                                }`}
                              >
                                {t.reason === 'stop' ? 'trailing stop' : t.reason === 'signal' ? 'di bawah EMA' : 'akhir periode'}
                              </span>
                            </td>
                          </>
                        )}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          {isIdx && (
            <section className={CARD}>
              <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
                <h2 className="m-0 text-lg font-semibold text-fg">Dividen</h2>
                <span className="rounded-md bg-panel-2 px-2 py-0.5 text-xs text-muted">
                  {DIV_LABEL[s.dividendMode]}
                  {s.dividendMode !== 'none' && ` · pajak ${fmt(s.divTax * 100, 0)}%`}
                </span>
              </div>
              <dl className="m-0 grid grid-cols-2 gap-3 lg:grid-cols-4">
                <Tile label="Pembagian" value={`${s.divEvents}×`} accent="from-accent to-accent-2" />
                <Tile label="Total per lembar" value={fmtMoney(s.divPerShare, quote, 2)} accent="from-accent-2 to-[#3b82f6]" />
                <Tile
                  label="Diterima"
                  value={showDiv ? fmtMoney(s.divReceived, quote) : '-'}
                  valueClass={showDiv && s.divReceived > 0 ? 'text-pos' : undefined}
                  accent="from-pos to-accent-2"
                />
                <Tile
                  label="Diterima · terlewat"
                  value={showDiv ? `${s.divReceivedCount} · ${Math.max(0, s.divEvents - s.divReceivedCount)}` : '-'}
                  sub={res.strategy === 'trend' && showDiv ? 'terlewat = sedang pegang kas' : undefined}
                  accent="from-warn to-[#f97316]"
                />
              </dl>
              {!showDiv ? (
                <p className="m-0 mt-4 rounded-lg border border-warn/30 bg-warn/10 px-3 py-2 text-sm text-warn">
                  Dividen tidak dihitung. Pilih “Simpan kas” atau “Ikut trading” supaya hasil dan buy &amp; hold adil.
                </p>
              ) : res.dividends.length === 0 ? (
                <div className="mt-4 rounded-xl border border-dashed border-line px-4 py-8 text-center text-sm text-muted">
                  Tidak ada dividen yang diterima di rentang ini.
                </div>
              ) : (
                <>
                  {divYears.length > 0 && (
                    <div className="mt-4 flex flex-wrap gap-2">
                      {divYears.map(([y, v]) => (
                        <span key={y} className="rounded-full border border-line bg-panel-2/60 px-3 py-1 text-xs text-muted">
                          {y}: <span className="font-semibold text-fg">{fmtMoney(v, quote)}</span>
                        </span>
                      ))}
                    </div>
                  )}
                  <div className="mt-4 max-h-[420px] overflow-auto rounded-xl border border-line">
                    <table className="w-full border-collapse text-sm tabular-nums [&_td]:border-0 [&_th]:border-0">
                      <thead className="sticky top-0 z-10 bg-panel-2">
                        <tr className="text-left text-[11px] uppercase tracking-wider text-muted">
                          <th className="px-4 py-3 font-medium">Tanggal ex</th>
                          <th className="px-4 py-3 text-right font-medium">Per lembar</th>
                          <th className="px-4 py-3 text-right font-medium">Lembar</th>
                          <th className="px-4 py-3 text-right font-medium">Diterima (bersih)</th>
                        </tr>
                      </thead>
                      <tbody>
                        {[...res.dividends].reverse().map((x) => (
                          <tr key={x.time} className="border-t border-line/70 transition hover:bg-panel-2/50">
                            <td className="whitespace-nowrap px-4 py-2.5 text-fg">{fmtDate(x.time)}</td>
                            <td className="whitespace-nowrap px-4 py-2.5 text-right text-fg">{fmtMoney(x.perShare, quote, 2)}</td>
                            <td className="whitespace-nowrap px-4 py-2.5 text-right text-fg">{fmtQty(x.shares)}</td>
                            <td className="whitespace-nowrap px-4 py-2.5 text-right font-semibold text-pos">
                              {fmtMoney(x.amount, quote)}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </>
              )}
            </section>
          )}
        </>
      )}
    </>
  );
}

function CtrlButton({ title, onClick, children }: { title: string; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      title={title}
      onClick={onClick}
      className="flex size-9 cursor-pointer items-center justify-center rounded-lg text-muted transition hover:bg-panel hover:text-fg"
    >
      <svg viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
        {children}
      </svg>
    </button>
  );
}

function Hero({ label, value, sub, cls, big }: { label: string; value: string; sub: string; cls: string; big?: boolean }) {
  return (
    <div>
      <div className="text-[11px] font-medium uppercase tracking-wider text-muted">{label}</div>
      <div className={`font-extrabold tabular-nums ${big ? 'text-4xl' : 'text-2xl'} ${cls}`}>{value}</div>
      <div className="text-xs text-muted">{sub}</div>
    </div>
  );
}

function Segmented({
  value,
  onChange,
  options,
}: {
  value: string;
  onChange: (v: string) => void;
  options: { value: string; label: string }[];
}) {
  return (
    <div className="flex gap-1 rounded-xl border border-line bg-panel-2/60 p-1">
      {options.map((o) => (
        <button
          key={o.value}
          onClick={() => onChange(o.value)}
          className={`cursor-pointer rounded-lg px-3 py-1 text-sm font-medium transition ${
            value === o.value
              ? 'bg-gradient-to-r from-accent to-accent-2 text-white shadow-md shadow-accent/30'
              : 'text-muted hover:text-fg'
          }`}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

function Tile({
  label,
  value,
  accent,
  valueClass,
  sub,
}: {
  label: string;
  value: string;
  accent: string;
  valueClass?: string;
  sub?: string;
}) {
  return (
    <div className="relative overflow-hidden rounded-xl border border-line/60 bg-panel-2/60 px-4 py-3.5">
      <div className={`absolute inset-y-0 left-0 w-1 bg-gradient-to-b ${accent}`} />
      <dt className="text-[11px] font-medium uppercase tracking-wider text-muted">{label}</dt>
      <dd className={`m-0 mt-1 truncate text-xl font-bold tabular-nums ${valueClass ?? 'text-fg'}`}>{value}</dd>
      {sub && <dd className="m-0 mt-0.5 text-xs text-muted">{sub}</dd>}
    </div>
  );
}

function Legend({ color, label, dashed }: { color: string; label: string; dashed?: boolean }) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <span className={`h-0.5 w-4 rounded ${dashed ? 'border-t-2 border-dashed border-neg bg-transparent' : color}`} />
      {label}
    </span>
  );
}
