package tradingbot

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Mode           string // "paper" or "live"
	StrategyName   string // "trend", "dca", or "ema"
	Exchange       string // exchange used for trading (ccxt id)
	Symbol         string // e.g. BTC/IDR
	DataExchange   string // exchange used for candles/signals (defaults to Exchange)
	DataSymbol     string
	Timeframe      string
	PositionSize   float64 // quote currency per trade (e.g. IDR)
	PaperCash      float64
	Fee            float64 // per side, 0.003 = 0.3%
	Slippage       float64 // limit price buffer, 0.003 = 0.3%
	MinOrderCost   float64 // exchange minimum order value in quote currency
	AmountDecimals int     // decimals allowed for order amount (BTC: 8)
	PriceDecimals  int     // decimals allowed for price (IDR: 0, USDT: 2)
	PollInterval   time.Duration
	APIKey         string
	APISecret      string
	TelegramToken  string
	TelegramChatID string
	EMA            StrategyParams
	Trend          TrendParams
	VolTarget      float64
	DCAAmount      float64       // quote currency per DCA buy
	DCAEvery       time.Duration // time between DCA buys
}

// LoadConfig reads settings. Precedence: overrides > environment variables > env file > defaults.
// A missing env file is fine (defaults are used).
func LoadConfig(envPath string, overrides map[string]string) (*Config, error) {
	file, err := ReadEnvFile(envPath)
	if err != nil {
		return nil, err
	}
	e := &envReader{file: file, overrides: overrides}
	c := &Config{
		Mode:           strings.ToLower(e.getStr("TRADING_MODE", "paper")),
		StrategyName:   strings.ToLower(e.getStr("STRATEGY", "trend")),
		Exchange:       e.getStr("EXCHANGE", "indodax"),
		Symbol:         symbolFrom(e),
		Timeframe:      e.getStr("TIMEFRAME", "1d"),
		PositionSize:   e.getFloat("POSITION_SIZE", 500_000),
		PaperCash:      e.getFloat("PAPER_CASH", 10_000_000),
		Fee:            e.getFloat("FEE", 0.003),
		Slippage:       e.getFloat("SLIPPAGE", 0.003),
		MinOrderCost:   e.getFloat("MIN_ORDER_COST", 10_000),
		AmountDecimals: e.getInt("AMOUNT_DECIMALS", 8),
		PriceDecimals:  e.getInt("PRICE_DECIMALS", 0),
		PollInterval:   time.Duration(e.getInt("POLL_SECONDS", 60)) * time.Second,
		APIKey:         e.getStr("API_KEY", ""),
		APISecret:      e.getStr("API_SECRET", ""),
		TelegramToken:  e.getStr("TELEGRAM_BOT_TOKEN", ""),
		TelegramChatID: e.getStr("TELEGRAM_CHAT_ID", ""),
		EMA: StrategyParams{
			Fast:   e.getInt("EMA_FAST", 20),
			Slow:   e.getInt("EMA_SLOW", 50),
			RSILen: e.getInt("RSI_LEN", 14),
			RSIMax: e.getFloat("RSI_MAX", 70),
			ATRLen: e.getInt("ATR_LEN", 14),
			SLATR:  e.getFloat("SL_ATR", 2.0),
			TPATR:  e.getFloat("TP_ATR", 4.0),
		},
		Trend: TrendParams{
			TrendLen:    e.getInt("TREND_LEN", 200),
			BreakoutLen: e.getInt("BREAKOUT_LEN", 20),
			ATRLen:      e.getInt("ATR_LEN", 14),
			TrailATR:    e.getFloat("TRAIL_ATR", 3.0),
		},
		VolTarget: e.getFloat("VOL_TARGET", 0),
		DCAAmount: e.getFloat("DCA_AMOUNT", 100_000),
		DCAEvery:  time.Duration(e.getInt("DCA_EVERY_DAYS", 7)) * 24 * time.Hour,
	}
	c.DataExchange = e.getStr("DATA_EXCHANGE", c.Exchange)
	c.DataSymbol = e.getStr("DATA_SYMBOL", c.Symbol)
	if e.err != nil {
		return nil, e.err
	}

	switch {
	case c.Mode != "paper" && c.Mode != "live":
		return nil, fmt.Errorf("TRADING_MODE harus 'paper' atau 'live', bukan %q", c.Mode)
	case c.Fee < 0 || c.Fee > 0.05 || c.Slippage < 0 || c.Slippage > 0.05:
		return nil, fmt.Errorf("FEE dan SLIPPAGE harus antara 0 dan 0.05")
	case c.PollInterval < 10*time.Second:
		return nil, fmt.Errorf("POLL_SECONDS minimal 10 (hindari kena rate limit)")
	case !strings.Contains(c.Symbol, "/"):
		return nil, fmt.Errorf("SYMBOL harus format BASE/QUOTE, mis. BTC/IDR")
	case c.PaperCash < 0 || c.MinOrderCost < 0:
		return nil, fmt.Errorf("PAPER_CASH dan MIN_ORDER_COST tidak boleh negatif")
	case c.AmountDecimals < 0 || c.AmountDecimals > 12 || c.PriceDecimals < 0 || c.PriceDecimals > 12:
		return nil, fmt.Errorf("AMOUNT_DECIMALS dan PRICE_DECIMALS harus 0-12")
	case c.VolTarget < 0 || c.VolTarget > 5:
		return nil, fmt.Errorf("VOL_TARGET harus antara 0 (mati) dan 5; contoh 0.6 = 60%% per tahun")
	}

	switch c.StrategyName {
	case "trend":
		t := c.Trend
		if t.TrendLen <= 0 || t.BreakoutLen <= 0 || t.ATRLen <= 0 || t.TrailATR <= 0 {
			return nil, fmt.Errorf("TREND_LEN, BREAKOUT_LEN, ATR_LEN, TRAIL_ATR harus > 0")
		}
		// Trailing stop uses candle highs, so candles must be of the traded pair.
		if c.DataExchange != c.Exchange || c.DataSymbol != c.Symbol {
			return nil, fmt.Errorf("strategi trend butuh DATA_EXCHANGE/DATA_SYMBOL sama dengan EXCHANGE/SYMBOL (kosongkan saja)")
		}
	case "ema":
		s := c.EMA
		if s.Fast <= 0 || s.Fast >= s.Slow {
			return nil, fmt.Errorf("EMA_FAST harus > 0 dan lebih kecil dari EMA_SLOW")
		}
		if s.RSILen <= 0 || s.ATRLen <= 0 || s.SLATR <= 0 || s.TPATR <= 0 {
			return nil, fmt.Errorf("RSI_LEN, ATR_LEN, SL_ATR, TP_ATR harus > 0")
		}
	case "dca":
		if c.DCAAmount < c.MinOrderCost || c.DCAAmount <= 0 {
			return nil, fmt.Errorf("DCA_AMOUNT harus > 0 dan >= MIN_ORDER_COST (%v)", c.MinOrderCost)
		}
		if c.DCAEvery < 24*time.Hour {
			return nil, fmt.Errorf("DCA_EVERY_DAYS minimal 1")
		}
	default:
		return nil, fmt.Errorf("STRATEGY harus 'trend', 'dca', atau 'ema', bukan %q", c.StrategyName)
	}
	if c.StrategyName != "dca" && c.PositionSize <= 0 {
		return nil, fmt.Errorf("POSITION_SIZE harus > 0")
	}
	if _, err := timeframeMillis(c.Timeframe); err != nil {
		return nil, err
	}
	return c, nil
}

// symbolFrom builds the pair from BASE + CURRENCY (e.g. BTC + IDR -> BTC/IDR).
// SYMBOL is still accepted (older .env files); BASE/CURRENCY take precedence when set.
func symbolFrom(e *envReader) string {
	symbol := e.getStr("SYMBOL", "BTC/IDR")
	base := strings.ToUpper(e.getStr("BASE", ""))
	currency := strings.ToUpper(e.getStr("CURRENCY", ""))
	if base == "" && currency == "" {
		return symbol
	}
	b, q, _ := strings.Cut(symbol, "/")
	if base == "" {
		base = b
	}
	if currency == "" {
		currency = q
	}
	return base + "/" + currency
}

// Base and Quote split the symbol, e.g. BTC/USDT -> BTC, USDT. All money amounts in the
// config (POSITION_SIZE, DCA_AMOUNT, MIN_ORDER_COST, PAPER_CASH) are in the quote currency.
func (c *Config) Base() string {
	base, _, _ := strings.Cut(c.Symbol, "/")
	return base
}

func (c *Config) Quote() string {
	_, quote, _ := strings.Cut(c.Symbol, "/")
	quote, _, _ = strings.Cut(quote, ":")
	return quote
}

// Money formats an amount in the quote currency, e.g. "Rp 500,000" or "30.00 USDT".
func (c *Config) Money(v float64) string {
	if q := c.Quote(); q != "IDR" {
		return fmtNum(v, 2) + " " + q
	}
	return "Rp " + fmtNum(v, 0)
}

// timeframeMillis converts "1m", "15m", "4h", "1d", "1w" to milliseconds.
func timeframeMillis(tf string) (int64, error) {
	if len(tf) < 2 {
		return 0, fmt.Errorf("timeframe tidak valid: %q", tf)
	}
	n, err := strconv.Atoi(tf[:len(tf)-1])
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("timeframe tidak valid: %q", tf)
	}
	unit := map[byte]int64{'m': 60_000, 'h': 3_600_000, 'd': 86_400_000, 'w': 604_800_000}[tf[len(tf)-1]]
	if unit == 0 {
		return 0, fmt.Errorf("timeframe tidak valid: %q (pakai m, h, d, atau w)", tf)
	}
	return int64(n) * unit, nil
}

type envReader struct {
	file, overrides map[string]string
	err             error
}

func (e *envReader) getStr(k, def string) string {
	if v := strings.TrimSpace(e.overrides[k]); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	if v := strings.TrimSpace(e.file[k]); v != "" {
		return v
	}
	return def
}

func (e *envReader) getFloat(k string, def float64) float64 {
	v := e.getStr(k, "")
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(v, "_", ""), 64)
	if err != nil && e.err == nil {
		e.err = fmt.Errorf("%s bukan angka: %q", k, v)
	}
	return f
}

func (e *envReader) getInt(k string, def int) int {
	v := e.getStr(k, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(strings.ReplaceAll(v, "_", ""))
	if err != nil && e.err == nil {
		e.err = fmt.Errorf("%s bukan bilangan bulat: %q", k, v)
	}
	return n
}
