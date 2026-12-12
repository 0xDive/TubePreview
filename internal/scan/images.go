package scan

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/0xDive/TubePreview/internal/domain"
	"github.com/0xDive/TubePreview/internal/images"
	"github.com/0xDive/TubePreview/internal/youtube"
)

const imageWorkers = 4

type imageResult struct {
	candidate youtube.Candidate
	body      []byte
	acquired  bool
	status    int
	err       error
	elapsedMS int64
}

func (s *Service) fetchImage(ctx context.Context, c youtube.Candidate) imageResult {
	// Keep the slot until the coordinator has decoded and released the body.
	select {
	case s.imageSlots <- struct{}{}:
	case <-ctx.Done():
		return imageResult{candidate: c, err: ctx.Err()}
	}
	start := time.Now()
	body, status, err := s.client.Get(ctx, c.URL, c.Locale)
	return imageResult{candidate: c, acquired: true, body: body, status: status, err: err, elapsedMS: time.Since(start).Milliseconds()}
}

// Take one candidate from each family per wave. The coordinator decides
// whether alternate URLs are still needed after the previous results.
func (s *Service) fetchImageFamilies(ctx context.Context, candidates []youtube.Candidate, prepare func(youtube.Candidate) bool, consume func(imageResult)) {
	apply := func(r imageResult) {
		consume(r)
		if r.acquired {
			<-s.imageSlots
		}
	}
	if len(candidates) < 2 {
		for _, c := range candidates {
			if prepare(c) {
				apply(s.fetchImage(ctx, c))
			}
		}
		return
	}

	families := make(map[string][]youtube.Candidate)
	var order []string
	for _, c := range candidates {
		family := c.Family()
		if _, exists := families[family]; !exists {
			order = append(order, family)
		}
		families[family] = append(families[family], c)
	}
	for len(order) > 0 && ctx.Err() == nil {
		var batch []youtube.Candidate
		next := order[:0]
		for _, family := range order {
			remaining := families[family]
			for len(remaining) > 0 {
				c := remaining[0]
				remaining = remaining[1:]
				if prepare(c) {
					batch = append(batch, c)
					break
				}
			}
			families[family] = remaining
			if len(remaining) > 0 {
				next = append(next, family)
			}
		}
		s.fetchImageBatch(ctx, batch, apply)
		order = next
	}
}

func (s *Service) fetchImageBatch(ctx context.Context, candidates []youtube.Candidate, apply func(imageResult)) {
	if len(candidates) <= 1 {
		for _, c := range candidates {
			apply(s.fetchImage(ctx, c))
		}
		return
	}
	jobs := make(chan youtube.Candidate, len(candidates))
	for _, c := range candidates {
		jobs <- c
	}
	close(jobs)
	results := make(chan imageResult)
	var workers sync.WaitGroup
	for range min(imageWorkers, len(candidates)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for c := range jobs {
				if ctx.Err() != nil {
					return
				}
				results <- s.fetchImage(ctx, c)
			}
		}()
	}
	go func() {
		workers.Wait()
		close(results)
	}()
	for result := range results {
		apply(result)
	}
}

// A single scan coordinator owns this collection. Transfer workers never
// mutate its URL and decoded-family sets.
type imageCollection struct {
	service  *Service
	job      *job
	seen     map[string]bool
	retained map[string]domain.Asset
}

func (c *imageCollection) collect(ctx context.Context, candidates []youtube.Candidate, publish func(domain.Probe)) {
	prepare := func(candidate youtube.Candidate) bool {
		if ctx.Err() != nil || c.seen[candidate.URL] || !youtube.ValidThumbnail(candidate.URL, c.job.value.VideoID) {
			return false
		}
		fallback := candidate.IsCardVariantFallback()
		if !candidate.MayBePreviewSize() && !fallback {
			return false
		}
		// Different signed URLs in a page can identify distinct artwork.
		direct := candidate.Provider == "watch-page" || candidate.Provider == "channel-card" || candidate.Provider == "search-card" || candidate.Provider == "data-api"
		best := c.retained[candidate.Family()]
		size := domain.Asset{Width: candidate.Width, Height: candidate.Height}
		if (fallback && best.Width > 0 && !size.LargerThan(best)) || (!direct && best.IsPreviewSize()) {
			return false
		}
		c.seen[candidate.URL] = true
		c.service.update(c.job, func(v *domain.Scan) { v.Planned++ })
		return true
	}
	c.service.fetchImageFamilies(ctx, candidates, prepare, func(r imageResult) {
		p := c.inspect(r)
		if p.Asset != nil {
			if len(c.retained) == 0 {
				slog.Info("first thumbnail", "scan", c.job.value.ID, "elapsed_ms", time.Since(c.job.value.CreatedAt).Milliseconds())
			}
			c.retained[r.candidate.Family()] = *p.Asset
		}
		publish(p)
	})
}

func (c *imageCollection) inspect(r imageResult) domain.Probe {
	p := youtube.Describe(r.candidate)
	p.HTTPStatus, p.ElapsedMS, p.Outcome = r.status, r.elapsedMS, fetchOutcome(r.status, r.err)
	if r.err != nil {
		p.Note = r.err.Error()
		return p
	}
	a, err := images.Inspect(r.body)
	switch {
	case err != nil:
		p.Outcome, p.Note = domain.OutcomeInvalidImage, err.Error()
	case !a.IsPreviewSize() && !r.candidate.MatchesCard(a):
		size := domain.PreviewSize()
		p.Note = fmt.Sprintf("thumbnail is not %dx%d", size.Width, size.Height)
	default:
		if err := c.service.db.PutAsset(a, r.body); err != nil {
			p.Outcome, p.Note = domain.OutcomeError, "asset persistence failed"
		} else {
			p.Asset = &a
		}
	}
	return p
}

// Recheck known localized images first. Return only locales that still
// need a page visit for their title, even when their image was retained.
func (c *imageCollection) recheckLocalized(ctx context.Context, locales []string, publish func(domain.Probe)) []string {
	id := c.job.value.VideoID
	hints, err := c.service.db.KnownLocalizedCovers(ctx, id)
	if err != nil && ctx.Err() == nil {
		slog.Warn("read localized cover hints", "error", err)
	}
	var candidates []youtube.Candidate
	size := domain.PreviewSize()
	for _, hint := range hints {
		candidate := youtube.Candidate{Provider: "recent-localized", URL: hint.URL, Locale: hint.RequestedLocale, Width: size.Width, Height: size.Height}
		if !youtube.ValidLocale(hint.RequestedLocale) || !youtube.ValidThumbnail(candidate.URL, id) || youtube.Describe(candidate).ObservedLocale != hint.Locale {
			continue
		}
		if !c.retained[candidate.Family()].IsPreviewSize() {
			candidates = append(candidates, candidate)
		}
	}
	c.collect(ctx, candidates, publish)
	var fallback []string
	for _, candidate := range candidates {
		if !slices.Contains(locales, candidate.Locale) {
			fallback = appendLocales(fallback, []string{candidate.Locale})
		}
	}
	return fallback
}

// Defer smaller historical cards until current full-size URLs have had a chance.
func (c *imageCollection) recheckVariants(ctx context.Context, locales []string, automatic bool, publish func(domain.Probe)) []youtube.Candidate {
	id := c.job.value.VideoID
	hints, err := c.service.db.RecentVariants(ctx, id)
	if err != nil && ctx.Err() == nil {
		slog.Warn("read variant hints", "error", err)
	}
	var full, small []youtube.Candidate
	for _, hint := range hints {
		candidate := youtube.Candidate{Provider: "recent-card", URL: hint.URL, Locale: hint.Locale, Width: hint.Width, Height: hint.Height}
		if !youtube.ValidThumbnail(candidate.URL, id) {
			continue
		}
		p := youtube.Describe(candidate)
		if hint.Locale == "" {
			if cardID, _ := youtube.CardInput(hint.URL); cardID != id {
				continue
			}
		} else if !youtube.ValidLocale(hint.Locale) || (!slices.Contains(locales, hint.Locale) && (!automatic || p.Kind != domain.ThumbnailVariant)) {
			continue
		}
		if p.Variant == 0 {
			continue
		}
		if candidate.IsCardVariantFallback() {
			small = append(small, candidate)
		} else {
			full = append(full, candidate)
		}
	}
	c.collect(ctx, full, publish)
	return small
}
