// Package openapi owns the served API contract and its static reference.
package openapi

import (
	"embed"
	"net/http"
)

//go:embed openapi.yaml reference.html reference.js reference.css
var files embed.FS

// File constructs a handler for a known, embedded documentation asset.
func File(name string) http.HandlerFunc {
	body, err := files.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		switch name {
		case "openapi.yaml":
			w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		case "reference.js":
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		case "reference.css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			// Limit the external script to the same pinned Scalar asset as Rofls Stars.
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.81.0/dist/browser/standalone.min.js; style-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'; form-action 'none'; base-uri 'none'")
		}
		_, _ = w.Write(body)
	}
}
