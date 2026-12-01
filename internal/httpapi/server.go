package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/0xDive/TubePreview/api/openapi"
	"github.com/0xDive/TubePreview/internal/domain"
	"github.com/0xDive/TubePreview/internal/scan"
	"github.com/0xDive/TubePreview/internal/store"
	"github.com/0xDive/TubePreview/internal/youtube"
)

func New(s *scan.Service, db *store.Store, web http.FileSystem, experimental, hasAPIKey bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/openapi.yaml", openapi.File("openapi.yaml"))
	mux.HandleFunc("GET /api/docs", openapi.File("reference.html"))
	mux.HandleFunc("GET /api/docs/reference.js", openapi.File("reference.js"))
	mux.HandleFunc("GET /api/docs/reference.css", openapi.File("reference.css"))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := db.Ping(r.Context()); err != nil {
			problem(w, 503, "database_unavailable")
			return
		}
		write(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/v1/config", func(w http.ResponseWriter, r *http.Request) {
		write(w, 200, map[string]any{"locales": youtube.Locales(), "experimental": experimental, "hasAPIKey": hasAPIKey})
	})
	mux.HandleFunc("POST /api/v1/scans", func(w http.ResponseWriter, r *http.Request) {
		var req domain.Request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
			problem(w, 400, "invalid scan request")
			return
		}
		result, err := s.Start(req)
		if errors.Is(err, scan.ErrBusy) {
			problem(w, 409, err.Error())
			return
		}
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
		write(w, 202, result)
	})
	mux.HandleFunc("GET /api/v1/scans", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.List(r.Context())
		if e != nil {
			problem(w, 500, "history unavailable")
			return
		}
		write(w, 200, v)
	})
	mux.HandleFunc("GET /api/v1/scans/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Get(r.Context(), r.PathValue("id"))
		if e != nil {
			scanError(w, e)
			return
		}
		write(w, 200, v)
	})
	mux.HandleFunc("POST /api/v1/scans/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		if e := s.Cancel(r.PathValue("id")); e != nil {
			scanError(w, e)
			return
		}
		write(w, 202, map[string]string{"status": "canceling"})
	})
	mux.HandleFunc("GET /api/v1/scans/{id}/events", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		v, e := s.Get(r.Context(), id)
		if e != nil {
			scanError(w, e)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache, no-transform")
		w.Header().Set("X-Accel-Buffering", "no")
		controller := http.NewResponseController(w)
		ticker := time.NewTicker(700 * time.Millisecond)
		defer ticker.Stop()
		last := time.Time{}
		for {
			if !v.UpdatedAt.Equal(last) {
				b, e := json.Marshal(v)
				if e != nil {
					return
				}
				_ = controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if _, e = fmt.Fprintf(w, "data: %s\n\n", b); e != nil {
					return
				}
				if e = controller.Flush(); e != nil {
					return
				}
				last = v.UpdatedAt
			}
			if v.State.Terminal() {
				return
			}
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
			}
			v, e = s.Get(r.Context(), id)
			if e != nil {
				return
			}
		}
	})
	mux.HandleFunc("GET /api/v1/assets/{sha}", func(w http.ResponseWriter, r *http.Request) {
		p, e := db.AssetPath(r.PathValue("sha"))
		if e != nil {
			problem(w, 404, "asset not found")
			return
		}
		f, e := os.Open(p)
		if e != nil {
			problem(w, 404, "asset not found")
			return
		}
		defer f.Close()
		info, e := f.Stat()
		if e != nil || !info.Mode().IsRegular() {
			problem(w, 404, "asset not found")
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=86400")
		http.ServeContent(w, r, "", info.ModTime(), f)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { problem(w, 404, "endpoint not found") })
	mux.Handle("/", http.FileServer(web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		// Reject cross-site state-changing browser requests; deployment must additionally enforce authentication.
		if r.Method != "GET" && r.Method != "HEAD" && strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
			problem(w, 403, "cross-site request denied")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, status int, message string) {
	write(w, status, map[string]string{"error": message})
}
func scanError(w http.ResponseWriter, e error) {
	if errors.Is(e, scan.ErrNotFound) {
		problem(w, 404, "scan not found")
		return
	}
	problem(w, 500, "scan unavailable")
}
