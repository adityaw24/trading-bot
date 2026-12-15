"""Market data: crypto via ccxt, Indonesian stocks (IDX) via yfinance."""
import time

import pandas as pd

COLUMNS = ["open", "high", "low", "close", "volume"]


def make_exchange(exchange_id: str, api_key=None, secret=None):
    import ccxt

    if not hasattr(ccxt, exchange_id):
        raise SystemExit(f"Exchange '{exchange_id}' tidak dikenal ccxt")
    config = {"enableRateLimit": True}
    if api_key and secret:
        config.update(apiKey=api_key, secret=secret)
    return getattr(ccxt, exchange_id)(config)


_public_exchanges = {}


def fetch_crypto(exchange_id: str, symbol: str, timeframe: str = "4h", bars: int = 500) -> pd.DataFrame:
    """Fetch the last `bars` CLOSED candles."""
    if exchange_id not in _public_exchanges:  # reuse instance so markets load only once
        _public_exchanges[exchange_id] = make_exchange(exchange_id)
    ex = _public_exchanges[exchange_id]
    if not ex.has.get("fetchOHLCV"):
        raise SystemExit(
            f"{exchange_id} tidak menyediakan data candle via ccxt. "
            "Set DATA_EXCHANGE ke exchange lain (mis. binance / tokocrypto) untuk data sinyal."
        )
    tf_ms = ex.parse_timeframe(timeframe) * 1000
    now = ex.milliseconds()
    since = now - (bars + 2) * tf_ms
    rows = []
    import ccxt

    while True:
        try:
            batch = ex.fetch_ohlcv(symbol, timeframe, since=since, limit=1000)
        except ccxt.NetworkError as e:
            raise SystemExit(
                f"Tidak bisa terhubung ke {exchange_id}: {type(e).__name__}. "
                "Cek internet, atau exchange ini mungkin diblokir di jaringan Anda. "
                "Coba exchange lain, mis. --exchange bitstamp --symbol BTC/USD"
            ) from None
        except ccxt.BadSymbol:
            raise SystemExit(f"Pair {symbol} tidak ada di {exchange_id}") from None
        if not batch:
            break
        rows.extend(batch)
        last_ts = batch[-1][0]
        if last_ts < since or last_ts + tf_ms >= now:
            break
        since = last_ts + tf_ms
        time.sleep(ex.rateLimit / 1000)

    if not rows:
        raise SystemExit(f"Tidak ada data untuk {symbol} di {exchange_id}")
    df = pd.DataFrame(rows, columns=["ts"] + COLUMNS).drop_duplicates("ts").sort_values("ts")
    df = df[df["ts"] + tf_ms <= now]  # drop the candle that is still forming
    df.index = pd.to_datetime(df.pop("ts"), unit="ms", utc=True)
    return df.astype(float).tail(bars)


def fetch_idx(symbol: str, period: str = "5y", interval: str = "1d") -> pd.DataFrame:
    """symbol in Yahoo format, e.g. BBCA.JK"""
    import yfinance as yf

    if not symbol.upper().endswith(".JK"):
        symbol = symbol.upper() + ".JK"
    df = yf.Ticker(symbol).history(period=period, interval=interval, auto_adjust=False)
    if df.empty:
        raise ValueError(f"Tidak ada data untuk {symbol}")
    df = df.rename(columns=str.lower)
    if "dividends" not in df.columns:
        df["dividends"] = 0.0
    df = df[COLUMNS + ["dividends"]].dropna(subset=COLUMNS)
    traded = df["volume"] > 0
    df["dividends"] = df["dividends"].fillna(0.0).groupby(traded[::-1].cumsum()[::-1]).transform("sum")
    df = df[traded]  # drop suspended / no-trade days
    return df.astype(float)
