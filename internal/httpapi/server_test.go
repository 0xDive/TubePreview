package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/0xDive/TubePreview/internal/scan"
	"github.com/0xDive/TubePreview/internal/store"
)

func TestAPIValidation(t *testing.T) {
	db, e := store.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := scan.New(db, scan.Config{})
	defer s.Close()
	h := New(s, db, http.Dir(t.TempDir()), false, false)
	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/healthz", "", 200}, {"GET", "/api/v1/config", "", 200}, {"GET", "/api/v1/scans/missing", "", 404},
		{"POST", "/api/v1/scans", `{"input":"https://evil.example/","mode":"deep"}`, 400},
		{"POST", "/api/v1/scans", `{"input":"dQw4w9WgXcQ","unexpected":true}`, 400},
		{"GET", "/api/v1/assets/not-a-hash", "", 404},
	} {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.status {
			t.Errorf("%s %s: got %d want %d", c.method, c.path, w.Code, c.status)
		}
	}
}

func TestOpenAPIDocumentation(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := scan.New(db, scan.Config{})
	defer s.Close()
	h := New(s, db, http.Dir(t.TempDir()), false, false)
	for _, tc := range []struct {
		path, contentType, marker string
	}{
		{"/api/openapi.yaml", "application/yaml", "openapi: 3.1.0"},
		{"/api/docs", "text/html", "TubePreview"},
		{"/api/docs/reference.js", "application/javascript", "createApiReference"},
		{"/api/docs/reference.css", "text/css", ".docs-header"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), tc.contentType) || !strings.Contains(w.Body.String(), tc.marker) {
			t.Errorf("%s: unexpected response %d %s", tc.path, w.Code, w.Header().Get("Content-Type"))
		}
		if tc.path == "/api/docs" && !strings.Contains(w.Header().Get("Content-Security-Policy"), "@scalar/api-reference@1.81.0") {
			t.Fatal("documentation CSP does not allow the pinned script")
		}
	}
}
