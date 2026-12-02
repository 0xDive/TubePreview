package scan

import (
	"context"
	"errors"
	"slices"
	"sort"

	"github.com/0xDive/TubePreview/internal/domain"
	"github.com/0xDive/TubePreview/internal/youtube"
)

// discover publishes observations; run owns the job's terminal transition.
func (s *Service) discover(ctx context.Context, j *job, locales []string) {
	id, deep := j.value.VideoID, j.value.Mode == domain.Deep
	if !deep {
		ctx = youtube.QuickRequests(ctx)
	}
	if !s.cfg.Experimental {
		s.update(j, func(v *domain.Scan) {
			v.Warnings = append(v.Warnings, "Experimental locale, variant and watch-page providers are disabled by server configuration.")
		})
	}
	if s.cfg.APIKey == "" && !s.cfg.Experimental {
		s.update(j, func(v *domain.Scan) {
			v.Warnings = append(v.Warnings, "Metadata unavailable: configure an API key or enable permitted experimental sources.")
		})
	}
	upstreamRefused := false
	addProbe := func(p domain.Probe) {
		if p.Outcome.Refused() {
			upstreamRefused = true
		}
		s.update(j, func(v *domain.Scan) { v.Probes = append(v.Probes, p); v.Attempted++ })
	}
	plan := func(n int) { s.update(j, func(v *domain.Scan) { v.Planned += n }) }
	covers := imageCollection{service: s, job: j, seen: make(map[string]bool), retained: make(map[string]bool)}
	automatic := !deep && len(locales) == 0
	if automatic && s.cfg.Experimental {
		locales = []string{"ru", "en"}
	}
	// Publish the standard cover immediately. Metadata visits overlap network
	// latency; the client still controls pacing and cooldown for every request.
	base := youtube.Standard(id, deep)
	var pending []youtube.Candidate
	for _, c := range base {
		if c.Family() == "cover" {
			covers.collect(ctx, []youtube.Candidate{c}, addProbe)
		} else {
			pending = append(pending, c)
		}
	}
	if s.cfg.Experimental && ctx.Err() == nil {
		covers.recheckVariants(ctx, locales, addProbe, func() bool {
			return upstreamRefused || hasVariantPair(j.value.Probes)
		})
	}
	var channel string
	var localized []string
	variants := map[int]bool{}
	var sample, localizedCard visit
	var cardFallbacks []youtube.Candidate
	consume := func(result metadataResult) {
		result.probe.Outcome = fetchOutcome(result.probe.HTTPStatus, result.fetchErr)
		if result.parseErr != nil {
			result.probe.Outcome = domain.OutcomeUnavailable
			result.probe.Note = result.parseErr.Error()
			if errors.Is(result.parseErr, youtube.ErrCardMissing) {
				result.probe.Outcome = domain.OutcomeNotFound
			}
		}
		addProbe(result.probe)
		s.update(j, func(v *domain.Scan) { v.Metadata = append(v.Metadata, result.metadata...) })
		var fullSize []youtube.Candidate
		for _, c := range result.images {
			if c.MayBePreviewSize() {
				fullSize = append(fullSize, c)
			} else if c.IsCardVariantFallback() {
				cardFallbacks = append(cardFallbacks, c)
			}
			p := youtube.Describe(c)
			if p.ObservedLocale != "" {
				localized = appendLocales(localized, []string{p.ObservedLocale})
				if result.probe.Provider == "channel-card" {
					localizedCard = result.page
				}
			}
			if p.Variant > 0 {
				variants[p.Variant] = true
				if (c.MayBePreviewSize() || c.IsCardVariantFallback()) && (result.probe.Provider == "channel-card" || (result.probe.Provider == "search-card" && sample.raw == "")) {
					sample = result.page
				}
			}
		}
		covers.collect(ctx, fullSize, addProbe)
	}
	setProgress := func(n int) { s.update(j, func(v *domain.Scan) { v.Progress = n }) }
	setProgress(10)
	if s.cfg.APIKey != "" && ctx.Err() == nil {
		raw := youtube.DataURL(id, s.cfg.APIKey)
		plan(1)
		result := s.visit(ctx, id, visit{provider: "data-api", raw: raw, display: youtube.DataURL(id, "REDACTED")})
		consume(result)
		if len(result.metadata) > 0 {
			channel = result.metadata[0].ChannelID
		}
		if automatic && s.cfg.Experimental && len(result.metadata) > 0 {
			var declared []string
			for lang := range result.metadata[0].Translations {
				declared = append(declared, lang)
			}
			sort.Strings(declared)
			locales = appendLocales(locales, declared)
		}
	}
	if s.cfg.Experimental {
		done := 0
		s.metadata(ctx, id, channel, locales, deep, plan, func(result metadataResult) {
			consume(result)
			if result.probe.Provider == "channel-card" {
				return
			}
			done++
			setProgress(10 + 75*done/(2*len(locales)))
		})
		if automatic && !upstreamRefused && ctx.Err() == nil {
			fallback := covers.recheckLocalized(ctx, locales, addProbe)
			for _, p := range j.value.Probes {
				if p.Asset != nil && p.ObservedLocale != "" && youtube.ValidLocale(p.ObservedLocale) && !slices.Contains(locales, p.ObservedLocale) {
					fallback = appendLocales(fallback, []string{p.ObservedLocale})
				}
			}
			if !upstreamRefused && ctx.Err() == nil {
				pages := make([]visit, 0, len(fallback))
				for _, lang := range fallback {
					raw := youtube.WatchURL(id, lang, "")
					pages = append(pages, visit{provider: "watch-page", raw: raw, display: raw, locale: lang})
				}
				plan(len(pages))
				s.fetchVisits(ctx, id, pages, consume)
			}
		}
		// A localized uploads card can hide numbered artwork in the other
		// requested language. Deep mode has already visited every selected locale.
		if sample.raw == "" && !deep && localizedCard.raw != "" && len(locales) > 1 && !upstreamRefused && ctx.Err() == nil {
			plan(1)
			consume(s.visit(ctx, id, localizedCard.inLocale(id, locales[1])))
		}
		// Alternate the requested languages when re-reading an observed card.
		// A repeated number alone does not give the gallery a second cover.
		if sample.raw != "" {
			source := sample
			sampleLocales := locales
			if automatic && len(cardFallbacks) > 0 {
				sampleLocales = appendLocales(slices.Clone(locales), youtube.Locales())
			}
			first := slices.Index(sampleLocales, source.locale)
			for i := range 4 {
				if upstreamRefused || ctx.Err() != nil || hasVariantPair(j.value.Probes) || (len(cardFallbacks) > 0 && variants[1] && variants[2] && variants[3]) {
					break
				}
				plan(1)
				lang := sampleLocales[(first+i+1)%len(sampleLocales)]
				page := source.inLocale(id, lang)
				if len(cardFallbacks) > 0 {
					if i%2 == 0 && youtube.ValidChannelID(source.channel) {
						raw := youtube.ChannelURL(source.channel, id, lang)
						page = visit{provider: "channel-card", raw: raw, display: raw, locale: lang, channel: source.channel}
					} else {
						raw := youtube.SearchURL(id, lang)
						page = visit{provider: "search-card", raw: raw, display: raw, locale: lang}
					}
				}
				r := s.visit(ctx, id, page)
				consume(r)
				if r.fetchErr != nil || (r.parseErr != nil && !errors.Is(r.parseErr, youtube.ErrCardMissing)) {
					break
				}
			}
		}
		for _, c := range youtube.Variants(id) {
			if deep || variants[youtube.Describe(c).Variant] {
				pending = append(pending, c)
			}
		}
		if deep {
			localized = locales
		}
		pending = append(pending, youtube.Localized(id, localized)...)
	}
	completedImages := 0
	covers.collect(ctx, pending, func(p domain.Probe) {
		addProbe(p)
		completedImages++
		n := 85 + 14*completedImages/len(pending)
		if n != j.value.Progress {
			setProgress(n)
		}
	})
	// Only after all full-size candidates have been tried, take the best
	// observed rendition of each still-missing numbered family.
	if ctx.Err() == nil {
		sort.SliceStable(cardFallbacks, func(i, j int) bool {
			if cardFallbacks[i].Width == cardFallbacks[j].Width {
				return cardFallbacks[i].Height > cardFallbacks[j].Height
			}
			return cardFallbacks[i].Width > cardFallbacks[j].Width
		})
		covers.collect(ctx, cardFallbacks, addProbe)
	}
}

// Mark 403/429 as upstream refusal, not evidence that an asset does not exist.
func fetchOutcome(status int, err error) domain.ProbeOutcome {
	if err == nil {
		return domain.OutcomeOK
	}
	if errors.Is(err, youtube.ErrCooldown) {
		return domain.OutcomeCooldown
	}
	if status == 404 || status == 410 {
		return domain.OutcomeNotFound
	}
	if status == 403 || status == 429 {
		return domain.OutcomeBlocked
	}
	return domain.OutcomeError
}
