package tradingbot

import (
	"strings"
	"testing"
)

func TestQuoteAndMoney(t *testing.T) {
	cases := []struct{ symbol, base, quote, money string }{
		{"BTC/IDR", "BTC", "IDR", "Rp 1,500,000"},
		{"BTC/USDT", "BTC", "USDT", "1,500,000.00 USDT"},
		{"BTC/USDT:USDT", "BTC", "USDT", "1,500,000.00 USDT"},
	}
	for _, c := range cases {
		cfg := &Config{Symbol: c.symbol}
		if cfg.Base() != c.base || cfg.Quote() != c.quote || cfg.Money(1_500_000) != c.money {
			t.Fatalf("%s: got %s / %s / %s", c.symbol, cfg.Base(), cfg.Quote(), cfg.Money(1_500_000))
		}
	}
}

func TestSymbolFromBaseAndCurrency(t *testing.T) {
	cases := []struct {
		vars map[string]string
		want string
	}{
		{map[string]string{}, "BTC/IDR"},
		{map[string]string{"SYMBOL": "ETH/USDT"}, "ETH/USDT"},
		{map[string]string{"CURRENCY": "usdt"}, "BTC/USDT"},
		{map[string]string{"SYMBOL": "ETH/IDR", "CURRENCY": "USDT"}, "ETH/USDT"},
		{map[string]string{"BASE": "eth", "CURRENCY": "IDR"}, "ETH/IDR"},
	}
	for _, c := range cases {
		if got := symbolFrom(&envReader{overrides: c.vars}); got != c.want {
			t.Fatalf("%v: got %s, want %s", c.vars, got, c.want)
		}
	}
}

func TestSettingsCurrencyWritesSymbol(t *testing.T) {
	path := t.TempDir() + "/.env"
	if err := WriteEnvFile(path, map[string]string{"SYMBOL": "BTC/IDR"}); err != nil {
		t.Fatal(err)
	}
	if err := UpdateSettings(path, map[string]string{"CURRENCY": "USDT", "PRICE_DECIMALS": "2",
		"POSITION_SIZE": "30", "DCA_AMOUNT": "10", "MIN_ORDER_COST": "5"}); err != nil {
		t.Fatal(err)
	}
	got, _ := ReadEnvFile(path)
	if got["SYMBOL"] != "BTC/USDT" || got["CURRENCY"] != "USDT" {
		t.Fatalf("SYMBOL=%q CURRENCY=%q", got["SYMBOL"], got["CURRENCY"])
	}
}

func TestChangesMarket(t *testing.T) {
	cfg := &Config{Exchange: "indodax", Symbol: "BTC/IDR"}
	same := map[string]string{"EXCHANGE": "indodax", "BASE": "btc", "CURRENCY": "IDR", "FEE": "0.001"}
	if changesMarket(cfg, same) {
		t.Fatal("same market (case-insensitive) must not count as a change")
	}
	if !changesMarket(cfg, map[string]string{"CURRENCY": "USDT"}) {
		t.Fatal("currency change not detected")
	}
	if !changesMarket(cfg, map[string]string{"EXCHANGE": "tokocrypto"}) {
		t.Fatal("exchange change not detected")
	}
}

func TestFilesArePerSymbol(t *testing.T) {
	a := StateFile("d", "paper", "trend", "BTC/IDR")
	b := StateFile("d", "paper", "trend", "BTC/USDT")
	if a == b || !strings.HasSuffix(a, "state_paper_trend_BTC-IDR.json") {
		t.Fatalf("unexpected state files: %s, %s", a, b)
	}
	if strings.Contains(StateFile("d", "paper", "trend", "../../etc/passwd"), "..") {
		t.Fatal("symbol must not allow path traversal")
	}
}
