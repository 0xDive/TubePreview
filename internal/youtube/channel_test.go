package youtube

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestChannelCards(t *testing.T) {
	const channel = "UCX6OQ3DkcsbYNE6H8uQQuVA"
	const id = "6C-xmYnZ_Rc"
	const signed = "https://i.ytimg.com/vi/6C-xmYnZ_Rc/hq720_custom_2.jpg?sqp=abc&rs=signed"
	const lockup = `{"richItemRenderer":{"content":{"lockupViewModel":{"contentId":"6C-xmYnZ_Rc","contentType":"LOCKUP_CONTENT_TYPE_VIDEO","metadata":{"lockupMetadataViewModel":{"title":{"content":"Alternative"}}},"contentImage":{"thumbnailViewModel":{"image":{"sources":[{"url":"` + signed + `","width":720}]}}}}}}}`
	search := `var ytInitialData = ` + lockup + `;`
	meta, images, err := ParseSearch([]byte(search), id, "en")
	if err != nil || len(meta) != 1 || meta[0].Title != "Alternative" || len(images) != 1 || images[0].URL != signed {
		t.Fatalf("search lockup: %+v %+v %v", meta, images, err)
	}
	const page = `var ytInitialData = {"metadata":{"channelMetadataRenderer":{"externalId":"` + channel + `"}},"contents":{"twoColumnBrowseResultsRenderer":{"tabs":[{"tabRenderer":{"selected":true,"content":{"richGridRenderer":{"contents":[` + lockup + `]}}}}]}}};`
	m, c, err := ParseChannel([]byte(page), channel, id, "ru")
	if err != nil || len(m) != 1 || len(c) != 1 || c[0].Width != 720 || c[0].URL != signed || m[0].Title != "Alternative" || m[0].TitleLocale != "ru" || len(m[0].ThumbnailURLs) != 1 || m[0].ThumbnailURLs[0] != signed || Describe(c[0]).Variant != 2 {
		t.Fatalf("cards=%+v images=%+v err=%v", m, c, err)
	}
	for _, changed := range []string{
		strings.Replace(page, `"contentId":"`+id, `"contentId":"dQw4w9WgXcQ`, 1),
		strings.Replace(page, "LOCKUP_CONTENT_TYPE_VIDEO", "LOCKUP_CONTENT_TYPE_PLAYLIST", 1),
		strings.Replace(page, "richItemRenderer", "recommendationShelfRenderer", 1),
	} {
		if _, _, err := ParseChannel([]byte(changed), channel, id, "ru"); !errors.Is(err, ErrCardMissing) {
			t.Fatalf("expected no target card: %v", err)
		}
	}
	for _, changed := range []string{strings.Replace(page, "true", "false", 1), strings.Replace(page, channel, "UCxxxxxxxxxxxxxxxxxxxxxx", 1)} {
		if _, _, err := ParseChannel([]byte(changed), channel, id, "ru"); err == nil || errors.Is(err, ErrCardMissing) {
			t.Fatalf("unexpected page accepted: %v", err)
		}
	}
	for _, query := range []string{"", id} {
		u, err := url.Parse(ChannelURL(channel, query, "ru"))
		if err != nil || !allowedURL(u) || u.Query().Get("query") != query || u.Query().Get("hl") != "ru" {
			t.Fatalf("bad channel URL %v", u)
		}
	}
	if ChannelURL("../watch", "", "en") != "" {
		t.Fatal("accepted invalid channel ID")
	}
}
