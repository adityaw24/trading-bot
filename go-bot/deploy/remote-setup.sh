#!/usr/bin/env bash
# Runs ON THE VPS as root (called by deploy.sh). Installs/updates the service.
set -euo pipefail

BIN="${1:?binary path}"
DIR=/opt/tradingbot

id tradingbot >/dev/null 2>&1 || useradd --system --home-dir "$DIR" --shell /usr/sbin/nologin tradingbot
install -d -m 700 -o tradingbot -g tradingbot "$DIR"
install -m 755 -o root -g root "$BIN" "$DIR/server"
install -m 644 /tmp/tradingbot.service /etc/systemd/system/tradingbot.service
rm -f "$BIN" /tmp/tradingbot.service /tmp/remote-setup.sh

systemctl daemon-reload
systemctl enable tradingbot >/dev/null
systemctl restart tradingbot
sleep 2
systemctl --no-pager --lines=8 status tradingbot || true

echo
echo "Public IP of this VPS (add it to the exchange API IP whitelist):"
curl -fsS https://ifconfig.me || true
echo
