package youtube

import "testing"

func TestDisplayedWatchText(t *testing.T) {
	const id = "6C-xmYnZ_Rc"
	const player = `var ytInitialPlayerResponse = {"playabilityStatus":{"status":"OK"},"videoDetails":{"videoId":"6C-xmYnZ_Rc","title":"Player title","shortDescription":"Player description","thumbnail":{"thumbnails":[{"url":"https://i.ytimg.com/vi_lc/6C-xmYnZ_Rc/maxresdefault_ru.jpg?rs=intact"}]}}};`
	const primary = `{"videoPrimaryInfoRenderer":{"title":{"runs":[{"text":"Мой "},{"text":"ролик"}]}}}`
	const secondary = `{"videoSecondaryInfoRenderer":{"attributedDescription":{"content":"Моё описание\nЧто дальше?"},"description":{"runs":[{"text":"Older text"}]}}}`
	const panel = `[{"engagementPanelSectionListRenderer":{"targetId":"engagement-panel-structured-description","content":{"structuredDescriptionContentRenderer":{"items":[{"expandableVideoDescriptionBodyRenderer":{"attributedDescriptionBodyText":{"content":"Текст панели"}}}]}}}}]`
	for _, tc := range []struct{ name, endpoint, entries, panels, title, desc, titleLocale, descLocale string }{
		{"visible text", id, primary + "," + secondary, panel, "Мой ролик", "Моё описание\nЧто дальше?", "ru", "ru"},
		{"only panel", id, "", panel, "Player title", "Текст панели", "", "ru"},
		{"legacy runs", id, `{"videoSecondaryInfoRenderer":{"description":{"runs":[{"text":"Два "},{"text":"слова"}]}}}`, "[]", "Player title", "Два слова", "", "ru"},
		{"no displayed text", id, "", "[]", "Player title", "Player description", "", ""},
		{"different current video", "dQw4w9WgXcQ", primary + "," + secondary, panel, "Player title", "Player description", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := `var ytInitialData = {"currentVideoEndpoint":{"watchEndpoint":{"videoId":"` + tc.endpoint + `"}},"contents":{"twoColumnWatchNextResults":{"results":{"results":{"contents":[` + tc.entries + `]}},"secondaryResults":{"videoSecondaryInfoRenderer":{"attributedDescription":{"content":"Wrong video"}}}}},"engagementPanels":` + tc.panels + `};`
			m, images, err := ParseWatch([]byte(player+page), id, "ru", "")
			if err != nil || m.Title != tc.title || m.Description != tc.desc || m.TitleLocale != tc.titleLocale || m.DescriptionLocale != tc.descLocale {
				t.Fatalf("metadata=%+v err=%v", m, err)
			}
			if len(images) != 1 || images[0].URL != "https://i.ytimg.com/vi_lc/6C-xmYnZ_Rc/maxresdefault_ru.jpg?rs=intact" {
				t.Fatalf("lost cover: %v", images)
			}
		})
	}
}
