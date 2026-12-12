package domain

import (
	"slices"
	"sort"
	"strings"
)

type DisplayTitle struct {
	Text    string   `json:"text"`
	Locales []string `json:"locales"`
}
type CoverLabel struct {
	Kind    ThumbnailKind `json:"kind,omitempty"`
	Variant int           `json:"variant,omitempty"`
	Locale  string        `json:"locale,omitempty"`
}
type Cover struct {
	Asset  Asset        `json:"asset"`
	Labels []CoverLabel `json:"labels"`
}
type DisplayScan struct {
	ID        string         `json:"id"`
	VideoID   string         `json:"videoId"`
	State     State          `json:"state"`
	Progress  int            `json:"progress"`
	Titles    []DisplayTitle `json:"titles"`
	Covers    []Cover        `json:"covers"`
	Tags      []string       `json:"tags"`
	TagsKnown bool           `json:"tagsKnown"`
}

func Display(s Scan) DisplayScan {
	d := DisplayScan{ID: s.ID, VideoID: s.VideoID, State: s.State, Progress: s.Progress, Titles: []DisplayTitle{}, Covers: []Cover{}, Tags: []string{}}
	titles := map[string]int{}
	add := func(text, lang string) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		i, ok := titles[text]
		if !ok {
			i = len(d.Titles)
			titles[text] = i
			d.Titles = append(d.Titles, DisplayTitle{text, []string{}})
		}
		if lang != "" && !slices.Contains(d.Titles[i].Locales, lang) {
			d.Titles[i].Locales = append(d.Titles[i].Locales, lang)
		}
	}
	var seenTags map[string]bool
	for _, m := range s.Metadata {
		add(m.Title, m.TitleLocale)
		langs := make([]string, 0, len(m.Translations))
		for lang := range m.Translations {
			langs = append(langs, lang)
		}
		sort.Strings(langs)
		for _, lang := range langs {
			add(m.Translations[lang].Title, lang)
		}
		if m.Provider == "data-api" || m.Provider == "watch-page" {
			d.TagsKnown = true
		}
		if len(m.Tags) > 0 && seenTags == nil {
			seenTags = make(map[string]bool, len(m.Tags))
			d.Tags = make([]string, 0, len(m.Tags))
		}
		for _, tag := range m.Tags {
			tag = strings.TrimSpace(tag)
			if tag != "" && !seenTags[tag] {
				seenTags[tag] = true
				d.Tags = append(d.Tags, tag)
			}
		}
	}
	// Older reports can contain several renditions of a numbered card.
	best := make(map[CoverLabel]Asset)
	for _, p := range s.Probes {
		if p.Variant == 0 || p.Asset == nil || (!p.Asset.IsPreviewSize() && !isCardRendition(p)) {
			continue
		}
		label := CoverLabel{p.Kind, p.Variant, p.ObservedLocale}
		if p.Asset.LargerThan(best[label]) {
			best[label] = *p.Asset
		}
	}
	index := map[string]int{}
	for _, p := range s.Probes {
		label := CoverLabel{p.Kind, p.Variant, p.ObservedLocale}
		if p.Asset == nil || (!p.Asset.IsPreviewSize() && (!isCardRendition(p) || best[label].LargerThan(*p.Asset))) {
			continue
		}
		key := p.Asset.PixelSHA256
		if key == "" {
			key = p.Asset.SHA256
		}
		i, ok := index[key]
		if !ok {
			i = len(d.Covers)
			index[key] = i
			d.Covers = append(d.Covers, Cover{Asset: *p.Asset})
		}
		if !slices.Contains(d.Covers[i].Labels, label) {
			d.Covers[i].Labels = append(d.Covers[i].Labels, label)
		}
	}
	return d
}

func CardProvider(provider string) bool {
	switch provider {
	case "channel-card", "search-card", "watch-page", "recent-card", "input-card":
		return true
	}
	return false
}

func isCardRendition(p Probe) bool {
	return p.Variant > 0 && CardProvider(p.Provider) &&
		p.Asset.Width > 0 && p.Asset.Height > 0 && p.Asset.Width <= previewSize.Width && p.Asset.Height <= previewSize.Height
}
