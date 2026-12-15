package tradingbot

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// API is the HTTP JSON API used by the dashboard (web server and desktop app).
type API struct {
	m     *Manager
	token string
	mux   *http.ServeMux
}

// NewAPI returns the /api/* handler. If token is non-empty, every request needs
// "Authorization: Bearer <token>". The desktop app passes "" (not reachable from the network).
func NewAPI(m *Manager, token string) http.Handler {
	a := &API{m: m, token: token, mux: http.NewServeMux()}
	a.mux.HandleFunc("GET /api/info", a.info)
	a.mux.HandleFunc("GET /api/bots", a.bots)
	a.mux.HandleFunc("POST /api/bots/{name}/start", a.start)
	a.mux.HandleFunc("POST /api/bots/{name}/stop", a.stop)
	a.mux.HandleFunc("GET /api/bots/{name}/logs", a.logs)
	a.mux.HandleFunc("GET /api/trades", a.trades)
	a.mux.HandleFunc("GET /api/chart", a.chart)
	a.mux.HandleFunc("GET /api/backtest", a.backtest)
	a.mux.HandleFunc("GET /api/stocks/candles", a.stockCandles)
	a.mux.HandleFunc("GET /api/portfolio", a.portfolio)
	a.mux.HandleFunc("GET /api/forecast", a.forecast)
	a.mux.HandleFunc("GET /api/manual", a.manualStatus)
	a.mux.HandleFunc("POST /api/manual/{action}", a.manualAction)
	a.mux.HandleFunc("GET /api/settings", a.getSettings)
	a.mux.HandleFunc("PUT /api/settings", a.putSettings)
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if a.token != "" {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(a.token)) != 1 {
			writeErr(w, http.StatusUnauthorized, "token salah atau belum diisi")
			return
		}
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		// Requiring JSON forces a CORS preflight, so other websites can't trigger actions.
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			writeErr(w, http.StatusUnsupportedMediaType, "Content-Type harus application/json")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	}
	a.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (a *API) info(w http.ResponseWriter, r *http.Request) {
	resp := map[string]any{"allowLive": a.m.Options().AllowLive, "strategies": Strategies, "portfolioSymbols": DefaultPortfolioSymbols}
	if cfg, err := LoadConfig(a.m.Options().EnvPath, map[string]string{"STRATEGY": "trend", "TRADING_MODE": "paper"}); err == nil {
		resp["symbol"], resp["exchange"], resp["timeframe"] = cfg.Symbol, cfg.Exchange, cfg.Timeframe
	} else {
		resp["configError"] = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *API) bots(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"bots": a.m.List()})
}

func (a *API) start(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode    string `json:"mode"`
		Confirm string `json:"confirm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if body.Mode == "live" && body.Confirm != "LIVE" {
		writeErr(w, http.StatusBadRequest, "mode live butuh konfirmasi \"LIVE\"")
		return
	}
	if err := a.m.Start(r.PathValue("name"), body.Mode); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) stop(w http.ResponseWriter, r *http.Request) {
	if err := a.m.Stop(r.PathValue("name")); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) logs(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	lines, err := a.m.Logs(r.PathValue("name"), after)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines})
}

func (a *API) trades(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rows, err := a.m.Trades(q.Get("strategy"), q.Get("mode"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"trades": rows})
}

func (a *API) chart(w http.ResponseWriter, r *http.Request) {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil {
		limit = 365
	}
	data, err := a.m.Chart(limit)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (a *API) backtest(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	req := BacktestRequest{Strategy: q.Get("strategy"), Start: q.Get("start"), End: q.Get("end"),
		Market: q.Get("market"), Symbol: q.Get("symbol"), Dividends: q.Get("dividends"), DivTax: 0.10}
	req.Cash, _ = strconv.ParseFloat(q.Get("cash"), 64)
	req.DCAAmount, _ = strconv.ParseFloat(q.Get("dcaAmount"), 64)
	req.DCAEvery, _ = strconv.Atoi(q.Get("dcaEvery"))
	if s := q.Get("divTax"); s != "" {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "divTax tidak valid (contoh 0.1 = 10%)")
			return
		}
		req.DivTax = v
	}
	res, err := a.m.Backtest(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *API) portfolio(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	req := PortfolioRequest{Strategy: q.Get("strategy"), Start: q.Get("start"), End: q.Get("end"),
		Dividends: q.Get("dividends"), DivTax: 0.10}
	if s := q.Get("symbols"); s != "" {
		req.Symbols = strings.Split(s, ",")
	}
	req.Cash, _ = strconv.ParseFloat(q.Get("cash"), 64)
	req.DCAAmount, _ = strconv.ParseFloat(q.Get("dcaAmount"), 64)
	req.DCAEvery, _ = strconv.Atoi(q.Get("dcaEvery"))
	if s := q.Get("divTax"); s != "" {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "divTax tidak valid (contoh 0.1 = 10%)")
			return
		}
		req.DivTax = v
	}
	res, err := a.m.Portfolio(r.Context(), req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *API) forecast(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var horizons []int
	if s := q.Get("horizons"); s != "" {
		for _, part := range strings.Split(s, ",") {
			h, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil {
				writeErr(w, http.StatusBadRequest, "horizons harus angka, pisah koma (contoh 7,30,90)")
				return
			}
			horizons = append(horizons, h)
		}
	}
	history, _ := strconv.Atoi(q.Get("history"))
	res, err := a.m.Forecast(r.Context(), q.Get("market"), q.Get("symbol"), horizons, history)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *API) stockCandles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	end := time.Now()
	start := end.AddDate(-10, 0, 0)
	var err error
	if s := q.Get("start"); s != "" {
		if start, err = time.Parse("2006-01-02", s); err != nil {
			writeErr(w, http.StatusBadRequest, "tanggal start tidak valid (format YYYY-MM-DD)")
			return
		}
	}
	if s := q.Get("end"); s != "" {
		if end, err = time.Parse("2006-01-02", s); err != nil {
			writeErr(w, http.StatusBadRequest, "tanggal end tidak valid (format YYYY-MM-DD)")
			return
		}
		end = end.AddDate(0, 0, 1)
	}
	if !end.After(start) {
		writeErr(w, http.StatusBadRequest, "tanggal end harus setelah start")
		return
	}
	sym, err := NormalizeStockSymbol(q.Get("symbol"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	bars, err := FetchStock(r.Context(), sym, start, end)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	divs := 0
	for _, b := range bars {
		if b.Dividend > 0 {
			divs++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "dividends": divs, "bars": bars})
}

func (a *API) manualStatus(w http.ResponseWriter, r *http.Request) {
	s, err := a.m.ManualStatus()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s)
}

// manualAction handles simulated buy / sell / reset. Simulation only, never a real order.
func (a *API) manualAction(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Amount float64 `json:"amount"` // buy: quote currency to spend
		Qty    float64 `json:"qty"`    // sell: base units
		Cash   float64 `json:"cash"`   // reset: new starting balance
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	var (
		s   *ManualSnapshot
		err error
	)
	switch r.PathValue("action") {
	case "buy":
		s, err = a.m.ManualBuy(body.Amount)
	case "sell":
		s, err = a.m.ManualSell(body.Qty)
	case "reset":
		s, err = a.m.ManualReset(body.Cash)
	default:
		writeErr(w, http.StatusNotFound, "aksi tidak dikenal")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (a *API) getSettings(w http.ResponseWriter, r *http.Request) {
	groups, err := GetSettings(a.m.Options().EnvPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
}

func (a *API) putSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Values map[string]string `json:"values"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	restarted, err := a.m.UpdateSettings(body.Values)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if restarted == nil {
		restarted = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restarted": restarted})
}
