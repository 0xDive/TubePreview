package scan

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/0xDive/TubePreview/internal/domain"
	"github.com/0xDive/TubePreview/internal/store"
)

type stubFetcher func(context.Context, string, string) ([]byte, int, error)

func (f stubFetcher) Get(ctx context.Context, url, locale string) ([]byte, int, error) {
	return f(ctx, url, locale)
}

func TestCompletedScanPersistsAndKeepsMissingSeparate(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := New(db, Config{})
	defer s.Close()
	var buf bytes.Buffer
	if err = png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 120, 90))); err != nil {
		t.Fatal(err)
	}
	s.client = stubFetcher(func(_ context.Context, url, _ string) ([]byte, int, error) {
		if strings.HasSuffix(url, "/default.jpg") {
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
		got, e := s.Get(ctx, v.ID)
		if e != nil {
			t.Fatal(e)
		}
		if got.State.Terminal() {
			if got.State != domain.Completed || got.Attempted != 7 || got.Planned != 7 {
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
}

func TestCancelAndSingleActiveScan(t *testing.T) {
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
	if _, err = s.Start(req); err != ErrBusy {
		t.Fatalf("expected busy, got %v", err)
	}
	if err = s.Cancel(v.ID); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for {
		got, e := s.Get(ctx, v.ID)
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
