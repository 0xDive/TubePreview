package scan

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xDive/TubePreview/internal/domain"
	"github.com/0xDive/TubePreview/internal/store"
)

type stubFetcher func(context.Context, string, string) ([]byte, int, error)

func (f stubFetcher) Get(ctx context.Context, url, locale string) ([]byte, int, error) {
	return f(ctx, url, locale)
}

func TestCompletedScanPersistsFullSizeCover(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, suffix string
		attempts     int
	}{
		{"first JPEG succeeds", "/maxresdefault.jpg", 1},
		{"full-size WebP fallback", "/maxresdefault.webp", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := store.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			s := New(db, Config{})
			defer s.Close()
			var buf bytes.Buffer
			if err = png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1280, 720))); err != nil {
				t.Fatal(err)
			}
			s.client = stubFetcher(func(_ context.Context, url, _ string) ([]byte, int, error) {
				if strings.HasSuffix(url, tc.suffix) {
					return buf.Bytes(), 200, nil
				}
				return nil, 404, ErrNotFound
			})
			v, err := s.Start(domain.Request{Input: "dQw4w9WgXcQ", Mode: domain.Quick})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			for {
				got, e := s.Get(ctx, v.ID, false)
				if e != nil {
					t.Fatal(e)
				}
				if got.State.Terminal() {
					if got.State != domain.Completed || got.Attempted != tc.attempts || got.Planned != tc.attempts {
						t.Fatalf("unexpected result %+v", got)
					}
					count := 0
					for _, p := range got.Probes {
						if p.Asset != nil {
							count++
						} else if p.Outcome != "not_found" {
							t.Fatalf("unexpected probe %+v", p)
						}
					}
					if count != 1 {
						t.Fatalf("expected one asset, got %d", count)
					}
					if _, e = db.Get(ctx, v.ID); e != nil {
						t.Fatal("terminal result was not persisted", e)
					}
					return
				}
				select {
				case <-ctx.Done():
					t.Fatal("scan did not finish")
				case <-time.After(5 * time.Millisecond):
				}
			}
		})
	}
}

func TestHighestQualityAndCache(t *testing.T) {
	t.Parallel()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := New(db, Config{Experimental: true})
	defer service.Close()
	const id = "dQw4w9WgXcQ"
	const root = "https://i.ytimg.com/vi_lc/" + id + "/"
	const high = root + "maxresdefault_ru.jpg?sqp=fallback&rs=signed"
	const low = root + "hq720_ru.jpg?rs=l"
	const unexpectedSize = root + "maxresdefault_ru.jpg?rs=fallback"
	var img, small bytes.Buffer
	if err := png.Encode(&small, image.NewNRGBA(image.Rect(0, 0, 1280, 640))); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&img, image.NewNRGBA(image.Rect(0, 0, 1280, 720))); err != nil {
		t.Fatal(err)
	}
	service.client = stubFetcher(func(_ context.Context, raw, locale string) ([]byte, int, error) {
		switch {
		case strings.Contains(raw, "/watch?"):
			body := `var ytInitialPlayerResponse = {"playabilityStatus":{"status":"OK"},"videoDetails":{"videoId":"` + id + `","thumbnail":{"thumbnails":[{"url":"` + low + `","width":360},{"url":"` + high + `","width":480,"height":360},{"url":"` + unexpectedSize + `","width":1280,"height":720}]}}};`
			return []byte(body), 200, nil
		case raw == low:
			t.Error("downloaded smaller signed rendition")
		case raw == unexpectedSize:
			return small.Bytes(), 200, nil
		case raw == high || strings.HasSuffix(raw, "/"+id+"/maxresdefault.jpg"):
			return img.Bytes(), 200, nil
		}
		return nil, 404, ErrNotFound
	})
	req := domain.Request{Input: id, Mode: domain.Quick, Locales: []string{"ru", "en"}}
	started, err := service.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	service.wg.Wait()
	full, err := service.Get(context.Background(), started.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, p := range full.Probes {
		if p.URL == unexpectedSize && p.Asset != nil {
			t.Fatal("retained a response whose decoded size was incorrect")
		}
		if p.URL == high && p.Asset != nil {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one successful fetch across two locales, got %d", count)
	}
	restarted := New(db, Config{Experimental: true})
	defer restarted.Close()
	restarted.client = service.client
	cached, err := restarted.Start(req)
	if err != nil || cached.ID != started.ID || !cached.State.Terminal() {
		t.Fatalf("persistent cache miss: %v %v", cached.ID, err)
	}
	rows, err := restarted.List(context.Background(), true)
	if err != nil || len(rows) != 1 || len(rows[0].Probes) != 1 || len(rows[0].Metadata) > 1 {
		t.Fatalf("bad history summary: %v", err)
	}
	req.Refresh = true
	refreshed, err := restarted.Start(req)
	if err != nil || refreshed.ID == started.ID {
		t.Fatalf("refresh reused report: %v", err)
	}
	restarted.wg.Wait()
}

func TestQuickSearchPrefersFullSizeForNumberedCards(t *testing.T) {
	t.Parallel()
	for _, fullSize := range []bool{false, true} {
		t.Run(fmt.Sprintf("full-size-available=%t", fullSize), func(t *testing.T) {
			db, err := store.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			service := New(db, Config{Experimental: true})
			defer service.Close()
			const id = "dQw4w9WgXcQ"
			const cover = "https://i.ytimg.com/vi/" + id + "/maxresdefault.jpg"
			const lowVariant = "https://i.ytimg.com/vi/" + id + "/hq720_custom_1.jpg?rs=observed"
			const fullSizeVariant = "https://i.ytimg.com/vi/" + id + "/maxresdefault_custom_1.jpg"
			var img, small bytes.Buffer
			if err := png.Encode(&small, image.NewNRGBA(image.Rect(0, 0, 720, 404))); err != nil {
				t.Fatal(err)
			}
			triedMaxres := false
			if err := png.Encode(&img, image.NewNRGBA(image.Rect(0, 0, 1280, 720))); err != nil {
				t.Fatal(err)
			}
			service.client = stubFetcher(func(_ context.Context, raw, locale string) ([]byte, int, error) {
				switch {
				case raw == lowVariant:
					if !triedMaxres || fullSize {
						t.Error("unexpected card download")
					}
					return small.Bytes(), 200, nil
				case raw == fullSizeVariant:
					triedMaxres = true
					if fullSize {
						return img.Bytes(), 200, nil
					}
					return nil, 404, ErrNotFound
				case raw == cover:
					return img.Bytes(), 200, nil
				case strings.Contains(raw, "/watch?"):
					return []byte(`var ytInitialPlayerResponse = {"playabilityStatus":{"status":"OK"},"videoDetails":{"videoId":"` + id + `","title":"Один ролик","thumbnail":{"thumbnails":[{"url":"` + cover + `","width":1280}]}}};`), 200, nil
				case strings.Contains(raw, "/results?"):
					return []byte(`var ytInitialData = {"videoRenderer":{"videoId":"` + id + `","title":{"simpleText":"Один ролик"},"thumbnail":{"thumbnails":[{"url":"` + cover + `","width":1280},{"url":"` + lowVariant + `&tiny=1","width":360,"height":202},{"url":"` + lowVariant + `","width":720,"height":404}]}}};`), 200, nil
				default:
					t.Errorf("unexpected speculative URL %s", raw)
					return nil, 404, ErrNotFound
				}
			})
			started, err := service.Start(domain.Request{Input: id})
			if err != nil {
				t.Fatal(err)
			}
			service.wg.Wait()
			v, err := service.Get(context.Background(), started.ID, false)
			if err != nil {
				t.Fatal(err)
			}
			gallery := domain.Display(v).Covers
			if fullSize {
				// The fixture returns identical full-size pixels for the variant and main.
				if len(gallery) != 1 || len(gallery[0].Labels) != 2 {
					t.Fatalf("full-size labels: %+v", gallery)
				}
			} else if len(gallery) != 2 || gallery[1].Asset.Width != 720 {
				t.Fatalf("missing largest card rendition: %+v", gallery)
			}
			if v.Mode != domain.Quick || v.State != domain.Completed || v.Progress != 100 {
				t.Fatalf("mode=%s state=%s progress=%d requests=%d", v.Mode, v.State, v.Progress, v.Attempted)
			}
		})
	}
}

func TestCancelAndDeduplicateScan(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := New(db, Config{})
	defer s.Close()
	s.client = stubFetcher(func(ctx context.Context, _, _ string) ([]byte, int, error) { <-ctx.Done(); return nil, 0, ctx.Err() })
	req := domain.Request{Input: "dQw4w9WgXcQ", Mode: domain.Quick}
	v, err := s.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	if duplicate, err := s.Start(req); err != nil || duplicate.ID != v.ID {
		t.Fatalf("expected shared scan, got %v %v", duplicate, err)
	}
	if err = s.Cancel(v.ID); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for {
		got, e := s.Get(ctx, v.ID, false)
		if e != nil {
			t.Fatal(e)
		}
		if got.State.Terminal() {
			if got.State != domain.Canceled {
				t.Fatalf("expected canceled, got %s", got.State)
			}
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("cancel did not finish")
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func TestPrioritizeObservedLocaleSources(t *testing.T) {
	t.Parallel()
	const id = "dQw4w9WgXcQ"
	const signed = "https://i.ytimg.com/vi_lc/" + id + "/hq720_ru.jpg?rs=signed"
	many := make([]string, 101)
	for i := range many {
		many[i] = fmt.Sprintf("en-%03d", i)
	}
	many[100] = "ru"
	for _, tt := range []struct {
		name    string
		locales []string
		mode    domain.Mode
	}{
		{"default", nil, domain.Quick},
		{"explicit order", []string{"ja", "ru"}, domain.Quick},
		{"over 100 languages", many, domain.Deep},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db, err := store.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			s := New(db, Config{Experimental: true})
			defer s.Close()
			var img bytes.Buffer
			if err := png.Encode(&img, image.NewNRGBA(image.Rect(0, 0, 1280, 720))); err != nil {
				t.Fatal(err)
			}
			s.client = stubFetcher(func(ctx context.Context, raw, locale string) ([]byte, int, error) {
				if _, ok := ctx.Deadline(); ok {
					t.Error("unexpected scan-wide deadline")
				}
				if strings.Contains(raw, "/results?") && locale == "ru" && strings.Contains(raw, "hl=ru") {
					body := `var ytInitialData = {"videoRenderer":{"videoId":"` + id + `","title":{"simpleText":"Title"},"thumbnail":{"thumbnails":[{"url":"` + signed + `","width":1280,"height":720}]}}};`
					return []byte(body), 200, nil
				}
				if raw == signed {
					return img.Bytes(), 200, nil
				}
				return nil, 404, ErrNotFound
			})
			started, err := s.Start(domain.Request{Input: id, Mode: tt.mode, Locales: tt.locales})
			if err != nil {
				t.Fatal(err)
			}
			s.wg.Wait()
			v, err := s.Get(context.Background(), started.ID, false)
			if err != nil {
				t.Fatal(err)
			}
			var watches, searches []string
			found := false
			for _, p := range v.Probes {
				if tt.mode == domain.Quick && p.Provider == "variant-cdn" {
					t.Fatal("unguarded variant enumeration")
				}
				if p.Provider == "watch-page" {
					watches = append(watches, p.RequestedLocale)
				}
				if p.Provider == "search-card" && strings.Contains(p.URL, "search_query="+id) {
					searches = append(searches, p.RequestedLocale)
				}
				if p.Provider == "search-card" && p.ObservedLocale == "ru" && p.URL == signed && p.Asset != nil {
					found = true
				}
			}
			want := tt.locales
			if want == nil {
				want = []string{"ru", "en"}
			}
			if !slices.Equal(watches, want) || !slices.Equal(searches, want) {
				t.Fatalf("locale coverage: watch=%v search=%v want=%v", watches, searches, want)
			}
			if !found || v.State != domain.Completed || v.Attempted != v.Planned || v.Budget != 0 {
				t.Fatalf("Russian thumbnail=%t state=%s attempts=%d/%d budget=%d", found, v.State, v.Attempted, v.Planned, v.Budget)
			}
		})
	}
}

func TestChannelLookupFallsBackOnlyAfterMissingUpload(t *testing.T) {
	const channel = "UCX6OQ3DkcsbYNE6H8uQQuVA"
	const id = "6C-xmYnZ_Rc"
	const cover = "https://i.ytimg.com/vi/" + id + "/maxresdefault.jpg"
	base := `var ytInitialData = {"metadata":{"channelMetadataRenderer":{"externalId":"` + channel + `"}},"contents":{"twoColumnBrowseResultsRenderer":{"tabs":[%s]}}};`
	for _, blocked := range []bool{false, true} {
		t.Run(fmt.Sprintf("blocked=%t", blocked), func(t *testing.T) {
			s := New(nil, Config{})
			s.client = stubFetcher(func(_ context.Context, raw, locale string) ([]byte, int, error) {
				switch {
				case strings.Contains(raw, "/watch?") && locale == "en":
					return []byte(`var ytInitialPlayerResponse = {"playabilityStatus":{"status":"OK"},"videoDetails":{"videoId":"` + id + `","channelId":"` + channel + `"}};`), 200, nil
				case strings.Contains(raw, "/videos?"):
					if blocked {
						return nil, 429, fmt.Errorf("upstream refused")
					}
					return []byte(fmt.Sprintf(base, `{"tabRenderer":{"selected":true,"content":{"richGridRenderer":{"contents":[]}}}}`)), 200, nil
				case strings.Contains(raw, "/search?"):
					if blocked || locale != "ru" || !strings.Contains(raw, "query="+id) {
						t.Errorf("unexpected channel search %s", raw)
					}
					tab := `{"expandableTabRenderer":{"selected":true,"content":{"sectionListRenderer":{"contents":[{"itemSectionRenderer":{"contents":[{"videoRenderer":{"videoId":"` + id + `","title":{"runs":[{"text":"Channel alternative"}]},"thumbnail":{"thumbnails":[{"url":"` + cover + `"}]}}}]}}]}}}}`
					return []byte(fmt.Sprintf(base, tab)), 200, nil
				default:
					return nil, 404, ErrNotFound
				}
			})
			planned, attempted, channelVisits := 0, 0, 0
			found := false
			s.metadata(context.Background(), id, "", []string{"ru", "en"}, false, func(n int) { planned += n }, func(r metadataResult) {
				attempted++
				if r.probe.Provider != "channel-card" {
					return
				}
				channelVisits++
				if len(r.metadata) == 1 && r.metadata[0].Title == "Channel alternative" && len(r.images) == 1 && r.images[0].URL == cover {
					found = true
				}
			})
			want := 2
			if blocked {
				want = 1
			}
			if planned != attempted || channelVisits != want || found == blocked {
				t.Fatalf("planned=%d attempted=%d channel=%d found=%t", planned, attempted, channelVisits, found)
			}
		})
	}
}

func TestChannelLookupUsesSearchOwnerAfterWatchRedirect(t *testing.T) {
	const id = "gTKS8SAwUzE"
	const channel = "UCX6OQ3DkcsbYNE6H8uQQuVA"
	service := New(nil, Config{})
	service.client = stubFetcher(func(_ context.Context, raw, _ string) ([]byte, int, error) {
		switch {
		case strings.Contains(raw, "/watch?"):
			return nil, 302, fmt.Errorf("upstream redirect")
		case strings.Contains(raw, "/results?"):
			return []byte(`var ytInitialData = {"videoRenderer":{"videoId":"` + id + `","title":{"simpleText":"Title"},"thumbnail":{"thumbnails":[{"url":"https://i.ytimg.com/vi/` + id + `/hq720_custom_1.jpg"}]},"ownerText":{"runs":[{"navigationEndpoint":{"browseEndpoint":{"browseId":"` + channel + `"}}}]}}};`), 200, nil
		default:
			return nil, 404, ErrNotFound
		}
	})
	visits := 0
	service.metadata(context.Background(), id, "", []string{"en"}, false, func(int) {}, func(r metadataResult) {
		if r.page.provider == "channel-card" && r.page.channel == channel {
			visits++
		}
	})
	if visits != 1 {
		t.Fatalf("expected one channel lookup for exact search result, got %d", visits)
	}
}

func TestFreshScanCollectsAllNumberedCovers(t *testing.T) {
	t.Parallel()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := New(db, Config{Experimental: true})
	defer s.Close()
	const id = "NPEm6i4v-jg"
	const base = "https://i.ytimg.com/vi/" + id + "/"
	const third = base + "hq720_custom_3.jpg?sqp=CMCa99gG-oaymwEcCNAFEJQDSFXyq4qpAw4IARUAAIhCGAFwAcABBg==&rs=AOn4CLCWJxJxY_qQzeVDEnEVCKLHjr3QHQ"
	makeImage := func(red uint8, w, h int) []byte {
		var buf bytes.Buffer
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		img.Set(0, 0, color.NRGBA{R: red, A: 255})
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	covers := map[string][]byte{
		base + "hq720_custom_1.jpg?rs=first":  makeImage(0, 1280, 720),
		base + "hq720_custom_2.jpg?rs=second": makeImage(255, 1280, 720),
		third:                                 makeImage(128, 720, 404),
	}
	pageVisits, thirdDownloads := 0, 0
	stale, pagesUnavailable := false, false
	s.client = stubFetcher(func(_ context.Context, raw, _ string) ([]byte, int, error) {
		if strings.Contains(raw, "/results?") {
			pageVisits++
			if pagesUnavailable {
				return nil, 0, context.DeadlineExceeded
			}
			url, w, h := base+"hq720.jpg", 720, 404
			switch pageVisits {
			case 1:
				if !strings.Contains(raw, "search_query="+id) {
					t.Errorf("first query %s", raw)
				}
			case 2:
				if !strings.Contains(raw, "search_query=Title+%26+More") {
					t.Errorf("title query %s", raw)
				}
				url, w, h = base+"hq720_custom_1.jpg?rs=first", 1280, 720
			case 3:
				url, w, h = base+"hq720_custom_2.jpg?rs=second", 1280, 720
			case 4:
				url = base + "hq720_custom_3.jpg?rs=expired"
			case 7:
				url = third
			}
			page := fmt.Sprintf(`var ytInitialData = {"videoRenderer":{"videoId":"%s","title":{"simpleText":"Title & More"},"thumbnail":{"thumbnails":[{"url":"%s","width":%d,"height":%d}]}}};`, id, url, w, h)
			return []byte(page), 200, nil
		}
		if raw == third {
			thirdDownloads++
			if stale {
				return nil, 404, ErrNotFound
			}
		}
		if body, ok := covers[raw]; ok {
			return body, 200, nil
		}
		return nil, 404, ErrNotFound
	})
	run := func(want int) domain.Scan {
		t.Helper()
		started, err := s.Start(domain.Request{Input: id, Locales: []string{"ru"}, Refresh: true})
		if err != nil {
			t.Fatal(err)
		}
		s.wg.Wait()
		v, err := s.Get(context.Background(), started.ID, false)
		if err != nil || v.Attempted != v.Planned || verifiedVariants(v.Probes) != want || len(domain.Display(v).Covers) != want {
			t.Fatalf("want %d validated gallery variants, got %v, error %v", want, domain.Display(v).Covers, err)
		}
		return v
	}
	run(3)
	if pageVisits != 7 || thirdDownloads != 1 {
		t.Fatalf("first scan pages=%d downloads=%d", pageVisits, thirdDownloads)
	}
	v := run(3)
	if pageVisits != 8 || thirdDownloads != 2 || !slices.ContainsFunc(v.Probes, func(p domain.Probe) bool {
		return p.Provider == "recent-card" && p.URL == third && p.Asset != nil && p.Asset.Width == 720
	}) {
		t.Fatalf("refresh pages=%d downloads=%d", pageVisits, thirdDownloads)
	}
	pagesUnavailable = true
	run(3)
	stale = true
	run(2)
	if thirdDownloads != 4 {
		t.Fatalf("third signature downloaded %d times", thirdDownloads)
	}
}

func TestAutomaticScanRechecksKnownLocalizedCovers(t *testing.T) {
	t.Parallel()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := New(db, Config{Experimental: true})
	defer service.Close()
	const id = "wS64_n65u3k"
	const base = "https://i.ytimg.com/vi_lc/" + id + "/maxresdefault_"
	const es = base + "es.jpg?rs=known"
	const expiredFR = base + "fr.jpg?rs=expired"
	const fr = base + "fr.jpg?rs=fresh"
	old := domain.Scan{ID: "previous", VideoID: id, CreatedAt: time.Now().Add(-time.Hour), State: domain.Completed,
		Probes: []domain.Probe{
			{URL: es, Kind: "localized", ObservedLocale: "es", RequestedLocale: "es", Asset: &domain.Asset{Width: 1280, Height: 720}},
			{URL: expiredFR, Kind: "localized", ObservedLocale: "fr", RequestedLocale: "fr", Asset: &domain.Asset{Width: 1280, Height: 720}},
		},
	}
	if err := db.Save(context.Background(), old); err != nil {
		t.Fatal(err)
	}
	var imageData bytes.Buffer
	if err := png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 1280, 720))); err != nil {
		t.Fatal(err)
	}
	service.client = stubFetcher(func(_ context.Context, raw, lang string) ([]byte, int, error) {
		switch {
		case raw == es || raw == fr:
			return imageData.Bytes(), 200, nil
		case strings.Contains(raw, "/watch?") && lang == "fr":
			page := fmt.Sprintf(`var ytInitialPlayerResponse = {"playabilityStatus":{"status":"OK"},"videoDetails":{"videoId":"%s","thumbnail":{"thumbnails":[{"url":"%s","width":1280,"height":720}]}}};`, id, fr)
			return []byte(page), 200, nil
		default:
			return nil, 404, ErrNotFound
		}
	})
	started, err := service.Start(domain.Request{Input: id})
	if err != nil {
		t.Fatal(err)
	}
	service.wg.Wait()
	result, err := service.Get(context.Background(), started.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]string)
	esPages := 0
	for _, probe := range result.Probes {
		if probe.Asset != nil {
			got[probe.ObservedLocale] = probe.URL
		}
		if probe.RequestedLocale == "es" && probe.Kind == "" {
			esPages++
		}
	}
	if esPages != 1 {
		t.Fatalf("expected one title lookup for Spanish, got %d", esPages)
	}
	if got["es"] != es || got["fr"] != fr || len(got) != 2 {
		t.Fatalf("unexpected cover URLs: %v", got)
	}
}

func TestCompactHistoryDuringPersistence(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	s := New(db, Config{})
	// The finished snapshot can be committed before the worker releases
	// the active slot. The previous unsaved report is still in memory.
	active := domain.Scan{ID: "current", State: domain.Completed}
	if err := db.Save(ctx, active); err != nil {
		t.Fatal(err)
	}
	s.active[active.ID] = &job{value: active, owners: map[string]string{active.ID: ""}}
	last := domain.Scan{ID: "unsaved", Warnings: []string{"warning"}, Metadata: []domain.Metadata{{Title: "title", Description: "full text"}}}
	s.unsaved = []*job{{value: last, owners: map[string]string{last.ID: ""}}}
	rows, err := s.List(ctx, true)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
	if rows[0].ID != "unsaved" || len(rows[0].Warnings) != 0 || len(rows[0].Metadata) != 1 || rows[0].Metadata[0].Description != "" || rows[1].ID != "current" {
		t.Fatalf("unexpected compact rows %+v", rows)
	}
	if len(last.Warnings) != 1 || last.Metadata[0].Description == "" {
		t.Fatal("compaction changed the full report")
	}
}

func TestPersistenceFailurePublishesAndWakesWaiter(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New(db, Config{})
	defer s.Close()
	started := make(chan struct{})
	var signalStart sync.Once
	release := make(chan struct{})
	s.client = stubFetcher(func(ctx context.Context, _, _ string) ([]byte, int, error) {
		signalStart.Do(func() { close(started) })
		select {
		case <-release:
		case <-ctx.Done():
		}
		return nil, 404, ErrNotFound
	})
	v, err := s.Start(domain.Request{Input: "dQw4w9WgXcQ", Refresh: true})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	close(release)
	for !v.State.Terminal() {
		if err := s.Wait(ctx, v.ID, v.UpdatedAt); err != nil {
			t.Fatal(err)
		}
		v, err = s.Get(ctx, v.ID, false)
		if err != nil {
			t.Fatal(err)
		}
	}
	if v.State != domain.Partial || !strings.Contains(strings.Join(v.Warnings, " "), "could not be saved") {
		t.Fatalf("unexpected report %+v", v)
	}
	if err := s.Cancel(v.ID); err != ErrNotFound {
		t.Fatalf("worker slot still active: %v", err)
	}
}

func TestVisitBatchOwnsOrderedDelivery(t *testing.T) {
	s := New(nil, Config{})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	second := make(chan struct{})
	s.client = stubFetcher(func(ctx context.Context, raw, _ string) ([]byte, int, error) {
		if raw == "first" {
			select {
			case <-second:
			case <-ctx.Done():
			}
		} else {
			close(second)
		}
		return nil, 404, ErrNotFound
	})
	visits := []visit{{raw: "first"}, {raw: "second"}}
	var order []string
	s.fetchVisits(ctx, "dQw4w9WgXcQ", visits, func(r metadataResult) { order = append(order, r.page.raw) })
	if !slices.Equal(order, []string{"first", "second"}) {
		t.Fatalf("publish order %v", order)
	}
}

func TestSignedCardRefreshesVideoLookup(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := New(db, Config{Experimental: true})
	defer s.Close()
	const id = "NPEm6i4v-jg"
	const card = "https://i.ytimg.com/vi/" + id + "/hq720_custom_3.jpg?sqp=abc==&rs=signed"
	var main, small bytes.Buffer
	if err := png.Encode(&main, image.NewRGBA(image.Rect(0, 0, 1280, 720))); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&small, image.NewRGBA(image.Rect(0, 0, 720, 404))); err != nil {
		t.Fatal(err)
	}
	downloads := 0
	s.client = stubFetcher(func(_ context.Context, raw, _ string) ([]byte, int, error) {
		switch raw {
		case "https://i.ytimg.com/vi/" + id + "/maxresdefault.jpg":
			return main.Bytes(), 200, nil
		case card:
			downloads++
			return small.Bytes(), 200, nil
		}
		return nil, 404, ErrNotFound
	})
	run := func(input string) domain.Scan {
		t.Helper()
		start, err := s.Start(domain.Request{Input: input})
		if err != nil {
			t.Fatal(err)
		}
		s.wg.Wait()
		v, err := s.Get(t.Context(), start.ID, false)
		if err != nil || v.VideoID != id {
			t.Fatalf("scan %s: %v", input, err)
		}
		return v
	}
	old := run(id)
	if v := run(card); len(domain.Display(v).Covers) != 2 || downloads != 1 {
		t.Fatalf("card lost: %+v", v.Probes)
	}
	if v := run(id); v.ID == old.ID || len(domain.Display(v).Covers) != 2 || downloads != 2 {
		t.Fatalf("stale video result: %+v", v.Probes)
	}
}

func TestTitleSearchRequiresExactVideoAfterIDMiss(t *testing.T) {
	const id = "NPEm6i4v-jg"
	s := New(nil, Config{})
	defer s.Close()
	s.client = stubFetcher(func(_ context.Context, raw, lang string) ([]byte, int, error) {
		if strings.Contains(raw, "/watch?") {
			return []byte(`var ytInitialPlayerResponse = {"playabilityStatus":{"status":"OK"},"videoDetails":{"videoId":"NPEm6i4v-jg","title":"A & B"}};`), 200, nil
		}
		if lang != "es" {
			return []byte(`var ytInitialData = {};`), 200, nil
		}
		if !strings.Contains(raw, "search_query=A+%26+B") {
			t.Errorf("query %s", raw)
		}
		return []byte(`var ytInitialData = [{"videoId":"dQw4w9WgXcQ","thumbnail":{"thumbnails":[{"url":"https://i.ytimg.com/vi/NPEm6i4v-jg/hq720_custom_1.jpg?rs=wrong"}]}},{"videoId":"NPEm6i4v-jg","thumbnail":{"thumbnails":[{"url":"https://i.ytimg.com/vi/NPEm6i4v-jg/hq720_custom_3.jpg?rs=correct","width":720,"height":404}]}}];`), 200, nil
	})
	var images []string
	s.metadata(t.Context(), id, "", []string{"ru", "en", "es"}, false, func(int) {}, func(r metadataResult) {
		for _, c := range r.images {
			images = append(images, c.URL)
		}
	})
	if len(images) != 1 || !strings.HasSuffix(images[0], "rs=correct") {
		t.Fatalf("images %v", images)
	}
}
