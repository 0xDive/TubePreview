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
	// Use the first watch/search responses to choose a query for the remaining
	// languages. Some IDs are interpreted as words and miss the video entirely.
	var title string
	var missing bool
	addLocales := func(langs []string, query string) {
		for _, l := range langs {
			add("watch-page", youtube.WatchURL(id, l, ""), l, "")
			add("search-card", youtube.SearchURL(query, l), l, "")
		}
	}
	first := min(len(locales), 2)
	addLocales(locales[:first], id)
	plan(2 * len(locales))
	channelLocales := locales[:1]
	if deep {
		channelLocales = locales
	}
	observe := func(r metadataResult) {
		consume(r)
		if title == "" && len(r.metadata) > 0 {
			title = r.metadata[0].Title
		}
		if r.page.provider == "search-card" && errors.Is(r.parseErr, youtube.ErrCardMissing) {
			missing = true
		}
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
	if first < len(locales) {
		current := pages
		pages = nil
		s.fetchVisits(ctx, id, current, observe)
		query := id
		if missing && title != "" {
			query = title
		}
		addLocales(locales[first:], query)
	}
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
