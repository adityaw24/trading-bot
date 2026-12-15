package tradingbot

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// State is persisted to disk so a restart keeps track of the open position.
type State struct {
	InPosition  bool    `json:"in_position"`
	PendingExit bool    `json:"pending_exit"` // an exit failed and must be retried
	Qty         float64 `json:"qty"`
	EntryPrice  float64 `json:"entry_price"`
	Stop        float64 `json:"stop"`
	Target      float64 `json:"target"`
	Highest     float64 `json:"highest"` // trend: highest high since entry (trailing stop)
	LastBar     string  `json:"last_bar"`
	Cash        float64 `json:"cash"`     // paper mode only
	LastDCA     string  `json:"last_dca"` // dca: time of last buy (RFC3339)
	Invested    float64 `json:"invested"` // dca: total quote currency spent

	path string
}

func LoadState(path string, paperCash float64) (*State, error) {
	st := &State{Cash: paperCash}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err := json.Unmarshal(data, st); err != nil {
			return nil, fmt.Errorf("file state rusak (%s): %w", path, err)
		}
	}
	st.path = path
	return st, nil
}

// Save writes atomically (temp file + rename) so a crash can't corrupt the state.
func (s *State) Save() error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *State) ResetPosition() {
	s.InPosition, s.PendingExit = false, false
	s.Qty, s.EntryPrice, s.Stop, s.Target, s.Highest = 0, 0, 0, 0, 0
}

func LogTrade(path, side, symbol string, qty, price float64, reason string, pnl *float64) error {
	_, statErr := os.Stat(path)
	isNew := errors.Is(statErr, os.ErrNotExist)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	if isNew {
		w.Write([]string{"time", "side", "symbol", "qty", "price", "reason", "pnl"})
	}
	pnlStr := ""
	if pnl != nil {
		pnlStr = strconv.FormatFloat(*pnl, 'f', 2, 64)
	}
	w.Write([]string{
		time.Now().UTC().Format(time.RFC3339), side, symbol,
		strconv.FormatFloat(qty, 'f', -1, 64), strconv.FormatFloat(price, 'f', -1, 64),
		reason, pnlStr,
	})
	w.Flush()
	return w.Error()
}
