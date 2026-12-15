package tradingbot

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Manual paper trading: the user clicks Buy/Sell in the dashboard with virtual money at the
// live exchange price. Simulation only: nothing here sends orders to the exchange.
//
// Fills: buy at the ask, sell at the bid (falls back to last), minus FEE per side,
// so the spread and fees are felt like in real trading.

const maxManualTrades = 2000

var manualMu sync.Mutex

type ManualTrade struct {
	Time  string   `json:"time"` // RFC3339
	Side  string   `json:"side"` // "buy" | "sell"
	Qty   float64  `json:"qty"`
	Price float64  `json:"price"`
	Fee   float64  `json:"fee"`   // in quote currency
	Total float64  `json:"total"` // buy: cash spent incl. fee; sell: cash received after fee
	PnL   *float64 `json:"pnl"`   // sells only
}

type ManualState struct {
	Symbol   string        `json:"symbol"`
	Initial  float64       `json:"initial"`
	Cash     float64       `json:"cash"`
	Qty      float64       `json:"qty"`
	AvgCost  float64       `json:"avgCost"` // per unit, incl. buy fee
	Realized float64       `json:"realized"`
	Trades   []ManualTrade `json:"trades"`
}

type ManualSnapshot struct {
	ManualState
	Price          float64 `json:"price"`
	Bid            float64 `json:"bid"`
	Ask            float64 `json:"ask"`
	PriceError     string  `json:"priceError,omitempty"`
	Value          float64 `json:"value"`  // qty at the bid
	Equity         float64 `json:"equity"` // cash + value
	Unrealized     float64 `json:"unrealized"`
	UnrealizedPct  float64 `json:"unrealizedPct"` // fraction
	Return         float64 `json:"return"`        // equity / initial - 1
	Fee            float64 `json:"fee"`
	MinOrderCost   float64 `json:"minOrderCost"`
	PriceDecimals  int     `json:"priceDecimals"`
	AmountDecimals int     `json:"amountDecimals"`
}

func (m *Manager) manualPath(symbol string) string {
	return filepath.Join(m.opts.DataDir, fmt.Sprintf("manual_paper_%s.json", symbolSlug(symbol)))
}

func (m *Manager) loadManual(cfg *Config) (*ManualState, error) {
	b, err := os.ReadFile(m.manualPath(cfg.Symbol))
	if errors.Is(err, os.ErrNotExist) {
		return &ManualState{Symbol: cfg.Symbol, Initial: cfg.PaperCash, Cash: cfg.PaperCash, Trades: []ManualTrade{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var st ManualState
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, fmt.Errorf("file simulasi rusak: %w", err)
	}
	if st.Trades == nil {
		st.Trades = []ManualTrade{}
	}
	return &st, nil
}

func (m *Manager) saveManual(st *ManualState) error {
	if len(st.Trades) > maxManualTrades {
		st.Trades = st.Trades[len(st.Trades)-maxManualTrades:]
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	path := m.manualPath(st.Symbol)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (m *Manager) manualConfig() (*Config, error) {
	return LoadConfig(m.opts.EnvPath, map[string]string{"STRATEGY": "trend", "TRADING_MODE": "paper"})
}

// manualTicker fetches the live price with a public (keyless) client.
func (m *Manager) manualTicker(cfg *Config) (Ticker, error) {
	m.candleMu.Lock()
	defer m.candleMu.Unlock()
	ex, ok := m.candleEx[cfg.Exchange]
	if !ok {
		var err error
		if ex, err = NewExchange(cfg.Exchange, "", ""); err != nil {
			return Ticker{}, err
		}
		m.candleEx[cfg.Exchange] = ex
	}
	t, err := ex.Ticker(cfg.Symbol)
	if err != nil {
		return Ticker{}, err
	}
	if t.Last <= 0 && t.Bid <= 0 && t.Ask <= 0 {
		return Ticker{}, errors.New("harga dari exchange kosong")
	}
	if t.Last <= 0 {
		t.Last = math.Max(t.Bid, t.Ask)
	}
	if t.Bid <= 0 {
		t.Bid = t.Last
	}
	if t.Ask <= 0 {
		t.Ask = t.Last
	}
	return t, nil
}

func manualSnapshot(cfg *Config, st *ManualState, t Ticker, priceErr error) *ManualSnapshot {
	s := &ManualSnapshot{ManualState: *st, Price: t.Last, Bid: t.Bid, Ask: t.Ask, Fee: cfg.Fee,
		MinOrderCost: cfg.MinOrderCost, PriceDecimals: cfg.PriceDecimals, AmountDecimals: cfg.AmountDecimals}
	if priceErr != nil {
		s.PriceError = priceErr.Error()
	}
	s.Value = st.Qty * t.Bid * (1 - cfg.Fee)
	s.Equity = st.Cash + s.Value
	if cost := st.Qty * st.AvgCost; cost > 0 {
		s.Unrealized = s.Value - cost
		s.UnrealizedPct = s.Value/cost - 1
	}
	if st.Initial > 0 {
		s.Return = s.Equity/st.Initial - 1
	}
	return s
}

// ManualStatus returns the simulated account at the current price.
func (m *Manager) ManualStatus() (*ManualSnapshot, error) {
	cfg, err := m.manualConfig()
	if err != nil {
		return nil, err
	}
	t, priceErr := m.manualTicker(cfg)
	manualMu.Lock()
	defer manualMu.Unlock()
	st, err := m.loadManual(cfg)
	if err != nil {
		return nil, err
	}
	return manualSnapshot(cfg, st, t, priceErr), nil
}

// ManualBuy spends `amount` of quote currency (fee included) at the ask.
func (m *Manager) ManualBuy(amount float64) (*ManualSnapshot, error) {
	cfg, err := m.manualConfig()
	if err != nil {
		return nil, err
	}
	if !(amount > 0) || math.IsInf(amount, 0) {
		return nil, errors.New("nominal beli harus lebih dari 0")
	}
	t, err := m.manualTicker(cfg)
	if err != nil {
		return nil, fmt.Errorf("ambil harga: %w", err)
	}
	manualMu.Lock()
	defer manualMu.Unlock()
	st, err := m.loadManual(cfg)
	if err != nil {
		return nil, err
	}
	if amount > st.Cash+1e-9 {
		return nil, fmt.Errorf("saldo tidak cukup: sisa %s", cfg.Money(st.Cash))
	}
	if amount < cfg.MinOrderCost {
		return nil, fmt.Errorf("minimal order %s", cfg.Money(cfg.MinOrderCost))
	}
	qty := floorDec(amount/(t.Ask*(1+cfg.Fee)), cfg.AmountDecimals)
	if qty <= 0 {
		return nil, errors.New("nominal terlalu kecil untuk 1 unit terkecil")
	}
	gross := qty * t.Ask
	fee := gross * cfg.Fee
	total := gross + fee
	st.AvgCost = (st.AvgCost*st.Qty + total) / (st.Qty + qty)
	st.Qty += qty
	st.Cash -= total
	st.Trades = append(st.Trades, ManualTrade{Time: time.Now().UTC().Format(time.RFC3339), Side: "buy",
		Qty: qty, Price: t.Ask, Fee: fee, Total: total})
	if err := m.saveManual(st); err != nil {
		return nil, err
	}
	return manualSnapshot(cfg, st, t, nil), nil
}

// ManualSell sells `qty` units (capped at what is held) at the bid.
func (m *Manager) ManualSell(qty float64) (*ManualSnapshot, error) {
	cfg, err := m.manualConfig()
	if err != nil {
		return nil, err
	}
	if !(qty > 0) || math.IsInf(qty, 0) {
		return nil, errors.New("jumlah jual harus lebih dari 0")
	}
	t, err := m.manualTicker(cfg)
	if err != nil {
		return nil, fmt.Errorf("ambil harga: %w", err)
	}
	manualMu.Lock()
	defer manualMu.Unlock()
	st, err := m.loadManual(cfg)
	if err != nil {
		return nil, err
	}
	if st.Qty <= 0 {
		return nil, fmt.Errorf("tidak ada %s untuk dijual", cfg.Base())
	}
	sellAll := qty >= st.Qty-1e-12
	if sellAll {
		qty = st.Qty
	} else {
		qty = floorDec(qty, cfg.AmountDecimals)
		if qty <= 0 {
			return nil, errors.New("jumlah jual terlalu kecil")
		}
		if qty*t.Bid < cfg.MinOrderCost {
			return nil, fmt.Errorf("minimal order %s (atau jual semua)", cfg.Money(cfg.MinOrderCost))
		}
	}
	gross := qty * t.Bid
	fee := gross * cfg.Fee
	total := gross - fee
	pnl := total - st.AvgCost*qty
	st.Cash += total
	st.Realized += pnl
	st.Qty -= qty
	if sellAll || st.Qty < 1e-12 {
		st.Qty, st.AvgCost = 0, 0
	}
	st.Trades = append(st.Trades, ManualTrade{Time: time.Now().UTC().Format(time.RFC3339), Side: "sell",
		Qty: qty, Price: t.Bid, Fee: fee, Total: total, PnL: &pnl})
	if err := m.saveManual(st); err != nil {
		return nil, err
	}
	return manualSnapshot(cfg, st, t, nil), nil
}

// ManualReset starts the simulated account over with `cash` (0 = PAPER_CASH).
func (m *Manager) ManualReset(cash float64) (*ManualSnapshot, error) {
	cfg, err := m.manualConfig()
	if err != nil {
		return nil, err
	}
	if cash <= 0 || math.IsInf(cash, 0) || math.IsNaN(cash) {
		cash = cfg.PaperCash
	}
	t, priceErr := m.manualTicker(cfg)
	manualMu.Lock()
	defer manualMu.Unlock()
	st := &ManualState{Symbol: cfg.Symbol, Initial: cash, Cash: cash, Trades: []ManualTrade{}}
	if err := m.saveManual(st); err != nil {
		return nil, err
	}
	return manualSnapshot(cfg, st, t, priceErr), nil
}
