import argparse

import numpy as np
import pandas as pd

from backtest import to_ts
from data import fetch_crypto, fetch_idx

FEATURES = ["r1", "r2", "r3", "r5", "mom20", "mom60", "trend200", "vol20", "rsi14", "range"]
HORIZONS = (7, 30, 90)
QUANTILES = (0.10, 0.25, 0.50, 0.75, 0.90)


def features(df):
    c = df["close"]
    lr = np.log(c).diff()
    f = pd.DataFrame(index=df.index)
    f["r1"] = lr
    f["r2"] = lr.shift(1)
    f["r3"] = lr.shift(2)
    f["r5"] = np.log(c / c.shift(5))
    f["mom20"] = np.log(c / c.shift(20))
    f["mom60"] = np.log(c / c.shift(60))
    f["trend200"] = np.log(c / c.ewm(span=200, adjust=False).mean())
    f["vol20"] = lr.rolling(20).std()
    delta = c.diff()
    gain = delta.clip(lower=0).ewm(alpha=1 / 14, adjust=False).mean()
    loss = (-delta.clip(upper=0)).ewm(alpha=1 / 14, adjust=False).mean()
    f["rsi14"] = gain / (gain + loss) - 0.5
    f["range"] = np.log(df["high"] / df["low"])
    f.iloc[:200] = np.nan
    return f


def sigmoid(z):
    return 1.0 / (1.0 + np.exp(-np.clip(z, -30, 30)))


def fit_logit(X, y, l2=1.0):
    X1 = np.column_stack([np.ones(len(X)), X])
    w = np.zeros(X1.shape[1])
    reg = np.eye(len(w)) * l2
    reg[0, 0] = 0.0
    for _ in range(50):
        p = sigmoid(X1 @ w)
        grad = X1.T @ (p - y) + reg @ w
        hess = (X1 * (p * (1 - p))[:, None]).T @ X1 + reg
        step = np.linalg.solve(hess, grad)
        w -= step
        if np.abs(step).max() < 1e-8:
            break
    return w


def walk_forward(X, up, start_i, end_i, refit):
    try:
        from sklearn.ensemble import HistGradientBoostingClassifier as GB
    except ImportError:
        GB = None
        print("scikit-learn tidak terpasang: model gradient boosting dilewati (pip install scikit-learn)")
    probs = {"logistic regression": np.full(len(X), np.nan)}
    if GB:
        probs["gradient boosting"] = np.full(len(X), np.nan)
    for t0 in range(start_i, end_i, refit):
        t1 = min(t0 + refit, end_i)
        Xtr, ytr = X[: t0 - 1], up[: t0 - 1]
        mu, sd = Xtr.mean(axis=0), Xtr.std(axis=0) + 1e-12
        w = fit_logit((Xtr - mu) / sd, ytr)
        probs["logistic regression"][t0:t1] = sigmoid(w[0] + ((X[t0:t1] - mu) / sd) @ w[1:])
        if GB:
            model = GB(max_iter=150, learning_rate=0.05, max_leaf_nodes=15, l2_regularization=1.0, random_state=0)
            probs["gradient boosting"][t0:t1] = model.fit(Xtr, ytr).predict_proba(X[t0:t1])[:, 1]
    return probs


def trade_stats(pos, ret, idx, fee_buy, fee_sell):
    prev = np.concatenate([[0.0], pos[:-1]])
    cost = np.where(pos > prev, fee_buy, 0.0) + np.where(pos < prev, fee_sell, 0.0)
    eq = np.cumprod(1 + pos * ret - cost)
    years = max((idx[-1] - idx[0]).days / 365.25, 1e-9)
    dd = (eq / np.maximum.accumulate(eq) - 1).min()
    return eq[-1] - 1, eq[-1] ** (1 / years) - 1, dd, pos.mean(), int((pos > prev).sum())


def direction_report(data, start_i, end_i, refit, fee_buy, fee_sell):
    X = data[FEATURES].to_numpy()
    ret = data["y"].to_numpy()
    up = (ret > 0).astype(float)
    win = slice(start_i, end_i)
    idx = data.index[win]
    up_w, ret_w = up[win], ret[win]
    n = end_i - start_i
    base = up_w.mean()
    majority = max(base, 1 - base)

    rules = {
        "selalu beli (buy & hold)": np.ones(n),
        "momentum 1 candle": (data["r1"].to_numpy()[win] > 0).astype(float),
        "di atas EMA 200": (data["trend200"].to_numpy()[win] > 0).astype(float),
    }
    print(f"\nMelatih model walk-forward (latih ulang tiap {refit} candle)...")
    for name, p in walk_forward(X, up, start_i, end_i, refit).items():
        rules[name] = (p[win] > 0.5).astype(float)

    rows = []
    for name, pos in rules.items():
        acc = ((pos == 1) == (up_w == 1)).mean()
        z = (acc - majority) / np.sqrt(majority * (1 - majority) / n)
        total, cagr, dd, exposure, trades = trade_stats(pos, ret_w, idx, fee_buy, fee_sell)
        rows.append(dict(cara=name, akurasi=acc, z_vs_tebak=z, return_=total, per_tahun=cagr,
                         max_dd=dd, di_pasar=exposure, trade=trades))

    print(f"\n=== A. Tebak arah candle berikutnya ===")
    print(f"Periode uji      : {idx[0].date()} -> {idx[-1].date()} ({n} candle)")
    print(f"Candle naik      : {base:.1%}  (tebakan paling sederhana benar {majority:.1%})")
    print(f"Fee              : beli {fee_buy:.2%}, jual {fee_sell:.2%}; posisi masuk di open candle berikutnya")
    out = pd.DataFrame(rows).rename(columns={"return_": "return"})
    print(out.to_string(index=False, formatters={
        "akurasi": "{:.1%}".format, "z_vs_tebak": "{:+.2f}".format, "return": "{:+.1%}".format,
        "per_tahun": "{:+.1%}".format, "max_dd": "{:.1%}".format, "di_pasar": "{:.0%}".format}))
    print("z_vs_tebak: selisih akurasi dengan tebakan paling sederhana, dalam satuan simpangan baku. "
          "Di bawah +2 = tidak beda dari kebetulan.")


def vol_report(df, start_date, h, ann, market):
    close = df["close"]
    lr = np.log(close).diff()
    sq = lr ** 2
    ewma = sq.ewm(alpha=0.06, adjust=False).mean() ** 0.5
    naive = sq.rolling(20).mean() ** 0.5
    longrun = sq.expanding(20).mean() ** 0.5
    realized = sq.rolling(h).mean().shift(-h) ** 0.5
    fwd = lr.rolling(h).sum().shift(-h)
    z = (fwd / (ewma * np.sqrt(h))).to_numpy()

    start_i = max(int(df.index.searchsorted(start_date)), 60)
    end_i = len(df) - h
    if end_i - start_i < 50:
        print("\nData terlalu sedikit untuk uji volatilitas.")
        return
    win = slice(start_i, end_i)
    real = realized.to_numpy()[win]
    print(f"\n=== B. Tebak volatilitas {h} candle ke depan ===")
    print(f"Periode uji      : {df.index[start_i].date()} -> {df.index[end_i - 1].date()} ({end_i - start_i} candle)")
    rows = []
    base_err = None
    for name, s in [("20 candle terakhir", naive), ("EWMA (0,94)", ewma), ("rata-rata jangka panjang", longrun)]:
        pred = s.to_numpy()[win]
        mae = np.nanmean(np.abs(pred - real))
        base_err = base_err or mae
        rows.append(dict(model=name, galat_rata2=mae * np.sqrt(ann), vs_20_candle=mae / base_err - 1,
                         korelasi=pd.Series(pred).corr(pd.Series(real))))
    print(pd.DataFrame(rows).to_string(index=False, formatters={
        "galat_rata2": "{:.1%}".format, "vs_20_candle": "{:+.0%}".format, "korelasi": "{:.2f}".format}))
    print("galat_rata2 dalam volatilitas tahunan. Negatif di vs_20_candle = lebih akurat.")

    sig = (ewma * np.sqrt(h)).to_numpy()
    fwd_v = fwd.to_numpy()
    hits = {"normal 80%": [], "normal 50%": [], "historis 80%": [], "historis 50%": []}
    for t in range(start_i, end_i):
        past = z[: t - h + 1]
        past = past[np.isfinite(past)]
        if len(past) < 100 or not np.isfinite(fwd_v[t]):
            continue
        q10, q25, q75, q90 = np.quantile(past, [0.10, 0.25, 0.75, 0.90])
        r, s = fwd_v[t], sig[t]
        hits["normal 80%"].append(-1.2816 * s <= r <= 1.2816 * s)
        hits["normal 50%"].append(-0.6745 * s <= r <= 0.6745 * s)
        hits["historis 80%"].append(q10 * s <= r <= q90 * s)
        hits["historis 50%"].append(q25 * s <= r <= q75 * s)
    print(f"\nRentang harga {h} candle ke depan: seberapa sering harga benar-benar jatuh di dalam rentang")
    for name, v in hits.items():
        if v:
            print(f"  {name:<14}: {np.mean(v):.1%}  (target {name.split()[-1]})")

    unit = "hari bursa" if market == "idx" else "candle"
    last_close, last_sig = close.iloc[-1], ewma.iloc[-1]
    print(f"\n=== C. Rentang harga dari sekarang ({df.index[-1].date()}, harga {last_close:,.0f}) ===")
    print(f"Volatilitas EWMA : {last_sig * np.sqrt(ann):.1%} per tahun")
    rows = []
    for H in HORIZONS:
        zh = (lr.rolling(H).sum().shift(-H) / (ewma * np.sqrt(H))).dropna().to_numpy()
        s = last_sig * np.sqrt(H)
        row = {"horizon": f"{H} {unit}"}
        for q in QUANTILES:
            row[f"p{int(q * 100)}"] = last_close * np.exp(s * np.quantile(zh, q))
        row["turun>20%"] = (zh < np.log(0.8) / s).mean()
        row["naik>20%"] = (zh > np.log(1.2) / s).mean()
        rows.append(row)
    fmt = {f"p{int(q * 100)}": "{:,.0f}".format for q in QUANTILES}
    fmt.update({"turun>20%": "{:.0%}".format, "naik>20%": "{:.0%}".format})
    print(pd.DataFrame(rows).to_string(index=False, formatters=fmt))
    print("p10..p90: 80% kemungkinan harga ada di antara p10 dan p90, 50% di antara p25 dan p75 "
          "(dari volatilitas sekarang + pola return historis). Ini rentang, bukan arah.")


def main():
    ap = argparse.ArgumentParser(description="Uji forecast arah dan volatilitas (walk-forward, jujur)")
    ap.add_argument("market", choices=["crypto", "idx"])
    ap.add_argument("--symbol", required=True)
    ap.add_argument("--exchange", default="indodax")
    ap.add_argument("--timeframe", default="1d")
    ap.add_argument("--bars", type=int, default=3500)
    ap.add_argument("--period", default="10y")
    ap.add_argument("--start", help="YYYY-MM-DD, awal periode uji (default: setelah --train-min candle)")
    ap.add_argument("--train-min", type=int, default=750, help="minimal candle untuk latihan pertama")
    ap.add_argument("--refit", type=int, default=20, help="latih ulang model tiap N candle")
    ap.add_argument("--horizon", type=int, default=20, help="horizon uji volatilitas (candle)")
    ap.add_argument("--fee", type=float, help="crypto: fee per sisi (default 0.003)")
    a = ap.parse_args()

    if a.market == "crypto":
        df = fetch_crypto(a.exchange, a.symbol, a.timeframe, a.bars)
        fee_buy = fee_sell = a.fee if a.fee is not None else 0.003
        ann = 365 if a.timeframe == "1d" else 365 * 86400 / (pd.Timedelta(a.timeframe).total_seconds())
    else:
        df = fetch_idx(a.symbol, a.period)
        fee_buy, fee_sell, ann = 0.0015, 0.0025, 252
    df = df[["open", "high", "low", "close", "volume"]]
    print(f"Data: {a.symbol} {df.index[0].date()} -> {df.index[-1].date()} ({len(df)} candle)")

    f = features(df)
    y = df["open"].shift(-2) / df["open"].shift(-1) - 1
    data = f.join(y.rename("y")).dropna(subset=FEATURES)
    end_i = len(data) - 2
    start_i = a.train_min
    if a.start:
        start_i = max(start_i, int(data.index.searchsorted(to_ts(a.start, data.index))))
    if end_i - start_i < 50:
        raise SystemExit("Data terlalu sedikit: kurangi --train-min, atau tambah --bars / --period.")

    direction_report(data, start_i, end_i, a.refit, fee_buy, fee_sell)
    vol_report(df, data.index[start_i], a.horizon, ann, a.market)


if __name__ == "__main__":
    main()
