package youtube

import (
	"errors"
	"net/url"
	"regexp"
	"slices"

	"github.com/0xDive/TubePreview/internal/domain"
)

const channelIDExpr = "UC[A-Za-z0-9_-]{22}"

var channelIDPattern = regexp.MustCompile("^" + channelIDExpr + "$")
var channelPagePath = regexp.MustCompile("^/channel/" + channelIDExpr + "/(videos|search)$")
var ErrCardMissing = errors.New("target video card was not observed on this channel page")

func ValidChannelID(channel string) bool { return channelIDPattern.MatchString(channel) }

// An empty video ID selects the uploads tab; otherwise search within the channel.
func ChannelURL(channel, id, locale string) string {
	if !channelIDPattern.MatchString(channel) {
		return ""
	}
	q := url.Values{"hl": {locale}}
	page := "videos"
	if id != "" {
		page = "search"
		q.Set("query", id)
	}
	return "https://www.youtube.com/channel/" + channel + "/" + page + "?" + q.Encode()
}

type cardSection struct {
	GridRenderer        *struct{ Items []cardSection }
	RichGridRenderer    *struct{ Contents []cardSection }
	RichItemRenderer    *struct{ Content *cardSection }
	SectionListRenderer *struct{ Contents []cardSection }
	ItemSectionRenderer *struct{ Contents []cardSection }
	VideoRenderer       *videoCard
	GridVideoRenderer   *videoCard
	LockupViewModel     *struct {
		ContentID, ContentType string
		Metadata               struct {
			LockupMetadataViewModel struct{ Title struct{ Content string } }
		}
		ContentImage struct {
			ThumbnailViewModel struct{ Image struct{ Sources []rendition } }
		}
	}
}
type videoCard struct {
	VideoID   string
	Title     watchRuns
	Thumbnail thumbnails
}

func (s cardSection) visit(id string, add func(string, thumbnails)) {
	for _, c := range []*videoCard{s.VideoRenderer, s.GridVideoRenderer} {
		if c != nil && c.VideoID == id {
			add(c.Title.text(), c.Thumbnail)
		}
	}
	if c := s.LockupViewModel; c != nil && c.ContentID == id && c.ContentType == "LOCKUP_CONTENT_TYPE_VIDEO" {
		add(c.Metadata.LockupMetadataViewModel.Title.Content, thumbnails{c.ContentImage.ThumbnailViewModel.Image.Sources})
	}
	if s.RichItemRenderer != nil && s.RichItemRenderer.Content != nil {
		s.RichItemRenderer.Content.visit(id, add)
	}
	var children []cardSection
	switch {
	case s.RichGridRenderer != nil:
		children = s.RichGridRenderer.Contents
	case s.SectionListRenderer != nil:
		children = s.SectionListRenderer.Contents
	case s.ItemSectionRenderer != nil:
		children = s.ItemSectionRenderer.Contents
	case s.GridRenderer != nil:
		children = s.GridRenderer.Items
	}
	for _, child := range children {
		child.visit(id, add)
	}
}

func ParseChannel(body []byte, channel, id, locale string) ([]domain.Metadata, []Candidate, error) {
	type tab struct {
		Selected bool
		Content  *cardSection
	}
	var page struct {
		Metadata struct{ ChannelMetadataRenderer struct{ ExternalID string } }
		Contents struct {
			TwoColumnBrowseResultsRenderer struct {
				Tabs []struct {
					TabRenderer, ExpandableTabRenderer *tab
				}
			}
		}
	}
	if err := assignedJSON(body, "ytInitialData", &page); err != nil {
		return nil, nil, err
	}
	if !channelIDPattern.MatchString(channel) || page.Metadata.ChannelMetadataRenderer.ExternalID != channel {
		return nil, nil, errors.New("channel page does not match the video owner")
	}
	for _, tabs := range page.Contents.TwoColumnBrowseResultsRenderer.Tabs {
		for _, tab := range []*tab{tabs.TabRenderer, tabs.ExpandableTabRenderer} {
			if tab == nil || !tab.Selected || tab.Content == nil {
				continue
			}
			var metadata []domain.Metadata
			var images []Candidate
			tab.Content.visit(id, func(title string, th thumbnails) {
				found := candidates(slices.Values(th.Thumbnails), id, "channel-card", locale, "")
				images = append(images, found...)
				if title != "" {
					metadata = append(metadata, cardMetadata(title, locale, "channel-card", found))
				}
			})
			if len(metadata)+len(images) == 0 {
				return nil, nil, ErrCardMissing
			}
			return metadata, images, nil
		}
	}
	return nil, nil, errors.New("selected channel tab was not returned")
}
