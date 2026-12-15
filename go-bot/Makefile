# Shortcuts. Run from the go-bot folder.
#   make test            Go unit tests
#   make web             build Next.js dashboard -> web/out
#   make cli             CLI bot -> dist/bot
#   make server          dashboard server for this machine -> dist/server
#   make desktop         Wails desktop app -> desktop/build/bin/
#   make deploy HOST=user@1.2.3.4 [ARCH=arm64]   build + install on VPS

ARCH ?= amd64

.PHONY: test web cli server desktop deploy

test:
	go test ./...

web:
	cd web && npm install && npm run build

cli:
	go build -o dist/bot ./cmd/bot

server: web
	go build -o dist/server ./cmd/server

desktop:
	cd desktop && go mod tidy && wails build

deploy:
	bash deploy/deploy.sh $(HOST) $(ARCH)
