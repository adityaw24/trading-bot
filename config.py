"""Settings loaded from environment variables / .env file."""
import os
from dataclasses import dataclass

from dotenv import load_dotenv

_ = load_dotenv()


def get(name: str, default: str | None = None) -> str | None:
    value = os.getenv(name)
    if value is None or value.strip() == "":
        return default
    return value.strip()


def get_float(name: str, default: float) -> float:
    value = get(name)
    return float(value if value is not None else default)


def get_int(name: str, default: int) -> int:
    value = get(name)
    return int(value) if value is not None else default


@dataclass(frozen=True)
class StrategyParams:
    fast: int = 20          # fast EMA length
    slow: int = 50          # slow EMA length
    rsi_len: int = 14
    rsi_max: float = 70.0   # skip entries when RSI is above this (overbought)
    atr_len: int = 14
    sl_atr: float = 2.0     # stop loss = entry - sl_atr * ATR
    tp_atr: float = 4.0     # take profit = entry + tp_atr * ATR


@dataclass(frozen=True)
class TrendParams:
    trend_len: int = 200     # regime filter: only long when close > EMA(trend_len)
    breakout_len: int = 20   # entry: close above highest close of previous N bars
    atr_len: int = 14
    trail_atr: float = 3.0   # trailing stop = highest high since entry - trail_atr * ATR


def trend_params(
    trend_len: int | None = None,
    breakout_len: int | None = None,
    atr_len: int | None = None,
    trail_atr: float | None = None,
) -> TrendParams:
    return TrendParams(
        trend_len=trend_len if trend_len is not None else get_int("TREND_LEN", 200),
        breakout_len=breakout_len if breakout_len is not None else get_int("BREAKOUT_LEN", 20),
        atr_len=atr_len if atr_len is not None else get_int("ATR_LEN", 14),
        trail_atr=trail_atr if trail_atr is not None else get_float("TRAIL_ATR", 3.0),
    )


def strategy_params(
    fast: int | None = None,
    slow: int | None = None,
    rsi_len: int | None = None,
    rsi_max: float | None = None,
    atr_len: int | None = None,
    sl_atr: float | None = None,
    tp_atr: float | None = None,
) -> StrategyParams:
    params = StrategyParams(
        fast=fast if fast is not None else get_int("EMA_FAST", 20),
        slow=slow if slow is not None else get_int("EMA_SLOW", 50),
        rsi_len=rsi_len if rsi_len is not None else get_int("RSI_LEN", 14),
        rsi_max=rsi_max if rsi_max is not None else get_float("RSI_MAX", 70),
        atr_len=atr_len if atr_len is not None else get_int("ATR_LEN", 14),
        sl_atr=sl_atr if sl_atr is not None else get_float("SL_ATR", 2.0),
        tp_atr=tp_atr if tp_atr is not None else get_float("TP_ATR", 4.0),
    )
    if params.fast >= params.slow:
        raise SystemExit("EMA_FAST harus lebih kecil dari EMA_SLOW")
    return params
