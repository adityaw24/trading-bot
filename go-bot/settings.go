package tradingbot

import (
	"fmt"
	"slices"
	"strings"
)

// SettingField describes one editable .env key for the dashboard settings page.
type SettingField struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Type    string   `json:"type"` // text | number | select | secret
	Options []string `json:"options,omitempty"`
	Default string   `json:"default"`
	Help    string   `json:"help,omitempty"`
	Unit    string   `json:"unit,omitempty"` // "quote" = amount in the pair's quote currency
	Value   string   `json:"value"` // never filled for secrets
	IsSet   bool     `json:"isSet"` // secrets: whether a value is stored
}

type SettingGroup struct {
	Name   string         `json:"name"`
	Fields []SettingField `json:"fields"`
}

var settingsSchema = []SettingGroup{
	{Name: "Pasar", Fields: []SettingField{
		{Key: "EXCHANGE", Label: "Exchange", Type: "select", Options: []string{"indodax", "tokocrypto", "binance"}, Default: "indodax"},
		{Key: "BASE", Label: "Koin", Type: "text", Default: "BTC"},
		{Key: "CURRENCY", Label: "Currency", Type: "select", Options: []string{"IDR", "USDT"}, Default: "IDR", Help: "Semua nominal di bawah dalam currency ini"},
		{Key: "TIMEFRAME", Label: "Timeframe", Type: "select", Options: []string{"1d", "4h", "1h"}, Default: "1d", Help: "Strategi trend hanya dibacktest di 1d"},
	}},
	{Name: "Ukuran & biaya", Fields: []SettingField{
		{Key: "POSITION_SIZE", Label: "Ukuran posisi (trend)", Type: "number", Default: "500000", Unit: "quote", Help: "Nominal per trade"},
		{Key: "PAPER_CASH", Label: "Saldo awal paper", Type: "number", Default: "10000000", Unit: "quote", Help: "Hanya berlaku saat state paper pair ini pertama kali dibuat"},
		{Key: "FEE", Label: "Fee per sisi", Type: "number", Default: "0.003", Help: "0.003 = 0,3%"},
		{Key: "SLIPPAGE", Label: "Buffer harga limit", Type: "number", Default: "0.003"},
		{Key: "MIN_ORDER_COST", Label: "Minimal order", Type: "number", Default: "10000", Unit: "quote", Help: "Cek aturan minimal order di exchange"},
		{Key: "AMOUNT_DECIMALS", Label: "Desimal jumlah", Type: "number", Default: "8"},
		{Key: "PRICE_DECIMALS", Label: "Desimal harga", Type: "number", Default: "0", Help: "IDR: 0, USDT: 2"},
		{Key: "POLL_SECONDS", Label: "Interval cek (detik)", Type: "number", Default: "60"},
	}},
	{Name: "Strategi trend", Fields: []SettingField{
		{Key: "TREND_LEN", Label: "EMA filter tren", Type: "number", Default: "200"},
		{Key: "BREAKOUT_LEN", Label: "Breakout N candle", Type: "number", Default: "20"},
		{Key: "ATR_LEN", Label: "Panjang ATR", Type: "number", Default: "14"},
		{Key: "TRAIL_ATR", Label: "Trailing stop x ATR", Type: "number", Default: "3.0"},
		{Key: "VOL_TARGET", Label: "Target volatilitas", Type: "number", Default: "0", Help: "0 = mati. 0.6 = posisi dikecilkan saat volatilitas tahunan > 60% (backtest BTC: drawdown -36% jadi -32%)"},
	}},
	{Name: "DCA", Fields: []SettingField{
		{Key: "DCA_AMOUNT", Label: "Nominal per beli", Type: "number", Default: "100000", Unit: "quote"},
		{Key: "DCA_EVERY_DAYS", Label: "Beli tiap N hari", Type: "number", Default: "7"},
	}},
	{Name: "API exchange (mode live)", Fields: []SettingField{
		{Key: "API_KEY", Label: "API key", Type: "secret", Help: "Izin trade saja, JANGAN aktifkan withdraw"},
		{Key: "API_SECRET", Label: "API secret", Type: "secret"},
	}},
	{Name: "Telegram (opsional)", Fields: []SettingField{
		{Key: "TELEGRAM_BOT_TOKEN", Label: "Bot token", Type: "secret"},
		{Key: "TELEGRAM_CHAT_ID", Label: "Chat ID", Type: "text"},
	}},
}

// GetSettings returns the schema filled with current values. Secrets are never returned.
func GetSettings(envPath string) ([]SettingGroup, error) {
	file, err := ReadEnvFile(envPath)
	if err != nil {
		return nil, err
	}
	// Older .env files only have SYMBOL: show it as BASE + CURRENCY.
	if b, q, ok := strings.Cut(file["SYMBOL"], "/"); ok {
		if strings.TrimSpace(file["BASE"]) == "" {
			file["BASE"] = b
		}
		if strings.TrimSpace(file["CURRENCY"]) == "" {
			file["CURRENCY"], _, _ = strings.Cut(q, ":")
		}
	}
	out := make([]SettingGroup, len(settingsSchema))
	for gi, g := range settingsSchema {
		fields := make([]SettingField, len(g.Fields))
		for fi, f := range g.Fields {
			v := strings.TrimSpace(file[f.Key])
			if f.Type == "secret" {
				f.IsSet = v != ""
			} else if v != "" {
				f.Value = v
			} else {
				f.Value = f.Default
			}
			fields[fi] = f
		}
		out[gi] = SettingGroup{Name: g.Name, Fields: fields}
	}
	return out, nil
}

// UpdateSettings validates and writes values. Empty secret values keep the stored secret.
func UpdateSettings(envPath string, values map[string]string) error {
	known := map[string]SettingField{}
	for _, g := range settingsSchema {
		for _, f := range g.Fields {
			known[f.Key] = f
		}
	}
	updates := map[string]string{}
	for k, v := range values {
		f, ok := known[k]
		if !ok {
			return fmt.Errorf("setting tidak dikenal: %s", k)
		}
		v = strings.TrimSpace(v)
		if strings.ContainsAny(v, "\r\n") {
			return fmt.Errorf("%s tidak boleh berisi baris baru", k)
		}
		if f.Type == "secret" && v == "" {
			continue
		}
		if k == "BASE" || k == "CURRENCY" {
			v = strings.ToUpper(v)
		}
		if f.Type == "select" && !slices.Contains(f.Options, v) {
			return fmt.Errorf("%s harus salah satu dari %v", k, f.Options)
		}
		if k == "BASE" && (v == "" || strings.ContainsAny(v, "/: ")) {
			return fmt.Errorf("Koin harus diisi, mis. BTC")
		}
		updates[k] = v
	}

	file, err := ReadEnvFile(envPath)
	if err != nil {
		return err
	}
	for k, v := range updates {
		file[k] = v
	}
	// Keep SYMBOL in sync so the CLI and older tools see the same pair.
	if _, hasBase := updates["BASE"]; hasBase || updates["CURRENCY"] != "" {
		sym := symbolFrom(&envReader{file: file})
		file["SYMBOL"], updates["SYMBOL"] = sym, sym
	}
	for _, s := range Strategies { // every strategy must still load after the change
		overrides := map[string]string{}
		for k, v := range file {
			overrides[k] = v
		}
		overrides["STRATEGY"], overrides["TRADING_MODE"] = s, "paper"
		if _, err := LoadConfig("", overrides); err != nil {
			return fmt.Errorf("tidak valid untuk strategi %s: %w", s, err)
		}
	}
	if len(updates) == 0 {
		return nil
	}
	return WriteEnvFile(envPath, updates)
}
