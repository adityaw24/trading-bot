# Trading Bot

- **Bot engine (Go)** in `go-bot/`: trades crypto spot (default BTC/IDR on Indodax) via [ccxt](https://github.com/ccxt/ccxt).
- **Dashboard (Next.js)** in `go-bot/web/`, served by a web server (local or VPS) and by a Wails desktop app. Both use the same Go API.
- **Research and backtest (Python)** in the root folder.
- **Indonesian stocks (IDX)**: backtest and portfolio test only (Python and dashboard), data from Yahoo Finance. The bot cannot trade stocks.

> **Status.** The CLI, Python backtest, local server and dashboard have been built and run in paper mode. The Go backtest API returns the same numbers as `backtest.py` (BTC/IDR trend 2018–2022: +278.39%, 29 trades; BBCA trend 2019→ with reinvested dividends: -10.21%, 36 trades), the Go portfolio API matches `portfolio.py` (20 stocks buy & hold +30.34%, DCA +6.79%, IHSG -2.25%), the Go forecast API matches `forecast.py` (BTC EWMA volatility 82.9%, 80% range hit 79.9% of the time), and the manual simulation API has been tested with curl. The latest dashboard pages (Tailwind redesign, Simulasi tab, backtest replay, IDX backtest, Portofolio IDX tab, Forecast tab) have not been checked in a browser yet, and `VOL_TARGET` in the Go bot and dashboard backtest has not been compiled or run yet. The desktop app, VPS deploy and **live trading have not been tested yet**. In particular, it is not verified whether ccxt works with Indodax *Trade API V2* keys. Test live with the smallest possible amount first.

## Layout

```
go-bot/
  *.go            engine (package tradingbot): strategies, broker, state, manager, HTTP API, settings
  backtest.go     backtest for the dashboard (same rules as backtest.py)
  manual.go       manual buy/sell simulation with virtual money
  stocks.go       IDX daily candles + dividends from Yahoo Finance
  portfolio.go    IDX portfolio backtest for the dashboard (same rules as portfolio.py)
  forecast.go     volatility and price-range forecast for the dashboard
  cmd/bot/        CLI: one strategy in the terminal
  cmd/server/     dashboard server (local or VPS), embeds web/out
  desktop/        Wails desktop app (separate Go module), embeds web/out
  web/            Next.js + Tailwind CSS v4 dashboard (static export -> web/out)
  deploy/         systemd unit + VPS deploy scripts
  Makefile        shortcuts
backtest.py       Python backtest (strategies ema / trend / dca), crypto or one IDX stock
portfolio.py      Python IDX portfolio backtest (equal weight, bh / trend / dca)
forecast.py       Python forecast tests: direction (walk-forward), volatility, price ranges
```

## Strategies

- **`trend`** (use `TIMEFRAME=1d`)
  - **Buy** when the close is above EMA 200 and breaks above the highest close of the previous 20 candles.
  - **No profit target.** The position exits on an ATR trailing stop (3×ATR below the highest high since entry, and it only moves up), or when the close drops below EMA 200.
  - Backtest on Indodax BTC/IDR, 2018–2026: +626% vs +294% buy & hold, max drawdown -36% vs -81%. It lags buy & hold in bull markets (2022-11 → 2026: +92% vs +159%) and protects capital in crashes (2018–2022: +278% vs +21%).
  - The results come from a few large trades, and the strategy is a well-known pattern on BTC, so expect live results to be worse than the backtest.
  - **Optional `VOL_TARGET`** (default `0` = off): at entry the position is `POSITION_SIZE × min(1, VOL_TARGET ÷ annualized EWMA volatility)`, so it shrinks when the market is wild. The size is fixed for the life of the position. Backtest with `0.6` (chosen before looking at results, close to BTC's long-run volatility): 2018–2026 +663% and drawdown -31.9% vs +626% and -36.1%; 2018–2022 drawdown -27.7% vs -36.1%; 2023→ almost unchanged (average size 100%). Crypto only; IDX backtests ignore it.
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

IDX stocks (see [Indonesian stocks](#indonesian-stocks-idx)):

```bash
python backtest.py idx --symbol BBCA.JK --period 10y --strategy trend --dividends reinvest
python backtest.py idx --symbol TLKM.JK --period 10y --strategy dca --dca-amount 1000000 --dca-every 30 --dividends cash
python portfolio.py --strategy bh --dividends cash
python portfolio.py --strategy trend --dividends cash
python portfolio.py --symbols BBCA,BBRI,TLKM --strategy dca --dca-amount 2000000 --dca-every 30
```

Volatility targeting and forecasts (see [Forecast](#forecast)):

```bash
python backtest.py crypto --exchange indodax --symbol BTC/IDR --timeframe 1d --bars 3500 --strategy trend --start 2018-01-01 --vol-target 0.6
pip install scikit-learn            # optional; without it the gradient boosting model is skipped
python forecast.py crypto --exchange indodax --symbol BTC/IDR --bars 3500
python forecast.py idx --symbol BBCA.JK --period max
```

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
| **Riwayat & Grafik** | *Riwayat bot*: real trades of the bots, candlestick chart with EMA 200, buy/sell markers, stop line, cumulative PnL. *Backtest*: run trend or DCA on crypto or one IDX stock, with an optional replay. |
| **Portofolio IDX** | Trend, DCA or buy & hold across many IDX stocks at once (equal weight), with dividends, vs buy & hold and IHSG. |
| **Forecast** | Current volatility and price ranges (fan chart) for crypto or one IDX stock. Ranges, not direction. |
| **Pengaturan** | Settings editor. Changed fields are highlighted until saved; API secrets are never sent back to the browser. |

### Backtest in the dashboard

**Riwayat & Grafik → Backtest.** Pick the strategy, start and end dates (or a preset: 1/3/5 years, since 2018, crash 2018–2022), optionally the starting cash or DCA amount/interval (empty = values from Pengaturan), then **Jalankan backtest**.

- Same rules as `backtest.py`: signals fill at the next candle's open, the trailing stop is checked intrabar, `FEE` per side, an open position is closed at the end.
- About 3×`TREND_LEN` extra candles are fetched before the start date so EMA 200 has converged. Up to 20,000 candles.
- The result shows the return vs buy & hold (trend) or vs lump sum (DCA), drawdown, win rate, best/worst trade, historical B/J markers, the profit curve and the trade list.
- **▶ Replay** plays the backtest candle by candle: play/pause, step, 1×–20× speed, a time slider, the strategy value on the left scale, the current position and the latest trades. At the end of the replay the value matches the summary.

- **Saham IDX:** choose *Pasar → Saham IDX*, type a ticker (`BBCA`, `.JK` is added) and the dividend mode. Empty fields default to Rp 10,000,000 cash, or Rp 1,000,000 every 30 days for DCA. The result adds a **Dividen** card (count, total per share, received vs missed, per year, every payment) and a dividend column in the trade list.

API: `GET /api/backtest?strategy=trend|dca&start=YYYY-MM-DD&end=YYYY-MM-DD[&cash=][&dcaAmount=][&dcaEvery=][&market=crypto|idx&symbol=BBCA&dividends=none|cash|reinvest&divTax=0.1]`.

### Manual simulation (Simulasi tab)

Trade by hand with virtual money. **It never sends orders to the exchange**, works without an API key, and is separate from the bots.

- Buys fill at the **ask** and sells at the **bid**, minus `FEE` on each side, so the spread and fees feel like real trading. A buy immediately followed by a sell loses about 2×`FEE` plus the spread.
- Buy by amount (in `CURRENCY`, fee included), sell by coin amount; 25/50/75/100% shortcuts. `MIN_ORDER_COST` applies, except that selling everything is always allowed.
- Shows total equity and return, cash, position and its value, average cost (incl. fees), unrealized and realized PnL, and the trade history. The price refreshes every 5 seconds.
- **Reset** starts over with `PAPER_CASH` or a balance you type in.

API: `GET /api/manual`, `POST /api/manual/buy {"amount":…}`, `POST /api/manual/sell {"qty":…}`, `POST /api/manual/reset {"cash":…}`.

### Indonesian stocks (IDX)

Backtest and portfolio test only. Indonesian retail brokers have no public trading API, so the bot cannot buy or sell stocks. Use the results as signals and place orders yourself in the broker app.

- **Data:** daily candles and dividends from Yahoo Finance (ticker `XXXX.JK`, IHSG `^JKSE`). Free but unofficial: it can break or contain gaps. Prices are split-adjusted; dividends are not folded into prices. Days with zero volume (suspensions) are dropped for stocks, and a dividend on such a day moves to the next trading day.
- **Costs:** buy 0.15%, sell 0.25% (includes the 0.1% sales tax), 1 lot = 100 shares.
- **Dividends** (`--dividends` / dashboard *Dividen*):
  - `none`: not counted (stocks with high dividends look much worse than they are).
  - `cash`: kept as cash, not used for trading.
  - `reinvest`: added to the money used for trading (trend: next entry; DCA: next buy).
  - Paid only on shares held at the close before the ex-date, after `--div-tax` (default 10%; set 0 if you qualify for the exemption). Buy & hold and lump sum use the same mode, so the comparison is fair. Simplification: the cash arrives on the ex-date.
- **Portfolio** (`portfolio.py`, dashboard tab *Portofolio IDX*): the money is split equally across the stocks (default: 20 large LQ45 names from around 2016, including ones that later fell hard, to reduce survivorship bias; the list is from memory, not an official 2016 index list). Trend runs per stock; DCA splits each buy and saves a stock's share until a full lot is affordable. No rebalancing. Defaults: 10 years, Rp 100,000,000, DCA Rp 2,000,000 every 30 days, dividends `cash`.
- **Results so far (2016-12 → 2026-12, dividends as cash):** buy & hold of the 20 stocks +30.3% (+2.7%/year, max drawdown -42.6%), trend -19.2% (beat buy & hold in only 5 of 20 stocks, mostly ones that collapsed), DCA +6.8% (price -49M, dividends +65.6M), IHSG -2.3%. No strategy tested so far is worth trading on IDX.
- The Go portfolio adds about 2.5 years of history before the start date so EMA 200 has converged; `portfolio.py` does not, so its trend numbers differ slightly (-21.1%).

API: `GET /api/portfolio?strategy=bh|trend|dca[&symbols=BBCA,BBRI][&start=][&end=][&cash=][&dcaAmount=][&dcaEvery=][&dividends=][&divTax=]`, `GET /api/stocks/candles?symbol=BBCA[&start=][&end=]`.

### Forecast

**Price direction cannot be predicted reliably; volatility can.** `forecast.py` tests this walk-forward (models retrained every 20 candles on past data only, then traded with fees):

- **Direction:** on BTC/IDR 2019–2026 no model beats chance (logistic regression 51.5% accuracy vs 51.4% "always up", z +0.08; gradient boosting and 1-candle momentum lose money after fees). On BBCA the best model (54.2%, z +1.38) is not significant either. The only useful rule was the existing "above EMA 200" filter, which is a risk filter, not a forecast.
- **Volatility:** EWMA (λ 0.94) is the most accurate of the tested methods (error 5–8% lower than the last-20-candle volatility).
- **Ranges:** ranges from EWMA volatility plus the historical shape of returns land close to target (BTC 79.4% / 53.4% for 80% / 50%); a normal-distribution range is too narrow for BTC (70.8% for 80%).

The **Forecast** tab (`/api/forecast`) shows:
- current EWMA volatility vs its long-run average and its percentile in history;
- for each horizon (default 7, 30, 90 candles): the 80% (p10–p90) and 50% (p25–p75) price ranges and the chance of a move beyond ±10% / ±20%;
- a fan chart (history + the range lines ahead) and the volatility history;
- the **coverage check**: how often the 30-candle 80% / 50% ranges actually contained the price, computed walk-forward with past data only.

The middle (p50) is pinned to the current price, so the chart never hides a direction guess. On stocks that trend up for years this makes the ranges slightly too narrow (BBCA: 77.4% / 41.8%); the coverage numbers show this. For stocks, future dates skip weekends but not exchange holidays.

API: `GET /api/forecast?market=crypto|idx[&symbol=BBCA][&horizons=7,30,90][&history=365]` (`history` = candles shown in the chart, max 2000; horizons up to 365).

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
| `Yahoo BBCA.JK: HTTP 401/429` or empty stock data | Yahoo refused or rate-limited the request; wait and retry, or test fewer stocks |
| Bot uses old values after editing `.env` by hand | edits made in the dashboard apply immediately; manual edits need a stop/start |
| Paper balance did not change after editing `PAPER_CASH` | it only applies when the paper state for that pair is first created |

## Notes

- `crypto_bot.py`, `notifier.py` and `go-bot/main.go` are leftovers and can be deleted.
- Indonesian stocks (IDX): backtest and portfolio test only, no automated trading.
- Forecast ranges are probabilities from past behavior, not promises. Anyone selling "AI price prediction" with 80–90% accuracy is almost certainly overfitting or a scam.
- No strategy guarantees profit. Only trade money you can afford to lose.
