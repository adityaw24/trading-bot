package tradingbot

import "math"

// Same strategy as ../strategy.py (EMA crossover + RSI filter, ATR stop/target),
// so Python backtest results apply to this bot. Keep both in sync.

type StrategyParams struct {
	Fast, Slow     int     // EMA lengths
	RSILen, ATRLen int
	RSIMax         float64 // skip entries when RSI >= this
	SLATR, TPATR   float64 // stop = entry - SLATR*ATR, target = entry + TPATR*ATR
}

type Candle struct {
	Time                           int64 // open time, unix ms
	Open, High, Low, Close, Volume float64
}

type TrendParams struct {
	TrendLen    int     // regime filter: only long when close > EMA(TrendLen)
	BreakoutLen int     // entry: close above highest close of previous N bars
	ATRLen      int
	TrailATR    float64 // trailing stop = highest high since entry - TrailATR * ATR
}

type Bar struct {
	Candle
	EMAFast, EMASlow, EMATrend, RSI, ATR float64
	Entry, Exit                          bool
}

// AnalyzeTrend matches add_trend_indicators in ../strategy.py.
//
//	entry: close > EMA(TrendLen) AND close > highest close of the previous BreakoutLen bars
//	exit:  close < EMA(TrendLen)   (plus the ATR trailing stop, handled by the bot)
func AnalyzeTrend(cs []Candle, p TrendParams) []Bar {
	n := len(cs)
	closes := make([]float64, n)
	tr := make([]float64, n)
	for i, c := range cs {
		closes[i] = c.Close
		if i == 0 {
			tr[i] = c.High - c.Low
			continue
		}
		pc := cs[i-1].Close
		tr[i] = math.Max(c.High-c.Low, math.Max(math.Abs(c.High-pc), math.Abs(c.Low-pc)))
	}
	emaT := ema(closes, p.TrendLen)
	atr := wilder(tr, p.ATRLen, 0)

	bars := make([]Bar, n)
	for i, c := range cs {
		bars[i] = Bar{Candle: c, EMATrend: emaT[i], ATR: atr[i], RSI: math.NaN()}
		if i < p.TrendLen { // warm-up
			continue
		}
		bars[i].Exit = c.Close < emaT[i]
		if i >= p.BreakoutLen {
			priorHigh := closes[i-p.BreakoutLen]
			for j := i - p.BreakoutLen + 1; j < i; j++ {
				priorHigh = math.Max(priorHigh, closes[j])
			}
			bars[i].Entry = c.Close > emaT[i] && c.Close > priorHigh
		}
	}
	return bars
}

// ema matches pandas ewm(span=n, adjust=False): y0 = x0, y = a*x + (1-a)*y_prev.
func ema(xs []float64, span int) []float64 {
	out := make([]float64, len(xs))
	if len(xs) == 0 {
		return out
	}
	a := 2.0 / float64(span+1)
	out[0] = xs[0]
	for i := 1; i < len(xs); i++ {
		out[i] = a*xs[i] + (1-a)*out[i-1]
	}
	return out
}

// wilder matches pandas ewm(alpha=1/n, adjust=False) starting at index `start`
// (values before start are NaN).
func wilder(xs []float64, n, start int) []float64 {
	out := make([]float64, len(xs))
	for i := range out {
		out[i] = math.NaN()
	}
	if start >= len(xs) {
		return out
	}
	a := 1.0 / float64(n)
	out[start] = xs[start]
	for i := start + 1; i < len(xs); i++ {
		out[i] = a*xs[i] + (1-a)*out[i-1]
	}
	return out
}

// Analyze computes indicators and signals for CLOSED candles (oldest first).
// A signal on bar i should be executed after bar i closes.
func Analyze(cs []Candle, p StrategyParams) []Bar {
	n := len(cs)
	closes := make([]float64, n)
	gains := make([]float64, n)
	losses := make([]float64, n)
	tr := make([]float64, n)
	for i, c := range cs {
		closes[i] = c.Close
		if i == 0 {
			tr[i] = c.High - c.Low
			continue
		}
		d := c.Close - cs[i-1].Close
		gains[i] = math.Max(d, 0)
		losses[i] = math.Max(-d, 0)
		pc := cs[i-1].Close
		tr[i] = math.Max(c.High-c.Low, math.Max(math.Abs(c.High-pc), math.Abs(c.Low-pc)))
	}

	emaF, emaS := ema(closes, p.Fast), ema(closes, p.Slow)
	avgGain, avgLoss := wilder(gains, p.RSILen, 1), wilder(losses, p.RSILen, 1)
	atr := wilder(tr, p.ATRLen, 0)

	bars := make([]Bar, n)
	prevAbove := false
	for i, c := range cs {
		rsi := 100 - 100/(1+avgGain[i]/avgLoss[i]) // avgLoss=0 -> +Inf -> 100; NaN stays NaN
		above := emaF[i] > emaS[i]
		crossUp := above && !prevAbove
		crossDown := !above && prevAbove
		prevAbove = above

		bars[i] = Bar{Candle: c, EMAFast: emaF[i], EMASlow: emaS[i], RSI: rsi, ATR: atr[i]}
		if i >= p.Slow { // warm-up: EMAs not reliable before this
			bars[i].Entry = crossUp && rsi < p.RSIMax // NaN comparison is false
			bars[i].Exit = crossDown
		}
	}
	return bars
}
