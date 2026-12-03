package scan

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/0xDive/TubePreview/internal/domain"
	"github.com/0xDive/TubePreview/internal/youtube"
)

type metadataResult struct {
	page               visit
	probe              domain.Probe
	metadata           []domain.Metadata
	images             []youtube.Candidate
	fetchErr, parseErr error
}

type visit struct {
	provider, raw, display, locale, channel string
}

func (v visit) inLocale(id, locale string) visit {
	if v.provider == "channel-card" {
		query := ""
		if v.raw == youtube.ChannelURL(v.channel, id, v.locale) {
			query = id
		}
		v.raw = youtube.ChannelURL(v.channel, query, locale)
	} else {
		v.raw = youtube.SearchURL(id, locale)
	}
	v.display, v.locale = v.raw, locale
	return v
}

func (s *Service) metadata(ctx context.Context, id, channel string, locales []string, deep bool, plan func(int), consume func(metadataResult)) {
	if len(locales) == 0 || ctx.Err() != nil {
		return
	}
	var pages []visit
	add := func(provider, raw, locale, owner string) {
		pages = append(pages, visit{provider: provider, raw: raw, display: raw, locale: locale, channel: owner})
	}
	for _, l := range locales {
		add("watch-page", youtube.WatchURL(id, l, ""), l, "")
		add("search-card", youtube.SearchURL(id, l), l, "")
	}
	plan(len(pages))
	channelLocales := locales[:1]
	if deep {
		channelLocales = locales
	}
	observe := func(r metadataResult) {
		consume(r)
		if len(channelLocales) > 0 {
			if !youtube.ValidChannelID(channel) {
				for _, m := range r.metadata {
					if youtube.ValidChannelID(m.ChannelID) {
						channel = m.ChannelID
						break
					}
				}
			}
			if youtube.ValidChannelID(channel) {
				for _, lang := range channelLocales {
					add("channel-card", youtube.ChannelURL(channel, "", lang), lang, channel)
				}
				plan(len(channelLocales))
				channelLocales = nil
			}
		}
		if errors.Is(r.parseErr, youtube.ErrCardMissing) && r.probe.URL == youtube.ChannelURL(channel, "", r.probe.RequestedLocale) {
			add("channel-card", youtube.ChannelURL(channel, id, r.probe.RequestedLocale), r.probe.RequestedLocale, channel)
			plan(1)
		}
	}
	// Run watch and search independently so a slow first page cannot stall the
	// other languages. Channel visits follow once a page identifies the owner.
	for len(pages) > 0 && ctx.Err() == nil {
		current := pages
		pages = nil
		s.fetchVisits(ctx, id, current, observe)
	}
}

func (s *Service) fetchVisits(ctx context.Context, id string, visits []visit, consume func(metadataResult)) {
	// Only the batch owns delivery. A visit can be reused for a direct
	// request or for another batch without retaining a result channel.
	results := make([]chan metadataResult, len(visits))
	jobs := make(chan int, len(visits))
	for i := range visits {
		results[i] = make(chan metadataResult, 1)
		jobs <- i
	}
	close(jobs)
	var workers sync.WaitGroup
	for range min(4, len(visits)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				results[i] <- s.visit(ctx, id, visits[i])
			}
		}()
	}
	defer workers.Wait()
	// Publish in requested locale order, even when later pages respond first.
	for _, result := range results {
		select {
		case <-ctx.Done():
			return
		case r := <-result:
			consume(r)
		}
	}
}

func (s *Service) visit(ctx context.Context, id string, v visit) metadataResult {
	select {
	case s.pageSlots <- struct{}{}:
		defer func() { <-s.pageSlots }()
	case <-ctx.Done():
		return metadataResult{page: v, fetchErr: ctx.Err()}
	}
	start := time.Now()
	body, status, err := s.client.Get(ctx, v.raw, v.locale)
	r := metadataResult{page: v, probe: domain.Probe{Provider: v.provider, RequestedLocale: v.locale, URL: v.display, HTTPStatus: status}, fetchErr: err}
	if err != nil {
		r.probe.Note = err.Error()
	} else if v.provider == "channel-card" {
		r.metadata, r.images, r.parseErr = youtube.ParseChannel(body, v.channel, id, v.locale)
	} else if v.provider == "search-card" {
		r.metadata, r.images, r.parseErr = youtube.ParseSearch(body, id, v.locale)
	} else {
		var m domain.Metadata
		if v.provider == "watch-page" {
			m, r.images, r.parseErr = youtube.ParseWatch(body, id, v.locale, "")
		} else {
			m, r.images, r.parseErr = youtube.ParseData(body, id)
		}
		if r.parseErr == nil {
			r.metadata = []domain.Metadata{m}
		}
	}
	r.probe.ElapsedMS = time.Since(start).Milliseconds()
	return r
}

// Count only retained, decoded numbered artwork. Two URLs, or two numbers
// with identical pixels, still give the gallery a single cover.
func hasVariantPair(probes []domain.Probe) bool {
	var firstNumber int
	var firstPixels string
	var differentNumber, differentPixels bool
	for _, p := range probes {
		if p.Variant == 0 || p.Asset == nil || !p.Asset.IsPreviewSize() {
			continue
		}
		if firstNumber == 0 {
			firstNumber, firstPixels = p.Variant, p.Asset.PixelSHA256
			continue
		}
		differentNumber = differentNumber || firstNumber != p.Variant
		differentPixels = differentPixels || firstPixels != p.Asset.PixelSHA256
		if differentNumber && differentPixels {
			return true
		}
	}
	return false
}
