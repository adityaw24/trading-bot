'use client';

import dynamic from 'next/dynamic';
import { useEffect, useMemo, useState } from 'react';
import { api, errMsg, type Dividends, type PortfolioResult, type PortfolioStrategy } from '@/lib/api';
import { fmt, fmtMoney, fmtPct, fmtQty } from '@/lib/format';

const PnlChart = dynamic(() => import('./Charts').then((m) => m.PnlChart), { ssr: false });

const CARD = 'rounded-2xl border border-line bg-panel/85 p-6 shadow-[var(--shadow)] backdrop-blur';
const INPUT =
  'w-full rounded-xl border border-line bg-panel-2 px-3 py-2.5 text-sm text-fg outline-none transition focus:border-accent focus:ring-2 focus:ring-accent/30';
const LABEL = 'mb-1.5 block text-[11px] font-medium uppercase tracking-wider text-muted';

const isoDate = (d: Date) => d.toISOString().slice(0, 10);
function yearsAgo(n: number): string {
  const d = new Date();
  d.setUTCFullYear(d.getUTCFullYear() - n);
  return isoDate(d);
}
const fmtDate = (ms: number) => (ms ? new Date(ms).toLocaleDateString('id-ID', { dateStyle: 'medium' }) : '-');
const pct = (v: number) => fmtPct(v * 100);
const tone = (v: number) => (v > 0 ? 'text-pos' : v < 0 ? 'text-neg' : 'text-fg');

const STRATEGY_LABEL: Record<PortfolioStrategy, string> = { bh: 'Buy & hold', trend: 'Trend', dca: 'DCA' };
const DIV_LABEL: Record<Dividends, string> = {
  none: 'tidak dihitung',
  cash: 'disimpan sebagai kas',
  reinvest: 'diikutkan trading',
};
const PRESETS: { label: string; start: () => string; end?: string }[] = [
  { label: '3 tahun', start: () => yearsAgo(3) },
  { label: '5 tahun', start: () => yearsAgo(5) },
  { label: '10 tahun', start: () => yearsAgo(10) },
  { label: 'Sejak 2018', start: () => '2018-01-01' },
  { label: '2018–2022', start: () => '2018-01-01', end: '2022-12-31' },
];

export default function PortfolioView() {
  const [defaults, setDefaults] = useState<string[]>([]);
  const [symbols, setSymbols] = useState<string[]>([]);
  const [draft, setDraft] = useState('');
  const [strategy, setStrategy] = useState<PortfolioStrategy>('bh');
  const [start, setStart] = useState(() => yearsAgo(10));
  const [end, setEnd] = useState(() => isoDate(new Date()));
  const [cash, setCash] = useState('');
  const [dcaAmount, setDcaAmount] = useState('');
  const [dcaEvery, setDcaEvery] = useState('');
  const [dividends, setDividends] = useState<Dividends>('cash');
  const [divTax, setDivTax] = useState('10');
  const [res, setRes] = useState<PortfolioResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    let alive = true;
    api
      .info()
      .then((i) => {
        if (!alive) return;
        const d = i.portfolioSymbols ?? [];
        setDefaults(d);
        setSymbols((s) => (s.length ? s : d));
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, []);

  const addSymbols = (text: string) => {
    const add = text
      .toUpperCase()
      .split(/[\s,;]+/)
      .map((x) => x.trim().replace(/\.JK$/, ''))
      .filter((x) => /^[A-Z0-9]{2,8}$/.test(x));
    if (add.length) setSymbols((s) => Array.from(new Set([...s, ...add])).slice(0, 40));
    setDraft('');
  };

  const run = async () => {
    if (symbols.length === 0) {
      setError('Tambahkan minimal satu saham.');
      return;
    }
    setLoading(true);
    setError('');
    try {
      setRes(
        await api.portfolio({
          strategy,
          symbols,
          start,
          end,
          cash: Number(cash) || 0,
          dcaAmount: Number(dcaAmount) || 0,
          dcaEvery: Number(dcaEvery) || 0,
          dividends,
          divTax: (Number(divTax) || 0) / 100,
        }),
      );
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setLoading(false);
    }
  };

  const profit = useMemo(() => {
    if (!res) return [];
    return res.equity.map((p, i) => ({
      time: p.time / 1000,
      value: p.value - (res.strategy === 'dca' ? res.benchmark[i]?.value ?? 0 : res.summary.initial),
    }));
  }, [res]);

  const bhProfit = useMemo(() => {
    if (!res || res.strategy !== 'trend') return [];
    return res.benchmark.map((p) => ({ time: p.time / 1000, value: p.value - res.summary.initial }));
  }, [res]);

  const maxAbs = useMemo(() => {
    if (!res) return 0.01;
    const vals = res.stocks.flatMap((st) =>
      res.strategy === 'dca' ? [] : res.strategy === 'trend' ? [st.return, st.buyHold] : [st.return],
    );
    return Math.max(0.01, ...vals.map(Math.abs));
  }, [res]);

  const s = res?.summary;

  return (
    <>
      <div>
        <h1 className="m-0 text-2xl font-bold text-fg">Portofolio IDX</h1>
        <p className="m-0 mt-1 text-sm text-muted">
          Uji strategi di banyak saham sekaligus dengan bobot sama, dividen dihitung. Sama dengan portfolio.py.
        </p>
      </div>

      <section className={CARD}>
        <div className="grid gap-5 lg:grid-cols-[auto_1fr_auto] lg:items-end">
          <div className="flex flex-wrap gap-4">
            <div>
              <span className={LABEL}>Strategi</span>
              <Segmented
                value={strategy}
                onChange={(v) => setStrategy(v as PortfolioStrategy)}
                options={(['bh', 'trend', 'dca'] as const).map((v) => ({ value: v, label: STRATEGY_LABEL[v] }))}
              />
            </div>
            <div>
              <span className={LABEL}>Dividen</span>
              <Segmented
                value={dividends}
                onChange={(v) => setDividends(v as Dividends)}
                options={[
                  { value: 'none', label: 'Tidak' },
                  { value: 'cash', label: 'Simpan kas' },
                  { value: 'reinvest', label: 'Ikut trading' },
                ]}
              />
            </div>
          </div>
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-5">
            <label>
              <span className={LABEL}>Start</span>
              <input type="date" value={start} onChange={(e) => setStart(e.target.value)} className={INPUT} />
            </label>
            <label>
              <span className={LABEL}>End</span>
              <input type="date" value={end} onChange={(e) => setEnd(e.target.value)} className={INPUT} />
            </label>
            {strategy === 'dca' ? (
              <>
                <label>
                  <span className={LABEL}>Nominal per beli</span>
                  <input
                    type="number"
                    min="0"
                    value={dcaAmount}
                    onChange={(e) => setDcaAmount(e.target.value)}
                    placeholder="default Rp 2.000.000"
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
                    placeholder="default 30"
                    className={INPUT}
                  />
                </label>
              </>
            ) : (
              <label className="xl:col-span-2">
                <span className={LABEL}>Modal total</span>
                <input
                  type="number"
                  min="0"
                  value={cash}
                  onChange={(e) => setCash(e.target.value)}
                  placeholder="default Rp 100.000.000"
                  className={INPUT}
                />
              </label>
            )}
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
            {loading ? `Mengambil ${symbols.length} saham…` : 'Jalankan'}
          </button>
        </div>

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

        <div className="mt-5 rounded-xl border border-line/60 bg-panel-2/40 p-4">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <span className={`${LABEL} mb-0`}>Saham ({symbols.length}/40)</span>
            <div className="flex gap-2">
              <button
                onClick={() => setSymbols(defaults)}
                disabled={defaults.length === 0}
                className="cursor-pointer rounded-lg border border-line bg-panel-2 px-3 py-1 text-xs font-medium text-muted transition hover:border-accent hover:text-accent disabled:cursor-not-allowed disabled:opacity-45"
              >
                Default {defaults.length} saham
              </button>
              <button
                onClick={() => setSymbols([])}
                className="cursor-pointer rounded-lg border border-line bg-panel-2 px-3 py-1 text-xs font-medium text-muted transition hover:border-neg hover:text-neg"
              >
                Kosongkan
              </button>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {symbols.map((sym) => (
              <span
                key={sym}
                className="inline-flex items-center gap-1 rounded-lg border border-accent/30 bg-accent/10 py-1 pr-1 pl-2.5 text-xs font-semibold text-accent"
              >
                {sym}
                <button
                  onClick={() => setSymbols((s) => s.filter((x) => x !== sym))}
                  title={`Hapus ${sym}`}
                  className="flex size-5 cursor-pointer items-center justify-center rounded text-accent/70 transition hover:bg-accent/20 hover:text-accent"
                >
                  ×
                </button>
              </span>
            ))}
            <input
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ',' || e.key === ' ') {
                  e.preventDefault();
                  addSymbols(draft);
                } else if (e.key === 'Backspace' && draft === '' && symbols.length) {
                  setSymbols((s) => s.slice(0, -1));
                }
              }}
              onBlur={() => draft && addSymbols(draft)}
              onPaste={(e) => {
                e.preventDefault();
                addSymbols(e.clipboardData.getData('text'));
              }}
              placeholder="tambah ticker, mis. ANTM"
              className="min-w-40 flex-1 bg-transparent px-1 py-1 text-sm text-fg uppercase outline-none placeholder:normal-case placeholder:text-muted"
            />
          </div>
          <p className="m-0 mt-3 text-xs text-muted">
            Data harian Yahoo Finance (tidak resmi). Fee beli 0,15%, jual 0,25%, 1 lot = 100 lembar. Daftar default sengaja
            memuat saham yang turun parah, supaya hasil tidak hanya dari saham pemenang.
          </p>
        </div>

        {error && (
          <p className="m-0 mt-4 rounded-lg border border-neg/30 bg-neg/10 px-3 py-2 text-sm text-neg">{error}</p>
        )}
      </section>

      {!res && !loading && (
        <div className="rounded-2xl border border-dashed border-line px-6 py-14 text-center">
          <p className="m-0 text-base font-medium text-fg">Pilih saham dan strategi, lalu klik “Jalankan”.</p>
          <p className="m-0 mt-1 text-sm text-muted">Mengambil data 20 saham butuh sekitar 10–30 detik.</p>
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
                  <span className="rounded-md bg-accent/15 px-2 py-0.5 font-semibold text-accent">
                    {STRATEGY_LABEL[res.strategy]}
                  </span>
                  <span className="rounded-md bg-panel-2 px-2 py-0.5 text-muted">{res.stocks.length} saham, bobot sama</span>
                  <span className="rounded-md bg-panel-2 px-2 py-0.5 text-muted">
                    dividen {DIV_LABEL[res.dividends]}
                    {res.dividends !== 'none' && `, pajak ${fmt(res.divTax * 100, 0)}%`}
                  </span>
                </div>
                <p className="m-0 mt-2 text-sm text-muted">
                  {fmtDate(res.start)} – {fmtDate(res.end)} · {fmt(s.years, 1)} tahun · fee beli {fmt(s.feeBuy * 100, 2)}% ·
                  jual {fmt(s.feeSell * 100, 2)}%
                </p>
              </div>
              <div className="flex flex-wrap gap-8">
                <Hero
                  label={res.strategy === 'dca' ? 'Return DCA' : `Return ${STRATEGY_LABEL[res.strategy].toLowerCase()}`}
                  value={pct(s.return)}
                  sub={res.strategy === 'dca' ? `nilai ${fmtMoney(s.final, 'IDR')}` : `per tahun ${pct(s.cagr)}`}
                  cls={tone(s.return)}
                  big
                />
                {res.strategy === 'trend' && (
                  <Hero
                    label="Buy & hold"
                    value={pct(s.buyHoldReturn)}
                    sub={`per tahun ${pct(s.buyHoldCagr)}`}
                    cls={tone(s.buyHoldReturn)}
                  />
                )}
                {res.strategy === 'dca' && (
                  <Hero
                    label="Lump sum di awal"
                    value={pct(s.lumpSumReturn)}
                    sub={`nilai ${fmtMoney(s.lumpSumFinal, 'IDR')}`}
                    cls={tone(s.lumpSumReturn)}
                  />
                )}
                <Hero
                  label="IHSG"
                  value={s.ihsgReturn === null ? '-' : pct(s.ihsgReturn)}
                  sub="harga saja, tanpa dividen"
                  cls={s.ihsgReturn === null ? 'text-muted' : tone(s.ihsgReturn)}
                />
              </div>
            </div>

            <dl className="relative m-0 mt-6 grid grid-cols-2 gap-3 md:grid-cols-4">
              {res.strategy === 'dca' ? (
                <>
                  <Tile label="Total disetor" value={fmtMoney(s.initial, 'IDR')} accent="from-accent to-accent-2" />
                  <Tile
                    label="Kali beli"
                    value={`${s.buys}× ${fmtMoney(s.dcaAmount, 'IDR')}`}
                    sub={`tiap ${s.dcaEveryDays} hari, dibagi ${res.stocks.length} saham`}
                    accent="from-accent-2 to-[#3b82f6]"
                  />
                  <Tile label="Titik terburuk" value={pct(s.worstPoint)} valueClass={tone(s.worstPoint)} accent="from-neg to-[#f97316]" />
                  <Tile label="Total dividen" value={fmtMoney(s.divTotal, 'IDR')} valueClass="text-pos" accent="from-pos to-accent-2" />
                </>
              ) : (
                <>
                  <Tile label="Modal akhir" value={fmtMoney(s.final, 'IDR')} sub={`dari ${fmtMoney(s.initial, 'IDR')}`} accent="from-accent to-accent-2" />
                  <Tile
                    label="Max drawdown"
                    value={pct(s.maxDrawdown)}
                    sub={res.strategy === 'trend' ? `buy & hold ${pct(s.buyHoldMaxDrawdown)}` : undefined}
                    valueClass="text-neg"
                    accent="from-neg to-[#f97316]"
                  />
                  {res.strategy === 'trend' ? (
                    <>
                      <Tile
                        label="Menang vs buy & hold"
                        value={`${s.beat} dari ${res.stocks.length}`}
                        sub="saham"
                        valueClass={s.beat * 2 > res.stocks.length ? 'text-pos' : 'text-neg'}
                        accent="from-warn to-[#f97316]"
                      />
                      <Tile label="Dividen diterima" value={fmtMoney(s.divTotal, 'IDR')} valueClass="text-pos" accent="from-pos to-accent-2" />
                    </>
                  ) : (
                    <>
                      <Tile
                        label="Saham naik"
                        value={`${res.stocks.filter((x) => x.return > 0).length} dari ${res.stocks.length}`}
                        accent="from-pos to-accent-2"
                      />
                      <Tile label="Per tahun" value={pct(s.cagr)} valueClass={tone(s.cagr)} accent="from-warn to-[#f97316]" />
                    </>
                  )}
                </>
              )}
            </dl>

            {res.skipped.length > 0 && (
              <div className="relative mt-4 rounded-lg border border-warn/30 bg-warn/10 px-3 py-2 text-xs text-warn">
                <div className="font-semibold">{res.skipped.length} saham dilewati:</div>
                <ul className="m-0 mt-1 list-disc pl-5">
                  {res.skipped.map((x) => (
                    <li key={x}>{x}</li>
                  ))}
                </ul>
              </div>
            )}
          </section>

          {profit.length > 1 && (
            <section className={CARD}>
              <h2 className="m-0 text-lg font-semibold text-fg">
                {res.strategy === 'dca' ? 'Untung/rugi vs total setoran' : `Profit ${STRATEGY_LABEL[res.strategy].toLowerCase()}`}
              </h2>
              <PnlChart points={profit} />
              {bhProfit.length > 1 && (
                <>
                  <h3 className="m-0 mt-6 text-sm font-semibold text-fg">Profit buy & hold (pembanding)</h3>
                  <PnlChart points={bhProfit} />
                </>
              )}
            </section>
          )}

          <section className={CARD}>
            <h2 className="m-0 mb-4 text-lg font-semibold text-fg">Per saham</h2>
            <div className="max-h-[640px] overflow-auto rounded-xl border border-line">
              <table className="w-full border-collapse text-sm tabular-nums [&_td]:border-0 [&_th]:border-0">
                <thead className="sticky top-0 z-10 bg-panel-2">
                  <tr className="text-left text-[11px] uppercase tracking-wider text-muted">
                    <th className="px-4 py-3 font-medium">#</th>
                    <th className="px-4 py-3 font-medium">Saham</th>
                    {res.strategy === 'dca' ? (
                      <>
                        <th className="px-4 py-3 text-right font-medium">Disetor</th>
                        <th className="px-4 py-3 text-right font-medium">Nilai</th>
                        <th className="px-4 py-3 text-right font-medium">Untung harga</th>
                        <th className="px-4 py-3 text-right font-medium">Dividen</th>
                        <th className="px-4 py-3 text-right font-medium">Total</th>
                        <th className="px-4 py-3 text-right font-medium">Lembar</th>
                      </>
                    ) : res.strategy === 'trend' ? (
                      <>
                        <th className="px-4 py-3 text-right font-medium">Strategi</th>
                        <th className="px-4 py-3 text-right font-medium">Buy & hold</th>
                        <th className="px-4 py-3 text-right font-medium">Max DD</th>
                        <th className="px-4 py-3 text-right font-medium">Trade</th>
                        <th className="px-4 py-3 text-right font-medium">Di pasar</th>
                        <th className="px-4 py-3 text-right font-medium">Dividen</th>
                        <th className="px-4 py-3 text-right font-medium">Div diterima</th>
                      </>
                    ) : (
                      <>
                        <th className="px-4 py-3 text-right font-medium">Return buy & hold</th>
                        <th className="px-4 py-3 font-medium">Data</th>
                      </>
                    )}
                  </tr>
                </thead>
                <tbody>
                  {res.stocks.map((st, i) => {
                    const won = res.strategy === 'trend' && st.return > st.buyHold;
                    const total = st.priceGain + st.dividends;
                    return (
                      <tr key={st.symbol} className="border-t border-line/70 transition hover:bg-panel-2/50">
                        <td className="px-4 py-2.5 text-muted">{i + 1}</td>
                        <td className="px-4 py-2.5">
                          <span className="font-semibold text-fg">{st.symbol}</span>
                          {won && (
                            <span className="ml-2 rounded-full bg-pos/15 px-2 py-0.5 text-[10px] font-semibold text-pos">
                              menang
                            </span>
                          )}
                        </td>
                        {res.strategy === 'dca' ? (
                          <>
                            <td className="whitespace-nowrap px-4 py-2.5 text-right text-fg">{fmtMoney(st.invested, 'IDR')}</td>
                            <td className="whitespace-nowrap px-4 py-2.5 text-right text-fg">{fmtMoney(st.value, 'IDR')}</td>
                            <td className={`whitespace-nowrap px-4 py-2.5 text-right font-semibold ${tone(st.priceGain)}`}>
                              {fmtMoney(st.priceGain, 'IDR')}
                            </td>
                            <td className="whitespace-nowrap px-4 py-2.5 text-right text-pos">{fmtMoney(st.dividends, 'IDR')}</td>
                            <td className={`whitespace-nowrap px-4 py-2.5 text-right font-semibold ${tone(total)}`}>
                              {fmtMoney(total, 'IDR')}
                            </td>
                            <td className="whitespace-nowrap px-4 py-2.5 text-right text-muted">{fmtQty(st.shares)}</td>
                          </>
                        ) : res.strategy === 'trend' ? (
                          <>
                            <td className="px-4 py-2.5">
                              <ReturnBar v={st.return} max={maxAbs} />
                            </td>
                            <td className="px-4 py-2.5">
                              <ReturnBar v={st.buyHold} max={maxAbs} />
                            </td>
                            <td className="whitespace-nowrap px-4 py-2.5 text-right text-neg">{pct(st.maxDrawdown)}</td>
                            <td className="px-4 py-2.5 text-right text-fg">{st.trades}</td>
                            <td className="px-4 py-2.5 text-right text-muted">{pct(st.exposure).replace('+', '')}</td>
                            <td className="whitespace-nowrap px-4 py-2.5 text-right text-pos">
                              {st.dividends ? fmtMoney(st.dividends, 'IDR') : '-'}
                            </td>
                            <td className="px-4 py-2.5 text-right text-muted">
                              {st.divReceived}/{st.divEvents}
                            </td>
                          </>
                        ) : (
                          <>
                            <td className="px-4 py-2.5">
                              <ReturnBar v={st.return} max={maxAbs} />
                            </td>
                            <td className="whitespace-nowrap px-4 py-2.5 text-xs text-muted">
                              {fmtDate(st.first)} – {fmtDate(st.last)}
                            </td>
                          </>
                        )}
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}
    </>
  );
}

function ReturnBar({ v, max }: { v: number; max: number }) {
  const w = Math.min(50, (Math.abs(v) / max) * 50);
  return (
    <div className="flex items-center justify-end gap-3">
      <span className={`w-20 text-right font-semibold ${tone(v)}`}>{pct(v)}</span>
      <div className="relative h-2 w-32 shrink-0 overflow-hidden rounded-full bg-panel-2">
        <div className="absolute inset-y-0 left-1/2 w-px bg-line" />
        <div
          className={`absolute inset-y-0 ${v >= 0 ? 'left-1/2 rounded-r-full bg-pos' : 'right-1/2 rounded-l-full bg-neg'}`}
          style={{ width: `${w}%` }}
        />
      </div>
    </div>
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
