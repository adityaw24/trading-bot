'use client';

import dynamic from 'next/dynamic';
import { useCallback, useEffect, useState } from 'react';
import { api, errMsg, type ForecastHorizon, type ForecastResult, type Market } from '@/lib/api';
import { fmt, fmtMoney, fmtPct, splitSymbol } from '@/lib/format';

const FanChart = dynamic(() => import('./Charts').then((m) => m.FanChart), {
  ssr: false,
  loading: () => (
    <div className="flex h-[460px] w-full animate-pulse items-center justify-center rounded-xl bg-panel-2/50 text-sm text-muted">
      Memuat grafik…
    </div>
  ),
});
const VolChart = dynamic(() => import('./Charts').then((m) => m.VolChart), { ssr: false });

const CARD = 'rounded-2xl border border-line bg-panel/85 p-6 shadow-[var(--shadow)] backdrop-blur';
const INPUT =
  'w-full rounded-xl border border-line bg-panel-2 px-3 py-2.5 text-sm text-fg outline-none transition focus:border-accent focus:ring-2 focus:ring-accent/30';
const LABEL = 'mb-1.5 block text-[11px] font-medium uppercase tracking-wider text-muted';

const pct = (v: number) => fmtPct(v * 100);
const fmtDate = (ms: number) => (ms ? new Date(ms).toLocaleDateString('id-ID', { dateStyle: 'medium' }) : '-');
const HORIZON_PRESETS = ['7,30,90', '7,14,30', '30,90,180'];
const HISTORY_OPTIONS = [
  { value: '365', label: '1 tahun' },
  { value: '1095', label: '3 tahun' },
  { value: '2000', label: 'Semua' },
];

export default function ForecastView() {
  const [market, setMarket] = useState<Market>('crypto');
  const [symbol, setSymbol] = useState('BBCA');
  const [horizons, setHorizons] = useState('7,30,90');
  const [history, setHistory] = useState('365');
  const [res, setRes] = useState<ForecastResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const run = useCallback(async () => {
    const hs = horizons
      .split(/[\s,;]+/)
      .map((x) => Number(x))
      .filter((x) => Number.isInteger(x) && x > 0);
    if (hs.length === 0) {
      setError('Isi horizon, contoh 7,30,90.');
      return;
    }
    setLoading(true);
    setError('');
    try {
      setRes(
        await api.forecast({
          market,
          symbol: market === 'idx' ? symbol.trim() : undefined,
          horizons: hs,
          history: Number(history),
        }),
      );
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setLoading(false);
    }
  }, [market, symbol, horizons, history]);

  useEffect(() => {
    run();
  }, []);

  const isIdx = res?.market === 'idx';
  const quote = isIdx ? 'IDR' : splitSymbol(res?.symbol).quote;
  const d = res?.priceDecimals ?? 0;
  const unit = isIdx ? 'hari bursa' : 'hari';

  return (
    <>
      <div>
        <h1 className="m-0 text-2xl font-bold text-fg">Forecast</h1>
        <p className="m-0 mt-1 text-sm text-muted">
          Seberapa jauh harga bisa bergerak, dari volatilitas sekarang dan pola return historis. Ini rentang, bukan
          tebakan naik atau turun.
        </p>
      </div>

      <section className={CARD}>
        <div className="grid gap-5 lg:grid-cols-[auto_1fr_auto] lg:items-end">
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
          <div className="grid gap-4 sm:grid-cols-3">
            {market === 'idx' ? (
              <label>
                <span className={LABEL}>Ticker</span>
                <input
                  value={symbol}
                  onChange={(e) => setSymbol(e.target.value.toUpperCase())}
                  onKeyDown={(e) => e.key === 'Enter' && run()}
                  placeholder="BBCA"
                  className={`${INPUT} uppercase`}
                />
              </label>
            ) : (
              <div>
                <span className={LABEL}>Pair</span>
                <div className="rounded-xl border border-line bg-panel-2/50 px-3 py-2.5 text-sm text-muted">
                  dari Pengaturan{res && !isIdx ? ` (${res.symbol})` : ''}
                </div>
              </div>
            )}
            <label>
              <span className={LABEL}>Horizon (candle)</span>
              <input
                value={horizons}
                onChange={(e) => setHorizons(e.target.value)}
                onKeyDown={(e) => e.key === 'Enter' && run()}
                placeholder="7,30,90"
                className={INPUT}
              />
            </label>
            <div>
              <span className={LABEL}>Grafik</span>
              <Segmented value={history} onChange={setHistory} options={HISTORY_OPTIONS} />
            </div>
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
            {loading ? 'Menghitung…' : 'Hitung'}
          </button>
        </div>
        <div className="mt-4 flex flex-wrap items-center gap-2">
          <span className="text-xs text-muted">Horizon cepat:</span>
          {HORIZON_PRESETS.map((h) => (
            <button
              key={h}
              onClick={() => setHorizons(h)}
              className="cursor-pointer rounded-full border border-line bg-panel-2/60 px-3 py-1 text-xs font-medium text-muted transition hover:border-accent hover:text-accent"
            >
              {h.split(',').join(' · ')}
            </button>
          ))}
        </div>
        {error && (
          <p className="m-0 mt-4 rounded-lg border border-neg/30 bg-neg/10 px-3 py-2 text-sm text-neg">{error}</p>
        )}
      </section>

      {!res && loading && (
        <div className="rounded-2xl border border-dashed border-line px-6 py-14 text-center text-sm text-muted">
          Mengambil data 10 tahun dan menghitung rentang…
        </div>
      )}

      {res && (
        <>
          <section className={`${CARD} relative overflow-hidden`}>
            <div className="pointer-events-none absolute -top-24 -right-24 size-72 rounded-full bg-accent/20 blur-3xl" />
            <div className="pointer-events-none absolute -bottom-24 -left-24 size-72 rounded-full bg-accent-2/15 blur-3xl" />
            <div className="relative flex flex-wrap items-center justify-between gap-6">
              <div>
                <div className="flex flex-wrap items-center gap-2 text-xs">
                  <span className="rounded-md bg-accent/15 px-2 py-0.5 font-semibold text-accent">{res.symbol}</span>
                  <span className="rounded-md bg-panel-2 px-2 py-0.5 text-muted">harian</span>
                  <span className="rounded-md bg-panel-2 px-2 py-0.5 text-muted">data sejak {fmtDate(res.firstAvailable)}</span>
                </div>
                <div className="mt-2 text-4xl font-extrabold tabular-nums text-fg">{fmtMoney(res.price, quote, d)}</div>
                <p className="m-0 mt-1 text-sm text-muted">penutupan {fmtDate(res.last)}</p>
              </div>
              <div className="flex flex-wrap gap-8">
                <Hero
                  label="Volatilitas sekarang"
                  value={`${fmt(res.vol * 100, 0)}%`}
                  sub={`per tahun · rata-rata ${fmt(res.volAvg * 100, 0)}%`}
                  cls={res.vol > res.volAvg ? 'text-warn' : 'text-pos'}
                />
                <Hero
                  label="Lebih tinggi dari"
                  value={`${fmt(res.volPercentile * 100, 0)}%`}
                  sub="hari dalam sejarah"
                  cls={res.volPercentile > 0.8 ? 'text-neg' : res.volPercentile > 0.5 ? 'text-warn' : 'text-pos'}
                />
                <Hero
                  label={`Ketepatan rentang ${res.coverageDays} ${unit}`}
                  value={`${fmt(res.coverage80 * 100, 0)}% · ${fmt(res.coverage50 * 100, 0)}%`}
                  sub={`target 80% · 50%, diuji ${fmt(res.coverageN, 0)} kali`}
                  cls={Math.abs(res.coverage80 - 0.8) <= 0.03 && Math.abs(res.coverage50 - 0.5) <= 0.05 ? 'text-pos' : 'text-warn'}
                />
              </div>
            </div>
            <p className="relative m-0 mt-5 rounded-lg border border-line/60 bg-panel-2/50 px-3 py-2 text-xs text-muted">
              Titik tengah (p50) sengaja disamakan dengan harga sekarang, jadi rentang ini tidak menebak arah. Untuk saham
              yang dalam sejarahnya terus naik, rentangnya bisa sedikit terlalu sempit. Lihat angka ketepatan di atas.
            </p>
          </section>

          <section className="grid gap-6 lg:grid-cols-3">
            {res.horizons.map((h) => (
              <HorizonCard key={h.days} h={h} price={res.price} quote={quote} decimals={d} unit={unit} />
            ))}
          </section>

          <section className={CARD}>
            <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
              <h2 className="m-0 text-lg font-semibold text-fg">Grafik kipas</h2>
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs text-muted">
                <Legend className="border-t-2 border-dashed border-accent/70" label="p10 / p90 (80%)" />
                <Legend className="h-0.5 bg-accent" label="p25 / p75 (50%)" />
                <Legend className="border-t-2 border-dotted border-muted" label="p50 = harga sekarang" />
                <Legend className="h-0.5 bg-warn" label={`EMA ${res.trendLen}`} />
              </div>
            </div>
            <FanChart candles={res.candles} bands={res.bands} decimals={d} emaLabel={`EMA ${res.trendLen}`} />
          </section>

          <section className={CARD}>
            <h2 className="m-0 text-lg font-semibold text-fg">Volatilitas per tahun</h2>
            <p className="m-0 mt-1 text-sm text-muted">
              EWMA (0,94). Garis kuning = rata-rata jangka panjang. Volatilitas tinggi biasanya bertahan beberapa waktu.
            </p>
            <VolChart points={res.volHistory} avg={res.volAvg} />
          </section>
        </>
      )}
    </>
  );
}

function HorizonCard({
  h,
  price,
  quote,
  decimals,
  unit,
}: {
  h: ForecastHorizon;
  price: number;
  quote: string;
  decimals: number;
  unit: string;
}) {
  const ch = (v: number) => pct(v / price - 1);
  return (
    <div className={`${CARD} relative overflow-hidden`}>
      <div className="absolute inset-x-0 top-0 h-1 bg-gradient-to-r from-accent to-accent-2" />
      <div className="flex items-baseline justify-between gap-2">
        <h3 className="m-0 text-lg font-bold text-fg">
          {h.days} {unit}
        </h3>
        <span className="text-xs text-muted">ke depan</span>
      </div>

      <div className="mt-4 rounded-xl border border-accent/30 bg-accent/10 px-4 py-3">
        <div className="text-[11px] font-medium uppercase tracking-wider text-accent">80% kemungkinan di antara</div>
        <div className="mt-1 flex flex-wrap items-baseline justify-between gap-x-3 text-base font-bold tabular-nums text-fg">
          <span>{fmtMoney(h.p10, quote, decimals)}</span>
          <span className="text-muted">–</span>
          <span>{fmtMoney(h.p90, quote, decimals)}</span>
        </div>
        <div className="flex justify-between text-xs tabular-nums">
          <span className="text-neg">{ch(h.p10)}</span>
          <span className="text-pos">{ch(h.p90)}</span>
        </div>
      </div>
      <div className="mt-3 rounded-xl border border-line/60 bg-panel-2/60 px-4 py-3">
        <div className="text-[11px] font-medium uppercase tracking-wider text-muted">50% kemungkinan di antara</div>
        <div className="mt-1 flex flex-wrap items-baseline justify-between gap-x-3 text-sm font-semibold tabular-nums text-fg">
          <span>{fmtMoney(h.p25, quote, decimals)}</span>
          <span className="text-muted">–</span>
          <span>{fmtMoney(h.p75, quote, decimals)}</span>
        </div>
        <div className="flex justify-between text-xs tabular-nums">
          <span className="text-neg">{ch(h.p25)}</span>
          <span className="text-pos">{ch(h.p75)}</span>
        </div>
      </div>

      <div className="mt-4 grid grid-cols-2 gap-x-4 gap-y-2.5">
        <ProbBar label="Turun > 20%" v={h.down20} neg />
        <ProbBar label="Naik > 20%" v={h.up20} />
        <ProbBar label="Turun > 10%" v={h.down10} neg />
        <ProbBar label="Naik > 10%" v={h.up10} />
      </div>
    </div>
  );
}

function ProbBar({ label, v, neg }: { label: string; v: number; neg?: boolean }) {
  return (
    <div>
      <div className="flex justify-between text-xs">
        <span className="text-muted">{label}</span>
        <span className={`font-semibold tabular-nums ${neg ? 'text-neg' : 'text-pos'}`}>{fmt(v * 100, 0)}%</span>
      </div>
      <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-panel-2">
        <div className={`h-full rounded-full ${neg ? 'bg-neg' : 'bg-pos'}`} style={{ width: `${Math.min(100, v * 100)}%` }} />
      </div>
    </div>
  );
}

function Hero({ label, value, sub, cls }: { label: string; value: string; sub: string; cls: string }) {
  return (
    <div>
      <div className="text-[11px] font-medium uppercase tracking-wider text-muted">{label}</div>
      <div className={`text-2xl font-extrabold tabular-nums ${cls}`}>{value}</div>
      <div className="text-xs text-muted">{sub}</div>
    </div>
  );
}

function Legend({ className, label }: { className: string; label: string }) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <span className={`w-4 rounded ${className}`} />
      {label}
    </span>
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
