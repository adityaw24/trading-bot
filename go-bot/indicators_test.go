package tradingbot

import (
	"math"
	"testing"
)

func candlesFromCloses(closes []float64) []Candle {
	cs := make([]Candle, len(closes))
	for i, c := range closes {
		cs[i] = Candle{Time: int64(i) * 60_000, Open: c, High: c * 1.01, Low: c * 0.99, Close: c}
	}
	return cs
}

func TestEMAConstantSeries(t *testing.T) {
	out := ema([]float64{5, 5, 5, 5}, 3)
	for i, v := range out {
		if v != 5 {
			t.Fatalf("ema[%d] = %v, want 5", i, v)
		}
	}
}

func TestEMAKnownValues(t *testing.T) {
	// span=3 -> alpha=0.5: 1, 1.5, 2.25
	out := ema([]float64{1, 2, 3}, 3)
	want := []float64{1, 1.5, 2.25}
	for i := range want {
		if math.Abs(out[i]-want[i]) > 1e-12 {
			t.Fatalf("ema[%d] = %v, want %v", i, out[i], want[i])
		}
	}
}

func TestRSIOnlyGainsIs100(t *testing.T) {
	closes := make([]float64, 30)
	for i := range closes {
		closes[i] = float64(100 + i)
	}
	bars := Analyze(candlesFromCloses(closes), StrategyParams{Fast: 3, Slow: 5, RSILen: 14, ATRLen: 14, RSIMax: 70, SLATR: 2, TPATR: 4})
	if !math.IsNaN(bars[0].RSI) {
		t.Fatalf("rsi[0] should be NaN, got %v", bars[0].RSI)
	}
	if bars[29].RSI != 100 {
		t.Fatalf("rsi = %v, want 100", bars[29].RSI)
	}
}

func TestCrossoverSignals(t *testing.T) {
	var closes []float64
	for i := 0; i < 20; i++ { // down trend
		closes = append(closes, 100-float64(i))
	}
	for i := 1; i <= 15; i++ { // up trend
		closes = append(closes, 81+float64(i)*2)
	}
	for i := 1; i <= 15; i++ { // down trend again
		closes = append(closes, 111-float64(i)*2)
	}
	p := StrategyParams{Fast: 3, Slow: 5, RSILen: 14, ATRLen: 14, RSIMax: 101, SLATR: 2, TPATR: 4}
	bars := Analyze(candlesFromCloses(closes), p)

	entryIdx, exitIdx, entries, exits := -1, -1, 0, 0
	for i, b := range bars {
		if b.Entry {
			entries++
			entryIdx = i
		}
		if b.Exit {
			exits++
			exitIdx = i
		}
	}
	if entries != 1 || exits != 1 {
		t.Fatalf("got %d entries, %d exits; want 1 and 1", entries, exits)
	}
	if !(entryIdx >= 20 && entryIdx < 35 && exitIdx > entryIdx) {
		t.Fatalf("entry at %d, exit at %d: unexpected positions", entryIdx, exitIdx)
	}
}

func TestRSIFilterBlocksEntry(t *testing.T) {
	var closes []float64
	for i := 0; i < 20; i++ {
		closes = append(closes, 100-float64(i))
	}
	for i := 1; i <= 15; i++ {
		closes = append(closes, 81+float64(i)*2)
	}
	p := StrategyParams{Fast: 3, Slow: 5, RSILen: 14, ATRLen: 14, RSIMax: 1, SLATR: 2, TPATR: 4}
	for _, b := range Analyze(candlesFromCloses(closes), p) {
		if b.Entry {
			t.Fatal("entry should be blocked by RSIMax=1")
		}
	}
}

func TestTrendSignals(t *testing.T) {
	var closes []float64
	for i := 0; i < 30; i++ { // flat: close == EMA, no entry
		closes = append(closes, 100)
	}
	for i := 1; i <= 10; i++ { // breakout up
		closes = append(closes, 100+float64(i))
	}
	for i := 1; i <= 20; i++ { // crash below EMA
		closes = append(closes, 110-float64(i)*2)
	}
	p := TrendParams{TrendLen: 10, BreakoutLen: 3, ATRLen: 5, TrailATR: 3}
	bars := AnalyzeTrend(candlesFromCloses(closes), p)

	firstEntry, firstExit := -1, -1
	for i, b := range bars {
		if b.Entry && firstEntry < 0 {
			firstEntry = i
		}
		if b.Exit && firstExit < 0 {
			firstExit = i
		}
	}
	if firstEntry != 30 {
		t.Fatalf("first entry at %d, want 30 (first close above flat range)", firstEntry)
	}
	if firstExit <= 40 {
		t.Fatalf("first exit at %d, want during the crash (> 40)", firstExit)
	}
	for i := 0; i < p.TrendLen; i++ {
		if bars[i].Entry || bars[i].Exit {
			t.Fatalf("signal during warm-up at %d", i)
		}
	}
}

func TestTimeframeMillis(t *testing.T) {
	cases := map[string]int64{"1m": 60_000, "15m": 900_000, "4h": 14_400_000, "1d": 86_400_000}
	for tf, want := range cases {
		got, err := timeframeMillis(tf)
		if err != nil || got != want {
			t.Fatalf("%s: got %d, %v; want %d", tf, got, err, want)
		}
	}
	for _, bad := range []string{"", "h", "0h", "4x", "1M"} {
		if _, err := timeframeMillis(bad); err == nil {
			t.Fatalf("%q should be invalid", bad)
		}
	}
}

func TestDecimals(t *testing.T) {
	if got := floorDec(0.123456789, 8); got != 0.12345678 {
		t.Fatalf("floorDec = %v", got)
	}
	if got := roundDec(1234567.6, 0); got != 1234568 {
		t.Fatalf("roundDec = %v", got)
	}
	if got := fmtNum(1234567.891, 0); got != "1,234,568" {
		t.Fatalf("fmtNum = %q", got)
	}
	if got := fmtNum(-1234.5, 2); got != "-1,234.50" {
		t.Fatalf("fmtNum = %q", got)
	}
}
