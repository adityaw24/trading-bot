// Web dashboard + API server. Runs locally or on a VPS.
//
//	go run ./cmd/server                                  # http://127.0.0.1:8080, paper only
//	./server -data /opt/tradingbot -allow-live           # VPS (see deploy/)
//
// The dashboard is protected by a token (DASHBOARD_TOKEN env var, or generated once and
// stored in <data>/dashboard_token). Keep -listen on 127.0.0.1 and use an SSH tunnel on a VPS.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"example.com/tradingbot"
	"example.com/tradingbot/web"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "alamat dashboard (biarkan 127.0.0.1 di VPS, akses via SSH tunnel)")
	dataDir := flag.String("data", ".", "folder data: .env, state, riwayat trade")
	allowLive := flag.Bool("allow-live", false, "izinkan bot mode live (uang sungguhan)")
	flag.Parse()

	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		log.Fatal(err)
	}
	m, err := tradingbot.NewManager(tradingbot.ManagerOptions{
		DataDir:    *dataDir,
		EnvPath:    filepath.Join(*dataDir, ".env"),
		AllowLive:  *allowLive,
		ResumeLive: *allowLive, // on a VPS, live bots must survive restarts
	})
	if err != nil {
		log.Fatal(err)
	}
	token, created, err := loadOrCreateToken(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	assets, err := fs.Sub(web.Out, "out")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", tradingbot.NewAPI(m, token))
	mux.Handle("/", http.FileServer(http.FS(assets)))
	srv := &http.Server{Addr: *listen, Handler: securityHeaders(mux), ReadHeaderTimeout: 10 * time.Second}

	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}
	m.Resume()
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	host := *listen
	if strings.HasPrefix(host, ":") {
		host = "localhost" + host
	}
	if !*allowLive {
		log.Printf("Mode live NONAKTIF (jalankan dengan -allow-live untuk mengaktifkan)")
	}
	if created {
		log.Printf("Dashboard: http://%s/#token=%s", host, token)
	} else {
		log.Printf("Dashboard: http://%s  (token ada di %s)", host, filepath.Join(*dataDir, "dashboard_token"))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	<-ctx.Done()
	stop()
	log.Printf("Mematikan: menunggu bot menyelesaikan tick...")
	m.StopAll(90 * time.Second)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

// loadOrCreateToken returns DASHBOARD_TOKEN, or a token persisted in <data>/dashboard_token.
func loadOrCreateToken(dataDir string) (token string, created bool, err error) {
	if t := strings.TrimSpace(os.Getenv("DASHBOARD_TOKEN")); t != "" {
		return t, false, nil
	}
	path := filepath.Join(dataDir, "dashboard_token")
	if data, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(data)) != "" {
		return strings.TrimSpace(string(data)), false, nil
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", false, err
	}
	token = hex.EncodeToString(buf)
	if err := os.WriteFile(path, []byte(token+"\n"), 0o600); err != nil {
		return "", false, err
	}
	return token, true, nil
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
