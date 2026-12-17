// Package ui contains shared, self-hosted web assets. No third-party scripts.
package ui

import (
	_ "embed"
	"net/http"
)

//go:embed ui.css
var css []byte

//go:embed menu.css
var menuCSS []byte

//go:embed ui.js
var js []byte

const Policy = "default-src 'none'; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"

func Asset(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "GET required", 405)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	var b []byte
	switch r.URL.Path {
	case "/ui/ui.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		b = css
	case "/ui/menu.css", "/radar/menu.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		b = menuCSS
	case "/ui/ui.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		b = js
	case "/ui/world.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		b = worldJS
	default:
		http.NotFound(w, r)
		return
	}
	if r.Method == "GET" {
		w.Write(b)
	}
}
