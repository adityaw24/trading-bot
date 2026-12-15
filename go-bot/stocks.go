package tradingbot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	wib           = time.FixedZone("WIB", 7*3600)
	stockSymbolRe = regexp.MustCompile(`^(\^[A-Z0-9]{2,10}|[A-Z0-9]{2,8}\.JK)$`)
	stockClient   = &http.Client{Timeout: 30 * time.Second}
)

type StockBar struct {
	Time     int64   `json:"time"`
	Open     float64 `json:"open"`
	High     float64 `json:"high"`
	Low      float64 `json:"low"`
	Close    float64 `json:"close"`
	Volume   float64 `json:"volume"`
	Dividend float64 `json:"dividend"`
}

type yahooChart struct {
	Chart struct {
		Result []struct {
			Timestamp []int64 `json:"timestamp"`
			Events    struct {
				Dividends map[string]struct {
					Amount float64 `json:"amount"`
					Date   int64   `json:"date"`
				} `json:"dividends"`
			} `json:"events"`
			Indicators struct {
				Quote []struct {
					Open   []*float64 `json:"open"`
					High   []*float64 `json:"high"`
					Low    []*float64 `json:"low"`
					Close  []*float64 `json:"close"`
					Volume []*float64 `json:"volume"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
		Error *struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

func NormalizeStockSymbol(s string) (string, error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s != "" && !strings.HasPrefix(s, "^") && !strings.HasSuffix(s, ".JK") {
		s += ".JK"
	}
	if !stockSymbolRe.MatchString(s) {
		return "", fmt.Errorf("ticker saham tidak valid: %q (contoh: BBCA atau BBCA.JK)", s)
	}
	return s, nil
}

func wibDay(sec int64) int64 {
	t := time.Unix(sec, 0).In(wib)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, wib).UnixMilli()
}

func FetchStock(ctx context.Context, symbol string, start, end time.Time) ([]StockBar, error) {
	symbol, err := NormalizeStockSymbol(symbol)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("period1", strconv.FormatInt(start.Unix(), 10))
	q.Set("period2", strconv.FormatInt(end.Unix(), 10))
	q.Set("interval", "1d")
	q.Set("events", "div,split")
	u := "https://query1.finance.yahoo.com/v8/finance/chart/" + url.PathEscape(symbol) + "?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "application/json")
	resp, err := stockClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil data %s dari Yahoo: %w", symbol, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca data %s dari Yahoo: %w", symbol, err)
	}

	var c yahooChart
	if err := json.Unmarshal(body, &c); err != nil {
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("Yahoo %s: HTTP %d", symbol, resp.StatusCode)
		}
		return nil, fmt.Errorf("respons Yahoo untuk %s tidak bisa dibaca", symbol)
	}
	if c.Chart.Error != nil {
		return nil, fmt.Errorf("Yahoo %s: %s", symbol, c.Chart.Error.Description)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Yahoo %s: HTTP %d", symbol, resp.StatusCode)
	}
	if len(c.Chart.Result) == 0 || len(c.Chart.Result[0].Indicators.Quote) == 0 {
		return nil, fmt.Errorf("data %s kosong", symbol)
	}

	r := c.Chart.Result[0]
	qt := r.Indicators.Quote[0]
	at := func(xs []*float64, i int) (float64, bool) {
		if i >= len(xs) || xs[i] == nil {
			return 0, false
		}
		return *xs[i], true
	}

	var bars []StockBar
	for i, ts := range r.Timestamp {
		o, okO := at(qt.Open, i)
		h, okH := at(qt.High, i)
		l, okL := at(qt.Low, i)
		cl, okC := at(qt.Close, i)
		v, _ := at(qt.Volume, i)
		if !okO || !okH || !okL || !okC || (v <= 0 && !strings.HasPrefix(symbol, "^")) {
			continue
		}
		day := wibDay(ts)
		if n := len(bars); n > 0 && day <= bars[n-1].Time {
			continue
		}
		bars = append(bars, StockBar{Time: day, Open: o, High: h, Low: l, Close: cl, Volume: v})
	}
	if len(bars) == 0 {
		return nil, fmt.Errorf("tidak ada data %s di rentang ini", symbol)
	}

	type divEvent struct {
		day    int64
		amount float64
	}
	events := make([]divEvent, 0, len(r.Events.Dividends))
	for _, d := range r.Events.Dividends {
		if d.Amount > 0 {
			events = append(events, divEvent{wibDay(d.Date), d.Amount})
		}
	}
	sort.Slice(events, func(i, j int) bool { return events[i].day < events[j].day })
	j := 0
	for _, e := range events {
		for j < len(bars) && bars[j].Time < e.day {
			j++
		}
		if j == len(bars) {
			break
		}
		bars[j].Dividend += e.amount
	}
	return bars, nil
}
