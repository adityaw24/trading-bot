"""Backtest strategies on historical data.

Strategies (--strategy):
  ema    EMA crossover + RSI filter + fixed ATR stop/target (what the Go bot runs today)
  trend  EMA200 regime filter + breakout entry + ATR trailing stop, no profit target
  dca    buy a fixed amount on a fixed schedule, never sell

Use --start / --end to split data: tune on one period, then test ONCE on a later period.
Indicators are computed on all fetched data, so the warm-up happens before --start.

Examples:
  python backtest.py crypto --exchange binance --symbol BTC/USDT --timeframe 1d --bars 3500 \
      --strategy trend --start 2018-06-01 --end 2022-12-31
  python backtest.py crypto --exchange binance --symbol BTC/USDT --timeframe 1d --bars 3500 \
      --strategy trend --start 2023-01-01
  python backtest.py crypto --exchange indodax --symbol BTC/IDR --timeframe 1d --bars 1500 \
      --strategy dca --dca-amount 500000 --dca-every 7
  python backtest.py idx --symbol BBCA.JK --period 10y --strategy trend
"""
import argparse
import math

import pandas as pd

from config import strategy_params, trend_params
from data import fetch_crypto, fetch_idx
from strategy import add_indicators, add_trend_indicators

# ---------------------------------------------------------------- helpers

def to_ts(value, index, end_of_day=False):
    """Parse YYYY-MM-DD into a timestamp comparable with the index (handles timezones)."""
    if not value:
        return None
    ts = pd.Timestamp(value)
    if end_of_day:
        ts += pd.Timedelta(days=1)
    if index.tz is not None and ts.tz is None:
        ts = ts.tz_localize(index.tz)
    return ts


def window_rows(df, start, end):
    """Rows inside [start, end) plus one row before start (to read its signal)."""
    rows = list(df.itertuples())
    idx = [i for i, r in enumerate(rows)
           if (start is None or r.Index >= start) and (end is None or r.Index < end)]
    if len(idx) < 2:
        raise SystemExit("Tidak ada data di rentang --start/--end itu.")
    return rows, idx[0], idx[-1]


def max_drawdown(series):
    return (series / series.cummax() - 1).min()


def div_of(row):
    d = getattr(row, "dividends", 0.0)
    return d if d and not math.isnan(d) else 0.0


def dividend_events(rows):
    return [(r.Index, div_of(r)) for r in rows if div_of(r) > 0]


def buy_hold_series(rows, dividends, div_tax):
    shares, extra, first, vals = 1.0, 0.0, rows[0].close, {}
    for k, r in enumerate(rows):
        d = div_of(r)
        if k > 0 and d > 0 and dividends != "none":
            amt = shares * d * (1 - div_tax)
            if dividends == "reinvest":
                shares += amt / r.close
            else:
                extra += amt
        vals[r.Index] = (shares * r.close + extra) / first
    return pd.Series(vals)


def report_dividends(received, events, dividends, div_tax, holder="strategi"):
    per_share = sum(d for _, d in events)
    if dividends == "none":
        if events:
            print(f"\nDividen        : {len(events)} kali di periode ini, total {per_share:,.2f} per lembar"
                  " -- TIDAK dihitung (pakai --dividends cash atau --dividends reinvest)")
        return
    how = "diikutkan trading (diinvestasikan ulang)" if dividends == "reinvest" else "disimpan sebagai kas, tidak diikutkan trading"
    total = sum(d["diterima"] for d in received)
    print(f"\nDividen        : {how}, pajak {div_tax:.0%} (buy & hold / lump sum di atas dihitung dengan cara yang sama)")
    print(f"Pembagian      : {len(events)} kali di periode ini, total {per_share:,.2f} per lembar")
    print(f"Diterima {holder:<6}: {total:,.0f}  ({len(received)} kali; sisanya terlewat karena tidak pegang saham)")
    if received:
        df = pd.DataFrame(received)
        per_year: dict[int, float] = {}
        for r in received:
            per_year[r["tanggal"].year] = per_year.get(r["tanggal"].year, 0.0) + r["diterima"]
        print("Per tahun      : " + ", ".join(f"{y}: {v:,.0f}" for y, v in per_year.items()))
        print("\n10 dividen terakhir yang diterima:")
        print(df.tail(10).to_string(index=False, formatters={
            "per_lembar": "{:,.2f}".format, "lembar": "{:,.0f}".format, "diterima": "{:,.0f}".format}))


def years_between(a, b):
    return max((b - a).days / 365.25, 1e-9)


# ---------------------------------------------------------------- signal strategies

def simulate(df, *, fee_buy, fee_sell, cash0, lot_size=None, sl_atr, tp_atr=None,
             trail_atr=None, start=None, end=None, dividends="none", div_tax=0.0, vol_target=None):
    """Long-only, all-in per trade. Signal on bar i executes at open of bar i+1.
    Stop/target checked intrabar; if both touched in one bar, stop is assumed first (conservative).
    With trail_atr, the stop ratchets up to (highest high since entry - trail_atr * ATR),
    using only information from bars already closed."""
    rows, first, last = window_rows(df, start, end)
    cash, qty, div_cash, trade_div = cash0, 0.0, 0.0, 0.0
    entry_time = None
    entry_price = stop = highest = 0.0
    target = math.inf
    entry_frac = 1.0
    trades, equity, bars_in_market, received = [], [], 0, []

    def buy_qty(price, frac):
        raw = cash * frac / (price * (1 + fee_buy))
        return math.floor(raw / lot_size) * lot_size if lot_size else raw

    def close_position(price, when, reason):
        nonlocal cash, qty
        proceeds = qty * price * (1 - fee_sell)
        cost = qty * entry_price * (1 + fee_buy)
        cash += proceeds
        trades.append({"entry_time": entry_time, "exit_time": when, "entry": entry_price, "exit": price,
                       "pnl": proceeds - cost, "ret": proceeds / cost - 1, "div": trade_div,
                       "size": entry_frac, "reason": reason})
        qty = 0.0

    for i in range(max(first, 1), last + 1):
        bar, prev = rows[i], rows[i - 1]

        d = div_of(bar)
        if d > 0 and qty > 0 and dividends != "none":
            amt = qty * d * (1 - div_tax)
            if dividends == "reinvest":
                cash += amt
            else:
                div_cash += amt
            trade_div += amt
            received.append({"tanggal": bar.Index, "per_lembar": d, "lembar": qty, "diterima": amt})

        # 1) execute previous bar's signal at this bar's open
        if qty == 0 and prev.entry and not math.isnan(prev.atr):
            vol = getattr(prev, "vol_ann", math.nan)
            frac = min(1.0, vol_target / vol) if vol_target and vol > 0 else 1.0
            q = buy_qty(bar.open, frac)
            if q > 0:
                qty = q
                entry_frac = frac
                cash -= qty * bar.open * (1 + fee_buy)
                trade_div = 0.0
                entry_price, entry_time, highest = bar.open, bar.Index, bar.open
                stop = bar.open - sl_atr * prev.atr
                target = bar.open + tp_atr * prev.atr if tp_atr else math.inf
        elif qty > 0 and prev.exit:
            close_position(bar.open, bar.Index, "signal")

        # 2) intrabar stop loss / take profit
        if qty > 0:
            if bar.low <= stop:
                close_position(min(bar.open, stop), bar.Index, "stop")
            elif bar.high >= target:
                close_position(max(bar.open, target), bar.Index, "target")

        # 3) ratchet trailing stop for the next bar
        if qty > 0 and trail_atr:
            highest = max(highest, bar.high)
            stop = max(stop, highest - trail_atr * bar.atr)

        if qty > 0:
            bars_in_market += 1
        equity.append((bar.Index, cash + qty * bar.close + div_cash))

    if qty > 0:  # close open position at last close
        close_position(rows[last].close, rows[last].Index, "end")
        equity[-1] = (rows[last].Index, cash + div_cash)

    eq = pd.Series(dict(equity))
    window = rows[max(first, 1):last + 1]
    bh = buy_hold_series(window, dividends, div_tax)
    return trades, eq, bh, bars_in_market / max(len(eq), 1), received, dividend_events(window[1:])


def report_signals(trades, eq, prices, exposure, cash0):
    final = eq.iloc[-1]
    yrs = years_between(eq.index[0], eq.index[-1])
    bh = prices.iloc[-1] / prices.iloc[0]
    wins = [t for t in trades if t["pnl"] > 0]

    print(f"\nPeriode        : {eq.index[0]} -> {eq.index[-1]} ({len(eq)} candle, {yrs:.1f} tahun)")
    print(f"Modal awal     : {cash0:,.0f}")
    print(f"Modal akhir    : {final:,.0f}")
    print(f"Return strategi: {final / cash0 - 1:+.2%}   (per tahun {(final / cash0) ** (1 / yrs) - 1:+.2%})")
    print(f"Buy & hold     : {bh - 1:+.2%}   (per tahun {bh ** (1 / yrs) - 1:+.2%})")
    print(f"Max drawdown   : {max_drawdown(eq):.2%}   (buy & hold {max_drawdown(prices):.2%})")
    print(f"Waktu di pasar : {exposure:.1%}")
    print(f"Jumlah trade   : {len(trades)}")
    if trades:
        print(f"Win rate       : {len(wins) / len(trades):.1%}")
        print(f"Rata2 per trade: {sum(t['ret'] for t in trades) / len(trades):+.2%}")
        print(f"Trade terbaik  : {max(t['ret'] for t in trades):+.2%}")
        print(f"Trade terburuk : {min(t['ret'] for t in trades):+.2%}")
        tdf = pd.DataFrame(trades)
        if not any(t["div"] for t in trades):
            tdf = tdf.drop(columns="div")
        if all(t["size"] == 1 for t in trades):
            tdf = tdf.drop(columns="size")
        else:
            print(f"Ukuran posisi  : rata2 {tdf['size'].mean():.0%} dari modal (min {tdf['size'].min():.0%})")
        print("\n10 trade terakhir:")
        print(tdf.tail(10).to_string(
            index=False, formatters={"ret": "{:+.2%}".format, "pnl": "{:,.0f}".format, "div": "{:,.0f}".format,
                                     "size": "{:.0%}".format,
                                     "entry": "{:,.2f}".format, "exit": "{:,.2f}".format}))


# ---------------------------------------------------------------- DCA

def simulate_dca(df, *, amount, every_days, fee, lot_size=None, start=None, end=None,
                 dividends="none", div_tax=0.0):
    rows, first, last = window_rows(df, start, end)
    rows = rows[first:last + 1]
    step = pd.Timedelta(days=every_days)
    next_buy = rows[0].Index
    qty = invested = leftover = spent = div_cash = 0.0
    buys = 0
    value_curve, worst, received = [], 0.0, []

    for bar in rows:
        d = div_of(bar)
        if d > 0 and qty > 0 and dividends != "none":
            amt = qty * d * (1 - div_tax)
            if dividends == "reinvest":
                leftover += amt
            else:
                div_cash += amt
            received.append({"tanggal": bar.Index, "per_lembar": d, "lembar": qty, "diterima": amt})
        if bar.Index >= next_buy:
            budget = amount + leftover
            raw = budget / (bar.open * (1 + fee))
            q = math.floor(raw / lot_size) * lot_size if lot_size else raw
            leftover = budget - q * bar.open * (1 + fee)
            spent += q * bar.open * (1 + fee)
            qty += q
            invested += amount
            buys += 1
            while next_buy <= bar.Index:  # skip missed dates (weekends / holidays)
                next_buy += step
        value = qty * bar.close + leftover + div_cash
        value_curve.append((bar.Index, value))
        if invested:
            worst = min(worst, value / invested - 1)

    final = value_curve[-1][1]
    lump_units = buy_hold_series(rows, dividends, div_tax)
    lump = invested * (1 - fee) * rows[0].close / rows[0].open * lump_units.iloc[-1]
    yrs = years_between(rows[0].Index, rows[-1].Index)
    avg_price = spent / qty if qty else float("nan")

    print(f"\nPeriode          : {rows[0].Index} -> {rows[-1].Index} ({yrs:.1f} tahun)")
    print(f"Beli tiap        : {every_days} hari x {amount:,.0f}  ({buys} kali beli)")
    print(f"Total disetor    : {invested:,.0f}")
    print(f"Nilai akhir      : {final:,.0f}")
    print(f"Return DCA       : {final / invested - 1:+.2%}")
    print(f"Harga beli rata2 : {avg_price:,.2f}   (harga akhir {rows[-1].close:,.2f})")
    print(f"Titik terburuk   : {worst:+.2%}  (nilai vs total setoran, saat paling rugi)")
    print(f"Lump sum di awal : {lump:,.0f}  ({lump / invested - 1:+.2%}) -- semua uang dibeli di hari pertama")
    report_dividends(received, dividend_events(rows[1:]), dividends, div_tax, holder="DCA")


# ---------------------------------------------------------------- CLI

def main():
    ap = argparse.ArgumentParser(description="Backtest strategi trading")
    ap.add_argument("market", choices=["crypto", "idx"])
    ap.add_argument("--symbol", required=True)
    ap.add_argument("--strategy", choices=["ema", "trend", "dca"], default="ema")
    ap.add_argument("--exchange", default="indodax")
    ap.add_argument("--timeframe", default="4h", help="crypto: 1h, 4h, 1d, ...")
    ap.add_argument("--bars", type=int, default=2000, help="crypto: jumlah candle")
    ap.add_argument("--period", default="5y", help="idx: 1y, 2y, 5y, 10y, max")
    ap.add_argument("--start", help="YYYY-MM-DD, awal periode tes")
    ap.add_argument("--end", help="YYYY-MM-DD, akhir periode tes (inklusif)")
    ap.add_argument("--cash", type=float, default=10_000_000)
    ap.add_argument("--fee", type=float, help="crypto: fee per sisi (default 0.003 = 0.3%%)")
    # ema strategy
    for name, typ in [("fast", int), ("slow", int), ("rsi-max", float), ("sl-atr", float), ("tp-atr", float)]:
        ap.add_argument(f"--{name}", type=typ)
    # trend strategy
    ap.add_argument("--trend-len", type=int, help="trend: panjang EMA filter (default 200)")
    ap.add_argument("--breakout-len", type=int, help="trend: breakout N candle (default 20)")
    ap.add_argument("--trail-atr", type=float, help="trend: trailing stop x ATR (default 3)")
    ap.add_argument("--vol-target", type=float,
                    help="ukuran posisi = min(100%%, target / volatilitas EWMA tahunan), mis. 0.6 = 60%%")
    # dca
    ap.add_argument("--dca-amount", type=float, default=500_000, help="dca: nominal per pembelian")
    ap.add_argument("--dca-every", type=int, default=7, help="dca: beli tiap N hari")
    ap.add_argument("--dividends", choices=["none", "cash", "reinvest"], default="none",
                    help="idx: none = tidak dihitung, cash = disimpan sebagai kas (tidak diikutkan trading), "
                         "reinvest = diikutkan trading / diinvestasikan ulang")
    ap.add_argument("--div-tax", type=float, default=0.10,
                    help="idx: pajak dividen (default 0.10 = 10%%; 0 kalau memenuhi syarat bebas pajak)")
    a = ap.parse_args()

    if a.market == "crypto":
        a.dividends = "none"
        df = fetch_crypto(a.exchange, a.symbol, a.timeframe, a.bars)
        fee = a.fee if a.fee is not None else 0.003
        fee_buy = fee_sell = fee
        lot = None
    else:
        df = fetch_idx(a.symbol, a.period)
        # Typical IDX retail fees: buy ~0.15%, sell ~0.25% (incl. 0.1% sales tax). 1 lot = 100 shares.
        fee_buy, fee_sell, lot = 0.0015, 0.0025, 100
    print(f"Data tersedia: {df.index[0]} -> {df.index[-1]} ({len(df)} candle)")

    start, end = to_ts(a.start, df.index), to_ts(a.end, df.index, end_of_day=True)

    if a.strategy == "dca":
        simulate_dca(df, amount=a.dca_amount, every_days=a.dca_every, fee=fee_buy,
                     lot_size=lot, start=start, end=end, dividends=a.dividends, div_tax=a.div_tax)
        return

    if a.strategy == "ema":
        p = strategy_params(fast=a.fast, slow=a.slow, rsi_max=a.rsi_max, sl_atr=a.sl_atr, tp_atr=a.tp_atr)
        data = add_indicators(df, p)
        stops = {"sl_atr": p.sl_atr, "tp_atr": p.tp_atr}
    else:
        p = trend_params(trend_len=a.trend_len, breakout_len=a.breakout_len, trail_atr=a.trail_atr)
        data = add_trend_indicators(df, p)
        stops = {"sl_atr": p.trail_atr, "trail_atr": p.trail_atr}
    print(f"Parameter: {p}")
    if a.vol_target:
        ann = 252 if a.market == "idx" else 365 * 86400 / pd.Timedelta(a.timeframe.replace("d", "D")).total_seconds()
        lr = (data["close"] / data["close"].shift()).apply(math.log)
        data["vol_ann"] = (lr ** 2).ewm(alpha=0.06, adjust=False).mean() ** 0.5 * math.sqrt(ann)
        print(f"Vol target     : {a.vol_target:.0%} per tahun (volatilitas EWMA sekarang {data['vol_ann'].iloc[-1]:.0%})")

    trades, eq, bh, exposure, received, events = simulate(
        data, fee_buy=fee_buy, fee_sell=fee_sell, cash0=a.cash, lot_size=lot, start=start, end=end,
        dividends=a.dividends, div_tax=a.div_tax, vol_target=a.vol_target, **stops)
    report_signals(trades, eq, bh, exposure, a.cash)
    if a.market == "idx":
        report_dividends(received, events, a.dividends, a.div_tax)


if __name__ == "__main__":
    main()
