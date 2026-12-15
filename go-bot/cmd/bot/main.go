// CLI: runs one strategy in the terminal (no dashboard).
//
//	go run ./cmd/bot                 # run forever, settings from .env (paper by default)
//	go run ./cmd/bot -once           # single check then exit
//	env STRATEGY=dca go run ./cmd/bot
//
// Live trading requires BOTH TRADING_MODE=live AND the -confirm-live flag.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/tradingbot"
)

func main() {
	once := flag.Bool("once", false, "satu kali cek lalu keluar")
	confirmLive := flag.Bool("confirm-live", false, "wajib untuk mode live (uang sungguhan)")
	envPath := flag.String("env", defaultEnvPath(), "lokasi file .env")
	dataDir := flag.String("data", ".", "folder state dan riwayat trade")
	flag.Parse()

	cfg, err := tradingbot.LoadConfig(*envPath, nil)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if cfg.Mode == "live" && !*confirmLive {
		log.Fatal("Mode LIVE butuh flag -confirm-live. Uang sungguhan akan dipakai.")
	}
	b, err := tradingbot.NewBot(cfg, *dataDir, log.Printf)
	if err != nil {
		log.Fatal(err)
	}

	// Ctrl+C / SIGTERM stops the bot between ticks, never in the middle of an order.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	b.Notify(b.Describe())
	for {
		if err := b.Tick(); err != nil {
			b.Notify(fmt.Sprintf("[%s] Error: %v", cfg.Symbol, err))
		}
		if err := b.SaveState(); err != nil {
			b.Notify(fmt.Sprintf("Gagal simpan state: %v", err))
		}
		if *once {
			return
		}
		select {
		case <-ctx.Done():
			b.Notify("Bot dihentikan.")
			return
		case <-time.After(cfg.PollInterval):
		}
	}
}

func defaultEnvPath() string {
	for _, p := range []string{".env", "../.env"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ".env"
}
