"""Settings loaded from environment variables / .env file."""
import os
from dataclasses import dataclass

from dotenv import load_dotenv

load_dotenv()


def get(name, default=None):
    value = os.getenv(name)
    if value is None or value.strip() == "":
        return default
    return value.strip()


def get_float(name, default):
    return float(get(name, default))


def get_int(name, default):
    return int(get(name, default))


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


def trend_params(**overrides):
    params = dict(
        trend_len=get_int("TREND_LEN", 200),
        breakout_len=get_int("BREAKOUT_LEN", 20),
        atr_len=get_int("ATR_LEN", 14),
        trail_atr=get_float("TRAIL_ATR", 3.0),
    )
    params.update({k: v for k, v in overrides.items() if v is not None})
    return TrendParams(**params)


def strategy_params(**overrides):
    params = dict(
        fast=get_int("EMA_FAST", 20),
        slow=get_int("EMA_SLOW", 50),
        rsi_len=get_int("RSI_LEN", 14),
        rsi_max=get_float("RSI_MAX", 70),
        atr_len=get_int("ATR_LEN", 14),
        sl_atr=get_float("SL_ATR", 2.0),
        tp_atr=get_float("TP_ATR", 4.0),
    )
    params.update({k: v for k, v in overrides.items() if v is not None})
    if params["fast"] >= params["slow"]:
        raise SystemExit("EMA_FAST harus lebih kecil dari EMA_SLOW")
    return StrategyParams(**params)
