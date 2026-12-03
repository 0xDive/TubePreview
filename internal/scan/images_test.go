package scan

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/0xDive/TubePreview/internal/youtube"
)

func TestImageFamiliesOverlapWithoutDownloadingRedundantAlternate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	started := make(chan string, 6)
	release := make(chan struct{})
	service := New(nil, Config{})
	service.client = stubFetcher(func(ctx context.Context, raw, _ string) ([]byte, int, error) {
		started <- raw
		select {
		case <-release:
			return nil, 200, nil
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
	})
	const root = "https://i.ytimg.com/vi_lc/wS64_n65u3k/"
	var candidates []youtube.Candidate
	for _, lang := range []string{"ru", "es", "ar", "de", "fr"} {
		candidates = append(candidates, youtube.Candidate{URL: fmt.Sprintf("%smaxresdefault_%s.jpg", root, lang)})
	}
	const alternate = root + "maxresdefault_ru.jpg?alternate"
	candidates = append(candidates, youtube.Candidate{URL: alternate})
	done := make(chan int, 1)
	go func() {
		count := 0
		largestRussianApplied := false
		service.fetchImageFamilies(ctx, candidates, func(candidate youtube.Candidate) bool {
			return candidate.URL != alternate || !largestRussianApplied
		}, func(result imageResult) {
			count++
			if result.status == 200 && result.candidate.URL == root+"maxresdefault_ru.jpg" {
				largestRussianApplied = true
			}
		})
		done <- count
	}()
	for range imageWorkers {
		select {
		case raw := <-started:
			if raw == alternate {
				t.Fatal("alternate URL started before first URL finished")
			}
		case <-ctx.Done():
			t.Fatal("independent image requests did not overlap")
		}
	}
	select {
	case <-started:
		t.Fatal("more than four image requests started simultaneously")
	default:
	}
	close(release)
	select {
	case count := <-done:
		if count != 5 {
			t.Fatalf("processed %d image responses, want 5", count)
		}
	case <-ctx.Done():
		t.Fatal("pending image requests did not finish")
	}
}
