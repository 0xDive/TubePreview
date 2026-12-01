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
