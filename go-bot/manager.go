package tradingbot

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Strategies the dashboard can run. Each runs as its own bot with its own state file.
var Strategies = []string{"trend", "dca"}

// ---------------------------------------------------------------- log buffer

type LogLine struct {
	ID   int64  `json:"id"`
	Time string `json:"time"`
	Msg  string `json:"msg"`
}

// LogBuffer keeps the last N log lines in memory and mirrors them to the standard logger.
type LogBuffer struct {
	mu     sync.Mutex
	lines  []LogLine
	next   int64
	max    int
	prefix string
}

func NewLogBuffer(prefix string, max int) *LogBuffer {
	return &LogBuffer{prefix: prefix, max: max}
}

func (l *LogBuffer) Logf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	log.Printf("[%s] %s", l.prefix, msg)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.next++
	l.lines = append(l.lines, LogLine{ID: l.next, Time: time.Now().UTC().Format(time.RFC3339), Msg: msg})
	if len(l.lines) > 2*l.max { // trim occasionally so the backing array doesn't grow forever
		l.lines = append([]LogLine(nil), l.lines[len(l.lines)-l.max:]...)
	}
}

// Since returns lines with ID > after (at most max).
func (l *LogBuffer) Since(after int64) []LogLine {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []LogLine{}
	for _, line := range l.lines {
		if line.ID > after {
			out = append(out, line)
		}
	}
	if len(out) > l.max {
		out = out[len(out)-l.max:]
	}
	return out
}

// ---------------------------------------------------------------- manager

type ManagerOptions struct {
	DataDir    string // state, trade history, running.json
	EnvPath    string // settings file
	AllowLive  bool   // permit starting live bots at all
	ResumeLive bool   // auto-restart live bots that were running before a restart (VPS)
}

// Manager starts/stops bots in background goroutines and exposes their status.
type Manager struct {
	opts    ManagerOptions
	mu      sync.Mutex // serializes Start/Stop/Resume
	runners map[string]*runner

	candleMu sync.Mutex
	candleEx map[string]*Exchange
}

type runner struct {
	name string
	logs *LogBuffer

	mu        sync.Mutex
	running   bool
	stopping  bool
	mode      string
	startedAt string
	cancel    context.CancelFunc
	done      chan struct{}
	snap      *Snapshot
	lastErr   string
	// set while a settings restart is pending; Stop/StopAll clear it so a manual stop wins
	wantRestart bool
}

type BotInfo struct {
	Name      string    `json:"name"`
	Running   bool      `json:"running"`
	Stopping  bool      `json:"stopping"`
	Mode      string    `json:"mode"`
	StartedAt string    `json:"startedAt"`
	LastError string    `json:"lastError"`
	Snapshot  *Snapshot `json:"snapshot"`
}

func NewManager(opts ManagerOptions) (*Manager, error) {
	if err := os.MkdirAll(opts.DataDir, 0o700); err != nil {
		return nil, err
	}
	m := &Manager{opts: opts, runners: map[string]*runner{}, candleEx: map[string]*Exchange{}}
	for _, s := range Strategies {
		m.runners[s] = &runner{name: s, logs: NewLogBuffer(s, 1000)}
	}
	return m, nil
}

func (m *Manager) Options() ManagerOptions { return m.opts }

func (m *Manager) runningPath() string { return filepath.Join(m.opts.DataDir, "running.json") }

func (m *Manager) runner(name string) (*runner, error) {
	r, ok := m.runners[name]
	if !ok {
		return nil, fmt.Errorf("strategi tidak dikenal: %q", name)
	}
	return r, nil
}

// Start launches a bot. The bot keeps running until Stop / StopAll.
func (m *Manager) Start(name, mode string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.runner(name)
	if err != nil {
		return err
	}
	if mode != "paper" && mode != "live" {
		return fmt.Errorf("mode harus paper atau live")
	}
	if mode == "live" && !m.opts.AllowLive {
		return fmt.Errorf("mode live dinonaktifkan di instance ini (jalankan server dengan -allow-live)")
	}
	r.mu.Lock()
	busy := r.running
	r.mu.Unlock()
	if busy {
		return fmt.Errorf("bot %s masih berjalan / sedang berhenti", name)
	}

	cfg, err := LoadConfig(m.opts.EnvPath, map[string]string{"STRATEGY": name, "TRADING_MODE": mode})
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	b, err := NewBot(cfg, m.opts.DataDir, r.logs.Logf)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	r.mu.Lock()
	r.running, r.stopping, r.mode = true, false, mode
	r.startedAt = time.Now().UTC().Format(time.RFC3339)
	r.cancel, r.done, r.lastErr = cancel, done, ""
	r.mu.Unlock()

	go r.loop(ctx, b, cfg.PollInterval, done)
	return m.saveRunningLocked()
}

func (r *runner) loop(ctx context.Context, b *Bot, interval time.Duration, done chan struct{}) {
	defer func() {
		if p := recover(); p != nil {
			r.logs.Logf("PANIC, bot berhenti: %v", p)
		}
		r.mu.Lock()
		r.running, r.stopping = false, false
		r.mu.Unlock()
		close(done)
	}()

	b.Notify(b.Describe())
	for {
		err := b.Tick()
		if err != nil {
			b.Notify(fmt.Sprintf("[%s] Error: %v", b.Config().Symbol, err))
		}
		if serr := b.SaveState(); serr != nil {
			b.Notify(fmt.Sprintf("Gagal simpan state: %v", serr))
		}
		snap := b.Snapshot()
		r.mu.Lock()
		r.snap = &snap
		r.lastErr = ""
		if err != nil {
			r.lastErr = err.Error()
		}
		r.mu.Unlock()

		select {
		case <-ctx.Done():
			b.Notify("Bot dihentikan.")
			return
		case <-time.After(interval):
		}
	}
}

// Stop asks a bot to stop. It finishes its current tick first (never stops mid-order).
func (m *Manager) Stop(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.runner(name)
	if err != nil {
		return err
	}
	r.mu.Lock()
	if !r.running {
		r.mu.Unlock()
		return fmt.Errorf("bot %s tidak berjalan", name)
	}
	r.stopping, r.wantRestart = true, false
	r.cancel()
	r.mu.Unlock()
	return m.saveRunningLocked()
}

// UpdateSettings saves settings and applies them right away by restarting running bots
// (each finishes its current tick first). Returns the names of restarted bots.
//
// Changing exchange/coin/currency is refused while the trend bot holds an open position:
// the restarted bot would trade the new pair and stop managing the old position's stop.
func (m *Manager) UpdateSettings(values map[string]string) ([]string, error) {
	before, _ := LoadConfig(m.opts.EnvPath, map[string]string{"STRATEGY": "trend", "TRADING_MODE": "paper"})
	if before != nil && changesMarket(before, values) {
		for _, info := range m.List() {
			if info.Running && info.Snapshot != nil && info.Snapshot.InPosition {
				return nil, fmt.Errorf("bot %s masih punya posisi terbuka di %s. Stop bot / tunggu posisi tutup dulu sebelum ganti exchange, koin, atau currency",
					info.Name, info.Snapshot.Symbol)
			}
		}
	}
	if err := UpdateSettings(m.opts.EnvPath, values); err != nil {
		return nil, err
	}

	var restarted []string
	for _, info := range m.List() {
		if info.Running && !info.Stopping {
			restarted = append(restarted, info.Name)
			go m.restart(info.Name, info.Mode)
		}
	}
	return restarted, nil
}

func changesMarket(cfg *Config, values map[string]string) bool {
	differs := func(key, current string) bool {
		v, ok := values[key]
		return ok && strings.TrimSpace(v) != "" && !strings.EqualFold(strings.TrimSpace(v), current)
	}
	return differs("EXCHANGE", cfg.Exchange) || differs("BASE", cfg.Base()) || differs("CURRENCY", cfg.Quote())
}

// restart stops a bot, waits for it to finish its tick, then starts it with the new settings.
func (m *Manager) restart(name, mode string) {
	r := m.runners[name]
	r.mu.Lock()
	if !r.running {
		r.mu.Unlock()
		return
	}
	r.stopping, r.wantRestart = true, true
	r.cancel()
	done := r.done
	r.mu.Unlock()

	<-done
	r.mu.Lock()
	want := r.wantRestart
	r.wantRestart = false
	r.mu.Unlock()
	if !want { // user pressed Stop (or app is shutting down) meanwhile
		return
	}
	r.logs.Logf("Menerapkan pengaturan baru...")
	if err := m.Start(name, mode); err != nil {
		r.logs.Logf("Gagal start ulang setelah update pengaturan: %v", err)
		r.mu.Lock()
		r.lastErr = "gagal start ulang: " + err.Error()
		r.mu.Unlock()
	}
}

// StopAll stops every bot and waits (up to timeout) for them to finish. Used on shutdown;
// running.json is kept so the same bots resume on next start.
func (m *Manager) StopAll(timeout time.Duration) {
	m.mu.Lock()
	var waits []chan struct{}
	for _, r := range m.runners {
		r.mu.Lock()
		if r.running {
			r.stopping, r.wantRestart = true, false
			r.cancel()
			waits = append(waits, r.done)
		}
		r.mu.Unlock()
	}
	m.mu.Unlock()

	deadline := time.After(timeout)
	for _, d := range waits {
		select {
		case <-d:
		case <-deadline:
			log.Printf("timeout menunggu bot berhenti")
			return
		}
	}
}

// Resume restarts bots that were running before the last shutdown.
func (m *Manager) Resume() {
	data, err := os.ReadFile(m.runningPath())
	if err != nil {
		return
	}
	var running map[string]string
	if err := json.Unmarshal(data, &running); err != nil {
		log.Printf("running.json rusak: %v", err)
		return
	}
	for _, name := range Strategies {
		mode, ok := running[name]
		if !ok {
			continue
		}
		r := m.runners[name]
		if mode == "live" && !(m.opts.AllowLive && m.opts.ResumeLive) {
			r.logs.Logf("Bot live tidak dilanjutkan otomatis di sini. Start manual dari dashboard.")
			continue
		}
		if err := m.Start(name, mode); err != nil {
			r.logs.Logf("Gagal melanjutkan bot: %v", err)
		}
	}
}

func (m *Manager) saveRunningLocked() error {
	running := map[string]string{}
	for name, r := range m.runners {
		r.mu.Lock()
		if r.running && !r.stopping {
			running[name] = r.mode
		}
		r.mu.Unlock()
	}
	data, _ := json.MarshalIndent(running, "", "  ")
	tmp := m.runningPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.runningPath())
}

func (m *Manager) List() []BotInfo {
	out := make([]BotInfo, 0, len(Strategies))
	for _, name := range Strategies {
		r := m.runners[name]
		r.mu.Lock()
		info := BotInfo{Name: name, Running: r.running, Stopping: r.stopping, Mode: r.mode,
			StartedAt: r.startedAt, LastError: r.lastErr}
		if r.snap != nil {
			s := *r.snap
			info.Snapshot = &s
		}
		r.mu.Unlock()
		out = append(out, info)
	}
	return out
}

func (m *Manager) Logs(name string, after int64) ([]LogLine, error) {
	r, err := m.runner(name)
	if err != nil {
		return nil, err
	}
	return r.logs.Since(after), nil
}

// ---------------------------------------------------------------- history & chart data

type TradeRow struct {
	Time   string   `json:"time"`
	Side   string   `json:"side"`
	Symbol string   `json:"symbol"`
	Qty    float64  `json:"qty"`
	Price  float64  `json:"price"`
	Reason string   `json:"reason"`
	PnL    *float64 `json:"pnl"`
}

func (m *Manager) Trades(name, mode string) ([]TradeRow, error) {
	if _, err := m.runner(name); err != nil {
		return nil, err
	}
	if mode != "paper" && mode != "live" {
		return nil, fmt.Errorf("mode harus paper atau live")
	}
	cfg, err := LoadConfig(m.opts.EnvPath, map[string]string{"STRATEGY": name, "TRADING_MODE": mode})
	if err != nil {
		return nil, err
	}
	f, err := os.Open(TradesFile(m.opts.DataDir, mode, name, cfg.Symbol)) // history of the current pair
	if errors.Is(err, os.ErrNotExist) {
		return []TradeRow{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, err
	}
	rows := []TradeRow{}
	for i, rec := range records {
		if i == 0 || len(rec) < 7 { // header
			continue
		}
		qty, _ := strconv.ParseFloat(rec[3], 64)
		price, _ := strconv.ParseFloat(rec[4], 64)
		row := TradeRow{Time: rec[0], Side: rec[1], Symbol: rec[2], Qty: qty, Price: price, Reason: rec[5]}
		if p, err := strconv.ParseFloat(rec[6], 64); err == nil {
			row.PnL = &p
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type ChartCandle struct {
	Time  int64   `json:"time"` // open time, unix ms
	Open  float64 `json:"open"`
	High  float64 `json:"high"`
	Low   float64 `json:"low"`
	Close float64 `json:"close"`
	EMA   float64 `json:"ema"` // trend filter EMA
}

type ChartData struct {
	Symbol        string        `json:"symbol"`
	Timeframe     string        `json:"timeframe"`
	TimeframeMs   int64         `json:"timeframeMs"`
	PriceDecimals int           `json:"priceDecimals"`
	TrendLen      int           `json:"trendLen"`
	Candles       []ChartCandle `json:"candles"`
}

// Chart returns recent candles of the configured pair with the trend EMA.
func (m *Manager) Chart(limit int) (*ChartData, error) {
	cfg, err := LoadConfig(m.opts.EnvPath, map[string]string{"STRATEGY": "trend", "TRADING_MODE": "paper"})
	if err != nil {
		return nil, err
	}
	limit = min(max(limit, 30), 1000)
	fetch := min(limit+2*cfg.Trend.TrendLen, 1000) // extra history so the EMA converges

	m.candleMu.Lock()
	defer m.candleMu.Unlock()
	ex, ok := m.candleEx[cfg.DataExchange]
	if !ok {
		if ex, err = NewExchange(cfg.DataExchange, "", ""); err != nil {
			return nil, err
		}
		m.candleEx[cfg.DataExchange] = ex
	}
	candles, err := FetchClosedCandles(ex, cfg.DataSymbol, cfg.Timeframe, fetch)
	if err != nil {
		return nil, err
	}
	bars := AnalyzeTrend(candles, cfg.Trend)
	if len(bars) > limit {
		bars = bars[len(bars)-limit:]
	}
	tf, _ := timeframeMillis(cfg.Timeframe)
	out := &ChartData{Symbol: cfg.Symbol, Timeframe: cfg.Timeframe, TimeframeMs: tf,
		PriceDecimals: cfg.PriceDecimals, TrendLen: cfg.Trend.TrendLen, Candles: make([]ChartCandle, len(bars))}
	for i, b := range bars {
		out.Candles[i] = ChartCandle{Time: b.Time, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, EMA: b.EMATrend}
	}
	return out, nil
}
