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
