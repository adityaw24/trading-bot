package tradingbot

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
)

const (
	ewmaLambda       = 0.94
	forecastYears    = 10
	coverageHorizon  = 30
	coverageMinZ     = 250
	maxForecastDays  = 365
	maxForecastChart = 2000
)

type ForecastBand struct {
	Time int64   `json:"time"`
	P10  float64 `json:"p10"`
	P25  float64 `json:"p25"`
	P50  float64 `json:"p50"`
	P75  float64 `json:"p75"`
	P90  float64 `json:"p90"`
}

type ForecastHorizon struct {
	Days   int     `json:"days"`
	P10    float64 `json:"p10"`
	P25    float64 `json:"p25"`
	P50    float64 `json:"p50"`
	P75    float64 `json:"p75"`
	P90    float64 `json:"p90"`
	Down10 float64 `json:"down10"`
	Down20 float64 `json:"down20"`
	Up10   float64 `json:"up10"`
	Up20   float64 `json:"up20"`
}

type ForecastResult struct {
	Market         string            `json:"market"`
	Symbol         string            `json:"symbol"`
	PriceDecimals  int               `json:"priceDecimals"`
	TrendLen       int               `json:"trendLen"`
	Last           int64             `json:"last"`
	Price          float64           `json:"price"`
	Vol            float64           `json:"vol"`
	VolAvg         float64           `json:"volAvg"`
	VolPercentile  float64           `json:"volPercentile"`
	PeriodsPerYear int               `json:"periodsPerYear"`
	FirstAvailable int64             `json:"firstAvailable"`
	Samples        int               `json:"samples"`
	Candles        []ChartCandle     `json:"candles"`
	VolHistory     []EquityPoint     `json:"volHistory"`
	Bands          []ForecastBand    `json:"bands"`
	Horizons       []ForecastHorizon `json:"horizons"`
	CoverageDays   int               `json:"coverageDays"`
	CoverageN      int               `json:"coverageN"`
	Coverage80     float64           `json:"coverage80"`
	Coverage50     float64           `json:"coverage50"`
}

func (m *Manager) Forecast(ctx context.Context, market, symbol string, horizons []int, history int) (*ForecastResult, error) {
	if market == "" {
		market = "crypto"
	}
	if market != "crypto" && market != "idx" {
		return nil, errors.New("pasar harus crypto atau idx")
	}
	if len(horizons) == 0 {
		horizons = []int{7, 30, 90}
	}
	maxH := 0
	for _, h := range horizons {
		if h < 1 || h > maxForecastDays {
			return nil, fmt.Errorf("horizon harus 1–%d candle", maxForecastDays)
		}
		maxH = max(maxH, h)
	}
	if history <= 0 {
		history = 365
	}
	history = min(history, maxForecastChart)

	cfg, err := LoadConfig(m.opts.EnvPath, map[string]string{"STRATEGY": "trend", "TRADING_MODE": "paper"})
	if err != nil {
		return nil, err
	}
	now := time.Now()
	res := &ForecastResult{Market: market, TrendLen: cfg.Trend.TrendLen}
	var cs []Candle
	if market == "idx" {
		if res.Symbol, err = NormalizeStockSymbol(symbol); err != nil {
			return nil, err
		}
		stock, err := FetchStock(ctx, res.Symbol, now.AddDate(-forecastYears, 0, 0), now)
		if err != nil {
			return nil, err
		}
		for _, b := range stock {
			cs = append(cs, Candle{Time: b.Time, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume})
		}
		res.PeriodsPerYear = 252
	} else {
		res.Symbol, res.PriceDecimals, res.PeriodsPerYear = cfg.Symbol, cfg.PriceDecimals, 365
		tf := int64(24 * time.Hour / time.Millisecond)
		m.candleMu.Lock()
		ex, ok := m.candleEx[cfg.DataExchange]
		if !ok {
			if ex, err = NewExchange(cfg.DataExchange, "", ""); err != nil {
				m.candleMu.Unlock()
				return nil, err
			}
			m.candleEx[cfg.DataExchange] = ex
		}
		cs, err = fetchHistory(ex, cfg.DataSymbol, tf, "1d", now.AddDate(-forecastYears, 0, 0).UnixMilli(), now.UnixMilli())
		m.candleMu.Unlock()
		if err != nil {
			return nil, err
		}
	}
	n := len(cs)
	if n < 300 {
		return nil, fmt.Errorf("data terlalu sedikit (%d candle, minimal 300)", n)
	}

	lr := make([]float64, n)
	prefix := make([]float64, n)
	sig := make([]float64, n)
	var v, sumSq float64
	for i := 1; i < n; i++ {
		lr[i] = math.Log(cs[i].Close / cs[i-1].Close)
		prefix[i] = prefix[i-1] + lr[i]
		sq := lr[i] * lr[i]
		sumSq += sq
		if i == 1 {
			v = sq
		} else {
			v = ewmaLambda*v + (1-ewmaLambda)*sq
		}
		sig[i] = math.Sqrt(v)
	}
	ann := math.Sqrt(float64(res.PeriodsPerYear))
	last := cs[n-1]
	sigLast := sig[n-1]
	if sigLast <= 0 {
		return nil, errors.New("volatilitas nol, data tidak bisa dipakai")
	}
	res.Last, res.Price = last.Time, last.Close
	res.Vol = sigLast * ann
	res.VolAvg = math.Sqrt(sumSq/float64(n-1)) * ann
	below, total := 0, 0
	for i := 20; i < n; i++ {
		total++
		if sig[i] <= sigLast {
			below++
		}
	}
	res.VolPercentile = float64(below) / float64(total)
	res.FirstAvailable = cs[0].Time

	zFor := func(h int) []float64 {
		out := make([]float64, 0, n)
		for j := 1; j+h < n; j++ {
			if sig[j] > 0 {
				out = append(out, (prefix[j+h]-prefix[j])/(sig[j]*math.Sqrt(float64(h))))
			}
		}
		sort.Float64s(out)
		return out
	}

	step := func(t int64) int64 {
		day := int64(24 * time.Hour / time.Millisecond)
		t += day
		if market == "idx" {
			for wd := time.UnixMilli(t).In(wib).Weekday(); wd == time.Saturday || wd == time.Sunday; wd = time.UnixMilli(t).In(wib).Weekday() {
				t += day
			}
		}
		return t
	}

	p := last.Close
	res.Bands = append(res.Bands, ForecastBand{last.Time, p, p, p, p, p})
	t := last.Time
	wanted := map[int]bool{}
	for _, h := range horizons {
		wanted[h] = true
	}
	for d := 1; d <= maxH; d++ {
		t = step(t)
		z := zFor(d)
		if len(z) < 50 {
			return nil, fmt.Errorf("data terlalu sedikit untuk horizon %d candle", d)
		}
		med := quantileSorted(z, 0.5)
		s := sigLast * math.Sqrt(float64(d))
		at := func(q float64) float64 { return p * math.Exp(s*(quantileSorted(z, q)-med)) }
		band := ForecastBand{t, at(0.10), at(0.25), p, at(0.75), at(0.90)}
		res.Bands = append(res.Bands, band)
		if d == maxH {
			res.Samples = len(z)
		}
		if !wanted[d] {
			continue
		}
		share := func(cond func(float64) bool) float64 {
			c := 0
			for _, x := range z {
				if cond(s * (x - med)) {
					c++
				}
			}
			return float64(c) / float64(len(z))
		}
		res.Horizons = append(res.Horizons, ForecastHorizon{
			Days: d, P10: band.P10, P25: band.P25, P50: band.P50, P75: band.P75, P90: band.P90,
			Down10: share(func(r float64) bool { return r < math.Log(0.9) }),
			Down20: share(func(r float64) bool { return r < math.Log(0.8) }),
			Up10:   share(func(r float64) bool { return r > math.Log(1.1) }),
			Up20:   share(func(r float64) bool { return r > math.Log(1.2) }),
		})
	}

	h := coverageHorizon
	sq := math.Sqrt(float64(h))
	var past []float64
	in80, in50 := 0, 0
	for t := 1; t+h < n; t++ {
		if j := t - h; j >= 1 && sig[j] > 0 {
			z := (prefix[j+h] - prefix[j]) / (sig[j] * sq)
			k := sort.SearchFloat64s(past, z)
			past = append(past, 0)
			copy(past[k+1:], past[k:])
			past[k] = z
		}
		if len(past) < coverageMinZ || sig[t] <= 0 {
			continue
		}
		r := (prefix[t+h] - prefix[t]) / (sig[t] * sq)
		med := quantileSorted(past, 0.5)
		if r >= quantileSorted(past, 0.10)-med && r <= quantileSorted(past, 0.90)-med {
			in80++
		}
		if r >= quantileSorted(past, 0.25)-med && r <= quantileSorted(past, 0.75)-med {
			in50++
		}
		res.CoverageN++
	}
	res.CoverageDays = h
	if res.CoverageN > 0 {
		res.Coverage80 = float64(in80) / float64(res.CoverageN)
		res.Coverage50 = float64(in50) / float64(res.CoverageN)
	}

	bars := AnalyzeTrend(cs, cfg.Trend)
	from := max(0, n-history)
	for i := from; i < n; i++ {
		b := bars[i]
		res.Candles = append(res.Candles, ChartCandle{Time: b.Time, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, EMA: b.EMATrend})
		res.VolHistory = append(res.VolHistory, EquityPoint{b.Time, sig[i] * ann})
	}
	return res, nil
}

func quantileSorted(xs []float64, q float64) float64 {
	if len(xs) == 0 {
		return math.NaN()
	}
	pos := q * float64(len(xs)-1)
	lo := int(math.Floor(pos))
	if lo >= len(xs)-1 {
		return xs[len(xs)-1]
	}
	frac := pos - float64(lo)
	return xs[lo] + frac*(xs[lo+1]-xs[lo])
}
