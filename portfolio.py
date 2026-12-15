"""Portfolio backtest for IDX stocks: capital split equally across many stocks, dividends included.

  python portfolio.py --strategy bh --dividends cash
  python portfolio.py --strategy trend --dividends reinvest
  python portfolio.py --strategy dca --dca-amount 2000000 --dca-every 30 --dividends cash
  python portfolio.py --symbols BBCA,BBRI,TLKM --strategy trend --start 2018-01-01

Default list: big LQ45 names that were already large around 2016, so the test is not
only made of today's winners (survivorship bias). Losers like UNVR, GGRM, SMGR are in on purpose.
"""
import argparse
import math

import pandas as pd

from backtest import buy_hold_series, max_drawdown, simulate, to_ts, years_between
from config import trend_params
from data import fetch_idx
from strategy import add_trend_indicators

DEFAULT_SYMBOLS = ["BBCA", "BBRI", "BMRI", "BBNI", "TLKM", "ASII", "UNVR", "ICBP", "INDF", "KLBF",
                   "UNTR", "PGAS", "SMGR", "GGRM", "HMSP", "JSMR", "ADRO", "PTBA", "CPIN", "INTP"]
FEE_BUY, FEE_SELL, LOT = 0.0015, 0.0025, 100


def in_window(df, start, end):
    mask = pd.Series(True, index=df.index)
    if start is not None:
        mask &= df.index >= start
    if end is not None:
        mask &= df.index < end
    return df[mask]


def fetch_all(symbols, period):
    frames = {}
    for s in symbols:
        try:
            frames[s] = fetch_idx(s, period)
            print(f"  {s:<5} {frames[s].index[0].date()} -> {frames[s].index[-1].date()} ({len(frames[s])} candle)")
        except Exception as e:
            print(f"  {s:<5} dilewati: {e}")
    if not frames:
        raise SystemExit("Tidak ada data saham sama sekali.")
    return frames


def ihsg_return(period, start, end):
    try:
        import yfinance as yf
        df = yf.Ticker("^JKSE").history(period=period, auto_adjust=False).rename(columns=str.lower)
        df = in_window(df, start, end)
        return df["close"].iloc[-1] / df["close"].iloc[0] - 1
    except Exception:
        return None


def combine(curves, fill):
    panel = pd.concat(curves, axis=1, sort=True).ffill()
    for col, value in fill.items():
        panel[col] = panel[col].fillna(value)
    return panel.sum(axis=1)


def buy_hold_portfolio(frames, start, end, cash0, dividends, div_tax):
    slot = cash0 / len(frames)
    curves, per_stock = {}, {}
    for s, df in frames.items():
        w = in_window(df, start, end)
        if len(w) < 2:
            continue
        units = buy_hold_series(list(w.itertuples()), dividends, div_tax)
        curves[s] = slot * (1 - FEE_BUY) * units
        per_stock[s] = units.iloc[-1] - 1
    return combine(curves, {s: slot for s in curves}), per_stock


def trend_portfolio(frames, start, end, cash0, dividends, div_tax, p):
    slot = cash0 / len(frames)
    curves, rows = {}, []
    for s, df in frames.items():
        try:
            data = add_trend_indicators(df, p)
            trades, eq, bh, exposure, received, events = simulate(
                data, fee_buy=FEE_BUY, fee_sell=FEE_SELL, cash0=slot, lot_size=LOT,
                sl_atr=p.trail_atr, trail_atr=p.trail_atr, start=start, end=end,
                dividends=dividends, div_tax=div_tax)
        except SystemExit as e:
            print(f"  {s:<5} dilewati: {e}")
            continue
        curves[s] = eq
        rows.append(dict(saham=s, strategi=eq.iloc[-1] / slot - 1, buy_hold=bh.iloc[-1] / bh.iloc[0] - 1,
                         max_dd=max_drawdown(eq), trade=len(trades),
                         di_pasar=exposure, dividen=sum(r["diterima"] for r in received),
                         div_diterima=f"{len(received)}/{len(events)}"))
    return combine(curves, {s: slot for s in curves}), rows


def dca_portfolio(frames, start, end, amount, every_days, dividends, div_tax):
    syms = list(frames)
    opens = pd.DataFrame({s: in_window(f, start, end)["open"] for s, f in frames.items()}).sort_index()
    closes = pd.DataFrame({s: in_window(f, start, end)["close"] for s, f in frames.items()}).sort_index().ffill()
    divs = pd.DataFrame({s: in_window(f, start, end)["dividends"] for s, f in frames.items()}).sort_index().fillna(0.0)
    dates = opens.index
    step = pd.Timedelta(days=every_days)
    next_buy = dates[0]
    qty = dict.fromkeys(syms, 0.0)
    budget = dict.fromkeys(syms, 0.0)
    spent = dict.fromkeys(syms, 0.0)
    received = dict.fromkeys(syms, 0.0)
    invested = div_cash = 0.0
    buys = 0
    curve, worst = {}, 0.0

    for t in dates:
        for s in syms:
            d = divs.at[t, s]
            if d > 0 and qty[s] > 0 and dividends != "none":
                amt = qty[s] * d * (1 - div_tax)
                received[s] += amt
                if dividends == "reinvest":
                    budget[s] += amt
                else:
                    div_cash += amt
        if t >= next_buy:
            for s in syms:
                budget[s] += amount / len(syms)
            invested += amount
            buys += 1
            while next_buy <= t:
                next_buy += step
        for s in syms:
            o = opens.at[t, s]
            if budget[s] > 0 and o == o and o > 0:
                q = math.floor(budget[s] / (o * (1 + FEE_BUY)) / LOT) * LOT
                if q > 0:
                    cost = q * o * (1 + FEE_BUY)
                    qty[s] += q
                    budget[s] -= cost
                    spent[s] += cost
        holdings = sum(qty[s] * closes.at[t, s] for s in syms if qty[s] > 0)
        value = holdings + sum(budget.values()) + div_cash
        curve[t] = value
        if invested:
            worst = min(worst, value / invested - 1)

    last = dates[-1]
    rows = []
    for s in syms:
        value_s = qty[s] * closes.at[last, s] if qty[s] > 0 else 0.0
        rows.append(dict(saham=s, disetor=spent[s], nilai=value_s, untung_harga=value_s - spent[s],
                         dividen=received[s], lembar=qty[s]))
    return pd.Series(curve), invested, buys, worst, rows


def main():
    ap = argparse.ArgumentParser(description="Backtest portofolio saham IDX (bobot sama)")
    ap.add_argument("--symbols", help="pisah koma, mis. BBCA,BBRI,TLKM (default: 20 saham besar LQ45)")
    ap.add_argument("--strategy", choices=["bh", "trend", "dca"], default="bh")
    ap.add_argument("--period", default="10y")
    ap.add_argument("--start", help="YYYY-MM-DD")
    ap.add_argument("--end", help="YYYY-MM-DD (inklusif)")
    ap.add_argument("--cash", type=float, default=100_000_000, help="bh/trend: modal total")
    ap.add_argument("--dca-amount", type=float, default=2_000_000, help="dca: nominal tiap beli (dibagi rata)")
    ap.add_argument("--dca-every", type=int, default=30)
    ap.add_argument("--dividends", choices=["none", "cash", "reinvest"], default="cash")
    ap.add_argument("--div-tax", type=float, default=0.10)
    ap.add_argument("--trend-len", type=int)
    ap.add_argument("--breakout-len", type=int)
    ap.add_argument("--trail-atr", type=float)
    a = ap.parse_args()

    symbols = [s.strip().upper() for s in a.symbols.split(",")] if a.symbols else DEFAULT_SYMBOLS
    print(f"Ambil data {len(symbols)} saham (Yahoo, {a.period})...")
    frames = fetch_all(symbols, a.period)
    ref = next(iter(frames.values())).index
    start, end = to_ts(a.start, ref), to_ts(a.end, ref, end_of_day=True)
    how = {"none": "tidak dihitung", "cash": "disimpan sebagai kas", "reinvest": "diikutkan trading"}[a.dividends]
    print(f"\nSaham          : {len(frames)} ({', '.join(frames)}), bobot sama")
    print(f"Dividen        : {how}, pajak {a.div_tax:.0%}")
    print(f"Fee            : beli {FEE_BUY:.2%}, jual {FEE_SELL:.2%}, lot {LOT} lembar")

    ihsg = ihsg_return(a.period, start, end)

    if a.strategy == "dca":
        curve, invested, buys, worst, rows = dca_portfolio(frames, start, end, a.dca_amount, a.dca_every,
                                                           a.dividends, a.div_tax)
        final = curve.iloc[-1]
        lump_units, _ = buy_hold_portfolio(frames, start, end, invested, a.dividends, a.div_tax)
        yrs = years_between(curve.index[0], curve.index[-1])
        print(f"\nPeriode        : {curve.index[0].date()} -> {curve.index[-1].date()} ({yrs:.1f} tahun)")
        print(f"Beli tiap      : {a.dca_every} hari x {a.dca_amount:,.0f}  ({buys} kali, dibagi {len(frames)} saham)")
        print(f"Total disetor  : {invested:,.0f}")
        print(f"Nilai akhir    : {final:,.0f}")
        print(f"Return DCA     : {final / invested - 1:+.2%}")
        print(f"Titik terburuk : {worst:+.2%}")
        print(f"Lump sum awal  : {lump_units.iloc[-1]:,.0f}  ({lump_units.iloc[-1] / invested - 1:+.2%})")
        if ihsg is not None:
            print(f"IHSG           : {ihsg:+.2%} (harga saja, tanpa dividen)")
        print("\nPer saham:")
        df = pd.DataFrame(rows).sort_values("untung_harga", ascending=False)
        df["total"] = df["untung_harga"] + df["dividen"]
        print(df.to_string(index=False, formatters={c: "{:,.0f}".format for c in
                                                    ["disetor", "nilai", "untung_harga", "dividen", "total", "lembar"]}))
        print(f"\nTotal dividen  : {df['dividen'].sum():,.0f}")
        return

    bh_curve, bh_per = buy_hold_portfolio(frames, start, end, a.cash, a.dividends, a.div_tax)
    if a.strategy == "trend":
        p = trend_params(trend_len=a.trend_len, breakout_len=a.breakout_len, trail_atr=a.trail_atr)
        print(f"Parameter      : {p}")
        curve, rows = trend_portfolio(frames, start, end, a.cash, a.dividends, a.div_tax, p)
    else:
        curve, rows = bh_curve, [dict(saham=s, buy_hold=r) for s, r in bh_per.items()]

    curve = curve[curve.index >= bh_curve.index[0]]
    yrs = years_between(curve.index[0], curve.index[-1])
    final, bh_final = curve.iloc[-1], bh_curve.iloc[-1]
    print(f"\nPeriode        : {curve.index[0].date()} -> {curve.index[-1].date()} ({yrs:.1f} tahun)")
    print(f"Modal awal     : {a.cash:,.0f}")
    print(f"Modal akhir    : {final:,.0f}")
    label = "Return trend" if a.strategy == "trend" else "Return B&H"
    print(f"{label:<15}: {final / a.cash - 1:+.2%}   (per tahun {(final / a.cash) ** (1 / yrs) - 1:+.2%})")
    if a.strategy == "trend":
        print(f"Buy & hold     : {bh_final / a.cash - 1:+.2%}   (per tahun {(bh_final / a.cash) ** (1 / yrs) - 1:+.2%})")
    print(f"Max drawdown   : {max_drawdown(curve):.2%}" +
          (f"   (buy & hold {max_drawdown(bh_curve):.2%})" if a.strategy == "trend" else ""))
    if ihsg is not None:
        print(f"IHSG           : {ihsg:+.2%} (harga saja, tanpa dividen)")

    print("\nPer saham:")
    df = pd.DataFrame(rows)
    df = df.sort_values("strategi" if "strategi" in df else "buy_hold", ascending=False)
    pct_cols = [c for c in ["strategi", "buy_hold", "max_dd", "di_pasar"] if c in df]
    fmt = {c: "{:+.1%}".format for c in pct_cols}
    fmt.update({"dividen": "{:,.0f}".format} if "dividen" in df else {})
    print(df.to_string(index=False, formatters=fmt))
    if a.strategy == "trend":
        beat = (df["strategi"] > df["buy_hold"]).sum()
        print(f"\nTrend menang vs buy & hold di {beat} dari {len(df)} saham. Total dividen diterima: {df['dividen'].sum():,.0f}")


if __name__ == "__main__":
    main()
