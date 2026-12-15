"""Strategies. All are long-only (spot crypto / IDX stocks, no retail shorting).

Signals are computed on CLOSED candles only. A signal on candle i is meant to be
executed at the open of candle i+1, so there is no look-ahead.

- add_indicators:        EMA crossover + RSI filter, fixed ATR stop/target (current Go bot)
- add_trend_indicators:  EMA regime filter + breakout entry, exit via trailing stop or regime break
"""
import pandas as pd

from config import StrategyParams, TrendParams


def atr(df: pd.DataFrame, length: int) -> pd.Series:
    """Average True Range, Wilder smoothing."""
    prev_close = df["close"].shift()
    true_range = pd.concat(
        [df["high"] - df["low"], (df["high"] - prev_close).abs(), (df["low"] - prev_close).abs()],
        axis=1,
    ).max(axis=1)
    return true_range.ewm(alpha=1 / length, adjust=False).mean()


def add_indicators(df: pd.DataFrame, p: StrategyParams) -> pd.DataFrame:
    """df needs columns: open, high, low, close, volume. Returns a copy with indicators + signals."""
    df = df.copy()
    close = df["close"]

    df["ema_fast"] = close.ewm(span=p.fast, adjust=False).mean()
    df["ema_slow"] = close.ewm(span=p.slow, adjust=False).mean()

    # RSI (Wilder smoothing)
    delta = close.diff()
    gain = delta.clip(lower=0).ewm(alpha=1 / p.rsi_len, adjust=False).mean()
    loss = (-delta.clip(upper=0)).ewm(alpha=1 / p.rsi_len, adjust=False).mean()
    df["rsi"] = 100 - 100 / (1 + gain / loss)

    df["atr"] = atr(df, p.atr_len)

    above = df["ema_fast"] > df["ema_slow"]
    prev_above = above.shift(1, fill_value=False).astype(bool)
    cross_up = above & ~prev_above
    cross_down = ~above & prev_above

    df["entry"] = cross_up & (df["rsi"] < p.rsi_max)
    df["exit"] = cross_down

    # Ignore warm-up period where EMAs are not reliable yet
    warmup = df.index[: p.slow]
    df.loc[warmup, "entry"] = False
    df.loc[warmup, "exit"] = False
    return df


def stop_and_target(entry_price: float, atr_value: float, p: StrategyParams):
    return entry_price - p.sl_atr * atr_value, entry_price + p.tp_atr * atr_value


def add_trend_indicators(df: pd.DataFrame, p: TrendParams) -> pd.DataFrame:
    """Trend following without a profit target, so winners can run.

    entry: close > EMA(trend_len) AND close > highest close of the previous breakout_len bars
    exit:  close < EMA(trend_len)  (plus an ATR trailing stop handled by the simulator)
    """
    df = df.copy()
    close = df["close"]
    df["ema_trend"] = close.ewm(span=p.trend_len, adjust=False).mean()
    df["atr"] = atr(df, p.atr_len)
    prior_high = close.shift(1).rolling(p.breakout_len).max()

    df["entry"] = (close > df["ema_trend"]) & (close > prior_high)
    df["exit"] = close < df["ema_trend"]

    warmup = df.index[: p.trend_len]
    df.loc[warmup, "entry"] = False
    df.loc[warmup, "exit"] = False
    return df
