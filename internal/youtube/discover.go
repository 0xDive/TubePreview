package youtube

import (
	"bytes"
	"encoding/json"
	"errors"
	"iter"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/0xDive/TubePreview/internal/domain"
)

type Candidate struct {
	URL      string
	Provider string
	Locale   string
	Region   string
	Width    int
	Height   int
}

var thumbnailName = regexp.MustCompile("^[A-Za-z0-9_-]+\\.(jpg|jpeg|webp|png)$")
var customMarker = regexp.MustCompile("_custom_([0-9]+)(?:_|\\.)")
var localeMarker = regexp.MustCompile("_(\\w{2,3}(?:-[A-Za-z0-9]{2,8}){0,2})\\.(?:jpg|jpeg|webp|png)$")

func ValidThumbnail(raw, id string) bool {
	u, err := url.Parse(raw)
	if err != nil || !allowedURL(u) || !imageHost(u.Hostname()) || len(raw) > 4096 {
		return false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 3 || parts[1] != id || !thumbnailName.MatchString(parts[2]) {
		return false
	}
	switch parts[0] {
	case "vi", "vi_lc", "vi_webp", "vi_lc_webp":
		return true
	}
	return false
}

var frameName = regexp.MustCompile("^(?:[123]|(?:hq|mq|sd|maxres|oar)[123]|frame0)\\.")

func localizedPath(path string) bool {
	return strings.HasPrefix(path, "/vi_lc/") || strings.HasPrefix(path, "/vi_lc_webp/")
}

func Describe(c Candidate) domain.Probe {
	p := domain.Probe{Provider: c.Provider, URL: c.URL, RequestedLocale: c.Locale, RequestedRegion: c.Region, Kind: domain.ThumbnailDefault}
	u, err := url.Parse(c.URL)
	if err != nil {
		return p
	}
	name := u.Path[strings.LastIndex(u.Path, "/")+1:]
	if localizedPath(u.Path) {
		p.Kind = domain.ThumbnailLocalized
		if m := localeMarker.FindStringSubmatch(name); len(m) == 2 {
			p.ObservedLocale = m[1]
		}
	}
	if m := customMarker.FindStringSubmatch(name); len(m) == 2 {
		p.Variant, _ = strconv.Atoi(m[1])
		if p.Kind != domain.ThumbnailLocalized {
			p.Kind = domain.ThumbnailVariant
		}
	}
	if frameName.MatchString(name) {
		p.Kind = domain.ThumbnailFrame
	}
	return p
}

// Size siblings share a family. Keep variant, locale and frame markers intact.
var sizePrefix = regexp.MustCompile("^(maxresdefault|hq720|sddefault|hqdefault|mqdefault|default|0)(_|$)")
var numberedFrame = regexp.MustCompile("^(?:maxres|sd|hq|mq)?([123])$")

func (c Candidate) Family() string {
	u, err := url.Parse(c.URL)
	if err != nil {
		return c.URL
	}
	name := strings.TrimSuffix(path.Base(u.Path), path.Ext(u.Path))
	if m := numberedFrame.FindStringSubmatch(name); m != nil {
		return "frame/" + m[1]
	}
	family := sizePrefix.ReplaceAllString(name, "cover$2")
	if strings.HasPrefix(u.Path, "/vi_lc") {
		return "localized/" + family
	}
	return family
}

// Keep historical reports readable in the gallery without changing the saved evidence.
func HighestRenditions(probes []domain.Probe) {
	best := map[string]domain.Asset{}
	for _, p := range probes {
		if p.Asset != nil {
			family := (Candidate{URL: p.URL}).Family()
			if p.Asset.LargerThan(best[family]) {
				best[family] = *p.Asset
			}
		}
	}
	for i, p := range probes {
		if p.Asset != nil && best[(Candidate{URL: p.URL}).Family()].LargerThan(*p.Asset) {
			probes[i].Asset = nil
		}
	}
}

var maxResolutionName = regexp.MustCompile(`^maxres(?:default(?:_[A-Za-z0-9_-]+)?|[123])\.(?:jpg|jpeg|webp|png)$`)

// Signed localized maxres URLs can serve 1280x720 even when the page
// advertises the size of its fallback. Validate the downloaded dimensions.
func (c Candidate) MayBePreviewSize() bool {
	u, err := url.Parse(c.URL)
	if err != nil {
		return false
	}
	maxres := maxResolutionName.MatchString(path.Base(u.Path))
	if maxres && localizedPath(u.Path) &&
		u.Query().Get("rs") != "" && u.Query().Get("sqp") != "" {
		return true
	}
	size := domain.PreviewSize()
	if (c.Width != 0 && c.Width != size.Width) || (c.Height != 0 && c.Height != size.Height) {
		return false
	}
	return (c.Width == size.Width && c.Height == size.Height) || maxres
}

// Signed hq720 URLs sometimes have no dimensions in the source card.
// Only accept a known card size after decoding those responses.
func (c Candidate) IsCardVariantFallback() bool {
	if !domain.CardProvider(c.Provider) || Describe(c).Variant == 0 || c.MayBePreviewSize() {
		return false
	}
	size := domain.PreviewSize()
	if c.Width == 0 || c.Height == 0 {
		u, err := url.Parse(c.URL)
		return err == nil && strings.HasPrefix(path.Base(u.Path), "hq720_custom_") && u.Query().Get("rs") != ""
	}
	return c.Width > 0 && c.Height > 0 && c.Width <= size.Width && c.Height <= size.Height
}

func (c Candidate) MatchesCard(a domain.Asset) bool {
	if !c.IsCardVariantFallback() || (c.Width != 0 && c.Width != a.Width) || (c.Height != 0 && c.Height != a.Height) {
		return false
	}
	return (c.Width > 0 && c.Height > 0) || (a.Width == 720 && a.Height == 404) || (a.Width == 360 && a.Height == 202)
}

func Standard(id string, deep bool) []Candidate {
	base := "https://i.ytimg.com/vi/" + id + "/"
	out := []Candidate{{URL: base + "maxresdefault.jpg", Provider: "cdn"}}
	out = append(out, Candidate{URL: "https://i.ytimg.com/vi_webp/" + id + "/maxresdefault.webp", Provider: "cdn"})
	if deep {
		for n := 1; n <= 3; n++ {
			out = append(out, Candidate{URL: base + "maxres" + strconv.Itoa(n) + ".jpg", Provider: "cdn"})
		}
	}
	return out
}

func Variants(id string) []Candidate {
	var out []Candidate
	for n := 1; n <= 3; n++ {
		out = append(out, Candidate{URL: "https://i.ytimg.com/vi/" + id + "/maxresdefault_custom_" + strconv.Itoa(n) + ".jpg", Provider: "variant-cdn"})
	}
	return out
}

func Localized(id string, locales []string) []Candidate {
	out := make([]Candidate, 0, len(locales))
	for _, locale := range locales {
		out = append(out, Candidate{URL: "https://i.ytimg.com/vi_lc/" + id + "/maxresdefault_" + locale + ".jpg", Provider: "locale-cdn", Locale: locale})
	}
	return out
}

type rendition struct {
	URL    string
	Width  int
	Height int
}

type thumbnails struct {
	Thumbnails []rendition `json:"thumbnails"`
}

func candidates(items iter.Seq[rendition], id, provider, locale, region string) []Candidate {
	var out []Candidate
	for item := range items {
		if ValidThumbnail(item.URL, id) {
			out = append(out, Candidate{URL: item.URL, Provider: provider, Locale: locale, Region: region, Width: item.Width, Height: item.Height})
		}
	}
	return out
}

// Extract only the JSON value following a known assignment, not a regex over arbitrary HTML.
func assignedJSON(body []byte, name string, out any) error {
	for _, prefix := range []string{"var " + name + " = ", name + " = ", name + "=", "window[\"" + name + "\"] = "} {
		if i := bytes.Index(body, []byte(prefix)); i >= 0 {
			d := json.NewDecoder(bytes.NewReader(body[i+len(prefix):]))
			if err := d.Decode(out); err == nil {
				return nil
			}
		}
	}
	return errors.New("expected YouTube JSON assignment was not found")
}

func WatchURL(id, locale, region string) string {
	q := url.Values{"v": {id}, "hl": {locale}}
	if region != "" {
		q.Set("gl", region)
	}
	return "https://www.youtube.com/watch?" + q.Encode()
}

func ParseWatch(body []byte, id, locale, region string) (domain.Metadata, []Candidate, error) {
	var r struct {
		Playability struct {
			Status string `json:"status"`
		} `json:"playabilityStatus"`
		Details struct {
			ID          string     `json:"videoId"`
			Title       string     `json:"title"`
			Description string     `json:"shortDescription"`
			Channel     string     `json:"channelId"`
			Author      string     `json:"author"`
			Duration    string     `json:"lengthSeconds"`
			Keywords    []string   `json:"keywords"`
			Thumbnail   thumbnails `json:"thumbnail"`
		} `json:"videoDetails"`
		Microformat struct {
			Player struct {
				PublishDate string `json:"publishDate"`
				Title       struct {
					Text string `json:"simpleText"`
				} `json:"title"`
				Description struct {
					Text string `json:"simpleText"`
				} `json:"description"`
				Thumbnail thumbnails `json:"thumbnail"`
			} `json:"playerMicroformatRenderer"`
		} `json:"microformat"`
	}
	if err := assignedJSON(body, "ytInitialPlayerResponse", &r); err != nil {
		return domain.Metadata{}, nil, err
	}
	if r.Playability.Status != "OK" || r.Details.ID != id {
		return domain.Metadata{}, nil, errors.New("video is unavailable or response does not match target")
	}
	d := r.Details
	p := r.Microformat.Player
	title, desc := d.Title, d.Description
	if p.Title.Text != "" {
		title = p.Title.Text
	}
	if p.Description.Text != "" {
		desc = p.Description.Text
	}
	meta := domain.Metadata{Provider: "watch-page", RequestedLocale: locale, RequestedRegion: region, Title: title, Description: desc, ChannelID: d.Channel, ChannelTitle: d.Author, PublishedAt: p.PublishDate, Duration: d.Duration, Tags: d.Keywords}
	pageTitle, pageDescription := watchPageText(body, id)
	if pageTitle != "" {
		meta.Title = pageTitle
		meta.TitleLocale = locale
	}
	if pageDescription != "" {
		meta.Description = pageDescription
		meta.DescriptionLocale = locale
	}
	out := candidates(slices.Values(d.Thumbnail.Thumbnails), id, "watch-page", locale, region)
	out = append(out, candidates(slices.Values(p.Thumbnail.Thumbnails), id, "watch-page", locale, region)...)
	return meta, out, nil
}

func SearchURL(query, locale string) string {
	return "https://www.youtube.com/results?" + url.Values{"search_query": {query}, "hl": {locale}}.Encode()
}

// Read observed title/thumbnail pairs only from renderers matching the requested ID.
func ParseSearch(body []byte, id, locale string) ([]domain.Metadata, []Candidate, error) {
	var root any
	if err := assignedJSON(body, "ytInitialData", &root); err != nil {
		return nil, nil, err
	}
	var metadata []domain.Metadata
	var urls []Candidate
	var walk func(any)
	walk = func(node any) {
		switch n := node.(type) {
		case []any:
			for _, v := range n {
				walk(v)
			}
		case map[string]any:
			if n["videoId"] == id || (n["contentId"] == id && n["contentType"] == "LOCKUP_CONTENT_TYPE_VIDEO") {
				title := rendererText(n["title"])
				var th thumbnails
				if n["videoId"] == id {
					b, _ := json.Marshal(n["thumbnail"])
					if json.Unmarshal(b, &th) != nil {
						th = thumbnails{}
					}
				} else {
					b, _ := json.Marshal(n)
					var card lockupCard
					if json.Unmarshal(b, &card) == nil {
						title = card.Metadata.LockupMetadataViewModel.Title.Content
						th.Thumbnails = card.ContentImage.ThumbnailViewModel.Image.Sources
					}
				}
				found := candidates(slices.Values(th.Thumbnails), id, "search-card", locale, "")
				urls = append(urls, found...)
				if title != "" && len(found) > 0 {
					m := cardMetadata(title, locale, "search-card", found)
					m.ChannelID = searchCardOwner(n)
					metadata = append(metadata, m)
				}
			}
			for _, v := range n {
				walk(v)
			}
		}
	}
	walk(root)
	if len(urls) == 0 {
		return nil, nil, ErrCardMissing
	}
	return metadata, urls, nil
}

// Read the uploader link only from the byline of the already matched video.
func searchCardOwner(card map[string]any) string {
	for _, key := range []string{"ownerText", "longBylineText", "shortBylineText"} {
		field, _ := card[key].(map[string]any)
		runs, _ := field["runs"].([]any)
		for _, item := range runs {
			run, _ := item.(map[string]any)
			endpoint, _ := run["navigationEndpoint"].(map[string]any)
			browse, _ := endpoint["browseEndpoint"].(map[string]any)
			id, _ := browse["browseId"].(string)
			if ValidChannelID(id) {
				return id
			}
		}
	}
	return ""
}

func cardMetadata(title, locale, provider string, images []Candidate) domain.Metadata {
	var urls []string
	for _, c := range images {
		urls = append(urls, c.URL)
	}
	return domain.Metadata{Provider: provider, RequestedLocale: locale, TitleLocale: locale, Title: title, ThumbnailURLs: urls}
}

func rendererText(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	if t, ok := m["simpleText"].(string); ok {
		return t
	}
	var text strings.Builder
	if runs, ok := m["runs"].([]any); ok {
		for _, run := range runs {
			if r, ok := run.(map[string]any); ok {
				if t, ok := r["text"].(string); ok {
					text.WriteString(t)
				}
			}
		}
	}
	return text.String()
}

func DataURL(id, key string) string {
	q := url.Values{"part": {"snippet,localizations,contentDetails"}, "id": {id}, "key": {key}}
	return "https://www.googleapis.com/youtube/v3/videos?" + q.Encode()
}

func ParseData(body []byte, id string) (domain.Metadata, []Candidate, error) {
	var r struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Title        string               `json:"title"`
				Description  string               `json:"description"`
				ChannelID    string               `json:"channelId"`
				ChannelTitle string               `json:"channelTitle"`
				PublishedAt  string               `json:"publishedAt"`
				Tags         []string             `json:"tags"`
				Thumbnails   map[string]rendition `json:"thumbnails"`
			} `json:"snippet"`
			Localizations  map[string]domain.Translation `json:"localizations"`
			ContentDetails struct {
				Duration string `json:"duration"`
			} `json:"contentDetails"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return domain.Metadata{}, nil, err
	}
	if len(r.Items) != 1 || r.Items[0].ID != id {
		return domain.Metadata{}, nil, errors.New("public video metadata was not returned")
	}
	item := r.Items[0]
	s := item.Snippet
	m := domain.Metadata{Provider: "data-api", Title: s.Title, Description: s.Description, ChannelID: s.ChannelID, ChannelTitle: s.ChannelTitle, PublishedAt: s.PublishedAt, Duration: item.ContentDetails.Duration, Tags: s.Tags, Translations: item.Localizations}
	return m, candidates(maps.Values(s.Thumbnails), id, "data-api", "", ""), nil
}
