package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/0xDive/TubePreview/api/openapi"
	"github.com/0xDive/TubePreview/internal/domain"
	"github.com/0xDive/TubePreview/internal/scan"
	"github.com/0xDive/TubePreview/internal/store"
)

func New(s *scan.Service, db *store.Store, web http.FileSystem) http.Handler {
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
		write(w, 200, s.Capabilities())
	})
	mux.HandleFunc("POST /api/v1/video/validate", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input string `json:"input"`
		}
		if err := decodeRequest(w, r, &req); err != nil {
			problem(w, 400, "invalid video request")
			return
		}
		id, err := scan.VideoID(req.Input)
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
		write(w, 200, map[string]string{"videoId": id})
	})
	mux.HandleFunc("POST /api/v1/scans", func(w http.ResponseWriter, r *http.Request) {
		var req domain.Request
		if err := decodeRequest(w, r, &req); err != nil {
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
		writeScan(w, r, 202, result)
	})
	mux.HandleFunc("GET /api/v1/scans", func(w http.ResponseWriter, r *http.Request) {
		if displayRequested(r) {
			write(w, 200, s.ActiveDisplay())
			return
		}
		v, e := s.List(r.Context(), r.URL.Query().Get("compact") == "true")
		if e != nil {
			problem(w, 500, "history unavailable")
			return
		}
		write(w, 200, v)
	})
	mux.HandleFunc("GET /api/v1/scans/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Get(r.Context(), r.PathValue("id"), r.URL.Query().Get("best") == "true")
		if e != nil {
			scanError(w, e)
			return
		}
		writeScan(w, r, 200, v)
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
		v, e := s.Get(r.Context(), id, false)
		if e != nil {
			scanError(w, e)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache, no-transform")
		w.Header().Set("X-Accel-Buffering", "no")
		controller := http.NewResponseController(w)
		var previous []byte
		last := time.Time{}
		for {
			if !v.UpdatedAt.Equal(last) {
				last = v.UpdatedAt
				var payload any = v
				if displayRequested(r) {
					payload = domain.Display(v)
				}
				b, e := json.Marshal(payload)
				if e != nil {
					return
				}
				if !bytes.Equal(previous, b) {
					previous = b
					_ = controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
					if _, e = fmt.Fprintf(w, "data: %s\n\n", b); e != nil {
						return
					}
					if e = controller.Flush(); e != nil {
						return
					}
				}
			}
			if v.State.Terminal() {
				return
			}
			if s.Wait(r.Context(), id, last) != nil {
				return
			}
			v, e = s.Get(r.Context(), id, false)
			if e != nil {
				return
			}
		}
	})
	mux.HandleFunc("GET /api/v1/assets/{sha}", func(w http.ResponseWriter, r *http.Request) {
		f, modified, e := db.OpenAsset(r.PathValue("sha"))
		if e != nil {
			problem(w, 404, "asset not found")
			return
		}
		defer f.Close()
		w.Header().Set("Cache-Control", "private, max-age=86400")
		http.ServeContent(w, r, "", modified, f)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { problem(w, 404, "endpoint not found") })
	mux.Handle("/", http.FileServer(web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/healthz" {
			w.Header().Add("Vary", "Accept-Language")
			w.Header().Set("Content-Language", responseLanguage(r.Header.Get("Accept-Language")))
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/studio") || r.URL.Path == "/healthz" {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		}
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
	if w.Header().Get("Content-Language") == "ru" {
		if translated, ok := russianErrors[message]; ok {
			message = translated
		} else {
			message = "Не удалось выполнить запрос."
		}
	}
	write(w, status, map[string]string{"error": message})
}
func scanError(w http.ResponseWriter, e error) {
	if errors.Is(e, scan.ErrNotFound) {
		problem(w, 404, "scan not found")
		return
	}
	problem(w, 500, "scan unavailable")
}

func decodeRequest(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("expected a single JSON value")
	}
	return nil
}

func displayRequested(r *http.Request) bool { return r.URL.Query().Get("view") == "display" }
func writeScan(w http.ResponseWriter, r *http.Request, status int, v domain.Scan) {
	if displayRequested(r) {
		write(w, status, domain.Display(v))
		return
	}
	write(w, status, v)
}
