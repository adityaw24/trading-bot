// Package web embeds the built Next.js dashboard (web/out) into the server and desktop app.
// Build it first with `npm run build` in this folder; otherwise a placeholder page is served.
package web

import "embed"

//go:embed all:out
var Out embed.FS
