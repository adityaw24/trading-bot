package tradingbot

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Broker executes orders. PaperBroker simulates with real prices; LiveBroker sends real orders.
type Broker interface {
	Price() (float64, error)
	QuoteFree() (float64, error)
	Buy(quoteAmount float64) (qty, fillPrice float64, err error)
	Sell(qty float64) (sold, fillPrice float64, err error)
}

func lastPrice(ex *Exchange, symbol string) (float64, error) {
	t, err := ex.Ticker(symbol)
	if err != nil {
		return 0, err
	}
	if t.Last <= 0 {
		return 0, fmt.Errorf("harga %s tidak valid: %v", symbol, t.Last)
	}
	return t.Last, nil
}

// ---------------------------------------------------------------- paper

type PaperBroker struct {
	ex  *Exchange
	cfg *Config
	st  *State
}

func (b *PaperBroker) Price() (float64, error)     { return lastPrice(b.ex, b.cfg.Symbol) }
func (b *PaperBroker) QuoteFree() (float64, error) { return b.st.Cash, nil }

func (b *PaperBroker) Buy(quote float64) (float64, float64, error) {
	price, err := b.Price()
	if err != nil {
		return 0, 0, err
	}
	quote = min(quote, b.st.Cash)
	fill := price * (1 + b.cfg.Slippage)
	qty := quote / (fill * (1 + b.cfg.Fee))
	b.st.Cash -= quote
	return qty, fill, nil
}

func (b *PaperBroker) Sell(qty float64) (float64, float64, error) {
	price, err := b.Price()
	if err != nil {
		return 0, 0, err
	}
	fill := price * (1 - b.cfg.Slippage)
	b.st.Cash += qty * fill * (1 - b.cfg.Fee)
	return qty, fill, nil
}

// ---------------------------------------------------------------- live

// LiveBroker uses limit orders with a price buffer (not market orders), so a sudden
// spike cannot fill at a terrible price. Unfilled remainder is cancelled after ~60s.
type LiveBroker struct {
	ex          *Exchange
	cfg         *Config
	base, quote string
	warn        func(string)
}

func NewLiveBroker(ex *Exchange, cfg *Config, warn func(string)) (*LiveBroker, error) {
	base, quote, ok := strings.Cut(cfg.Symbol, "/")
	if !ok || strings.Contains(quote, ":") {
		return nil, fmt.Errorf("hanya pair spot BASE/QUOTE yang didukung, bukan %q", cfg.Symbol)
	}
	return &LiveBroker{ex: ex, cfg: cfg, base: base, quote: quote, warn: warn}, nil
}

func (b *LiveBroker) Price() (float64, error) { return lastPrice(b.ex, b.cfg.Symbol) }

func (b *LiveBroker) QuoteFree() (float64, error) { return b.ex.FreeBalance(b.quote) }

func (b *LiveBroker) Buy(quote float64) (float64, float64, error) {
	t, err := b.ex.Ticker(b.cfg.Symbol)
	if err != nil {
		return 0, 0, err
	}
	ask := t.Ask
	if ask <= 0 {
		ask = t.Last
	}
	if ask <= 0 {
		return 0, 0, fmt.Errorf("harga ask tidak valid")
	}
	limit := ask * (1 + b.cfg.Slippage)
	return b.place("buy", quote/(limit*(1+b.cfg.Fee)), limit)
}

func (b *LiveBroker) Sell(qty float64) (float64, float64, error) {
	free, err := b.ex.FreeBalance(b.base)
	if err != nil {
		return 0, 0, err
	}
	qty = min(qty, free) // never sell coins the bot didn't buy
	t, err := b.ex.Ticker(b.cfg.Symbol)
	if err != nil {
		return 0, 0, err
	}
	bid := t.Bid
	if bid <= 0 {
		bid = t.Last
	}
	if bid <= 0 {
		return 0, 0, fmt.Errorf("harga bid tidak valid")
	}
	return b.place("sell", qty, bid*(1-b.cfg.Slippage))
}

func orderDone(status string) bool {
	switch status {
	case "closed", "canceled", "cancelled", "expired", "rejected":
		return true
	}
	return false
}

func (b *LiveBroker) place(side string, amount, limit float64) (float64, float64, error) {
	sym := b.cfg.Symbol
	amount = floorDec(amount, b.cfg.AmountDecimals)
	limit = roundDec(limit, b.cfg.PriceDecimals)
	if amount <= 0 || amount*limit < b.cfg.MinOrderCost {
		return 0, 0, fmt.Errorf("order %s terlalu kecil: %v @ %v (minimal %v)", side, amount, limit, b.cfg.MinOrderCost)
	}

	o, err := b.ex.LimitOrder(sym, side, amount, limit)
	if err != nil {
		return 0, 0, fmt.Errorf("gagal pasang order %s: %w", side, err)
	}
	if o.ID == "" {
		b.warn(fmt.Sprintf("Order %s %s terkirim tapi tanpa ID. Cek manual di exchange!", side, sym))
		return 0, 0, fmt.Errorf("order tanpa ID")
	}

	for i := 0; i < 12 && !orderDone(o.Status); i++ {
		time.Sleep(5 * time.Second)
		if latest, err := b.ex.GetOrder(sym, o.ID); err == nil {
			o = latest
		}
	}
	if !orderDone(o.Status) {
		if err := b.ex.Cancel(sym, o.ID, side); err != nil {
			b.warn(fmt.Sprintf("Gagal cancel sisa order %s (%s): %v. Cek manual di exchange!", o.ID, side, err))
		}
		if latest, err := b.ex.GetOrder(sym, o.ID); err == nil {
			o = latest
		}
	}

	avg := o.Average
	if avg <= 0 {
		avg = o.Price
	}
	if avg <= 0 {
		avg = limit
	}
	// Return the filled amount even if cancel failed: coins already traded must be tracked.
	return o.Filled, avg, nil
}

// ---------------------------------------------------------------- number helpers

func floorDec(v float64, dec int) float64 {
	p := math.Pow10(dec)
	return math.Floor(v*p) / p
}

func roundDec(v float64, dec int) float64 {
	p := math.Pow10(dec)
	return math.Round(v*p) / p
}
