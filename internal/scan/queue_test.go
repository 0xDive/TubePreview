package scan

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDive/TubePreview/internal/domain"
	"github.com/0xDive/TubePreview/internal/store"
)

func testPool(t *testing.T, cfg Config) (*Service, []byte) {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := New(db, cfg)
	t.Cleanup(func() { svc.Close(); db.Close() })
	var cover bytes.Buffer
	if err := png.Encode(&cover, image.NewGray(image.Rect(0, 0, 1280, 720))); err != nil {
		t.Fatal(err)
	}
	return svc, cover.Bytes()
}

func TestSharedScanIsolationAndQueue(t *testing.T) {
	s, cover := testPool(t, Config{Workers: 1, Queue: 3})
	alice := WithOwner(t.Context(), "alice")
	bob := WithOwner(t.Context(), "bob")
	charlie := WithOwner(t.Context(), "charlie")
	var requests atomic.Int32
	release := make(chan struct{})
	s.client = stubFetcher(func(ctx context.Context, _, _ string) ([]byte, int, error) {
		requests.Add(1)
		select {
		case <-release:
			return cover, 200, nil
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
	})
	start := func(ctx context.Context, id string) domain.Scan {
		t.Helper()
		v, err := s.StartFor(ctx, domain.Request{Input: id})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	a := start(alice, "00000000001")
	b := start(bob, a.VideoID)
	c := start(charlie, a.VideoID)
	if a.ID == b.ID || b.ID == c.ID || start(bob, a.VideoID).ID != b.ID {
		t.Fatal("private handles")
	}
	if _, err := s.Get(bob, a.ID, false); err != ErrNotFound {
		t.Fatal("foreign read", err)
	}
	if err := s.CancelFor(bob, a.ID); err != ErrNotFound {
		t.Fatal("foreign cancel", err)
	}
	if got := s.ActiveDisplay(bob); len(got) != 1 || got[0].ID != b.ID {
		t.Fatal(got)
	}
	queued := start(bob, "00000000002")
	if err := s.CancelFor(bob, queued.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.CancelFor(alice, a.ID); err != nil {
		t.Fatal(err)
	}
	close(release)
	s.wg.Wait()
	if requests.Load() != 1 {
		t.Fatalf("upstream requests: %d", requests.Load())
	}
	for _, tc := range []struct {
		ctx  context.Context
		id   string
		want domain.State
	}{
		{alice, a.ID, domain.Canceled}, {bob, b.ID, domain.Completed}, {charlie, c.ID, domain.Completed}, {bob, queued.ID, domain.Canceled},
	} {
		v, err := s.Get(tc.ctx, tc.id, false)
		if err != nil || v.ID != tc.id || v.State != tc.want {
			t.Fatalf("got %+v, %v", v, err)
		}
	}
	if _, err := s.Get(alice, b.ID, false); err != ErrNotFound {
		t.Fatal("foreign saved read", err)
	}
	rows, err := s.List(charlie, true)
	if err != nil || len(rows) != 1 || rows[0].ID != c.ID {
		t.Fatal(rows, err)
	}
	release = make(chan struct{})
	for i := 3; i <= 6; i++ {
		start(alice, fmt.Sprintf("%011d", i))
	}
	if _, err := s.StartFor(bob, domain.Request{Input: "00000000007"}); err != ErrBusy {
		t.Fatal("overflow", err)
	}
	if cached := start(bob, a.VideoID); cached.ID != b.ID || cached.State != domain.Completed {
		t.Fatal(cached)
	}
	if cached := start(alice, a.VideoID); cached.ID == b.ID || cached.State != domain.Completed {
		t.Fatal(cached)
	}
	s.Close()
	if len(s.active) != 0 || len(s.pending) != 0 || s.running != 0 {
		t.Fatal("shutdown left work behind")
	}
}

func TestConcurrentScanBurst(t *testing.T) {
	if os.Getenv("TUBEPREVIEW_LOAD_TEST") != "1" {
		t.Skip("set TUBEPREVIEW_LOAD_TEST=1 for the 1000-cover load test")
	}
	for _, workers := range []int{10, 100} {
		t.Run(fmt.Sprintf("workers-%d", workers), func(t *testing.T) {
			runScanBurst(t, workers, false)
		})
	}
	t.Run("unrestricted-100", func(t *testing.T) {
		runScanBurst(t, 100, true)
	})
}

func runScanBurst(t *testing.T, workers int, expandDownloads bool) {
	s, cover := testPool(t, Config{Workers: workers})
	// Compare against the same workload with the image limit raised only in this test.
	if expandDownloads {
		s.imageSlots = make(chan struct{}, workers)
	}
	downloads := int32(min(workers, cap(s.imageSlots)))
	const count = 1000
	var inflight, peak, requests atomic.Int32
	release := make(chan struct{})
	full := make(chan struct{})
	var once sync.Once
	s.client = stubFetcher(func(ctx context.Context, _, _ string) ([]byte, int, error) {
		requests.Add(1)
		n := inflight.Add(1)
		defer inflight.Add(-1)
		for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
		}
		if n == downloads {
			once.Do(func() { close(full) })
		}
		select {
		case <-release:
			return cover, 200, nil
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
	})
	started := time.Now()
	var clients sync.WaitGroup
	scans := make([]domain.Scan, count)
	for i := range count {
		clients.Go(func() {
			video := fmt.Sprintf("%011d", i)
			v, err := s.StartFor(WithOwner(t.Context(), video), domain.Request{Input: video})
			if err != nil {
				t.Error(err)
				return
			}
			scans[i] = v
		})
	}
	clients.Wait()
	select {
	case <-full:
	case <-time.After(10 * time.Second):
		t.Fatal("pool failed to fill")
	}
	admitted := time.Since(started)
	s.mu.Lock()
	running, queued := s.running, len(s.pending)
	s.mu.Unlock()
	close(release)
	s.wg.Wait()
	elapsed := time.Since(started)
	if running != workers || queued != count-workers || peak.Load() != downloads || requests.Load() != count {
		t.Fatal(running, queued, peak.Load(), requests.Load())
	}
	for _, v := range scans {
		got, err := s.Get(WithOwner(t.Context(), v.VideoID), v.ID, false)
		if err != nil || got.State != domain.Completed || got.VideoID != v.VideoID || !got.Reusable() {
			t.Fatalf("%+v %v", got, err)
		}
	}
	t.Logf("completed=%d running=%d downloads=%d queued=%d admission=%s elapsed=%s", count, running, peak.Load(), queued, admitted, elapsed)
}
