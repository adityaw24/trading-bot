package tradingbot

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

var DefaultPortfolioSymbols = []string{"BBCA", "BBRI", "BMRI", "BBNI", "TLKM", "ASII", "UNVR", "ICBP", "INDF", "KLBF",
	"UNTR", "PGAS", "SMGR", "GGRM", "HMSP", "JSMR", "ADRO", "PTBA", "CPIN", "INTP"}

const (
	idxFeeBuy           = 0.0015
	idxFeeSell          = 0.0025
	idxLot              = 100.0
	maxPortfolioSymbols = 40
)

type PortfolioRequest struct {
	Symbols   []string
	Strategy  string
	Start     string
	End       string
	Cash      float64
	DCAAmount float64
	DCAEvery  int
	Dividends string
	DivTax    float64
}

type PortfolioStock struct {
	Symbol      string  `json:"symbol"`
	Return      float64 `json:"return"`
	BuyHold     float64 `json:"buyHold"`
	MaxDrawdown float64 `json:"maxDrawdown"`
	Trades      int     `json:"trades"`
	Exposure    float64 `json:"exposure"`
	Dividends   float64 `json:"dividends"`
	DivReceived int     `json:"divReceived"`
	DivEvents   int     `json:"divEvents"`
	Invested    float64 `json:"invested"`
	Value       float64 `json:"value"`
	PriceGain   float64 `json:"priceGain"`
	Shares      float64 `json:"shares"`
	First       int64   `json:"first"`
	Last        int64   `json:"last"`
}

type PortfolioSummary struct {
	Years         float64  `json:"years"`
	Initial       float64  `json:"initial"`
	Final         float64  `json:"final"`
	Return        float64  `json:"return"`
	CAGR          float64  `json:"cagr"`
	MaxDrawdown   float64  `json:"maxDrawdown"`
	BuyHoldFinal  float64  `json:"buyHoldFinal"`
	BuyHoldReturn float64  `json:"buyHoldReturn"`
	BuyHoldCAGR   float64  `json:"buyHoldCagr"`
	BuyHoldMaxDD  float64  `json:"buyHoldMaxDrawdown"`
	IHSGReturn    *float64 `json:"ihsgReturn"`
	Beat          int      `json:"beat"`
	Buys          int      `json:"buys"`
	DCAAmount     float64  `json:"dcaAmount"`
	DCAEveryDays  int      `json:"dcaEveryDays"`
	WorstPoint    float64  `json:"worstPoint"`
	LumpSumFinal  float64  `json:"lumpSumFinal"`
	LumpSumReturn float64  `json:"lumpSumReturn"`
	DivTotal      float64  `json:"divTotal"`
	FeeBuy        float64  `json:"feeBuy"`
	FeeSell       float64  `json:"feeSell"`
	Lot           float64  `json:"lot"`
}

type PortfolioResult struct {
	Strategy  string           `json:"strategy"`
	Dividends string           `json:"dividends"`
	DivTax    float64          `json:"divTax"`
	TrendLen  int              `json:"trendLen"`
	Start     int64            `json:"start"`
	End       int64            `json:"end"`
	Stocks    []PortfolioStock `json:"stocks"`
	Skipped   []string         `json:"skipped"`
	Equity    []EquityPoint    `json:"equity"`
	Benchmark []EquityPoint    `json:"benchmark"`
	Summary   PortfolioSummary `json:"summary"`
}

type portfolioData struct {
	symbol      string
	bars        []Bar
	divs        []float64
	first, last int
}

func (m *Manager) Portfolio(ctx context.Context, req PortfolioRequest) (*PortfolioResult, error) {
	if req.Strategy != "bh" && req.Strategy != "trend" && req.Strategy != "dca" {
		return nil, errors.New("strategi portofolio harus bh, trend, atau dca")
	}
	if req.Dividends == "" {
		req.Dividends = "cash"
	}
	if req.Dividends != "none" && req.Dividends != "cash" && req.Dividends != "reinvest" {
		return nil, errors.New("mode dividen harus none, cash, atau reinvest")
	}
	if req.DivTax < 0 || req.DivTax >= 1 {
		return nil, errors.New("pajak dividen harus antara 0 dan 1 (0.1 = 10%)")
	}
	if len(req.Symbols) == 0 {
		req.Symbols = DefaultPortfolioSymbols
	}
	var symbols []string
	seen := map[string]bool{}
	for _, s := range req.Symbols {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		full, err := NormalizeStockSymbol(s)
		if err != nil {
			return nil, err
		}
		if !seen[full] {
			seen[full] = true
			symbols = append(symbols, full)
		}
	}
	if len(symbols) == 0 {
		return nil, errors.New("isi minimal satu ticker saham")
	}
	if len(symbols) > maxPortfolioSymbols {
		return nil, fmt.Errorf("maksimal %d saham", maxPortfolioSymbols)
	}

	cfg, err := LoadConfig(m.opts.EnvPath, map[string]string{"STRATEGY": "trend", "TRADING_MODE": "paper"})
	if err != nil {
		return nil, err
	}
	now := time.Now()
	start := time.Date(now.Year()-10, now.Month(), now.Day(), 0, 0, 0, 0, wib)
	end := now
	if req.Start != "" {
		if start, err = time.ParseInLocation("2006-01-02", req.Start, wib); err != nil {
			return nil, errors.New("tanggal start tidak valid (format YYYY-MM-DD)")
		}
	}
	if req.End != "" {
		if end, err = time.ParseInLocation("2006-01-02", req.End, wib); err != nil {
			return nil, errors.New("tanggal end tidak valid (format YYYY-MM-DD)")
		}
		end = end.AddDate(0, 0, 1)
	}
	if !end.After(start) {
		return nil, errors.New("tanggal end harus setelah start")
	}
	if end.Sub(start) > 31*365*24*time.Hour {
		return nil, errors.New("rentang maksimal 30 tahun")
	}
	startMs, endMs := start.UnixMilli(), min(end.UnixMilli(), now.UnixMilli())
	fetchFrom := start
	if req.Strategy == "trend" {
		fetchFrom = start.Add(-time.Duration(3*cfg.Trend.TrendLen+cfg.Trend.BreakoutLen+5) * 36 * time.Hour)
	}

	type fetched struct {
		bars []StockBar
		err  error
	}
	out := make([]fetched, len(symbols))
	var ihsg fetched
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, s := range symbols {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			out[i].bars, out[i].err = FetchStock(ctx, s, fetchFrom, time.UnixMilli(endMs))
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		sem <- struct{}{}
		defer func() { <-sem }()
		ihsg.bars, ihsg.err = FetchStock(ctx, "^JKSE", start, time.UnixMilli(endMs))
	}()
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	res := &PortfolioResult{Strategy: req.Strategy, Dividends: req.Dividends, DivTax: req.DivTax, TrendLen: cfg.Trend.TrendLen,
		Stocks: []PortfolioStock{}, Skipped: []string{}, Benchmark: []EquityPoint{}}
	var data []portfolioData
	for i, s := range symbols {
		name := strings.TrimSuffix(s, ".JK")
		if out[i].err != nil {
			res.Skipped = append(res.Skipped, name+": "+out[i].err.Error())
			continue
		}
		var cs []Candle
		var divs []float64
		for _, b := range out[i].bars {
			if b.Time >= endMs {
				break
			}
			cs = append(cs, Candle{Time: b.Time, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume})
			divs = append(divs, b.Dividend)
		}
		bars := AnalyzeTrend(cs, cfg.Trend)
		first, last := -1, -1
		for k, b := range bars {
			if b.Time >= startMs && b.Time < endMs {
				if first < 0 {
					first = k
				}
				last = k
			}
		}
		if first < 0 || last-first < 1 {
			res.Skipped = append(res.Skipped, name+": tidak ada data di rentang ini")
			continue
		}
		data = append(data, portfolioData{name, bars, divs, first, last})
	}
	if len(data) == 0 {
		return nil, errors.New("tidak ada data saham sama sekali di rentang ini")
	}

	s := &res.Summary
	s.FeeBuy, s.FeeSell, s.Lot = idxFeeBuy, idxFeeSell, idxLot
	if ihsg.err == nil {
		var f, l float64
		for _, b := range ihsg.bars {
			if b.Time >= startMs && b.Time < endMs {
				if f == 0 {
					f = b.Close
				}
				l = b.Close
			}
		}
		if f > 0 {
			r := l/f - 1
			s.IHSGReturn = &r
		}
	}

	if req.Strategy == "dca" {
		amount, every := 2_000_000.0, 30
		if req.DCAAmount > 0 {
			amount = req.DCAAmount
		}
		if req.DCAEvery > 0 {
			every = req.DCAEvery
		}
		portfolioDCA(res, data, amount, every, req.Dividends, req.DivTax)
		lump, _ := portfolioBuyHold(data, s.Initial, req.Dividends, req.DivTax)
		s.LumpSumFinal = lump[len(lump)-1].Value
		if s.Initial > 0 {
			s.LumpSumReturn = s.LumpSumFinal/s.Initial - 1
		}
		s.DCAAmount, s.DCAEveryDays = amount, every
		sort.SliceStable(res.Stocks, func(i, j int) bool { return res.Stocks[i].PriceGain > res.Stocks[j].PriceGain })
		return res, nil
	}

	cash := 100_000_000.0
	if req.Cash > 0 {
		cash = req.Cash
	}
	bh, bhRets := portfolioBuyHold(data, cash, req.Dividends, req.DivTax)
	curve := bh
	if req.Strategy == "trend" {
		slot := cash / float64(len(data))
		curves := make([][]EquityPoint, 0, len(data))
		for _, d := range data {
			r := &BacktestResult{}
			simulateTrend(r, d.bars, d.divs, d.first, d.last, slot, idxFeeBuy, idxFeeSell, idxLot, cfg.Trend.TrailATR, req.Dividends, req.DivTax)
			curves = append(curves, r.Equity)
			st := PortfolioStock{Symbol: d.symbol, Return: r.Summary.Return, BuyHold: r.Summary.BuyHoldReturn,
				MaxDrawdown: r.Summary.MaxDrawdown, Trades: r.Summary.Trades, Exposure: r.Summary.Exposure,
				First: d.bars[d.first].Time, Last: d.bars[d.last].Time}
			for _, x := range r.Dividends {
				st.Dividends += x.Amount
			}
			st.DivReceived = len(r.Dividends)
			for i := max(d.first, 1) + 1; i <= d.last; i++ {
				if divAt(d.divs, i) > 0 {
					st.DivEvents++
				}
			}
			if st.Return > st.BuyHold {
				s.Beat++
			}
			s.DivTotal += st.Dividends
			res.Stocks = append(res.Stocks, st)
		}
		curve = nil
		for _, p := range combineCurves(curves, slot) {
			if p.Time >= bh[0].Time {
				curve = append(curve, p)
			}
		}
		res.Benchmark = bh
	} else {
		for k, d := range data {
			res.Stocks = append(res.Stocks, PortfolioStock{Symbol: d.symbol, Return: bhRets[k], BuyHold: bhRets[k],
				First: d.bars[d.first].Time, Last: d.bars[d.last].Time})
		}
	}
	sort.SliceStable(res.Stocks, func(i, j int) bool { return res.Stocks[i].Return > res.Stocks[j].Return })

	res.Equity = curve
	res.Start, res.End = curve[0].Time, curve[len(curve)-1].Time
	s.Years = yearsBetween(res.Start, res.End)
	s.Initial = cash
	s.Final = curve[len(curve)-1].Value
	s.Return = s.Final/cash - 1
	s.CAGR = math.Pow(s.Final/cash, 1/s.Years) - 1
	s.MaxDrawdown = maxDrawdown(curve)
	s.BuyHoldFinal = bh[len(bh)-1].Value
	s.BuyHoldReturn = s.BuyHoldFinal/cash - 1
	s.BuyHoldCAGR = math.Pow(s.BuyHoldFinal/cash, 1/s.Years) - 1
	s.BuyHoldMaxDD = maxDrawdown(bh)
	return res, nil
}

func portfolioBuyHold(data []portfolioData, cash float64, mode string, tax float64) ([]EquityPoint, []float64) {
	slot := cash / float64(len(data))
	curves := make([][]EquityPoint, len(data))
	rets := make([]float64, len(data))
	for k, d := range data {
		units := buyHold(d.bars, d.divs, d.first, d.last, mode, tax)
		for j, u := range units {
			curves[k] = append(curves[k], EquityPoint{d.bars[d.first+j].Time, slot * (1 - idxFeeBuy) * u})
		}
		rets[k] = units[len(units)-1] - 1
	}
	return combineCurves(curves, slot), rets
}

func combineCurves(curves [][]EquityPoint, fill float64) []EquityPoint {
	set := map[int64]struct{}{}
	for _, c := range curves {
		for _, p := range c {
			set[p.Time] = struct{}{}
		}
	}
	times := make([]int64, 0, len(set))
	for t := range set {
		times = append(times, t)
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })

	pos := make([]int, len(curves))
	cur := make([]float64, len(curves))
	for k := range cur {
		cur[k] = fill
	}
	out := make([]EquityPoint, 0, len(times))
	for _, t := range times {
		sum := 0.0
		for k, c := range curves {
			for pos[k] < len(c) && c[pos[k]].Time <= t {
				cur[k] = c[pos[k]].Value
				pos[k]++
			}
			sum += cur[k]
		}
		out = append(out, EquityPoint{t, sum})
	}
	return out
}

func portfolioDCA(res *PortfolioResult, data []portfolioData, amount float64, every int, mode string, tax float64) {
	n := len(data)
	set := map[int64]struct{}{}
	for _, d := range data {
		for i := d.first; i <= d.last; i++ {
			set[d.bars[i].Time] = struct{}{}
		}
	}
	times := make([]int64, 0, len(set))
	for t := range set {
		times = append(times, t)
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })

	pos := make([]int, n)
	curIdx := make([]int, n)
	qty := make([]float64, n)
	budget := make([]float64, n)
	spent := make([]float64, n)
	received := make([]float64, n)
	lastClose := make([]float64, n)
	for k, d := range data {
		pos[k] = d.first
	}
	step := int64(every) * 24 * int64(time.Hour/time.Millisecond)
	next := times[0]
	var invested, divCash, worst float64
	buys := 0

	for _, t := range times {
		for k, d := range data {
			curIdx[k] = -1
			if pos[k] <= d.last && d.bars[pos[k]].Time == t {
				curIdx[k] = pos[k]
				lastClose[k] = d.bars[pos[k]].Close
				pos[k]++
			}
		}
		for k, d := range data {
			if curIdx[k] < 0 || qty[k] <= 0 || mode == "none" {
				continue
			}
			if dv := divAt(d.divs, curIdx[k]); dv > 0 {
				amt := qty[k] * dv * (1 - tax)
				received[k] += amt
				if mode == "reinvest" {
					budget[k] += amt
				} else {
					divCash += amt
				}
			}
		}
		if t >= next {
			for k := range budget {
				budget[k] += amount / float64(n)
			}
			invested += amount
			buys++
			for next <= t {
				next += step
			}
		}
		for k, d := range data {
			if curIdx[k] < 0 || budget[k] <= 0 {
				continue
			}
			o := d.bars[curIdx[k]].Open
			if o <= 0 {
				continue
			}
			if q := math.Floor(budget[k]/(o*(1+idxFeeBuy))/idxLot) * idxLot; q > 0 {
				cost := q * o * (1 + idxFeeBuy)
				qty[k] += q
				budget[k] -= cost
				spent[k] += cost
			}
		}
		value := divCash
		for k := range data {
			if qty[k] > 0 {
				value += qty[k] * lastClose[k]
			}
			value += budget[k]
		}
		res.Equity = append(res.Equity, EquityPoint{t, value})
		res.Benchmark = append(res.Benchmark, EquityPoint{t, invested})
		if invested > 0 {
			worst = math.Min(worst, value/invested-1)
		}
	}

	s := &res.Summary
	for k, d := range data {
		v := qty[k] * lastClose[k]
		res.Stocks = append(res.Stocks, PortfolioStock{Symbol: d.symbol, Invested: spent[k], Value: v, PriceGain: v - spent[k],
			Dividends: received[k], Shares: qty[k], First: d.bars[d.first].Time, Last: d.bars[d.last].Time})
		s.DivTotal += received[k]
	}
	res.Start, res.End = times[0], times[len(times)-1]
	s.Years = yearsBetween(res.Start, res.End)
	s.Initial = invested
	s.Final = res.Equity[len(res.Equity)-1].Value
	if invested > 0 {
		s.Return = s.Final/invested - 1
	}
	s.Buys = buys
	s.WorstPoint = worst
}
