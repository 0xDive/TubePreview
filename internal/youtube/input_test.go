package youtube

import "testing"

func TestParseVideoID(t *testing.T) {
	const id = "dQw4w9WgXcQ"
	for _, input := range []string{id, "https://youtu.be/" + id + "?si=abc", "https://www.youtube.com/watch?v=" + id, "https://youtube.com/shorts/" + id, "https://youtube.com/live/" + id, "https://www.youtube-nocookie.com/embed/" + id} {
		got, err := ParseVideoID(input)
		if err != nil || got != id {
			t.Errorf("%q: %q, %v", input, got, err)
		}
	}
	for _, input := range []string{"https://youtube.com.evil.example/watch?v=" + id, "https://youtube.com@evil.example/watch?v=" + id, "https://youtu.be:8080/" + id, "https://127.0.0.1/" + id, "https://youtube.com/playlist?list=" + id} {
		if _, err := ParseVideoID(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestSignedThumbnailAndMarker(t *testing.T) {
	id := "dQw4w9WgXcQ"
	raw := "https://i.ytimg.com/vi_lc/" + id + "/hq720_custom_2_ja.jpg?sqp=abc%3D&is=xyz&rs=signed"
	if !ValidThumbnail(raw, id) {
		t.Fatal("valid signed URL rejected")
	}
	p := Describe(Candidate{URL: raw, Provider: "watch-page", Locale: "en-US"})
	if p.URL != raw || p.ObservedLocale != "ja" || p.RequestedLocale != "en-US" || p.Variant != 2 {
		t.Fatalf("unexpected probe: %+v", p)
	}
	for _, bad := range []string{"https://i.ytimg.com.evil.example/vi/" + id + "/hqdefault.jpg", "https://i.ytimg.com/vi/abcdefghijk/hqdefault.jpg", "http://i.ytimg.com/vi/" + id + "/hqdefault.jpg"} {
		if ValidThumbnail(bad, id) {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestWatchParser(t *testing.T) {
	id := "dQw4w9WgXcQ"
	body := []byte(`<script>var ytInitialPlayerResponse = {"playabilityStatus":{"status":"OK"},"videoDetails":{"videoId":"dQw4w9WgXcQ","title":"Example","keywords":["one","two"],"thumbnail":{"thumbnails":[{"url":"https://i.ytimg.com/vi_lc/dQw4w9WgXcQ/hq720_ja.jpg?sqp=abc&rs=signed"},{"url":"https://i.ytimg.com/vi/abcdefghijk/hqdefault.jpg"}]}}};</script>`)
	m, c, e := ParseWatch(body, id, "ja", "JP")
	if e != nil || m.Title != "Example" || len(m.Tags) != 2 || len(c) != 1 || c[0].URL != "https://i.ytimg.com/vi_lc/dQw4w9WgXcQ/hq720_ja.jpg?sqp=abc&rs=signed" {
		t.Fatalf("unexpected parse: %+v %+v %v", m, c, e)
	}
	if _, _, e = ParseWatch(body, "abcdefghijk", "ja", "JP"); e == nil {
		t.Fatal("accepted wrong video")
	}
}

func TestLocaleCatalog(t *testing.T) {
	locales := Locales()
	validated, err := ValidateLocales(locales)
	if err != nil || len(validated) != len(locales) || len(locales) < 8 {
		t.Fatalf("bad locale catalog: %d / %d %v", len(validated), len(locales), err)
	}
	if _, err := ValidateLocales([]string{"../../etc"}); err == nil {
		t.Fatal("invalid locale accepted")
	}
}

func TestDataThumbnailsKeepExactTargetAndProvenance(t *testing.T) {
	const id = "dQw4w9WgXcQ"
	const signed = "https://i.ytimg.com/vi_lc/dQw4w9WgXcQ/maxresdefault_ru.jpg?sqp=abc%3D&rs=signed"
	body := []byte(`{"items":[{"id":"dQw4w9WgXcQ","snippet":{"title":"Original","thumbnails":{"exported":{"url":"` + signed + `","width":1280,"height":720},"other":{"url":"https://i.ytimg.com/vi/abcdefghijk/maxresdefault.jpg"}}}}]}`)
	meta, got, err := ParseData(body, id)
	want := Candidate{URL: signed, Provider: "data-api", Width: 1280, Height: 720}
	if err != nil || meta.Title != "Original" || len(got) != 1 || got[0] != want {
		t.Fatalf("metadata %+v, images %+v, err %v", meta, got, err)
	}
}

func TestExplicitEmptySearchTitleStillSuppliesArt(t *testing.T) {
	const id = "dQw4w9WgXcQ"
	const page = `var ytInitialData = {"videoRenderer":{"videoId":"dQw4w9WgXcQ","title":{"simpleText":"","runs":[{"text":"Fallback"}]},"thumbnail":{"thumbnails":[{"url":"https://i.ytimg.com/vi/dQw4w9WgXcQ/maxresdefault.jpg"}]}}};`
	meta, images, err := ParseSearch([]byte(page), id, "en")
	if err != nil || len(meta) != 0 || len(images) != 1 {
		t.Fatalf("metadata %+v, images %+v, err %v", meta, images, err)
	}
}

func TestSearchCardReportsUploaderForTargetVideo(t *testing.T) {
	const id = "gTKS8SAwUzE"
	const owner = "UCX6OQ3DkcsbYNE6H8uQQuVA"
	const page = `var ytInitialData = {"items":[{"videoRenderer":{"videoId":"gTKS8SAwUzE","title":{"simpleText":"Title"},"thumbnail":{"thumbnails":[{"url":"https://i.ytimg.com/vi/gTKS8SAwUzE/hq720_custom_2.jpg?sqp=small&rs=signed","width":720,"height":404}]},"longBylineText":{"runs":[{"navigationEndpoint":{"browseEndpoint":{"browseId":"UCX6OQ3DkcsbYNE6H8uQQuVA"}}}]}}}]};`
	meta, _, err := ParseSearch([]byte(page), id, "en")
	if err != nil || len(meta) != 1 || meta[0].ChannelID != owner {
		t.Fatalf("metadata %+v, error %v", meta, err)
	}
}

func TestSignedCardInputIsRestrictedToYouTubeVariants(t *testing.T) {
	const id = "NPEm6i4v-jg"
	const path = "/vi/" + id + "/hq720_custom_3.jpg"
	const query = "?sqp=abc==&rs=signed"
	const url = "https://i.ytimg.com" + path + query
	if got, err := ParseVideoID(url); err != nil || got != id {
		t.Fatalf("ID %q: %v", got, err)
	}
	for _, bad := range []string{"https://other.example" + path + query, "http://i.ytimg.com" + path + query, "https://i.ytimg.com" + path, url + "&other=1", url + "#fragment", "https://i.ytimg.com/vi/" + id + "/hq720.jpg" + query} {
		if _, err := ParseVideoID(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
