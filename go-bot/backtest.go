package tradingbot

import (
	"context"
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
	Market    string
	Symbol    string
	Dividends string
	DivTax    float64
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
	Div       float64 `json:"div"`
	Size      float64 `json:"size"`
}

type BacktestDividend struct {
	Time     int64   `json:"time"`
	PerShare float64 `json:"perShare"`
	Shares   float64 `json:"shares"`
	Amount   float64 `json:"amount"`
}

type EquityPoint struct {
	Time  int64   `json:"time"` // unix ms
	Value float64 `json:"value"`
}

type BacktestSummary struct {
	Years            float64 `json:"years"`
	Initial          float64 `json:"initial"` // trend: starting cash; dca: total invested
	Final            float64 `json:"final"`
	Return           float64 `json:"return"`
	CAGR             float64 `json:"cagr"`
	MaxDrawdown      float64 `json:"maxDrawdown"`
	BuyHoldReturn    float64 `json:"buyHoldReturn"`
	BuyHoldCAGR      float64 `json:"buyHoldCagr"`
	BuyHoldMaxDD     float64 `json:"buyHoldMaxDrawdown"`
	Exposure         float64 `json:"exposure"`
	Trades           int     `json:"trades"`
	WinRate          float64 `json:"winRate"`
	AvgTrade         float64 `json:"avgTrade"`
	BestTrade        float64 `json:"bestTrade"`
	WorstTrade       float64 `json:"worstTrade"`
	Buys             int     `json:"buys"`
	AvgPrice         float64 `json:"avgPrice"`
	WorstPoint       float64 `json:"worstPoint"`
	LumpSumFinal     float64 `json:"lumpSumFinal"`
	LumpSumReturn    float64 `json:"lumpSumReturn"`
	DCAAmount        float64 `json:"dcaAmount"`
	DCAEveryDays     int     `json:"dcaEveryDays"`
	TrailATR         float64 `json:"trailAtr"`
	BreakoutLen      int     `json:"breakoutLen"`
	Fee              float64 `json:"fee"`
	FeeSell          float64 `json:"feeSell"`
	Lot              float64 `json:"lot"`
	FirstAvailable   int64   `json:"firstAvailable"` // earliest candle the exchange returned, unix ms
	DividendMode     string  `json:"dividendMode"`
	DivTax           float64 `json:"divTax"`
	DivEvents        int     `json:"divEvents"`
	DivPerShare      float64 `json:"divPerShare"`
	DivReceived      float64 `json:"divReceived"`
	DivReceivedCount int     `json:"divReceivedCount"`
	VolTarget        float64 `json:"volTarget"`
}

type BacktestResult struct {
	Strategy      string             `json:"strategy"`
	Market        string             `json:"market"`
	Symbol        string             `json:"symbol"`
	Timeframe     string             `json:"timeframe"`
	TimeframeMs   int64              `json:"timeframeMs"`
	PriceDecimals int                `json:"priceDecimals"`
	TrendLen      int                `json:"trendLen"`
	Start         int64              `json:"start"` // first bar in the window, unix ms
	End           int64              `json:"end"`   // last bar in the window, unix ms
	Candles       []ChartCandle      `json:"candles"`
	Trades        []BacktestTrade    `json:"trades"`
	Equity        []EquityPoint      `json:"equity"`    // strategy value
	Benchmark     []EquityPoint      `json:"benchmark"` // trend: buy & hold; dca: total invested
	Dividends     []BacktestDividend `json:"dividends"`
	Summary       BacktestSummary    `json:"summary"`
}

// Backtest fetches history for the configured pair and simulates the strategy.
func (m *Manager) Backtest(req BacktestRequest) (*BacktestResult, error) {
	if req.Strategy != "trend" && req.Strategy != "dca" {
		return nil, fmt.Errorf("strategi backtest harus trend atau dca")
	}
	if req.Market == "" {
		req.Market = "crypto"
	}
	if req.Market != "crypto" && req.Market != "idx" {
		return nil, fmt.Errorf("pasar harus crypto atau idx")
	}
	idx := req.Market == "idx"
	if !idx || req.Dividends == "" {
		req.Dividends = "none"
	}
	if req.Dividends != "none" && req.Dividends != "cash" && req.Dividends != "reinvest" {
		return nil, fmt.Errorf("mode dividen harus none, cash, atau reinvest")
	}
	if req.DivTax < 0 || req.DivTax >= 1 {
		return nil, fmt.Errorf("pajak dividen harus antara 0 dan 1 (0.1 = 10%%)")
	}
	cfg, err := LoadConfig(m.opts.EnvPath, map[string]string{"STRATEGY": req.Strategy, "TRADING_MODE": "paper"})
	if err != nil {
		return nil, err
	}
	timeframe := cfg.Timeframe
	loc := time.UTC
	if idx {
		timeframe, loc = "1d", wib
	}
	tf, err := timeframeMillis(timeframe)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	start := now.AddDate(-3, 0, 0).Truncate(24 * time.Hour)
	end := now
	if req.Start != "" {
		if start, err = time.ParseInLocation("2006-01-02", req.Start, loc); err != nil {
			return nil, fmt.Errorf("tanggal start tidak valid (format YYYY-MM-DD)")
		}
	}
	if req.End != "" {
		if end, err = time.ParseInLocation("2006-01-02", req.End, loc); err != nil {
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
	if idx {
		warmup = warmup * 3 / 2
	}
	if (endMs-startMs+warmup)/tf > maxBacktestBars {
		return nil, fmt.Errorf("rentang terlalu panjang untuk timeframe %s (maks %d candle)", timeframe, maxBacktestBars)
	}

	symbol, decimals := cfg.Symbol, cfg.PriceDecimals
	feeBuy, feeSell, lot := cfg.Fee, cfg.Fee, 0.0
	var candles []Candle
	var divs []float64
	if idx {
		if symbol, err = NormalizeStockSymbol(req.Symbol); err != nil {
			return nil, err
		}
		stock, err := FetchStock(context.Background(), symbol, time.UnixMilli(startMs-warmup), time.UnixMilli(endMs))
		if err != nil {
			return nil, err
		}
		for _, b := range stock {
			if b.Time >= endMs {
				break
			}
			candles = append(candles, Candle{Time: b.Time, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume})
			divs = append(divs, b.Dividend)
		}
		decimals, feeBuy, feeSell, lot = 0, 0.0015, 0.0025, 100
	} else {
		m.candleMu.Lock()
		ex, ok := m.candleEx[cfg.DataExchange]
		if !ok {
			if ex, err = NewExchange(cfg.DataExchange, "", ""); err != nil {
				m.candleMu.Unlock()
				return nil, err
			}
			m.candleEx[cfg.DataExchange] = ex
		}
		candles, err = fetchHistory(ex, cfg.DataSymbol, tf, cfg.Timeframe, startMs-warmup, endMs)
		m.candleMu.Unlock()
		if err != nil {
			return nil, err
		}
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
		Strategy: req.Strategy, Market: req.Market, Symbol: symbol, Timeframe: timeframe, TimeframeMs: tf,
		PriceDecimals: decimals, TrendLen: cfg.Trend.TrendLen,
		Start: bars[first].Time, End: bars[last].Time,
	}
	for _, b := range bars[first : last+1] {
		res.Candles = append(res.Candles, ChartCandle{Time: b.Time, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, EMA: b.EMATrend})
	}
	res.Summary.Fee, res.Summary.FeeSell, res.Summary.Lot = feeBuy, feeSell, lot
	res.Summary.FirstAvailable = candles[0].Time
	res.Summary.DividendMode, res.Summary.DivTax = req.Dividends, req.DivTax

	divFrom := first + 1
	if req.Strategy == "dca" {
		amount := cfg.DCAAmount
		every := int(cfg.DCAEvery / (24 * time.Hour))
		if idx {
			amount, every = 1_000_000, 30
		}
		if req.DCAAmount > 0 {
			amount = req.DCAAmount
		}
		if req.DCAEvery > 0 {
			every = req.DCAEvery
		}
		var wdivs []float64
		if divs != nil {
			wdivs = divs[first : last+1]
		}
		simulateDCA(res, bars[first:last+1], wdivs, amount, every, feeBuy, lot, req.Dividends, req.DivTax)
	} else {
		cash := cfg.PaperCash
		if idx {
			cash = 10_000_000
		}
		if req.Cash > 0 {
			cash = req.Cash
		}
		if cash <= 0 {
			return nil, errors.New("modal awal harus lebih dari 0")
		}
		if !idx {
			res.Summary.VolTarget = cfg.VolTarget
		}
		simulateTrend(res, bars, divs, first, last, cash, feeBuy, feeSell, lot, cfg.Trend.TrailATR, req.Dividends, req.DivTax)
		res.Summary.TrailATR, res.Summary.BreakoutLen = cfg.Trend.TrailATR, cfg.Trend.BreakoutLen
		divFrom = max(first, 1) + 1
	}

	s := &res.Summary
	for i := divFrom; i <= last; i++ {
		if d := divAt(divs, i); d > 0 {
			s.DivEvents++
			s.DivPerShare += d
		}
	}
	for _, d := range res.Dividends {
		s.DivReceived += d.Amount
	}
	s.DivReceivedCount = len(res.Dividends)
	if res.Trades == nil {
		res.Trades = []BacktestTrade{}
	}
	if res.Dividends == nil {
		res.Dividends = []BacktestDividend{}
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

func ewmaVol(bars []Bar, periodsPerYear float64) []float64 {
	out := make([]float64, len(bars))
	if len(bars) > 0 {
		out[0] = math.NaN()
	}
	var v float64
	for i := 1; i < len(bars); i++ {
		r := math.Log(bars[i].Close / bars[i-1].Close)
		if i == 1 {
			v = r * r
		} else {
			v = ewmaLambda*v + (1-ewmaLambda)*r*r
		}
		out[i] = math.Sqrt(v * periodsPerYear)
	}
	return out
}

func volFraction(target, vol float64) float64 {
	if target <= 0 || !(vol > 0) {
		return 1
	}
	return math.Min(1, target/vol)
}

func divAt(divs []float64, i int) float64 {
	if i < 0 || i >= len(divs) {
		return 0
	}
	return divs[i]
}

func buyHold(bars []Bar, divs []float64, from, to int, mode string, tax float64) []float64 {
	shares, extra, first := 1.0, 0.0, bars[from].Close
	out := make([]float64, 0, to-from+1)
	for i := from; i <= to; i++ {
		if d := divAt(divs, i); i > from && d > 0 && mode != "none" {
			amt := shares * d * (1 - tax)
			if mode == "reinvest" {
				shares += amt / bars[i].Close
			} else {
				extra += amt
			}
		}
		out = append(out, (shares*bars[i].Close+extra)/first)
	}
	return out
}

// simulateTrend: long-only, all-in. Signal on bar i executes at the open of bar i+1.
// The trailing stop is checked intrabar and ratcheted using closed bars only.
func simulateTrend(res *BacktestResult, bars []Bar, divs []float64, first, last int, cash0, feeBuy, feeSell, lot, trail float64, divMode string, divTax float64) {
	cash, qty, divCash, tradeDiv := cash0, 0.0, 0.0, 0.0
	var entry, stop, highest float64
	var entryTime int64
	inMarket := 0
	entryFrac := 1.0
	var vols []float64
	if res.Summary.VolTarget > 0 {
		periods := 252.0
		if res.Market != "idx" && res.TimeframeMs > 0 {
			periods = 365 * 86_400_000 / float64(res.TimeframeMs)
		}
		vols = ewmaVol(bars, periods)
	}

	closePos := func(price float64, when int64, reason string) {
		proceeds := qty * price * (1 - feeSell)
		cost := qty * entry * (1 + feeBuy)
		cash += proceeds
		res.Trades = append(res.Trades, BacktestTrade{EntryTime: entryTime, ExitTime: when, Entry: entry, Exit: price,
			Qty: qty, PnL: proceeds - cost, Ret: proceeds/cost - 1, Reason: reason, Div: tradeDiv, Size: entryFrac})
		qty = 0
	}

	from := max(first, 1)
	for i := from; i <= last; i++ {
		bar, prev := bars[i], bars[i-1]

		if d := divAt(divs, i); d > 0 && qty > 0 && divMode != "none" {
			amt := qty * d * (1 - divTax)
			if divMode == "reinvest" {
				cash += amt
			} else {
				divCash += amt
			}
			tradeDiv += amt
			res.Dividends = append(res.Dividends, BacktestDividend{Time: bar.Time, PerShare: d, Shares: qty, Amount: amt})
		}

		if qty == 0 && prev.Entry && !math.IsNaN(prev.ATR) {
			frac := 1.0
			if vols != nil {
				frac = volFraction(res.Summary.VolTarget, vols[i-1])
			}
			q := cash * frac / (bar.Open * (1 + feeBuy))
			if lot > 0 {
				q = math.Floor(q/lot) * lot
			}
			if q > 0 {
				qty = q
				entryFrac = frac
				cash -= qty * bar.Open * (1 + feeBuy)
				tradeDiv = 0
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
		res.Equity = append(res.Equity, EquityPoint{bar.Time, cash + qty*bar.Close + divCash})
	}
	if qty > 0 {
		closePos(bars[last].Close, bars[last].Time, "end")
		res.Equity[len(res.Equity)-1].Value = cash + divCash
	}

	bh := buyHold(bars, divs, from, last, divMode, divTax)
	for k, v := range bh {
		res.Benchmark = append(res.Benchmark, EquityPoint{bars[from+k].Time, cash0 * v})
	}

	s := &res.Summary
	s.Years = yearsBetween(res.Equity[0].Time, res.Equity[len(res.Equity)-1].Time)
	s.Initial = cash0
	s.Final = res.Equity[len(res.Equity)-1].Value
	s.Return = s.Final/cash0 - 1
	s.CAGR = math.Pow(s.Final/cash0, 1/s.Years) - 1
	s.MaxDrawdown = maxDrawdown(res.Equity)
	s.BuyHoldReturn = bh[len(bh)-1] - 1
	s.BuyHoldCAGR = math.Pow(bh[len(bh)-1], 1/s.Years) - 1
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
func simulateDCA(res *BacktestResult, bars []Bar, divs []float64, amount float64, every int, fee, lot float64, divMode string, divTax float64) {
	step := int64(every) * 24 * int64(time.Hour/time.Millisecond)
	next := bars[0].Time
	var qty, invested, leftover, spent, divCash, worst float64
	buys := 0

	for k, bar := range bars {
		if d := divAt(divs, k); d > 0 && qty > 0 && divMode != "none" {
			amt := qty * d * (1 - divTax)
			if divMode == "reinvest" {
				leftover += amt
			} else {
				divCash += amt
			}
			res.Dividends = append(res.Dividends, BacktestDividend{Time: bar.Time, PerShare: d, Shares: qty, Amount: amt})
		}
		if bar.Time >= next {
			budget := amount + leftover
			q := budget / (bar.Open * (1 + fee))
			if lot > 0 {
				q = math.Floor(q/lot) * lot
			}
			cost := q * bar.Open * (1 + fee)
			leftover = budget - cost
			spent += cost
			qty += q
			invested += amount
			buys++
			if q > 0 {
				res.Trades = append(res.Trades, BacktestTrade{EntryTime: bar.Time, Entry: bar.Open, Qty: q, Reason: "dca"})
			}
			for next <= bar.Time {
				next += step
			}
		}
		value := qty*bar.Close + leftover + divCash
		res.Equity = append(res.Equity, EquityPoint{bar.Time, value})
		res.Benchmark = append(res.Benchmark, EquityPoint{bar.Time, invested})
		if invested > 0 {
			worst = math.Min(worst, value/invested-1)
		}
	}

	first, lastBar := bars[0], bars[len(bars)-1]
	bh := buyHold(bars, divs, 0, len(bars)-1, divMode, divTax)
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
		s.AvgPrice = spent / qty
	}
	s.WorstPoint = worst
	s.LumpSumFinal = invested * (1 - fee) * first.Close / first.Open * bh[len(bh)-1]
	if invested > 0 {
		s.LumpSumReturn = s.LumpSumFinal/invested - 1
	}
	s.BuyHoldReturn = bh[len(bh)-1] - 1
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
