package domain

import (
	_ "embed"
	"encoding/json"
	"slices"
	"time"
)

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

// Capabilities describes the enabled providers without exposing credentials.
type Capabilities struct {
	Locales      []string `json:"locales"`
	Experimental bool     `json:"experimental"`
	HasAPIKey    bool     `json:"hasAPIKey"`
}

type Request struct {
	Refresh bool     `json:"refresh,omitempty"`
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
	Progress  int        `json:"progress,omitempty"`
	Planned   int        `json:"planned"`
	Probes    []Probe    `json:"probes"`
	Metadata  []Metadata `json:"metadata"`
	Warnings  []string   `json:"warnings"`
}

func (s Scan) hasAsset() bool {
	return slices.ContainsFunc(s.Probes, func(p Probe) bool { return p.Asset != nil })
}

// ResultState classifies the collected evidence before persistence.
func (s Scan) ResultState(canceled bool) State {
	if canceled {
		return Canceled
	}
	if len(s.Metadata) == 0 && !s.hasAsset() {
		return Failed
	}
	for _, p := range s.Probes {
		switch p.Outcome {
		case OutcomeBlocked, OutcomeCooldown, OutcomeError, OutcomeUnavailable, OutcomeInvalidImage:
			return Partial
		}
	}
	return Completed
}

func (s Scan) Reusable() bool {
	if s.State == Partial {
		for _, p := range s.Probes {
			if p.Kind == ThumbnailDefault && p.Asset == nil && p.Outcome != OutcomeNotFound &&
				!slices.ContainsFunc(s.Probes, func(q Probe) bool { return q.Kind == ThumbnailDefault && q.Asset != nil && q.Asset.IsPreviewSize() }) {
				return false
			}
		}
	}
	return (s.State == Completed || s.State == Partial) && s.hasAsset()
}

type Asset struct {
	SHA256      string `json:"sha256"`
	PixelSHA256 string `json:"pixelSha256"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	MIME        string `json:"mime"`
	Bytes       int    `json:"bytes"`
}

type Dimensions struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

//go:embed preview.json
var previewJSON []byte

var previewSize = func() Dimensions {
	var size Dimensions
	if err := json.Unmarshal(previewJSON, &size); err != nil || size.Width <= 0 || size.Height <= 0 {
		panic("invalid embedded preview dimensions")
	}
	return size
}()

// PreviewSize returns a copy of the exact size used by discovery and the gallery.
func PreviewSize() Dimensions { return previewSize }

func (a Asset) IsPreviewSize() bool {
	return a.Width == previewSize.Width && a.Height == previewSize.Height
}

// Compare renditions by width, then prefer the taller image at equal width.
func (a Asset) LargerThan(b Asset) bool {
	return a.Width > b.Width || (a.Width == b.Width && a.Height > b.Height)
}

type ProbeOutcome string

const (
	OutcomeOK           ProbeOutcome = "ok"
	OutcomeNotFound     ProbeOutcome = "not_found"
	OutcomeBlocked      ProbeOutcome = "blocked"
	OutcomeCooldown     ProbeOutcome = "skipped_cooldown"
	OutcomeUnavailable  ProbeOutcome = "unavailable"
	OutcomeInvalidImage ProbeOutcome = "invalid_image"
	OutcomeError        ProbeOutcome = "error"
	// Older reports can contain this outcome from a scan-wide limit.
	OutcomeStorageLimit ProbeOutcome = "storage_limit"
)

func (o ProbeOutcome) Refused() bool {
	return o == OutcomeBlocked || o == OutcomeCooldown
}

type ThumbnailKind string

const (
	ThumbnailDefault   ThumbnailKind = "default"
	ThumbnailLocalized ThumbnailKind = "localized"
	ThumbnailVariant   ThumbnailKind = "custom_variant"
	ThumbnailFrame     ThumbnailKind = "generated_frame"
)

type Probe struct {
	Provider        string        `json:"provider"`
	URL             string        `json:"url"`
	RequestedLocale string        `json:"requestedLocale,omitempty"`
	ObservedLocale  string        `json:"observedLocale,omitempty"`
	RequestedRegion string        `json:"requestedRegion,omitempty"`
	Kind            ThumbnailKind `json:"kind,omitempty"`
	Variant         int           `json:"variant,omitempty"`
	Outcome         ProbeOutcome  `json:"outcome"`
	HTTPStatus      int           `json:"httpStatus,omitempty"`
	ElapsedMS       int64         `json:"elapsedMs"`
	Note            string        `json:"note,omitempty"`
	Asset           *Asset        `json:"asset,omitempty"`
}

type Translation struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type Metadata struct {
	TitleLocale       string                 `json:"titleLocale,omitempty"`
	DescriptionLocale string                 `json:"descriptionLocale,omitempty"`
	Provider          string                 `json:"provider"`
	RequestedLocale   string                 `json:"requestedLocale,omitempty"`
	RequestedRegion   string                 `json:"requestedRegion,omitempty"`
	Title             string                 `json:"title,omitempty"`
	Description       string                 `json:"description,omitempty"`
	ChannelID         string                 `json:"channelId,omitempty"`
	ChannelTitle      string                 `json:"channelTitle,omitempty"`
	PublishedAt       string                 `json:"publishedAt,omitempty"`
	Duration          string                 `json:"duration,omitempty"`
	Tags              []string               `json:"tags"`
	Translations      map[string]Translation `json:"translations,omitempty"`
	ThumbnailURLs     []string               `json:"thumbnailUrls,omitempty"`
}

// Compact provides enough data for a history row without transmitting its report.
func Compact(v Scan) Scan {
	probes := v.Probes
	v.Probes = []Probe{}
	for _, p := range probes {
		if p.Asset != nil {
			v.Probes = []Probe{p}
			break
		}
	}
	v.Warnings = []string{}
	for _, m := range v.Metadata {
		if m.Title != "" {
			v.Metadata = []Metadata{{Provider: m.Provider, Title: m.Title}}
			return v
		}
	}
	v.Metadata = []Metadata{}
	return v
}
