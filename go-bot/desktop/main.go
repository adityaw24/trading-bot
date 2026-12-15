// Desktop app (Wails). Same dashboard as the web server, bundled as a native app.
// Settings, state and trade history live in the user config dir:
//
//	macOS:   ~/Library/Application Support/TradingBot
//	Windows: %AppData%\TradingBot
//
// Build: `wails build` in this folder (it builds ../web first).
package main

import (
	"context"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"example.com/tradingbot"
	"example.com/tradingbot/web"
)

func main() {
	base, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	dataDir := filepath.Join(base, "TradingBot")
	m, err := tradingbot.NewManager(tradingbot.ManagerOptions{
		DataDir:    dataDir,
		EnvPath:    filepath.Join(dataDir, ".env"),
		AllowLive:  true,
		ResumeLive: false, // never auto-start real-money bots when the app opens
	})
	if err != nil {
		log.Fatal(err)
	}
	m.Resume()

	assets, err := fs.Sub(web.Out, "out")
	if err != nil {
		log.Fatal(err)
	}
	err = wails.Run(&options.App{
		Title:     "Trading Bot",
		Width:     1280,
		Height:    860,
		MinWidth:  960,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: tradingbot.NewAPI(m, ""), // /api/* requests go to the Go API
		},
		BackgroundColour: &options.RGBA{R: 13, G: 17, B: 23, A: 255},
		OnShutdown: func(ctx context.Context) {
			m.StopAll(90 * time.Second) // let bots finish their current tick
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
