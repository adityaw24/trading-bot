'use client';

import { useCallback, useEffect, useRef, useState } from 'react';
import { api, errMsg, type ManualSnapshot } from '@/lib/api';
import { fmt, fmtMoney, fmtMoneySigned, fmtPct, fmtQty, fmtTime, splitSymbol } from '@/lib/format';

// Manual buy/sell with virtual money at the live price. Nothing here sends real orders.

const CARD = 'rounded-2xl border border-line bg-panel/85 p-6 shadow-[var(--shadow)] backdrop-blur';
const INPUT =
  'w-full min-w-0 rounded-xl border border-line bg-panel-2 px-3 py-3 text-base font-semibold tabular-nums text-fg outline-none transition focus:border-accent focus:ring-2 focus:ring-accent/30';
const PCTS = [25, 50, 75, 100];
const pct = (v: number) => fmtPct(v * 100);
const tone = (v: number) => (v > 0 ? 'text-pos' : v < 0 ? 'text-neg' : 'text-fg');

export default function ManualTrade() {
  const [snap, setSnap] = useState<ManualSnapshot | null>(null);
  const [side, setSide] = useState<'buy' | 'sell'>('buy');
  const [amount, setAmount] = useState('');
  const [qty, setQty] = useState('');
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [flash, setFlash] = useState<'up' | 'down' | null>(null);
  const [resetCash, setResetCash] = useState('');
  const prevPrice = useRef(0);

  const apply = useCallback((s: ManualSnapshot) => {
    if (prevPrice.current && s.price && s.price !== prevPrice.current) {
      setFlash(s.price > prevPrice.current ? 'up' : 'down');
      setTimeout(() => setFlash(null), 900);
    }
    if (s.price) prevPrice.current = s.price;
    setSnap(s);
  }, []);

  const refresh = useCallback(async () => {
    try {
      apply(await api.manual());
    } catch (e) {
      setMsg({ ok: false, text: errMsg(e) });
    }
  }, [apply]);

  useEffect(() => {
    refresh();
    const id = setInterval(refresh, 5000);
    return () => clearInterval(id);
  }, [refresh]);

  const act = async (fn: () => Promise<ManualSnapshot>, okText: (s: ManualSnapshot) => string) => {
    setBusy(true);
    setMsg(null);
    try {
      const s = await fn();
      apply(s);
      setMsg({ ok: true, text: okText(s) });
      setAmount('');
      setQty('');
    } catch (e) {
      setMsg({ ok: false, text: errMsg(e) });
    } finally {
      setBusy(false);
    }
  };

  if (!snap) {
    return <div className={`${CARD} h-64 animate-pulse`} />;
  }

  const { base, quote } = splitSymbol(snap.symbol);
  const d = snap.priceDecimals;
  const qd = quote === 'IDR' ? 0 : 2;
  const floorTo = (v: number, dec: number) => Math.floor(v * 10 ** dec) / 10 ** dec;

  const amt = Number(amount) || 0;
  const estQty = snap.ask > 0 ? floorTo(amt / (snap.ask * (1 + snap.fee)), snap.amountDecimals) : 0;
  const sq = Math.min(Number(qty) || 0, snap.qty);
  const estGet = sq * snap.bid * (1 - snap.fee);
  const estPnl = estGet - sq * snap.avgCost;
  const spread = snap.ask > 0 && snap.bid > 0 ? snap.ask / snap.bid - 1 : 0;

  const canBuy = !busy && amt > 0 && amt <= snap.cash + 1e-9 && !snap.priceError;
  const canSell = !busy && sq > 0 && !snap.priceError;

  return (
    <>
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="m-0 text-2xl font-bold text-fg">Simulasi trading</h1>
          <p className="m-0 mt-1 text-sm text-muted">
            Beli dan jual manual dengan uang virtual di harga live exchange. Tidak ada order sungguhan.
          </p>
        </div>
        <span className="inline-flex items-center gap-1.5 rounded-full border border-accent/40 bg-accent/10 px-3 py-1 text-xs font-semibold text-accent">
          <span className="size-1.5 rounded-full bg-accent" />
          uang virtual
        </span>
      </div>

      {snap.priceError && (
        <p className="m-0 rounded-xl border border-neg/40 bg-neg/10 px-4 py-2.5 text-sm text-neg">
          Gagal ambil harga: {snap.priceError}
        </p>
      )}

      <div className="grid gap-6 xl:grid-cols-[1fr_400px]">
        <div className="flex min-w-0 flex-col gap-6">
          {/* price */}
          <section className={`${CARD} relative overflow-hidden`}>
            <div className="pointer-events-none absolute -top-20 -right-20 size-64 rounded-full bg-accent/20 blur-3xl" />
            <div className="relative flex flex-wrap items-end justify-between gap-6">
              <div>
                <div className="flex items-center gap-2 text-xs">
                  <span className="rounded-md bg-accent/15 px-2 py-0.5 font-semibold text-accent">{snap.symbol}</span>
                  <span className="inline-flex items-center gap-1.5 text-muted">
                    <span className="relative flex size-2">
                      <span className="absolute inline-flex size-full animate-ping rounded-full bg-pos opacity-60" />
                      <span className="relative inline-flex size-2 rounded-full bg-pos" />
                    </span>
                    live · tiap 5 detik
                  </span>
                </div>
                <div
                  className={`mt-2 text-4xl font-extrabold tabular-nums transition-colors duration-300 sm:text-5xl ${
                    flash === 'up' ? 'text-pos' : flash === 'down' ? 'text-neg' : 'text-fg'
                  }`}
                >
                  {fmtMoney(snap.price, quote, d)}
                </div>
              </div>
              <div className="flex gap-3">
                <PriceBox label="Bid (harga jual)" value={fmtMoney(snap.bid, quote, d)} cls="text-neg" />
                <PriceBox label="Ask (harga beli)" value={fmtMoney(snap.ask, quote, d)} cls="text-pos" />
                <PriceBox label="Spread" value={`${fmt(spread * 100, 3)}%`} cls="text-muted" />
              </div>
            </div>
          </section>

          {/* account */}
          <section className={CARD}>
            <div className="mb-4 flex flex-wrap items-baseline justify-between gap-2">
              <h2 className="m-0 text-lg font-semibold text-fg">Akun simulasi</h2>
              <span className="text-xs text-muted">modal awal {fmtMoney(snap.initial, quote)}</span>
            </div>
            <dl className="m-0 grid grid-cols-2 gap-3 lg:grid-cols-3">
              <Tile
                label="Total aset"
                value={fmtMoney(snap.equity, quote)}
                sub={`return ${pct(snap.return)}`}
                subCls={tone(snap.return)}
                accent="from-accent to-accent-2"
                big
              />
              <Tile label="Kas" value={fmtMoney(snap.cash, quote, qd)} accent="from-accent-2 to-[#3b82f6]" />
              <Tile
                label={`Posisi ${base}`}
                value={`${fmtQty(snap.qty)} ${base}`}
                sub={`nilai ${fmtMoney(snap.value, quote)}`}
                accent="from-accent to-[#ec4899]"
              />
              <Tile
                label="Harga beli rata-rata"
                value={snap.qty > 0 ? fmtMoney(snap.avgCost, quote, d) : '-'}
                sub="termasuk fee"
                accent="from-warn to-[#f97316]"
              />
              <Tile
                label="PnL belum terealisasi"
                value={snap.qty > 0 ? fmtMoneySigned(snap.unrealized, quote) : '-'}
                sub={snap.qty > 0 ? pct(snap.unrealizedPct) : 'tidak ada posisi'}
                valueCls={tone(snap.unrealized)}
                accent={snap.unrealized < 0 ? 'from-neg to-[#f97316]' : 'from-pos to-accent-2'}
              />
              <Tile
                label="PnL terealisasi"
                value={fmtMoneySigned(snap.realized, quote)}
                sub={`${snap.trades.filter((t) => t.side === 'sell').length} kali jual`}
                valueCls={tone(snap.realized)}
                accent={snap.realized < 0 ? 'from-neg to-[#f97316]' : 'from-pos to-accent-2'}
              />
            </dl>
          </section>

          {/* history */}
          <section className={CARD}>
            <h2 className="m-0 mb-4 text-lg font-semibold text-fg">Riwayat transaksi ({snap.trades.length})</h2>
            {snap.trades.length === 0 ? (
              <div className="rounded-xl border border-dashed border-line px-4 py-8 text-center text-sm text-muted">
                Belum ada transaksi. Coba beli di panel order.
              </div>
            ) : (
              <div className="max-h-[420px] overflow-auto rounded-xl border border-line">
                <table className="w-full border-collapse text-sm tabular-nums">
                  <thead className="sticky top-0 bg-panel-2">
                    <tr className="text-left text-[11px] uppercase tracking-wider text-muted">
                      <th className="px-4 py-3 font-medium">Waktu</th>
                      <th className="px-4 py-3 font-medium">Aksi</th>
                      <th className="px-4 py-3 text-right font-medium">Jumlah ({base})</th>
                      <th className="px-4 py-3 text-right font-medium">Harga</th>
                      <th className="px-4 py-3 text-right font-medium">Fee</th>
                      <th className="px-4 py-3 text-right font-medium">Total</th>
                      <th className="px-4 py-3 text-right font-medium">PnL</th>
                    </tr>
                  </thead>
                  <tbody>
                    {[...snap.trades].reverse().map((t, i) => (
                      <tr key={`${t.time}-${i}`} className="border-t border-line/70 transition hover:bg-panel-2/50">
                        <td className="whitespace-nowrap px-4 py-2.5 text-fg">{fmtTime(t.time)}</td>
                        <td className="px-4 py-2.5">
                          <span
                            className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                              t.side === 'sell' ? 'bg-neg/15 text-neg' : 'bg-pos/15 text-pos'
                            }`}
                          >
                            {t.side === 'sell' ? 'Jual' : 'Beli'}
                          </span>
                        </td>
                        <td className="whitespace-nowrap px-4 py-2.5 text-right text-fg">{fmtQty(t.qty)}</td>
                        <td className="whitespace-nowrap px-4 py-2.5 text-right text-fg">{fmtMoney(t.price, quote, d)}</td>
                        <td className="whitespace-nowrap px-4 py-2.5 text-right text-muted">{fmtMoney(t.fee, quote)}</td>
                        <td className="whitespace-nowrap px-4 py-2.5 text-right text-fg">{fmtMoney(t.total, quote)}</td>
                        <td
                          className={`whitespace-nowrap px-4 py-2.5 text-right font-semibold ${
                            t.pnl === null ? 'text-muted' : tone(t.pnl)
                          }`}
                        >
                          {t.pnl === null ? '-' : fmtMoneySigned(t.pnl, quote)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </div>

        {/* order panel */}
        <aside className="flex flex-col gap-6">
          <section className={`${CARD} xl:sticky xl:top-24`}>
            <div className="grid grid-cols-2 gap-1 rounded-xl border border-line bg-panel-2/60 p-1">
              {(['buy', 'sell'] as const).map((s) => (
                <button
                  key={s}
                  type="button"
                  onClick={() => {
                    setSide(s);
                    setMsg(null);
                  }}
                  className={`cursor-pointer rounded-lg py-2.5 text-sm font-bold transition ${
                    side === s
                      ? s === 'buy'
                        ? 'bg-gradient-to-r from-pos to-accent-2 text-white shadow-md shadow-pos/30'
                        : 'bg-gradient-to-r from-neg to-[#f97316] text-white shadow-md shadow-neg/30'
                      : 'text-muted hover:text-fg'
                  }`}
                >
                  {s === 'buy' ? 'Beli' : 'Jual'}
                </button>
              ))}
            </div>

            <form
              className="mt-5 flex flex-col gap-4"
              onSubmit={(e) => {
                e.preventDefault();
                if (side === 'buy' && canBuy) {
                  act(() => api.manualBuy(amt), (s) => `Beli ${fmtQty(s.trades[s.trades.length - 1]?.qty ?? 0)} ${base} berhasil.`);
                } else if (side === 'sell' && canSell) {
                  act(
                    () => api.manualSell(sq >= snap.qty ? snap.qty : sq),
                    (s) => {
                      const p = s.trades[s.trades.length - 1]?.pnl ?? 0;
                      return `Jual berhasil, PnL ${fmtMoneySigned(p, quote)}.`;
                    },
                  );
                }
              }}
            >
              <div className="flex items-baseline justify-between text-xs text-muted">
                <span>{side === 'buy' ? 'Tersedia' : 'Dimiliki'}</span>
                <span className="font-semibold text-fg">
                  {side === 'buy' ? fmtMoney(snap.cash, quote, qd) : `${fmtQty(snap.qty)} ${base}`}
                </span>
              </div>

              <label className="flex flex-col gap-1.5">
                <span className="text-[11px] font-medium uppercase tracking-wider text-muted">
                  {side === 'buy' ? `Nominal (${quote})` : `Jumlah (${base})`}
                </span>
                <div className="flex">
                  <input
                    inputMode="decimal"
                    value={side === 'buy' ? amount : qty}
                    onChange={(e) => (side === 'buy' ? setAmount(e.target.value) : setQty(e.target.value))}
                    placeholder="0"
                    className={`${INPUT} rounded-r-none`}
                  />
                  <span className="flex min-w-16 items-center justify-center rounded-r-xl border border-l-0 border-line bg-accent/10 px-3 text-xs font-bold text-accent">
                    {side === 'buy' ? quote : base}
                  </span>
                </div>
              </label>

              <div className="grid grid-cols-4 gap-2">
                {PCTS.map((p) => (
                  <button
                    key={p}
                    type="button"
                    onClick={() =>
                      side === 'buy'
                        ? setAmount(String(floorTo((snap.cash * p) / 100, qd)))
                        : setQty(String(p === 100 ? snap.qty : floorTo((snap.qty * p) / 100, snap.amountDecimals)))
                    }
                    className="cursor-pointer rounded-lg border border-line bg-panel-2/60 py-1.5 text-xs font-semibold text-muted transition hover:border-accent hover:text-accent"
                  >
                    {p}%
                  </button>
                ))}
              </div>

              <dl className="m-0 flex flex-col gap-2 rounded-xl bg-panel-2/60 px-4 py-3 text-sm">
                {side === 'buy' ? (
                  <>
                    <Row k="Harga (ask)" v={fmtMoney(snap.ask, quote, d)} />
                    <Row k={`Fee ${fmt(snap.fee * 100, 2)}%`} v={fmtMoney(amt - (amt / (1 + snap.fee)), quote)} />
                    <Row k="Perkiraan dapat" v={`${fmtQty(estQty)} ${base}`} strong />
                  </>
                ) : (
                  <>
                    <Row k="Harga (bid)" v={fmtMoney(snap.bid, quote, d)} />
                    <Row k="Perkiraan terima" v={fmtMoney(estGet, quote)} strong />
                    <Row
                      k="Perkiraan PnL"
                      v={sq > 0 ? fmtMoneySigned(estPnl, quote) : '-'}
                      cls={sq > 0 ? tone(estPnl) : undefined}
                    />
                  </>
                )}
              </dl>

              <button
                type="submit"
                disabled={side === 'buy' ? !canBuy : !canSell}
                className={`cursor-pointer rounded-xl py-3.5 text-base font-bold text-white shadow-lg transition hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-40 disabled:shadow-none ${
                  side === 'buy'
                    ? 'bg-gradient-to-r from-pos to-accent-2 shadow-pos/30'
                    : 'bg-gradient-to-r from-neg to-[#f97316] shadow-neg/30'
                }`}
              >
                {busy ? 'Memproses…' : side === 'buy' ? `Beli ${base}` : `Jual ${base}`}
              </button>

              {msg && (
                <p className={`m-0 rounded-lg px-3 py-2 text-sm ${msg.ok ? 'bg-pos/10 text-pos' : 'bg-neg/10 text-neg'}`}>
                  {msg.text}
                </p>
              )}
              <p className="m-0 text-center text-xs text-muted">
                Minimal order {fmtMoney(snap.minOrderCost, quote)} · simulasi, bukan order sungguhan
              </p>
            </form>
          </section>

          <section className={CARD}>
            <h2 className="m-0 text-sm font-semibold text-fg">Mulai ulang simulasi</h2>
            <p className="m-0 mt-1 text-xs text-muted">Hapus posisi dan riwayat, isi ulang saldo virtual.</p>
            <div className="mt-3 flex gap-2">
              <input
                inputMode="decimal"
                value={resetCash}
                onChange={(e) => setResetCash(e.target.value)}
                placeholder={`modal awal (${quote})`}
                className="w-full min-w-0 rounded-xl border border-line bg-panel-2 px-3 py-2 text-sm text-fg outline-none transition focus:border-accent focus:ring-2 focus:ring-accent/30"
              />
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  if (!window.confirm('Reset akun simulasi? Posisi dan riwayat akan dihapus.')) return;
                  act(
                    () => api.manualReset(Number(resetCash) || 0),
                    (s) => `Akun direset. Saldo ${fmtMoney(s.cash, quote)}.`,
                  );
                  setResetCash('');
                }}
                className="shrink-0 cursor-pointer rounded-xl border border-line bg-panel-2 px-4 py-2 text-sm font-medium text-fg transition hover:border-neg hover:text-neg disabled:opacity-50"
              >
                Reset
              </button>
            </div>
          </section>
        </aside>
      </div>
    </>
  );
}

function PriceBox({ label, value, cls }: { label: string; value: string; cls: string }) {
  return (
    <div className="rounded-xl border border-line/60 bg-panel-2/60 px-3.5 py-2.5">
      <div className="text-[10px] font-medium uppercase tracking-wider text-muted">{label}</div>
      <div className={`text-sm font-bold tabular-nums ${cls}`}>{value}</div>
    </div>
  );
}

function Tile({
  label,
  value,
  sub,
  accent,
  valueCls,
  subCls,
  big,
}: {
  label: string;
  value: string;
  sub?: string;
  accent: string;
  valueCls?: string;
  subCls?: string;
  big?: boolean;
}) {
  return (
    <div className="relative overflow-hidden rounded-xl border border-line/60 bg-panel-2/60 px-4 py-3.5">
      <div className={`absolute inset-y-0 left-0 w-1 bg-gradient-to-b ${accent}`} />
      <dt className="text-[11px] font-medium uppercase tracking-wider text-muted">{label}</dt>
      <dd className={`m-0 mt-1 truncate font-bold tabular-nums ${big ? 'text-2xl' : 'text-lg'} ${valueCls ?? 'text-fg'}`}>
        {value}
      </dd>
      {sub && <dd className={`m-0 mt-0.5 text-xs ${subCls ?? 'text-muted'}`}>{sub}</dd>}
    </div>
  );
}

function Row({ k, v, strong, cls }: { k: string; v: string; strong?: boolean; cls?: string }) {
  return (
    <div className="flex items-center justify-between gap-3">
      <dt className="text-muted">{k}</dt>
      <dd className={`m-0 tabular-nums ${strong ? 'font-bold' : ''} ${cls ?? 'text-fg'}`}>{v}</dd>
    </div>
  );
}
