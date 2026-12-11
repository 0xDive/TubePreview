package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/0xDive/TubePreview/internal/domain"
	"github.com/0xDive/TubePreview/internal/scan"
	"github.com/0xDive/TubePreview/internal/store"
)

func TestSessionHistoryAndEvents(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := scan.New(db, scan.Config{})
	defer service.Close()
	h := New(service, db, nil, false)
	request := func(method, path string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/v1/scans"+path, strings.NewReader(`{"input":"dQw4w9WgXcQ"}`))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	v := domain.Scan{ID: "saved", VideoID: "dQw4w9WgXcQ", Mode: domain.Quick, State: domain.Completed, UpdatedAt: time.Now()}
	if err := db.Save(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	if err := db.Remember(t.Context(), "discovery-v12/dQw4w9WgXcQ/quick/false/false/", v); err != nil {
		t.Fatal(err)
	}
	post := request("POST", "", nil)
	var got domain.Scan
	cookies := post.Result().Cookies()
	if post.Code != 202 || len(cookies) != 1 || !cookies[0].HttpOnly || json.Unmarshal(post.Body.Bytes(), &got) != nil || got.State != domain.Completed || got.ID == v.ID {
		t.Fatal(post.Body.String())
	}
	for _, path := range []string{"/" + got.ID, "/" + got.ID + "/events?view=display"} {
		if w := request("GET", path, nil); w.Code != 404 {
			t.Fatal("foreign access", path, w.Code)
		}
		if w := request("GET", path, cookies[0]); w.Code != 200 || !strings.Contains(w.Body.String(), got.ID) {
			t.Fatal(path, w.Body.String())
		}
	}
	if w := request("GET", "", nil); strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatal("shared history", w.Body.String())
	}
	if w := request("GET", "", cookies[0]); !strings.Contains(w.Body.String(), got.ID) {
		t.Fatal(w.Body.String())
	}
}

func TestAPIValidation(t *testing.T) {
	db, e := store.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := scan.New(db, scan.Config{})
	defer s.Close()
	h := New(s, db, http.Dir(t.TempDir()), false)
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
	h := New(s, db, http.Dir(t.TempDir()), false)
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

func TestConfigReportsEnabledProviders(t *testing.T) {
	for _, cfg := range []scan.Config{{}, {Experimental: true}, {APIKey: "test-secret"}, {Experimental: true, APIKey: "test-secret"}} {
		s := scan.New(nil, cfg)
		h := New(s, nil, nil, false)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/config", nil))
		var got struct {
			Experimental *bool
			HasAPIKey    *bool
			Locales      []string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if w.Code != http.StatusOK || got.Experimental == nil || *got.Experimental != cfg.Experimental ||
			got.HasAPIKey == nil || *got.HasAPIKey != (cfg.APIKey != "") || len(got.Locales) == 0 || strings.Contains(w.Body.String(), "test-secret") {
			t.Fatalf("unexpected capabilities: %s", w.Body)
		}
	}
}

func TestAssetDownload(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	data := []byte("example asset contents")
	sha := fmt.Sprintf("%x", sha256.Sum256(data))
	if err := db.PutAsset(domain.Asset{SHA256: sha}, data); err != nil {
		t.Fatal(err)
	}
	handler := New(scan.New(db, scan.Config{}), db, nil, false)
	request := func(method, digest, byteRange string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/v1/assets/"+digest, nil)
		if byteRange != "" {
			r.Header.Set("Range", byteRange)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	full := request(http.MethodGet, sha, "")
	if full.Code != 200 || full.Body.String() != string(data) || full.Header().Get("Cache-Control") != "private, max-age=86400" || full.Header().Get("Last-Modified") == "" {
		t.Fatalf("download: %v", full)
	}
	partial := request(http.MethodGet, sha, "bytes=0-6")
	if partial.Code != 206 || partial.Body.String() != "example" {
		t.Fatalf("range: %v", partial)
	}
	head := request(http.MethodHead, sha, "")
	if head.Code != 200 || head.Body.Len() != 0 {
		t.Fatalf("HEAD: %v", head)
	}
	if missing := request(http.MethodGet, strings.Repeat("0", 64), ""); missing.Code != 404 {
		t.Fatalf("missing asset: %v", missing)
	}
}

func TestHistoricalBestReportPreservesEvidence(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const root = "https://i.ytimg.com/vi/dQw4w9WgXcQ/"
	record := domain.Scan{ID: "historical", Probes: []domain.Probe{
		{URL: root + "hqdefault.jpg", Asset: &domain.Asset{Width: 480, Height: 360}},
		{URL: root + "maxresdefault.jpg", Asset: &domain.Asset{Width: 1280, Height: 720}},
	}}
	if err := db.Save(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	h := New(scan.New(db, scan.Config{}), db, nil, false)
	for _, opt := range []string{"?best=true", ""} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/scans/historical"+opt, nil))
		var got domain.Scan
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || len(got.Probes) != 2 || (got.Probes[0].Asset == nil) != (opt != "") || got.Probes[1].Asset == nil {
			t.Fatalf("view %q: %+v", opt, got.Probes)
		}
	}
}

func TestDisplayEventsAndLanguage(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := scan.New(db, scan.Config{})
	defer svc.Close()
	v := domain.Scan{ID: "stored", State: domain.Completed, VideoID: "example", Probes: []domain.Probe{{URL: "private-url", HTTPStatus: 404}}, Metadata: []domain.Metadata{{Title: "Hello", TitleLocale: "en", Translations: map[string]domain.Translation{"fr": {Title: "Hello"}, "ru": {Title: "Привет"}}, Tags: []string{"tag", "tag"}}}}
	v.UpdatedAt = time.Now()
	if err = db.Save(context.Background(), v); err != nil {
		t.Fatal(err)
	}
	h := New(svc, db, http.Dir(t.TempDir()), false)
	for _, suffix := range []string{"", "/events"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/scans/stored"+suffix+"?view=display", nil))
		b := strings.TrimPrefix(w.Body.String(), "data: ")
		var got domain.DisplayScan
		if json.Unmarshal([]byte(b), &got) != nil || len(got.Titles) != 2 || len(got.Titles[0].Locales) != 2 || len(got.Tags) != 1 || strings.Contains(b, "private-url") || strings.Contains(b, "404") {
			t.Fatalf("unexpected display snapshot %s", b)
		}
	}
	req := httptest.NewRequest("GET", "/api/v1/scans/missing", nil)
	req.Header.Set("Accept-Language", "en;q=0.3, ru-RU;q=0.9")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 404 || !strings.Contains(w.Body.String(), "Поиск не найден") || w.Header().Get("Content-Language") != "ru" {
		t.Fatal(w.Result(), w.Body.String())
	}
}

func TestValidateVideoChecksSyntaxWithoutScanService(t *testing.T) {
	h := New(nil, nil, nil, false)
	for _, tc := range []struct {
		body string
		code int
		want string
	}{
		{`{"input":"https://youtube.com/shorts/dQw4w9WgXcQ"}`, 200, `"videoId":"dQw4w9WgXcQ"`},
		{`{"input":"bad-link"}`, 400, "Введите ссылку"},
		{`{"input":"dQw4w9WgXcQ","refresh":true}`, 400, "Некорректный запрос"},
		{`{"input":"dQw4w9WgXcQ"} {}`, 400, "Некорректный запрос"},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/video/validate", strings.NewReader(tc.body))
		req.Header.Set("Accept-Language", "ru")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.code || !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%s: status=%d body=%s", tc.body, w.Code, w.Body.String())
		}
	}
}

func TestSnowModule(t *testing.T) {
	web := http.FS(fstest.MapFS{
		"assets/snow.js": {Data: []byte("enableSnow()")},
	})
	for enabled, want := range map[bool]string{false: "", true: "enableSnow()"} {
		h := New(nil, nil, web, enabled)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/assets/snow.js", nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
			t.Fatalf("snow=%t: unexpected response %d %v", enabled, w.Code, w.Header())
		}
		if w.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("snow=%t: browser must revalidate the module", enabled)
		}
		if w.Body.String() != want {
			t.Fatalf("snow=%t: unexpected script %q", enabled, w.Body.String())
		}
	}
}
