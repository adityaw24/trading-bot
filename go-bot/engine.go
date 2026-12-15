package tradingbot

import (
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"
)

// Bot runs one strategy for one symbol. It is not safe for concurrent use:
// call Tick, SaveState and Snapshot from a single goroutine.
type Bot struct {
	cfg        *Config
	st         *State
	broker     Broker
	data       *Exchange
	notify     *Notifier
	tradesFile string
	logf       func(string, ...any)
	lastPrice  float64
}

// State and history are kept per pair, so switching SYMBOL (e.g. BTC/IDR -> BTC/USDT)
// never mixes prices or balances of different currencies.
func StateFile(dataDir, mode, strategy, symbol string) string {
	return filepath.Join(dataDir, fmt.Sprintf("state_%s_%s_%s.json", mode, strategy, symbolSlug(symbol)))
}

func TradesFile(dataDir, mode, strategy, symbol string) string {
	return filepath.Join(dataDir, fmt.Sprintf("trades_%s_%s_%s.csv", mode, strategy, symbolSlug(symbol)))
}

func symbolSlug(symbol string) string {
	return strings.NewReplacer("/", "-", ":", "-", " ", "", "\\", "-", "..", "").Replace(symbol)
}

// NewBot wires up state, exchange clients and the broker. logf receives every log line.
func NewBot(cfg *Config, dataDir string, logf func(string, ...any)) (*Bot, error) {
	if logf == nil {
		logf = log.Printf
	}
	st, err := LoadState(StateFile(dataDir, cfg.Mode, cfg.StrategyName, cfg.Symbol), cfg.PaperCash)
	if err != nil {
		return nil, fmt.Errorf("state: %w", err)
	}
	notifier := NewNotifier(cfg.TelegramToken, cfg.TelegramChatID, logf)

	dataEx, err := NewExchange(cfg.DataExchange, "", "")
	if err != nil {
		return nil, err
	}

	var broker Broker
	if cfg.Mode == "live" {
		if cfg.APIKey == "" || cfg.APISecret == "" {
			return nil, fmt.Errorf("API_KEY / API_SECRET belum diisi")
		}
		tradeEx, err := NewExchange(cfg.Exchange, cfg.APIKey, cfg.APISecret)
		if err != nil {
			return nil, err
		}
		lb, err := NewLiveBroker(tradeEx, cfg, notifier.Send)
		if err != nil {
			return nil, err
		}
		broker = lb
	} else {
		pubEx := dataEx
		if cfg.Exchange != cfg.DataExchange {
			if pubEx, err = NewExchange(cfg.Exchange, "", ""); err != nil {
				return nil, err
			}
		}
		broker = &PaperBroker{ex: pubEx, cfg: cfg, st: st}
	}

	if cfg.StrategyName == "trend" && cfg.Timeframe != "1d" {
		logf("PERINGATAN: strategi trend hanya dibacktest di TIMEFRAME=1d, sekarang %s", cfg.Timeframe)
	}
	return &Bot{cfg: cfg, st: st, broker: broker, data: dataEx, notify: notifier,
		tradesFile: TradesFile(dataDir, cfg.Mode, cfg.StrategyName, cfg.Symbol), logf: logf}, nil
}

func (b *Bot) Config() *Config   { return b.cfg }
func (b *Bot) Notify(msg string) { b.notify.Send(msg) }
func (b *Bot) SaveState() error  { return b.st.Save() }

// Describe is the start-up message.
func (b *Bot) Describe() string {
	cfg := b.cfg
	var detail string
	if cfg.StrategyName == "dca" {
		detail = fmt.Sprintf("DCA %s tiap %d hari", cfg.Money(cfg.DCAAmount), int(cfg.DCAEvery.Hours()/24))
	} else {
		detail = fmt.Sprintf("timeframe %s, ukuran posisi %s", cfg.Timeframe, cfg.Money(cfg.PositionSize))
	}
	return fmt.Sprintf("Bot mulai [%s] strategi %s, %s di %s, %s",
		strings.ToUpper(cfg.Mode), cfg.StrategyName, cfg.Symbol, cfg.Exchange, detail)
}

// Snapshot is a read-only view of the bot for the dashboard.
type Snapshot struct {
	Strategy      string  `json:"strategy"`
	Mode          string  `json:"mode"`
	Symbol        string  `json:"symbol"`
	Price         float64 `json:"price"`
	PriceDecimals int     `json:"priceDecimals"`
	InPosition    bool    `json:"inPosition"`
	PendingExit   bool    `json:"pendingExit"`
	Qty           float64 `json:"qty"`
	EntryPrice    float64 `json:"entryPrice"`
	Stop          float64 `json:"stop"`
	Target        float64 `json:"target"`
	Highest       float64 `json:"highest"`
	Cash          float64 `json:"cash"`     // paper only
	Equity        float64 `json:"equity"`   // paper only: cash + position value
	Invested      float64 `json:"invested"` // dca
	PositionValue float64 `json:"positionValue"`
	UnrealizedPnL float64 `json:"unrealizedPnl"`
	UnrealizedPct float64 `json:"unrealizedPct"`
	LastBar       string  `json:"lastBar"`
	LastDCA       string  `json:"lastDca"`
	UpdatedAt     string  `json:"updatedAt"`
}

func (b *Bot) Snapshot() Snapshot {
	st, cfg := b.st, b.cfg
	s := Snapshot{
		Strategy: cfg.StrategyName, Mode: cfg.Mode, Symbol: cfg.Symbol,
		Price: b.lastPrice, PriceDecimals: cfg.PriceDecimals,
		InPosition: st.InPosition, PendingExit: st.PendingExit,
		Qty: st.Qty, EntryPrice: st.EntryPrice, Stop: st.Stop, Target: st.Target, Highest: st.Highest,
		Invested: st.Invested, LastBar: st.LastBar, LastDCA: st.LastDCA,
		PositionValue: st.Qty * b.lastPrice,
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	switch {
	case cfg.StrategyName == "dca" && st.Invested > 0 && b.lastPrice > 0:
		s.UnrealizedPnL = s.PositionValue - st.Invested
		s.UnrealizedPct = s.UnrealizedPnL / st.Invested * 100
	case st.InPosition && st.EntryPrice > 0 && b.lastPrice > 0:
		cost := st.Qty * st.EntryPrice * (1 + cfg.Fee)
		s.UnrealizedPnL = st.Qty*b.lastPrice*(1-cfg.Fee) - cost
		s.UnrealizedPct = s.UnrealizedPnL / cost * 100
	}
	if cfg.Mode == "paper" {
		s.Cash = st.Cash
		s.Equity = st.Cash + s.PositionValue
	}
	return s
}

// Tick runs one check. Panics (e.g. from a library) are turned into errors.
func (b *Bot) Tick() (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return b.tick()
}

func (b *Bot) tick() error {
	price, err := b.broker.Price()
	if err != nil {
		return fmt.Errorf("ambil harga: %w", err)
	}
	b.lastPrice = price
	if b.cfg.StrategyName == "dca" {
		return b.tickDCA()
	}
	st := b.st

	// 1) Risk management every poll: retry failed exits, check stop / target on live price.
	if st.InPosition {
		switch {
		case st.PendingExit:
			if err := b.closePosition("retry"); err != nil {
				return err
			}
		case price <= st.Stop:
			if err := b.closePosition("stop"); err != nil {
				return err
			}
		case st.Target > 0 && price >= st.Target:
			if err := b.closePosition("target"); err != nil {
				return err
			}
		}
	}

	// 2) Strategy signals once per newly closed candle. Skip the download if no new candle can exist yet.
	tf, _ := timeframeMillis(b.cfg.Timeframe) // validated in LoadConfig
	now := time.Now().UnixMilli()
	expected := time.UnixMilli(now/tf*tf - tf).UTC().Format(time.RFC3339)
	if expected == st.LastBar {
		return nil
	}

	isTrend := b.cfg.StrategyName == "trend"
	need, minBars := b.cfg.EMA.Slow*4, b.cfg.EMA.Slow+2
	if isTrend {
		need, minBars = b.cfg.Trend.TrendLen*3, b.cfg.Trend.TrendLen+2 // 3x so EMA200 converges
	}
	candles, err := FetchClosedCandles(b.data, b.cfg.DataSymbol, b.cfg.Timeframe, need)
	if err != nil {
		return fmt.Errorf("ambil candle: %w", err)
	}
	if len(candles) < minBars {
		return fmt.Errorf("data candle kurang: %d (butuh >= %d)", len(candles), minBars)
	}
	var bars []Bar
	if isTrend {
		bars = AnalyzeTrend(candles, b.cfg.Trend)
	} else {
		bars = Analyze(candles, b.cfg.EMA)
	}

	last := bars[len(bars)-1]
	barID := time.UnixMilli(last.Time).UTC().Format(time.RFC3339)
	if barID == st.LastBar {
		return nil
	}
	st.LastBar = barID

	if isTrend {
		vols := ewmaVol(bars, 365*86_400_000/float64(tf))
		return b.onTrendBar(barID, last, vols[len(vols)-1])
	}
	return b.onEMABar(barID, last)
}

func (b *Bot) onTrendBar(barID string, last Bar, vol float64) error {
	cfg, st, p := b.cfg, b.st, b.cfg.Trend
	b.logf("%s close=%s ema%d=%s atr=%s posisi=%v",
		barID, fmtNum(last.Close, cfg.PriceDecimals), p.TrendLen, fmtNum(last.EMATrend, cfg.PriceDecimals),
		fmtNum(last.ATR, cfg.PriceDecimals), st.InPosition)

	if st.InPosition {
		if last.Exit {
			return b.closePosition("signal")
		}
		// Ratchet the trailing stop with the candle that just closed (never moves down).
		st.Highest = max(st.Highest, last.High)
		if newStop := st.Highest - p.TrailATR*last.ATR; newStop > st.Stop {
			st.Stop = newStop
			b.logf("trailing stop naik ke %s", fmtNum(st.Stop, cfg.PriceDecimals))
		}
		return nil
	}
	if last.Entry {
		frac := volFraction(cfg.VolTarget, vol)
		if frac < 1 {
			b.logf("volatilitas %.0f%% > target %.0f%%: ukuran posisi %.0f%% dari POSITION_SIZE",
				vol*100, cfg.VolTarget*100, frac*100)
		}
		return b.openPosition(p.TrailATR*last.ATR, 0, frac)
	}
	return nil
}

func (b *Bot) onEMABar(barID string, last Bar) error {
	st, p := b.st, b.cfg.EMA
	b.logf("%s close=%.2f ema%d=%.2f ema%d=%.2f rsi=%.1f posisi=%v",
		barID, last.Close, p.Fast, last.EMAFast, p.Slow, last.EMASlow, last.RSI, st.InPosition)

	switch {
	case st.InPosition && last.Exit:
		return b.closePosition("signal")
	case !st.InPosition && last.Entry:
		// ATR as a fraction of price, so it still works if DATA_SYMBOL differs from SYMBOL.
		atr := last.ATR / last.Close * b.lastPrice
		return b.openPosition(p.SLATR*atr, p.TPATR*atr, 1)
	}
	return nil
}

// FetchClosedCandles returns the most recent `n` candles, excluding the one still forming.
func FetchClosedCandles(ex *Exchange, symbol, timeframe string, n int) ([]Candle, error) {
	tf, err := timeframeMillis(timeframe)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	cs, err := ex.Candles(symbol, timeframe, now-int64(n+2)*tf, int64(n+2))
	if err != nil {
		return nil, err
	}
	closed := cs[:0]
	var prevTime int64 = -1
	for _, c := range cs {
		if c.Time+tf <= now && c.Time != prevTime {
			closed = append(closed, c)
			prevTime = c.Time
		}
	}
	if len(closed) > n {
		closed = closed[len(closed)-n:]
	}
	return closed, nil
}

// openPosition buys POSITION_SIZE. stop = fill - stopDist; target = fill + targetDist (0 = no target).
func (b *Bot) openPosition(stopDist, targetDist, frac float64) error {
	cfg, st := b.cfg, b.st
	free, err := b.broker.QuoteFree()
	if err != nil {
		return err
	}
	budget := min(cfg.PositionSize*frac, free)
	if budget < cfg.MinOrderCost {
		b.notify.Send(fmt.Sprintf("[%s] Sinyal BELI, tapi saldo tidak cukup (%s).", cfg.Symbol, cfg.Money(free)))
		return nil
	}
	qty, fill, err := b.broker.Buy(budget)
	if err != nil {
		return fmt.Errorf("beli: %w", err)
	}
	if qty <= 0 {
		b.notify.Send(fmt.Sprintf("[%s] Order beli tidak terisi.", cfg.Symbol))
		return nil
	}
	st.InPosition, st.PendingExit = true, false
	st.Qty, st.EntryPrice, st.Highest = qty, fill, fill
	st.Stop = fill - stopDist
	st.Target = 0
	if targetDist > 0 {
		st.Target = fill + targetDist
	}
	if err := st.Save(); err != nil { // save immediately: real money just moved
		b.notify.Send(fmt.Sprintf("Gagal simpan state: %v", err))
	}
	if err := LogTrade(b.tradesFile, "buy", cfg.Symbol, qty, fill, "signal", nil); err != nil {
		b.logf("log trade: %v", err)
	}
	target := "tanpa target (trailing stop)"
	if st.Target > 0 {
		target = fmtNum(st.Target, cfg.PriceDecimals)
	}
	b.notify.Send(fmt.Sprintf("[%s] BELI %.8f %s @ %s\nStop loss: %s | Target: %s",
		strings.ToUpper(cfg.Mode), qty, cfg.Symbol, fmtNum(fill, cfg.PriceDecimals),
		fmtNum(st.Stop, cfg.PriceDecimals), target))
	return nil
}

func (b *Bot) closePosition(reason string) error {
	cfg, st := b.cfg, b.st
	sold, fill, err := b.broker.Sell(st.Qty)
	if err != nil || sold <= 0 {
		st.PendingExit = true
		if err == nil {
			err = fmt.Errorf("order tidak terisi")
		}
		return fmt.Errorf("jual (%s) gagal, dicoba lagi tiap poll: %w", reason, err)
	}

	pnl := sold * (fill*(1-cfg.Fee) - st.EntryPrice*(1+cfg.Fee))
	if err := LogTrade(b.tradesFile, "sell", cfg.Symbol, sold, fill, reason, &pnl); err != nil {
		b.logf("log trade: %v", err)
	}
	sign := "+"
	if pnl < 0 {
		sign = ""
	}
	b.notify.Send(fmt.Sprintf("[%s] JUAL %.8f %s @ %s (%s)\nPnL: %s%s (%+.2f%%)",
		strings.ToUpper(cfg.Mode), sold, cfg.Symbol, fmtNum(fill, cfg.PriceDecimals), reason,
		sign, cfg.Money(pnl), (fill/st.EntryPrice-1)*100))

	remaining := st.Qty - sold
	if remaining*fill < cfg.MinOrderCost { // dust left: treat position as closed
		st.ResetPosition()
	} else {
		st.Qty = remaining
		st.PendingExit = true
	}
	return nil
}

// tickDCA buys DCA_AMOUNT every DCA_EVERY_DAYS. Never sells.
func (b *Bot) tickDCA() error {
	cfg, st := b.cfg, b.st
	now := time.Now().UTC()
	if st.LastDCA != "" {
		if last, err := time.Parse(time.RFC3339, st.LastDCA); err == nil && now.Before(last.Add(cfg.DCAEvery)) {
			return nil
		}
	}
	// On failure, retry in 1 hour instead of every poll (avoids notification spam).
	retryLater := func() { st.LastDCA = now.Add(-cfg.DCAEvery + time.Hour).Format(time.RFC3339) }

	free, err := b.broker.QuoteFree()
	if err != nil {
		retryLater()
		return err
	}
	if free < cfg.DCAAmount {
		retryLater()
		b.notify.Send(fmt.Sprintf("[%s] DCA: saldo tidak cukup (%s < %s). Dicoba lagi 1 jam.",
			cfg.Symbol, cfg.Money(free), cfg.Money(cfg.DCAAmount)))
		return nil
	}
	qty, fill, err := b.broker.Buy(cfg.DCAAmount)
	if err != nil || qty <= 0 {
		retryLater()
		if err == nil {
			err = fmt.Errorf("order tidak terisi")
		}
		return fmt.Errorf("DCA beli: %w", err)
	}
	st.Qty += qty
	st.Invested += cfg.DCAAmount
	st.LastDCA = now.Format(time.RFC3339)
	if err := st.Save(); err != nil {
		b.notify.Send(fmt.Sprintf("Gagal simpan state: %v", err))
	}
	if err := LogTrade(b.tradesFile, "buy", cfg.Symbol, qty, fill, "dca", nil); err != nil {
		b.logf("log trade: %v", err)
	}
	value := st.Qty * fill
	b.notify.Send(fmt.Sprintf("[%s] DCA BELI %.8f %s @ %s\nTotal: %.8f | Disetor: %s | Rata2: %s | Nilai: %s (%+.2f%%)",
		strings.ToUpper(cfg.Mode), qty, cfg.Symbol, fmtNum(fill, cfg.PriceDecimals),
		st.Qty, cfg.Money(st.Invested), fmtNum(st.Invested/st.Qty, cfg.PriceDecimals),
		cfg.Money(value), (value/st.Invested-1)*100))
	return nil
}
