package scan

import (
	"context"
	"sort"

	"github.com/0xDive/TubePreview/internal/domain"
	"github.com/0xDive/TubePreview/internal/youtube"
)

// A video ID can be a poor search query, especially outside the uploader's
// language. A title is only a query hint. ParseSearch still requires the ID.
type variantCards struct {
	title     string
	channel   visit
	search    bool
	samples   int
	observed  map[int]bool
	fallbacks []youtube.Candidate
}

func (v *variantCards) observe(r metadataResult) {
	for _, m := range r.metadata {
		if v.title == "" && m.Title != "" {
			v.title = m.Title
		}
	}
	if len(r.images) == 0 {
		return
	}
	switch r.page.provider {
	case "channel-card":
		v.channel = r.page
	case "search-card":
		v.search = true
	}
}

func (v *variantCards) collect(ctx context.Context, covers *imageCollection, deep bool, publish func(domain.Probe)) {
	var full []youtube.Candidate
	for _, c := range youtube.Variants(covers.job.value.VideoID) {
		if deep || v.observed[youtube.Describe(c).Variant] {
			full = append(full, c)
		}
	}
	covers.collect(ctx, full, publish)
	sort.SliceStable(v.fallbacks, func(i, j int) bool {
		a, b := v.fallbacks[i], v.fallbacks[j]
		if a.Width == b.Width {
			return a.Height > b.Height
		}
		return a.Width > b.Width
	})
	covers.collect(ctx, v.fallbacks, publish)
	v.fallbacks = nil
}

// Count verified downloads, never just filenames. An expired signature must
// not prevent a later card from supplying a usable URL for the same number.
func verifiedVariants(probes []domain.Probe) int {
	var found [4]bool
	count := 0
	for _, p := range probes {
		if p.Asset != nil && p.Variant >= 1 && p.Variant <= 3 && !found[p.Variant] {
			found[p.Variant] = true
			count++
		}
	}
	return count
}

// A plain card can rotate into a numbered one. Spend more requests only
// once we have evidence of a variant, and stop after all three decode.
func (v *variantCards) nextBatch(id string, locales []string, verified int) []visit {
	if verified == 3 || (!v.search && v.channel.raw == "" && v.title == "") {
		return nil
	}
	limit := 8
	if verified > 0 || len(v.observed) > 0 {
		limit = 48
	}
	var pages []visit
	for range min(4, len(locales), limit-v.samples) {
		i := v.samples
		v.samples++
		lang := locales[i%len(locales)]
		if v.channel.raw != "" && i%2 == 0 {
			page := v.channel.inLocale(id, lang)
			// Sample both the uploads tab and exact-ID channel search.
			if i%4 == 2 {
				page.raw = youtube.ChannelURL(page.channel, id, lang)
				page.display = page.raw
			}
			pages = append(pages, page)
			continue
		}
		query := v.title
		if query == "" {
			query = id
		}
		raw := youtube.SearchURL(query, lang)
		pages = append(pages, visit{provider: "search-card", raw: raw, display: raw, locale: lang})
	}
	return pages
}
