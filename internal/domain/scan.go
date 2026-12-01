package domain

import "time"

type State string

const (
	Queued    State = "queued"
	Running   State = "running"
	Completed State = "completed"
	Partial   State = "partial"
	Failed    State = "failed"
	Canceled  State = "canceled"
)

func (s State) Terminal() bool {
	return s == Completed || s == Partial || s == Failed || s == Canceled
}

type Mode string

const (
	Quick Mode = "quick"
	Deep  Mode = "deep"
)

type Request struct {
	Input   string   `json:"input"`
	Mode    Mode     `json:"mode"`
	Locales []string `json:"locales,omitempty"`
}

type Scan struct {
	ID        string     `json:"id"`
	VideoID   string     `json:"videoId"`
	Mode      Mode       `json:"mode"`
	State     State      `json:"state"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
	Budget    int        `json:"budget"`
	Attempted int        `json:"attempted"`
	Planned   int        `json:"planned"`
	Probes    []Probe    `json:"probes"`
	Metadata  []Metadata `json:"metadata"`
	Warnings  []string   `json:"warnings"`
}

type Asset struct {
	SHA256      string `json:"sha256"`
	PixelSHA256 string `json:"pixelSha256"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	MIME        string `json:"mime"`
	Bytes       int    `json:"bytes"`
}

type Probe struct {
	Provider        string `json:"provider"`
	URL             string `json:"url"`
	RequestedLocale string `json:"requestedLocale,omitempty"`
	ObservedLocale  string `json:"observedLocale,omitempty"`
	RequestedRegion string `json:"requestedRegion,omitempty"`
	Kind            string `json:"kind,omitempty"`
	Variant         int    `json:"variant,omitempty"`
	Outcome         string `json:"outcome"`
	HTTPStatus      int    `json:"httpStatus,omitempty"`
	ElapsedMS       int64  `json:"elapsedMs"`
	Note            string `json:"note,omitempty"`
	Asset           *Asset `json:"asset,omitempty"`
}

type Translation struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type Metadata struct {
	Provider        string                 `json:"provider"`
	RequestedLocale string                 `json:"requestedLocale,omitempty"`
	RequestedRegion string                 `json:"requestedRegion,omitempty"`
	Title           string                 `json:"title,omitempty"`
	Description     string                 `json:"description,omitempty"`
	ChannelID       string                 `json:"channelId,omitempty"`
	ChannelTitle    string                 `json:"channelTitle,omitempty"`
	PublishedAt     string                 `json:"publishedAt,omitempty"`
	Duration        string                 `json:"duration,omitempty"`
	Tags            []string               `json:"tags"`
	Translations    map[string]Translation `json:"translations,omitempty"`
	ThumbnailURLs   []string               `json:"thumbnailUrls,omitempty"`
}
