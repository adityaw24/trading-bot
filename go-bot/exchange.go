package tradingbot

// All ccxt-specific code lives in this file. If a ccxt Go release changes its API,
// only this file needs fixing.

import (
	"fmt"
	"sort"

	ccxt "github.com/ccxt/ccxt/go/v4"
)

// ccxtClient is the subset of the ccxt typed exchange API this bot uses.
type ccxtClient interface {
	FetchTicker(symbol string, options ...ccxt.FetchTickerOptions) (ccxt.Ticker, error)
	FetchOHLCV(symbol string, options ...ccxt.FetchOHLCVOptions) ([]ccxt.OHLCV, error)
	FetchBalance(params ...any) (ccxt.Balances, error)
	CreateOrder(symbol string, typeVar string, side string, amount float64, options ...ccxt.CreateOrderOptions) (ccxt.Order, error)
	FetchOrder(id string, options ...ccxt.FetchOrderOptions) (ccxt.Order, error)
	CancelOrder(id string, options ...ccxt.CancelOrderOptions) (ccxt.Order, error)
}

type Exchange struct {
	ID string
	c  ccxtClient
}

type Ticker struct{ Last, Bid, Ask float64 }

type OrderResult struct {
	ID, Status             string
	Filled, Average, Price float64
}

// NewExchange creates a client. Pass empty key/secret for public data only.
// To support another exchange, add a case below (any exchange ccxt supports).
func NewExchange(id, apiKey, secret string) (*Exchange, error) {
	cfg := map[string]interface{}{"enableRateLimit": true}
	if apiKey != "" && secret != "" {
		cfg["apiKey"] = apiKey
		cfg["secret"] = secret
	}
	var c ccxtClient
	switch id {
	case "indodax":
		c = ccxt.NewIndodax(cfg)
	case "tokocrypto":
		c = ccxt.NewTokocrypto(cfg)
	case "binance":
		c = ccxt.NewBinance(cfg)
	default:
		return nil, fmt.Errorf("exchange %q belum didukung, tambahkan di exchange.go", id)
	}
	return &Exchange{ID: id, c: c}, nil
}

func f64(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (e *Exchange) Ticker(symbol string) (Ticker, error) {
	t, err := e.c.FetchTicker(symbol)
	if err != nil {
		return Ticker{}, err
	}
	return Ticker{Last: f64(t.Last), Bid: f64(t.Bid), Ask: f64(t.Ask)}, nil
}

// Candles returns candles sorted oldest first.
func (e *Exchange) Candles(symbol, timeframe string, since, limit int64) ([]Candle, error) {
	rows, err := e.c.FetchOHLCV(symbol,
		ccxt.WithFetchOHLCVTimeframe(timeframe),
		ccxt.WithFetchOHLCVSince(since),
		ccxt.WithFetchOHLCVLimit(limit),
	)
	if err != nil {
		return nil, err
	}
	out := make([]Candle, 0, len(rows))
	for _, r := range rows {
		out = append(out, Candle{Time: r.Timestamp, Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Volume: r.Volume})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time < out[j].Time })
	return out, nil
}

func (e *Exchange) FreeBalance(currency string) (float64, error) {
	b, err := e.c.FetchBalance()
	if err != nil {
		return 0, err
	}
	return f64(b.Free[currency]), nil
}

func toResult(o ccxt.Order) OrderResult {
	return OrderResult{ID: str(o.Id), Status: str(o.Status), Filled: f64(o.Filled), Average: f64(o.Average), Price: f64(o.Price)}
}

func (e *Exchange) LimitOrder(symbol, side string, amount, price float64) (OrderResult, error) {
	o, err := e.c.CreateOrder(symbol, "limit", side, amount, ccxt.WithCreateOrderPrice(price))
	if err != nil {
		return OrderResult{}, err
	}
	return toResult(o), nil
}

func (e *Exchange) GetOrder(symbol, id string) (OrderResult, error) {
	o, err := e.c.FetchOrder(id, ccxt.WithFetchOrderSymbol(symbol))
	if err != nil {
		return OrderResult{}, err
	}
	return toResult(o), nil
}

func (e *Exchange) Cancel(symbol, id, side string) error {
	opts := []ccxt.CancelOrderOptions{ccxt.WithCancelOrderSymbol(symbol)}
	if e.ID == "indodax" { // indodax requires the order side to cancel
		opts = append(opts, ccxt.WithCancelOrderParams(map[string]interface{}{"side": side}))
	}
	_, err := e.c.CancelOrder(id, opts...)
	return err
}
