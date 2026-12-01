package youtube

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/0xDive/TubePreview/internal/domain"
)

type Candidate struct {
	URL      string
	Provider string
	Locale   string
	Region   string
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

func Describe(c Candidate) domain.Probe {
	p := domain.Probe{Provider: c.Provider, URL: c.URL, RequestedLocale: c.Locale, RequestedRegion: c.Region, Kind: "default"}
	u, err := url.Parse(c.URL)
	if err != nil {
		return p
	}
	name := u.Path[strings.LastIndex(u.Path, "/")+1:]
	if strings.HasPrefix(u.Path, "/vi_lc/") || strings.HasPrefix(u.Path, "/vi_lc_webp/") {
		p.Kind = "localized"
		if m := localeMarker.FindStringSubmatch(name); len(m) == 2 {
			p.ObservedLocale = m[1]
		}
	}
	if m := customMarker.FindStringSubmatch(name); len(m) == 2 {
		p.Variant, _ = strconv.Atoi(m[1])
		if p.Kind != "localized" {
			p.Kind = "custom_variant"
		}
	}
	if regexp.MustCompile("^(?:[123]|(?:hq|mq|sd|maxres|oar)[123]|frame0)\\.").MatchString(name) {
		p.Kind = "generated_frame"
	}
	return p
}

func Standard(id string, deep bool) []Candidate {
	var out []Candidate
	for _, size := range []string{"maxresdefault", "hq720", "sddefault", "hqdefault", "mqdefault", "default", "0"} {
		out = append(out, Candidate{URL: "https://i.ytimg.com/vi/" + id + "/" + size + ".jpg", Provider: "cdn"})
	}
	if deep {
		for _, size := range []string{"maxresdefault", "hq720", "sddefault", "hqdefault", "mqdefault", "default"} {
			out = append(out, Candidate{URL: "https://i.ytimg.com/vi_webp/" + id + "/" + size + ".webp", Provider: "cdn"})
		}
		for _, size := range []string{"1", "2", "3", "hq1", "hq2", "hq3", "maxres1", "maxres2", "maxres3", "oar1", "oar2", "oar3", "frame0"} {
			out = append(out, Candidate{URL: "https://i.ytimg.com/vi/" + id + "/" + size + ".jpg", Provider: "cdn"})
		}
	}
	return out
}

func Variants(id string, deep bool) []Candidate {
	var out []Candidate
	sizes := []string{"mqdefault"}
	if deep {
		sizes = []string{"mqdefault", "hq720", "hqdefault", "maxresdefault"}
	}
	for _, s := range sizes {
		for n := 1; n <= 3; n++ {
			out = append(out, Candidate{URL: "https://i.ytimg.com/vi/" + id + "/" + s + "_custom_" + strconv.Itoa(n) + ".jpg", Provider: "variant-cdn"})
		}
	}
	return out
}

func Localized(id string, locales []string, deep bool) []Candidate {
	var out []Candidate
	sizes := []string{"maxresdefault"}
	if deep {
		sizes = append(sizes, "hq720")
	}
	for _, size := range sizes {
		for _, l := range locales {
			out = append(out, Candidate{URL: "https://i.ytimg.com/vi_lc/" + id + "/" + size + "_" + l + ".jpg", Provider: "locale-cdn", Locale: l})
		}
	}
	return out
}

type thumbnails struct {
	Thumbnails []struct {
		URL string `json:"url"`
	} `json:"thumbnails"`
}

func candidates(t thumbnails, id, provider, locale, region string) []Candidate {
	out := make([]Candidate, 0, len(t.Thumbnails))
	for _, item := range t.Thumbnails {
		if ValidThumbnail(item.URL, id) {
			out = append(out, Candidate{item.URL, provider, locale, region})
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
	out := candidates(d.Thumbnail, id, "watch-page", locale, region)
	out = append(out, candidates(p.Thumbnail, id, "watch-page", locale, region)...)
	return meta, out, nil
}

func SearchURL(id, locale string) string {
	return "https://www.youtube.com/results?" + url.Values{"search_query": {id}, "hl": {locale}}.Encode()
}

// Read observed title/thumbnail pairs only from renderers matching the requested ID.
func ParseSearch(body []byte, id, locale string) ([]domain.Metadata, []Candidate, error) {
	var root any
	if err := assignedJSON(body, "ytInitialData", &root); err != nil {
		return nil, nil, err
	}
	var metadata []domain.Metadata
	var urls []Candidate
	var walk func(any, int)
	walk = func(node any, depth int) {
		if depth > 80 || len(urls) > 100 {
			return
		}
		switch n := node.(type) {
		case []any:
			for _, v := range n {
				walk(v, depth+1)
			}
		case map[string]any:
			if n["videoId"] == id {
				if t, ok := n["thumbnail"].(map[string]any); ok {
					b, _ := json.Marshal(t)
					var th thumbnails
					if json.Unmarshal(b, &th) == nil {
						found := candidates(th, id, "search-card", locale, "")
						urls = append(urls, found...)
						if title := rendererText(n["title"]); title != "" && len(found) > 0 {
							pair := make([]string, 0, len(found))
							for _, c := range found {
								pair = append(pair, c.URL)
							}
							metadata = append(metadata, domain.Metadata{Provider: "search-card", RequestedLocale: locale, Title: title, ThumbnailURLs: pair})
						}
					}
				}
			}
			for _, v := range n {
				walk(v, depth+1)
			}
		}
	}
	walk(root, 0)
	if len(urls) == 0 {
		return nil, nil, errors.New("target video card was not observed")
	}
	return metadata, urls, nil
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
				Title        string   `json:"title"`
				Description  string   `json:"description"`
				ChannelID    string   `json:"channelId"`
				ChannelTitle string   `json:"channelTitle"`
				PublishedAt  string   `json:"publishedAt"`
				Tags         []string `json:"tags"`
				Thumbnails   map[string]struct {
					URL string `json:"url"`
				} `json:"thumbnails"`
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
	var out []Candidate
	for _, th := range s.Thumbnails {
		if ValidThumbnail(th.URL, id) {
			out = append(out, Candidate{URL: th.URL, Provider: "data-api"})
		}
	}
	return m, out, nil
}
