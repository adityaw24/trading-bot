# Trading Bot

- **Bot engine (Go)** in `go-bot/`: trades crypto spot (default BTC/IDR on Indodax) via [ccxt](https://github.com/ccxt/ccxt).
- **Dashboard (Next.js)** in `go-bot/web/`, served by a web server (local or VPS) and by a Wails desktop app. Both use the same Go API.
- **Research and backtest (Python)** in the root folder.

> **Status.** The CLI, Python backtest, local server and dashboard have been built and run in paper mode. The Go backtest API returns the same numbers as `backtest.py` (BTC/IDR trend 2018–2022: +278.39%, 29 trades), and the manual simulation API has been tested with curl. The latest dashboard pages (Tailwind redesign, Simulasi tab, backtest replay) have not been checked in a browser yet. The desktop app, VPS deploy and **live trading have not been tested yet**. In particular, it is not verified whether ccxt works with Indodax *Trade API V2* keys. Test live with the smallest possible amount first.

## Layout

```
go-bot/
  *.go            engine (package tradingbot): strategies, broker, state, manager, HTTP API, settings
  backtest.go     backtest for the dashboard (same rules as backtest.py)
  manual.go       manual buy/sell simulation with virtual money
  cmd/bot/        CLI: one strategy in the terminal
  cmd/server/     dashboard server (local or VPS), embeds web/out
  desktop/        Wails desktop app (separate Go module), embeds web/out
  web/            Next.js + Tailwind CSS v4 dashboard (static export -> web/out)
  deploy/         systemd unit + VPS deploy scripts
  Makefile        shortcuts
backtest.py       Python backtest (strategies ema / trend / dca)
```

## Strategies

- **`trend`** (use `TIMEFRAME=1d`)
  - **Buy** when the close is above EMA 200 and breaks above the highest close of the previous 20 candles.
  - **No profit target.** The position exits on an ATR trailing stop (3×ATR below the highest high since entry, and it only moves up), or when the close drops below EMA 200.
  - Backtest on Indodax BTC/IDR, 2018–2026: +626% vs +294% buy & hold, max drawdown -36% vs -81%. It lags buy & hold in bull markets (2022-11 → 2026: +92% vs +159%) and protects capital in crashes (2018–2022: +278% vs +21%).
  - The results come from a few large trades, and the strategy is a well-known pattern on BTC, so expect live results to be worse than the backtest.
- **`dca`**: buys `DCA_AMOUNT` every `DCA_EVERY_DAYS` days and never sells.
- **`ema`** (old, CLI only): it lost money in both bull and bear backtests, so do not use it.

Each strategy runs as its own bot, so trend and DCA can run side by side.

## Settings

Settings live in a `.env` file (see `.env.example`). In the dashboard they are edited on the **Pengaturan** tab.

**Pair and currency.** The pair is set with `BASE` (coin, for example `BTC`) and `CURRENCY` (`IDR` or `USDT`). All money settings are in `CURRENCY`: `POSITION_SIZE`, `DCA_AMOUNT`, `MIN_ORDER_COST` and `PAPER_CASH`. With USDT, `POSITION_SIZE=100000` means 100,000 USDT per trade.

| Setting | IDR example | USDT example |
|---|---|---|
| `POSITION_SIZE` | 500000 | 30 |
| `DCA_AMOUNT` | 100000 | 10 |
| `MIN_ORDER_COST` | 10000 | 5 |
| `PAPER_CASH` | 10000000 | 1000 |
| `PRICE_DECIMALS` | 0 | 2 |

The minimum order values are estimates; check the exchange's rules. The older `SYMBOL=BTC/IDR` form still works, but `BASE`/`CURRENCY` take precedence.

**Saving applies immediately.** Running bots restart with the new settings after finishing their current tick, in the same mode. Changing exchange, coin or currency is refused while the trend bot has an open position. Otherwise the bot would switch pairs and stop managing the old position's stop.

**Storage.** There is no database. Everything is plain files in the data folder:

| File | Content |
|---|---|
| `.env` | settings, including API key and secret (permission 0600, **not encrypted**) |
| `state_<mode>_<strategy>_<PAIR>.json` | current position / paper balance (per pair, so currencies never mix) |
| `trades_<mode>_<strategy>_<PAIR>.csv` | trade history and PnL |
| `manual_paper_<PAIR>.json` | manual simulation account: balance, position, history (max 2000 trades) |
| `running.json` | bots to resume after a restart |
| `dashboard_token` | dashboard access token (server only) |

Data folder: `-data` for the server, `~/Library/Application Support/TradingBot` for the desktop app, and `/opt/tradingbot` on the VPS.

## 1. Backtest (Python)

```bash
python3 -m venv .venv
source .venv/bin/activate          # fish: source .venv/bin/activate.fish
pip install -r requirements.txt
python backtest.py crypto --exchange indodax --symbol BTC/IDR --timeframe 1d --bars 3500 --strategy trend --start 2018-01-01
python backtest.py crypto --exchange indodax --symbol BTC/IDR --timeframe 1d --bars 3500 --strategy dca --dca-amount 100000 --dca-every 7 --start 2018-01-01
```

- Use `--start` and `--end` to split the data: tune parameters on one period, then test once on a later one.
- Without activating the venv, use `.venv/bin/python backtest.py ...`.
- If Binance is blocked on your network, use `--exchange indodax` (BTC/IDR from 2017) or `--exchange bitstamp --symbol BTC/USD`.
- The same trend and DCA backtests are also available in the dashboard (see below), using the pair and fees from the settings.

## 2. Build

Requirements: Go 1.25+ and Node.js 20+. Tailwind is a dev dependency of `web/`; if `make web` complains about `@tailwindcss/postcss`, run `cd web && npm i -D tailwindcss@4 @tailwindcss/postcss@4`. The desktop app also needs the Wails CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`) and Xcode Command Line Tools on macOS.

```bash
cd go-bot
go mod tidy
make test          # Go unit tests
make web           # Next.js -> web/out (must run before building server/desktop)
make server        # -> dist/server
make desktop       # -> desktop/build/bin/TradingBot.app
make cli           # -> dist/bot
```

## 3. Run

| How | Command | Live allowed? |
|---|---|---|
| Local dashboard, paper only | `./dist/server -data ./data` | no |
| Local dashboard with live | `./dist/server -data ./data -allow-live` | yes |
| Desktop app | open `desktop/build/bin/TradingBot.app` | yes (never auto-resumed on launch) |
| VPS | systemd service (see below) | yes (`-allow-live` in the unit file) |
| CLI | `./dist/bot` (reads `../.env`) | only with `TRADING_MODE=live` **and** `-confirm-live` |

**Why "live nonaktif" appears.** Live is a separate safety switch on the server command line (`-allow-live`). Entering an API key does not enable it, so someone with the dashboard token alone cannot turn on real-money trading. Even with live allowed, starting a live bot requires typing `LIVE`.

For the server, open the URL it prints on first start (it contains the token). Later starts print where the token is stored.

**After `make server`, restart the running server** (Ctrl+C, then start it again). The old process keeps serving the old code, and new endpoints answer `404 page not found`.

### Dashboard

The sun/moon button in the header switches between dark and light themes (saved in the browser; the first visit follows the system setting).

| Tab | What it does |
|---|---|
| **Dashboard** | Start/stop each bot (paper or live), live status (price, position, entry, trailing stop, PnL in the pair's currency) and the bot log. |
| **Simulasi** | Manual buy/sell with virtual money at the live exchange price (see below). |
| **Riwayat & Grafik** | *Riwayat bot*: real trades of the bots, candlestick chart with EMA 200, buy/sell markers, stop line, cumulative PnL. *Backtest*: run trend or DCA on history, with an optional replay. |
| **Pengaturan** | Settings editor. Changed fields are highlighted until saved; API secrets are never sent back to the browser. |

### Backtest in the dashboard

**Riwayat & Grafik → Backtest.** Pick the strategy, start and end dates (or a preset: 1/3/5 years, since 2018, crash 2018–2022), optionally the starting cash or DCA amount/interval (empty = values from Pengaturan), then **Jalankan backtest**.

- Same rules as `backtest.py`: signals fill at the next candle's open, the trailing stop is checked intrabar, `FEE` per side, an open position is closed at the end.
- About 3×`TREND_LEN` extra candles are fetched before the start date so EMA 200 has converged. Up to 20,000 candles.
- The result shows the return vs buy & hold (trend) or vs lump sum (DCA), drawdown, win rate, best/worst trade, historical B/J markers, the profit curve and the trade list.
- **▶ Replay** plays the backtest candle by candle: play/pause, step, 1×–20× speed, a time slider, the strategy value on the left scale, the current position and the latest trades. At the end of the replay the value matches the summary.

API: `GET /api/backtest?strategy=trend|dca&start=YYYY-MM-DD&end=YYYY-MM-DD[&cash=][&dcaAmount=][&dcaEvery=]`.

### Manual simulation (Simulasi tab)

Trade by hand with virtual money. **It never sends orders to the exchange**, works without an API key, and is separate from the bots.

- Buys fill at the **ask** and sells at the **bid**, minus `FEE` on each side, so the spread and fees feel like real trading. A buy immediately followed by a sell loses about 2×`FEE` plus the spread.
- Buy by amount (in `CURRENCY`, fee included), sell by coin amount; 25/50/75/100% shortcuts. `MIN_ORDER_COST` applies, except that selling everything is always allowed.
- Shows total equity and return, cash, position and its value, average cost (incl. fees), unrealized and realized PnL, and the trade history. The price refreshes every 5 seconds.
- **Reset** starts over with `PAPER_CASH` or a balance you type in.

API: `GET /api/manual`, `POST /api/manual/buy {"amount":…}`, `POST /api/manual/sell {"qty":…}`, `POST /api/manual/reset {"cash":…}`.

CLI examples: `./dist/bot -once`, `env STRATEGY=dca ./dist/bot`.

Running in the background on a Mac (fish):

```fish
nohup ./dist/server -data ./data >> server.log 2>&1 &
echo $last_pid > server.pid
caffeinate -i -w (cat server.pid) &
kill (cat server.pid)                 # stop
```

The Mac still stops the bot when the lid is closed or the Mac restarts. For live trading 24/7, use a VPS.

## 4. VPS (live 24/7)

1. Get a Linux VPS (Ubuntu or Debian), ideally in Singapore or Jakarta, with SSH access.
2. Deploy from your Mac:
   ```bash
   cd go-bot
   bash deploy/deploy.sh user@VPS_IP           # add "arm64" for ARM VPS
   ```
   The script builds the frontend and a Linux binary, installs it to `/opt/tradingbot`, and runs it as a systemd service (`Restart=always`, survives reboots). It prints the VPS public IP at the end.
3. Add that IP to the exchange's API IP whitelist.
4. Open the dashboard through an SSH tunnel. The dashboard is only bound to localhost on the VPS:
   ```bash
   ssh -N -L 8080:127.0.0.1:8080 user@VPS_IP
   ssh -t user@VPS_IP sudo cat /opt/tradingbot/dashboard_token
   ```
   Browse to http://localhost:8080, enter the token, fill in the API key on **Pengaturan**, then start the bots.
5. Firewall: allow only SSH, with `sudo ufw allow OpenSSH && sudo ufw enable`.

Running bots resume automatically after a restart or reboot, live ones included. View logs with `journalctl -u tradingbot -f`. To make the VPS paper-only, remove `-allow-live` from `deploy/tradingbot.service`.

If the cross-compile fails with cgo errors, build on the VPS instead: install Go there, copy `go-bot/` including `web/out`, and run `go build -o server ./cmd/server`.

## Live trading

Before going live:
1. **API key:** trade permission only, **withdraw disabled**, IP whitelist set to the machine running the bot (`curl ifconfig.me`). If a key was created with withdraw enabled, delete it and create a new one.
2. **Amounts:** check that the money settings match `CURRENCY`, and start small.
3. **Process:** backtest, then paper trade for several weeks, then live with the minimum amount.

How the live bot behaves:
- It uses limit orders with a `SLIPPAGE` buffer, not market orders. Unfilled remainders are cancelled after about 60 seconds.
- It only sells what it bought itself, so other coins in the account are never touched.
- A failed sell is retried on every poll.
- Stopping a bot, restarting it after a settings change, or shutting the server down waits for the current tick to finish, so a bot is never killed mid-order.
- The trailing stop is checked only while the bot runs. If the bot is stopped or the machine sleeps, an open position is unprotected.

## Troubleshooting

| Problem | Cause / fix |
|---|---|
| "live nonaktif" in the dashboard | server started without `-allow-live` |
| `404 page not found` on a new feature | the old server is still running; restart it after `make server` |
| Dashboard looks unchanged after an edit | run `make web && make server`, then restart the server |
| `syntax error near unexpected token '('` | a fish command was pasted into bash; in bash use `$(cat file)` instead of `(cat file)` |
| `python: command not found` | venv not active in this shell; use `.venv/bin/python` |
| `.venv/bin/activate` error in fish | use `source .venv/bin/activate.fish` |
| `Failed to resolve api.binance.com` | Binance is blocked by DNS on your network; use Indodax or Bitstamp data |
| Bot uses old values after editing `.env` by hand | edits made in the dashboard apply immediately; manual edits need a stop/start |
| Paper balance did not change after editing `PAPER_CASH` | it only applies when the paper state for that pair is first created |

## Notes

- `crypto_bot.py`, `notifier.py` and `go-bot/main.go` are leftovers and can be deleted.
- Indonesian stocks (IDX): backtest only.
- No strategy guarantees profit. Only trade money you can afford to lose.
