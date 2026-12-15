#!/usr/bin/env bash
# Build and deploy the dashboard server to a Linux VPS (Ubuntu/Debian with systemd).
#
# Usage (run from the go-bot folder, on your Mac):
#   bash deploy/deploy.sh user@VPS_IP            # amd64 VPS (most common)
#   bash deploy/deploy.sh user@VPS_IP arm64      # ARM VPS
#
# Re-running it updates the binary; data in /opt/tradingbot (.env, state, history) is kept.
set -euo pipefail

HOST="${1:?Usage: bash deploy/deploy.sh user@host [amd64|arm64]}"
ARCH="${2:-amd64}"
cd "$(dirname "$0")/.."

echo "==> Build frontend"
(cd web && npm install && npm run build)

echo "==> Build server (linux/$ARCH)"
mkdir -p dist
GOOS=linux GOARCH="$ARCH" CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "dist/server-linux-$ARCH" ./cmd/server

echo "==> Upload to $HOST"
scp "dist/server-linux-$ARCH" deploy/tradingbot.service deploy/remote-setup.sh "$HOST":/tmp/

echo "==> Install (sudo password may be asked)"
ssh -t "$HOST" "sudo bash /tmp/remote-setup.sh /tmp/server-linux-$ARCH"

cat <<EOF

Done. Open the dashboard through an SSH tunnel:
  ssh -N -L 8080:127.0.0.1:8080 $HOST
then browse to http://localhost:8080 and enter the token from:
  ssh -t $HOST sudo cat /opt/tradingbot/dashboard_token
EOF
