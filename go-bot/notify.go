package tradingbot

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Notifier logs every message and also sends it to Telegram when configured.
type Notifier struct {
	token, chatID string
	client        *http.Client
	logf          func(string, ...any)
}

func NewNotifier(token, chatID string, logf func(string, ...any)) *Notifier {
	if logf == nil {
		logf = log.Printf
	}
	return &Notifier{token: token, chatID: chatID, client: &http.Client{Timeout: 10 * time.Second}, logf: logf}
}

func (n *Notifier) Send(msg string) {
	n.logf("%s", msg)
	if n.token == "" || n.chatID == "" {
		return
	}
	body, _ := json.Marshal(map[string]string{"chat_id": n.chatID, "text": msg})
	resp, err := n.client.Post("https://api.telegram.org/bot"+n.token+"/sendMessage", "application/json", bytes.NewReader(body))
	if err != nil {
		// url.Error contains the full URL, which includes the bot token; log only the cause.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		n.logf("[telegram] gagal kirim: %v", err)
		return
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		n.logf("[telegram] status %d (cek TELEGRAM_BOT_TOKEN / TELEGRAM_CHAT_ID)", resp.StatusCode)
	}
}

// fmtNum formats with thousand separators, e.g. 1234567.8 -> "1,234,568" (dec=0).
func fmtNum(v float64, dec int) string {
	s := strconv.FormatFloat(math.Abs(v), 'f', dec, 64)
	intPart, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, ch := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	out := b.String()
	if frac != "" {
		out += "." + frac
	}
	if v < 0 && strings.Trim(out, "0.,") != "" {
		out = "-" + out
	}
	return out
}
