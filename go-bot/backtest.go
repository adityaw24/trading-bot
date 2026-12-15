package tradingbot

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Backtest for the dashboard. Same rules as simulate()/simulate_dca() in ../backtest.py,
// so results should match `python backtest.py ... --strategy trend|dca --start --end`.

const maxBacktestBars = 20000

type BacktestRequest struct {
	Strategy  string  // "trend" or "dca"
	Start     string  // YYYY-MM-DD, inclusive (empty = 3 years ago)
	End       string  // YYYY-MM-DD, inclusive (empty = today)
	Cash      float64 // trend: starting cash (0 = PAPER_CASH)
	DCAAmount float64 // dca: amount per buy (0 = DCA_AMOUNT)
	DCAEvery  int     // dca: days between buys (0 = DCA_EVERY_DAYS)
}

type BacktestTrade struct {
	EntryTime int64   `json:"entryTime"` // unix ms
	ExitTime  int64   `json:"exitTime"`  // unix ms, 0 for DCA buys
	Entry     float64 `json:"entry"`
	Exit      float64 `json:"exit"`
	Qty       float64 `json:"qty"`
	PnL       float64 `json:"pnl"`
	Ret       float64 `json:"ret"` // fraction, 0.05 = +5%
	Reason    string  `json:"reason"`
}

type EquityPoint struct {
	Time  int64   `json:"time"` // unix ms
	Value float64 `json:"value"`
}

type BacktestSummary struct {
	Years          float64 `json:"years"`
	Initial        float64 `json:"initial"` // trend: starting cash; dca: total invested
	Final          float64 `json:"final"`
	Return         float64 `json:"return"`
	CAGR           float64 `json:"cagr"`
	MaxDrawdown    float64 `json:"maxDrawdown"`
	BuyHoldReturn  float64 `json:"buyHoldReturn"`
	BuyHoldCAGR    float64 `json:"buyHoldCagr"`
	BuyHoldMaxDD   float64 `json:"buyHoldMaxDrawdown"`
	Exposure       float64 `json:"exposure"`
	Trades         int     `json:"trades"`
	WinRate        float64 `json:"winRate"`
	AvgTrade       float64 `json:"avgTrade"`
	BestTrade      float64 `json:"bestTrade"`
	WorstTrade     float64 `json:"worstTrade"`
	Buys           int     `json:"buys"`
	AvgPrice       float64 `json:"avgPrice"`
	WorstPoint     float64 `json:"worstPoint"`
	LumpSumFinal   float64 `json:"lumpSumFinal"`
	LumpSumReturn  float64 `json:"lumpSumReturn"`
	DCAAmount      float64 `json:"dcaAmount"`
	DCAEveryDays   int     `json:"dcaEveryDays"`
	TrailATR       float64 `json:"trailAtr"`
	BreakoutLen    int     `json:"breakoutLen"`
	Fee            float64 `json:"fee"`
	FirstAvailable int64   `json:"firstAvailable"` // earliest candle the exchange returned, unix ms
}

type BacktestResult struct {
	Strategy      string          `json:"strategy"`
	Symbol        string          `json:"symbol"`
	Timeframe     string          `json:"timeframe"`
	TimeframeMs   int64           `json:"timeframeMs"`
	PriceDecimals int             `json:"priceDecimals"`
	TrendLen      int             `json:"trendLen"`
	Start         int64           `json:"start"` // first bar in the window, unix ms
	End           int64           `json:"end"`   // last bar in the window, unix ms
	Candles       []ChartCandle   `json:"candles"`
	Trades        []BacktestTrade `json:"trades"`
	Equity        []EquityPoint   `json:"equity"`    // strategy value
	Benchmark     []EquityPoint   `json:"benchmark"` // trend: buy & hold; dca: total invested
	Summary       BacktestSummary `json:"summary"`
}

// Backtest fetches history for the configured pair and simulates the strategy.
func (m *Manager) Backtest(req BacktestRequest) (*BacktestResult, error) {
	if req.Strategy != "trend" && req.Strategy != "dca" {
		return nil, fmt.Errorf("strategi backtest harus trend atau dca")
	}
	cfg, err := LoadConfig(m.opts.EnvPath, map[string]string{"STRATEGY": req.Strategy, "TRADING_MODE": "paper"})
	if err != nil {
		return nil, err
	}
	tf, err := timeframeMillis(cfg.Timeframe)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	start := now.AddDate(-3, 0, 0).Truncate(24 * time.Hour)
	end := now
	if req.Start != "" {
		if start, err = time.Parse("2006-01-02", req.Start); err != nil {
			return nil, fmt.Errorf("tanggal start tidak valid (format YYYY-MM-DD)")
		}
	}
	if req.End != "" {
		if end, err = time.Parse("2006-01-02", req.End); err != nil {
			return nil, fmt.Errorf("tanggal end tidak valid (format YYYY-MM-DD)")
		}
		end = end.AddDate(0, 0, 1) // inclusive end date
	}
	if !end.After(start) {
		return nil, fmt.Errorf("tanggal end harus setelah start")
	}
	startMs, endMs := start.UnixMilli(), min(end.UnixMilli(), now.UnixMilli())

	// Extra history before start so EMA(TrendLen) has converged (3x span ~ 0.25% residual).
	warmup := int64(3*cfg.Trend.TrendLen+cfg.Trend.BreakoutLen+5) * tf
	if (endMs-startMs+warmup)/tf > maxBacktestBars {
		return nil, fmt.Errorf("rentang terlalu panjang untuk timeframe %s (maks %d candle)", cfg.Timeframe, maxBacktestBars)
	}

	m.candleMu.Lock()
	ex, ok := m.candleEx[cfg.DataExchange]
	if !ok {
		if ex, err = NewExchange(cfg.DataExchange, "", ""); err != nil {
			m.candleMu.Unlock()
			return nil, err
		}
		m.candleEx[cfg.DataExchange] = ex
	}
	candles, err := fetchHistory(ex, cfg.DataSymbol, tf, cfg.Timeframe, startMs-warmup, endMs)
	m.candleMu.Unlock()
	if err != nil {
		return nil, err
	}
	if len(candles) < 2 {
		return nil, errors.New("data candle tidak tersedia untuk rentang ini")
	}

	bars := AnalyzeTrend(candles, cfg.Trend)
	first, last := -1, -1
	for i, b := range bars {
		if b.Time >= startMs && b.Time < endMs {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 || last-first < 1 {
		return nil, errors.New("tidak ada data di rentang tanggal itu")
	}

	res := &BacktestResult{
		Strategy: req.Strategy, Symbol: cfg.Symbol, Timeframe: cfg.Timeframe, TimeframeMs: tf,
		PriceDecimals: cfg.PriceDecimals, TrendLen: cfg.Trend.TrendLen,
		Start: bars[first].Time, End: bars[last].Time,
	}
	for _, b := range bars[first : last+1] {
		res.Candles = append(res.Candles, ChartCandle{Time: b.Time, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, EMA: b.EMATrend})
	}
	res.Summary.Fee = cfg.Fee
	res.Summary.FirstAvailable = candles[0].Time

	if req.Strategy == "dca" {
		amount := cfg.DCAAmount
		if req.DCAAmount > 0 {
			amount = req.DCAAmount
		}
		every := int(cfg.DCAEvery / (24 * time.Hour))
		if req.DCAEvery > 0 {
			every = req.DCAEvery
		}
		simulateDCA(res, bars[first:last+1], amount, every, cfg.Fee)
	} else {
		cash := cfg.PaperCash
		if req.Cash > 0 {
			cash = req.Cash
		}
		if cash <= 0 {
			return nil, errors.New("modal awal harus lebih dari 0")
		}
		simulateTrend(res, bars, first, last, cash, cfg.Fee, cfg.Trend.TrailATR)
		res.Summary.TrailATR, res.Summary.BreakoutLen = cfg.Trend.TrailATR, cfg.Trend.BreakoutLen
	}
	if res.Trades == nil {
		res.Trades = []BacktestTrade{}
	}
	return res, nil
}

// fetchHistory pages through closed candles in [since, until).
func fetchHistory(ex *Exchange, symbol string, tf int64, timeframe string, since, until int64) ([]Candle, error) {
	now := time.Now().UnixMilli()
	var out []Candle
	cursor := since
	for range 200 {
		batch, err := ex.Candles(symbol, timeframe, cursor, 1000)
		if err != nil {
			return nil, err
		}
		if len(batch) == 0 {
			break
		}
		for _, c := range batch {
			if c.Time < cursor || c.Time >= until || c.Time+tf > now {
				continue
			}
			if len(out) == 0 || c.Time > out[len(out)-1].Time {
				out = append(out, c)
			}
		}
		lastTime := batch[len(batch)-1].Time
		if lastTime < cursor || lastTime+tf >= until {
			break
		}
		cursor = lastTime + tf
		if len(out) > maxBacktestBars {
			return nil, fmt.Errorf("terlalu banyak candle (maks %d)", maxBacktestBars)
		}
	}
	return out, nil
}

// simulateTrend: long-only, all-in. Signal on bar i executes at the open of bar i+1.
// The trailing stop is checked intrabar and ratcheted using closed bars only.
func simulateTrend(res *BacktestResult, bars []Bar, first, last int, cash0, fee, trail float64) {
	cash, qty := cash0, 0.0
	var entry, stop, highest float64
	var entryTime int64
	inMarket := 0

	closePos := func(price float64, when int64, reason string) {
		proceeds := qty * price * (1 - fee)
		cost := qty * entry * (1 + fee)
		cash += proceeds
		res.Trades = append(res.Trades, BacktestTrade{EntryTime: entryTime, ExitTime: when, Entry: entry, Exit: price,
			Qty: qty, PnL: proceeds - cost, Ret: proceeds/cost - 1, Reason: reason})
		qty = 0
	}

	from := max(first, 1)
	for i := from; i <= last; i++ {
		bar, prev := bars[i], bars[i-1]

		if qty == 0 && prev.Entry && !math.IsNaN(prev.ATR) {
			if q := cash / (bar.Open * (1 + fee)); q > 0 {
				qty = q
				cash -= qty * bar.Open * (1 + fee)
				entry, entryTime, highest = bar.Open, bar.Time, bar.Open
				stop = bar.Open - trail*prev.ATR
			}
		} else if qty > 0 && prev.Exit {
			closePos(bar.Open, bar.Time, "signal")
		}

		if qty > 0 && bar.Low <= stop {
			closePos(math.Min(bar.Open, stop), bar.Time, "stop")
		}

		if qty > 0 {
			highest = math.Max(highest, bar.High)
			stop = math.Max(stop, highest-trail*bar.ATR)
			inMarket++
		}
		res.Equity = append(res.Equity, EquityPoint{bar.Time, cash + qty*bar.Close})
	}
	if qty > 0 {
		closePos(bars[last].Close, bars[last].Time, "end")
		res.Equity[len(res.Equity)-1].Value = cash
	}

	firstClose := bars[from].Close
	for i := from; i <= last; i++ {
		res.Benchmark = append(res.Benchmark, EquityPoint{bars[i].Time, cash0 * bars[i].Close / firstClose})
	}

	s := &res.Summary
	s.Years = yearsBetween(res.Equity[0].Time, res.Equity[len(res.Equity)-1].Time)
	s.Initial = cash0
	s.Final = res.Equity[len(res.Equity)-1].Value
	s.Return = s.Final/cash0 - 1
	s.CAGR = math.Pow(s.Final/cash0, 1/s.Years) - 1
	s.MaxDrawdown = maxDrawdown(res.Equity)
	bh := bars[last].Close / firstClose
	s.BuyHoldReturn = bh - 1
	s.BuyHoldCAGR = math.Pow(bh, 1/s.Years) - 1
	s.BuyHoldMaxDD = maxDrawdown(res.Benchmark)
	s.Exposure = float64(inMarket) / float64(len(res.Equity))
	s.Trades = len(res.Trades)
	if s.Trades > 0 {
		wins, sum := 0, 0.0
		s.BestTrade, s.WorstTrade = math.Inf(-1), math.Inf(1)
		for _, t := range res.Trades {
			if t.PnL > 0 {
				wins++
			}
			sum += t.Ret
			s.BestTrade = math.Max(s.BestTrade, t.Ret)
			s.WorstTrade = math.Min(s.WorstTrade, t.Ret)
		}
		s.WinRate = float64(wins) / float64(s.Trades)
		s.AvgTrade = sum / float64(s.Trades)
	}
}

// simulateDCA buys `amount` at the open every `every` days and never sells.
func simulateDCA(res *BacktestResult, bars []Bar, amount float64, every int, fee float64) {
	step := int64(every) * 24 * int64(time.Hour/time.Millisecond)
	next := bars[0].Time
	var qty, invested, leftover, worst float64
	buys := 0

	for _, bar := range bars {
		if bar.Time >= next {
			budget := amount + leftover
			q := budget / (bar.Open * (1 + fee))
			leftover = budget - q*bar.Open*(1+fee)
			qty += q
			invested += amount
			buys++
			res.Trades = append(res.Trades, BacktestTrade{EntryTime: bar.Time, Entry: bar.Open, Qty: q, Reason: "dca"})
			for next <= bar.Time {
				next += step
			}
		}
		value := qty*bar.Close + leftover
		res.Equity = append(res.Equity, EquityPoint{bar.Time, value})
		res.Benchmark = append(res.Benchmark, EquityPoint{bar.Time, invested})
		if invested > 0 {
			worst = math.Min(worst, value/invested-1)
		}
	}

	first, lastBar := bars[0], bars[len(bars)-1]
	s := &res.Summary
	s.Years = yearsBetween(first.Time, lastBar.Time)
	s.Initial = invested
	s.Final = res.Equity[len(res.Equity)-1].Value
	if invested > 0 {
		s.Return = s.Final/invested - 1
	}
	s.Buys = buys
	s.Trades = buys
	if qty > 0 {
		s.AvgPrice = (invested - leftover) / qty
	}
	s.WorstPoint = worst
	s.LumpSumFinal = invested * (1 - fee) * lastBar.Close / first.Open
	if invested > 0 {
		s.LumpSumReturn = s.LumpSumFinal/invested - 1
	}
	s.BuyHoldReturn = lastBar.Close/first.Close - 1
	s.DCAAmount, s.DCAEveryDays = amount, every
}

func yearsBetween(aMs, bMs int64) float64 {
	return math.Max(float64(bMs-aMs)/(365.25*24*3600*1000), 1e-9)
}

func maxDrawdown(pts []EquityPoint) float64 {
	peak, dd := math.Inf(-1), 0.0
	for _, p := range pts {
		peak = math.Max(peak, p.Value)
		if peak > 0 {
			dd = math.Min(dd, p.Value/peak-1)
		}
	}
	return dd
}
